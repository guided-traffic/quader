package cran

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// twin is the in-memory twin of the data port: the files by item in the order of their uploads, the spellings, the revisions and the
// published events.
type twin struct {
	mu        sync.Mutex
	files     map[int64]rows.File
	order     []int64
	names     map[string]string // repo/fold -> spelling
	revs      map[string]rows.Revision
	published []rows.Published
	// indexes are the source indexes the remotes store, by repository: the path and the bytes; fills the repositories whose index fill
	// was queued.
	indexes map[int64][]twinIndex
	fills   []int64
	// beside are the PACKAGES the port names once the PACKAGES.gz of their directory is left out.
	beside []twinIndex
	// opened are the paths of the stored lists opened.
	opened []string
	// lost is how many files Directory hands over before it starts over, as a transaction repeated after a lost connection does.
	lost int
}

// twinIndex is a package list a remote of the twin stores, the source list first.
type twinIndex struct {
	path string
	body []byte
	// lost says that the object store has lost the bytes, which the first read of them marks, as the blob store does; gone that the
	// upstream deleted the list, whose row the port then leaves out.
	lost, marked, gone bool
}

var _ Store = (*twin)(nil)

func newTwin() *twin {
	return &twin{files: map[int64]rows.File{}, names: map[string]string{}, revs: map[string]rows.Revision{}, indexes: map[int64][]twinIndex{}}
}

func (t *twin) VersionFile(_ context.Context, _ formats.Tx, repoID int64, dir, name, canon string) (rows.File, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.files {
		if r.RepoID == repoID && r.Dir == dir && r.Name == name && r.Canon == canon {
			return r, true, nil
		}
	}
	return rows.File{}, false, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, r rows.File) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, o := range t.files {
		if o.RepoID == r.RepoID && o.Dir == r.Dir && (o.File == r.File || o.Name == r.Name && o.Canon == r.Canon) && id != r.ItemID {
			return fmt.Errorf("twin: %s/%s holds a file of %s %s", r.Dir, o.File, r.Name, r.Version)
		}
	}
	r.StoredAt = time.Now()
	t.files[r.ItemID] = r
	t.order = append(t.order, r.ItemID)
	return nil
}

// kept reports a file of the spelling.
func (t *twin) kept(repoID int64, name string) bool {
	for _, r := range t.files {
		if r.RepoID == repoID && r.Name == name {
			return true
		}
	}
	return false
}

func (t *twin) Spelling(_ context.Context, repoID int64, name string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	held := t.names[fmt.Sprint(repoID, "/", strings.ToLower(name))]
	if held != "" && t.kept(repoID, held) {
		return held, nil
	}
	return "", nil
}

func (t *twin) TakeName(_ context.Context, _ formats.Tx, repoID int64, name string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := fmt.Sprint(repoID, "/", strings.ToLower(name))
	if held := t.names[k]; held != "" && held != name && t.kept(repoID, held) {
		return held, nil
	}
	t.names[k] = name
	return name, nil
}

func (t *twin) RaiseRevision(_ context.Context, _ formats.Tx, repoID int64, dir string) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := fmt.Sprint(repoID, "/", dir)
	r := rows.Revision{Revision: t.revs[k].Revision + 1, ChangedAt: time.Now().UTC().Truncate(time.Microsecond)}
	t.revs[k] = r
	return r, nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out, canons []string
	// The newest upload first; of versions R holds equal, the spelling of the first file stored.
	first := map[string]string{}
	for _, id := range t.order {
		if r, ok := t.files[id]; ok && r.RepoID == repoID && r.Name == name && first[r.Canon] == "" {
			first[r.Canon] = r.Version
		}
	}
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		r, ok := t.files[t.order[i]]
		if ok && r.RepoID == repoID && r.Name == name && r.State == rows.StateLive && !slices.Contains(canons, r.Canon) {
			canons = append(canons, r.Canon)
			out = append(out, first[r.Canon])
		}
	}
	return out, nil
}

func (t *twin) Revision(_ context.Context, repoID int64, dir string) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.revs[fmt.Sprint(repoID, "/", dir)], nil
}

// live is the directory's live files by name and item, as the statement orders them.
func (t *twin) live(repoID int64, dir string) []rows.File {
	var out []rows.File
	for _, r := range t.files {
		if r.RepoID == repoID && r.Dir == dir && r.State == rows.StateLive {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b rows.File) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return int(a.ItemID - b.ItemID)
	})
	return out
}

