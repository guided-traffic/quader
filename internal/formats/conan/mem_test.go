package conan

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// twin is the in-memory twin of the data port.
type twin struct {
	mu        sync.Mutex
	revisions []*twinRevision
	published []rows.Published
	// documents and contents are what a remote's blobs hold, by path: the upstream's documents and the stored files.
	documents, contents map[string][]byte
	// live says whether the item at a stored path is live, as the query of a version's files joins them; nil takes every file as live.
	live func(stored string) bool
}

type twinRevision struct {
	key       rows.Key
	row       rows.Revision
	conaninfo []byte
	files     []rows.File
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{documents: map[string][]byte{}, contents: map[string][]byte{}} }

func (t *twin) at(k rows.Key) *twinRevision {
	for _, r := range t.revisions {
		if r.key == k {
			return r
		}
	}
	return nil
}

func (t *twin) byID(id int64) *twinRevision { return t.revisions[id-1] }

func (t *twin) Revision(_ context.Context, _ formats.Tx, k rows.Key) (rows.Revision, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if r := t.at(k); r != nil {
		return r.row, true, nil
	}
	return rows.Revision{}, false, nil
}

// take is the row of a key, written where there is none.
func (t *twin) take(k rows.Key) *twinRevision {
	r := t.at(k)
	if r == nil {
		r = &twinRevision{key: k, row: rows.Revision{ID: int64(len(t.revisions) + 1)}}
		t.revisions = append(t.revisions, r)
	}
	return r
}

func (t *twin) TakeFetched(_ context.Context, _ formats.Tx, k rows.Key) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.take(k).row, nil
}

func (t *twin) StoredDocument(_ context.Context, _ formats.Tx, _ int64, path string, limit int64) ([]byte, bool, error) {
	return t.blob(t.documents, path, limit)
}

func (t *twin) StoredFile(_ context.Context, _ formats.Tx, _ int64, path string, limit int64) ([]byte, bool, error) {
	return t.blob(t.contents, path, limit)
}

func (t *twin) blob(m map[string][]byte, path string, limit int64) ([]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	b, ok := m[path]
	if !ok || int64(len(b)) > limit {
		return nil, false, nil
	}
	return slices.Clone(b), true, nil
}

func (t *twin) VersionFiles(_ context.Context, _ formats.Tx, repoID int64, name, version string) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.File
	for _, r := range t.revisions {
		if r.key.RepoID == repoID && r.key.Name == name && r.key.Version == version {
			ref, err := refs.ParseVersionText(name, version)
			if err != nil {
				return nil, err
			}
			l := location{ref: ref, rrev: r.key.RRev, pkgid: r.key.PackageID, prev: r.key.PRev}
			for _, f := range r.files {
				if f.Stored = l.stored(f.Path); t.live == nil || t.live(f.Stored) {
					out = append(out, f)
				}
			}
		}
	}
	return out, nil
}

func (t *twin) TakeRevision(_ context.Context, _ formats.Tx, k rows.Key) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.take(k)
	if r.row.Complete && !r.row.Held {
		r.row.Complete, r.row.RevisedAt, r.conaninfo = false, time.Time{}, nil
	}
	return r.row, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, revisionID, itemID int64, path string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.byID(revisionID)
	r.files = slices.DeleteFunc(r.files, func(f rows.File) bool { return f.Path == path }) // the item the new one replaces is live no more
	r.files = append(r.files, rows.File{ItemID: itemID, Path: path})
	sort.Slice(r.files, func(i, j int) bool { return r.files[i].Path < r.files[j].Path })
	return nil
}

// fill sets what the queries read of a file's item.
func (t *twin) fill(itemID int64, stored string, sha256 [32]byte, size int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.revisions {
		for i := range r.files {
			if r.files[i].ItemID == itemID {
				r.files[i].Stored, r.files[i].SHA256, r.files[i].Size = stored, sha256, size
			}
		}
	}
}

func (t *twin) Files(_ context.Context, _ formats.Tx, revisionID int64) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.byID(revisionID).files), nil
}

func (t *twin) Complete(_ context.Context, _ formats.Tx, revisionID int64, at time.Time, conaninfo []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.byID(revisionID)
	r.row.Complete, r.row.Held, r.row.RevisedAt, r.conaninfo = true, true, at, conaninfo
	return nil
}

func (t *twin) Pending(_ context.Context, itemID int64) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.revisions {
		if slices.ContainsFunc(r.files, func(f rows.File) bool { return f.ItemID == itemID }) {
			return !r.row.Complete, nil
		}
	}
	return false, nil
}