func (t *twin) Directory(_ context.Context, repoID int64, dir string, begin func(rows.Revision) error, file func(*rows.File) error) error {
	t.mu.Lock()
	rev, files := t.revs[fmt.Sprint(repoID, "/", dir)], t.live(repoID, dir)
	t.mu.Unlock()
	for _, attempt := range [][]rows.File{files[:min(t.lost, len(files))], files} {
		if err := begin(rev); err != nil {
			return err
		}
		for i := range attempt {
			if err := file(&attempt[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *twin) NameFiles(_ context.Context, repoID int64, dir, name string) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.File
	for _, r := range t.live(repoID, dir) {
		if r.Name == name {
			r.Description = nil
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b rows.File) int { return a.StoredAt.Compare(b.StoredAt) })
	return out, nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

func (t *twin) SetFileState(_ context.Context, _ formats.Tx, repoID int64, items []int64, state string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range items {
		if r, ok := t.files[id]; ok && r.RepoID == repoID {
			r.State = state
			t.files[id] = r
		}
	}
	return nil
}

func (t *twin) RemoveFiles(_ context.Context, _ formats.Tx, repoID int64, items []int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range items {
		if r, ok := t.files[id]; ok && r.RepoID == repoID {
			delete(t.files, id)
		}
	}
	return nil
}

func (t *twin) VersionCounts(_ context.Context, _ formats.Tx, repoID int64, name, canon string) (live, trashed int64, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.files {
		if r.RepoID != repoID || r.Name != name || r.Canon != canon {
			continue
		}
		if r.State == rows.StateTrashed {
			trashed++
		} else {
			live++
		}
	}
	return live, trashed, nil
}

func (t *twin) FileByItem(_ context.Context, _ formats.Tx, repoID, itemID int64) (rows.File, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.files[itemID]
	return r, ok && r.RepoID == repoID, nil
}

func (t *twin) RemoteIndexes(_ context.Context, repoID int64) ([]rows.StoredDocument, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.StoredDocument
	for _, x := range t.indexes[repoID] {
		if x.marked && x.gone {
			out = append(out, docsOf(t.beside)...)
			continue
		}
		out = append(out, docsOf([]twinIndex{x})...)
	}
	return out, nil
}

func docsOf(xs []twinIndex) (out []rows.StoredDocument) {
	for _, x := range xs {
		out = append(out, rows.StoredDocument{Path: x.path, SHA256: sha256.Sum256(x.body), Size: int64(len(x.body)), Lost: x.marked})
	}
	return out
}

func (t *twin) OpenDocument(_ context.Context, d rows.StoredDocument) (io.ReadCloser, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.opened = append(t.opened, d.Path)
	for _, lists := range append(slices.Collect(maps.Values(t.indexes)), t.beside) {
		for i, x := range lists {
			if sha256.Sum256(x.body) == d.SHA256 {
				if x.lost {
					lists[i].marked = true
					return nil, fmt.Errorf("the object store has lost %s", x.path)
				}
				return io.NopCloser(bytes.NewReader(x.body)), nil
			}
		}
	}
	return nil, fmt.Errorf("no stored document %x", d.SHA256)
}

func (t *twin) QueueIndexFill(_ context.Context, repoID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fills = append(t.fills, repoID)
	return nil
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every upload through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

// put sends PUT of body to a path of the layout.
func put(h *formattest.Host, p string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPut, p, bytes.NewReader(body), false, func(r *http.Request) {
		r.ContentLength = int64(len(body))
	})
}

// get sends GET of a path of the layout.
func get(h *formattest.Host, p string) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodGet, p, nil, false)
}

// stored is a seed step: the PUT of a package file to its directory that must store it.
func stored(dir string, s crantest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		p := dir + "/" + crantest.File(s)
		r, err := put(h, p, crantest.Build(s))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("upload %s: %d %s", p, r.Code, r.Body.String())
		}
		return err
	}
}

// source is a seed step: a source package's upload to src/contrib.
func source(name, v string) func(h *formattest.Host) error {
	return stored(dirSources, crantest.Source(name, v))
}

// The view's part of the port: the twin links no item to a generic version, so it describes none and finds none; view_test.go holds the
// view's reading of the rows.
func (t *twin) ViewLeads(context.Context, []int64) ([]rows.ViewFile, error) { return nil, nil }
func (t *twin) ViewFiles(context.Context, []int64) ([]rows.ViewFile, error) { return nil, nil }
func (t *twin) ViewFind(context.Context, []string, string, int) ([]int64, error) {
	return nil, nil
}
func (t *twin) PutDependencies(context.Context, formats.Tx, int64) error { return nil }