func (t *twin) Revisions(_ context.Context, _ formats.Tx, k rows.Key, limit int) ([]rows.Dated, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Dated
	for _, r := range t.revisions {
		at := r.key
		at.PRev = ""
		if k.IsRecipe() {
			at.RRev = ""
		}
		rev := r.key.PRev
		if k.IsRecipe() {
			rev = r.key.RRev
		}
		if at == k && r.row.Held {
			out = append(out, rows.Dated{Revision: rev, RevisedAt: r.row.RevisedAt})
		}
	}
	slices.SortFunc(out, func(a, b rows.Dated) int {
		return cmp.Or(b.RevisedAt.Compare(a.RevisedAt), cmp.Compare(b.Revision, a.Revision))
	})
	return out[:min(len(out), limit)], nil
}

func (t *twin) Binaries(_ context.Context, k rows.Key, maxBytes int64) ([]rows.Binary, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Binary
	for _, r := range t.revisions {
		if !r.key.IsRecipe() && r.key.Recipe() == k && r.row.Held && !slices.ContainsFunc(out, func(b rows.Binary) bool { return b.PackageID == r.key.PackageID }) {
			out = append(out, rows.Binary{PackageID: r.key.PackageID, Conaninfo: r.conaninfo})
		}
	}
	slices.SortFunc(out, func(a, b rows.Binary) int { return cmp.Compare(a.PackageID, b.PackageID) })
	for i, n := 0, int64(0); i < len(out); i++ {
		if n += int64(len(out[i].Conaninfo)); n > maxBytes {
			return out[:i+1], nil
		}
	}
	return out, nil
}

func (t *twin) References(_ context.Context, repoID int64, after rows.Reference, to string, limit int) ([]rows.Reference, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	order := func(a, b rows.Reference) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version))
	}
	var out []rows.Reference
	for _, r := range t.revisions {
		x := rows.Reference{Name: r.key.Name, Version: r.key.Version}
		if r.key.RepoID == repoID && r.key.IsRecipe() && r.row.Held && x.Name < to && order(x, after) > 0 {
			out = append(out, x)
		}
	}
	slices.SortFunc(out, order)
	out = slices.Compact(out)
	return out[:min(len(out), limit)], nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.revisions) - 1; i >= 0 && len(out) < limit; i-- {
		r := t.revisions[i]
		if r.key.RepoID == repoID && r.key.Name == name && r.key.IsRecipe() && r.row.Held && !slices.Contains(out, r.key.Version) {
			out = append(out, r.key.Version)
		}
	}
	return out, nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

// noting is the format whose hook tells the twin what the database reads of an item: its path, digest and size.
type noting struct {
	*Format
}

func (f noting) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if err := f.Format.OnCommit(ctx, tx, c); err != nil {
		return err
	}
	if t, ok := c.Data.(*twin); ok {
		t.fill(c.Item.ID, c.Path.Path, [32]byte(c.Digests.SHA256), c.Size)
	}
	return nil
}

// proceedResolver lets every first version through the shadowing check and counts the checks.
type proceedResolver struct {
	formattest.Resolver
	asked *int
}

func (r proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	if r.asked != nil {
		*r.asked++
	}
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every upload through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

// send sends a request of the format's routes.
func send(h *formattest.Host, method, p string, body []byte, opts ...func(*http.Request)) (*formattest.Response, error) {
	return h.Serve(context.Background(), method, p, bytes.NewReader(body), false, append([]func(*http.Request){func(r *http.Request) {
		r.ContentLength = int64(len(body))
	}}, opts...)...)
}

// put uploads one file of a revision with its SHA-1, as the client does.
func put(h *formattest.Host, r conantest.Revision, f conantest.File) (*formattest.Response, error) {
	return send(h, http.MethodPut, r.Path(f.Name), f.Data, func(rq *http.Request) { rq.Header.Set(headerSHA1, f.SHA1()) })
}

// uploaded is a seed step: the upload of revisions in Conan's order, each of which must complete.
func uploaded(rs ...conantest.Revision) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		for _, r := range rs {
			for _, f := range r.Files {
				if res, err := put(h, r, f); err != nil {
					return err
				} else if res.Code != http.StatusCreated {
					return fmt.Errorf("upload of %s: %d %s", r.Path(f.Name), res.Code, res.Body.String())
				}
			}
		}
		return nil
	}
}

// started is a seed step: the upload of a revision without its manifest.
func started(r conantest.Revision) func(h *formattest.Host) error {
	return uploaded(r.Without(manifest.FileName))
}
