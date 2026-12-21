package vsx

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// twin is the in-memory twin of the data port (R-VSX-013): the extensions by their folded ID, the versions a page lists, the files a fill
// stored and the documents the engine stored, by repository. internal/formatdata/vsx is the port over PostgreSQL; the integration area
// test/integration/vsxremote holds the two to the same answers.
type twin struct {
	mu         sync.Mutex
	extensions map[string]rows.Extension
	versions   map[string]rows.Version
	files      map[string]rows.File
	documents  map[string][]byte
	// mapped are the stored paths the URL map holds a row of (R-REPO-043): the kit's host keeps no URL map, so a test notes them.
	mapped map[string]bool
	// keys are the keys the remote's fills handed KeyStored, by repository and key ID.
	keys []string
	// stored are the versions the fills stored, by repository and folded ID, in the order of their first .vsix.
	stored map[string][]string
	// viewFiles and assets are what the screens read of the versions' .vsix files, as a test seeds them: the kit's host links no item
	// to a version the twin could follow.
	viewFiles []rows.ViewFile
	assets    map[string]map[string]rows.Asset
}

var _ Store = (*twin)(nil)

func newTwin() *twin {
	return &twin{
		extensions: map[string]rows.Extension{}, versions: map[string]rows.Version{}, files: map[string]rows.File{},
		documents: map[string][]byte{}, mapped: map[string]bool{}, stored: map[string][]string{}, assets: map[string]map[string]rows.Asset{},
	}
}

func repoKey(repoID int64, parts ...string) string {
	k := strconv.FormatInt(repoID, 10)
	for _, p := range parts {
		k += " " + p
	}
	return k
}

func (t *twin) MirrorExtension(_ context.Context, _ formats.Tx, repoID int64, e rows.Extension) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.extensions[repoKey(repoID, e.Folded)] = e
	return nil
}

func (t *twin) MirrorPage(_ context.Context, _ formats.Tx, repoID int64, e rows.Extension, page string, versions []rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.extensions[repoKey(repoID, e.Folded)]; !ok {
		t.extensions[repoKey(repoID, e.Folded)] = e
	}
	listed := map[string]bool{}
	for _, v := range versions {
		k := repoKey(repoID, e.Folded, v.Version, v.Platform)
		listed[k] = true
		v.SeenAt = time.Now().UTC() // the column's default; a later write keeps it, as the store's upsert does
		if was, ok := t.versions[k]; ok && !was.SeenAt.IsZero() {
			v.SeenAt = was.SeenAt
		}
		t.versions[k] = v
	}
	for k, v := range t.versions {
		if v.Page != page || listed[k] {
			continue
		}
		if _, held := t.files[k]; held {
			v.Page = ""
			t.versions[k] = v
			continue
		}
		delete(t.versions, k)
	}
	return nil
}

func (t *twin) DropPages(_ context.Context, _ formats.Tx, repoID int64, pages []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	prefix := repoKey(repoID) + " "
	for k, v := range t.versions {
		if len(k) < len(prefix) || k[:len(prefix)] != prefix || !slices.Contains(pages, v.Page) {
			continue
		}
		if _, held := t.files[k]; held {
			v.Page = ""
			t.versions[k] = v
			continue
		}
		delete(t.versions, k)
	}
	return nil
}

func (t *twin) ListedVersion(_ context.Context, _ formats.Tx, repoID int64, folded, version, platform string) (rows.Version, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.versions[repoKey(repoID, folded, version, platform)]
	return v, ok, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, repoID int64, folded string, f rows.File) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.files[repoKey(repoID, folded, f.Version, f.Platform)] = f
	k := repoKey(repoID, folded)
	t.stored[k] = append(slices.DeleteFunc(t.stored[k], func(v string) bool { return v == f.Version }), f.Version)
	return nil
}

func (t *twin) ViewFiles(_ context.Context, versionIDs []int64) ([]rows.ViewFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewFile
	for _, f := range t.viewFiles {
		if slices.Contains(versionIDs, f.VersionID) {
			out = append(out, f)
		}
	}
	return out, nil
}

func (t *twin) ViewAssets(_ context.Context, f rows.ViewFile, _ untrusted.Limits, want map[string]int64) (map[string]rows.Asset, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]rows.Asset{}
	for kind, max := range want {
		a, ok := t.assets[f.Path][kind]
		if !ok {
			continue
		}
		if int64(len(a.Data)) > max {
			a.Data, a.Cut = a.Data[:max], true
		}
		out[kind] = a
	}
	return out, nil
}

// ViewFind finds nothing: the description search is a statement over the rows, which the integration area vsxremote runs (view_test.go).
func (*twin) ViewFind(context.Context, []string, string, int) ([]int64, error) { return nil, nil }

func (t *twin) StoredVersions(_ context.Context, repoID int64, folded string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	vs := slices.Clone(t.stored[repoKey(repoID, folded)])
	slices.Reverse(vs)
	return vs[:min(len(vs), max(limit, 0))], nil
}

func (t *twin) StoredDocument(_ context.Context, _ formats.Tx, repoID int64, path string, limit int64) ([]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	doc, ok := t.documents[repoKey(repoID, path)]
	if !ok || int64(len(doc)) > limit {
		return nil, false, nil
	}
	return slices.Clone(doc), true, nil
}

func (t *twin) Extensions(_ context.Context, _ formats.Tx, repoID int64, folded []string) ([]rows.Listed, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Listed
	for _, f := range folded {
		e, ok := t.extensions[repoKey(repoID, f)]
		if !ok {
			continue
		}
		l := rows.Listed{Extension: e}
		prefix := repoKey(repoID, f) + " "
		for k, v := range t.versions {
			if strings.HasPrefix(k, prefix) {
				l.Versions = append(l.Versions, v)
			}
		}
		out = append(out, l)
	}
	return out, nil
}

func (t *twin) Folded(_ context.Context, _ formats.Tx, repoID int64) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	prefix := repoKey(repoID) + " "
	for k, e := range t.extensions {
		if strings.HasPrefix(k, prefix) {
			out = append(out, e.Folded)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (t *twin) KeyStored(_ context.Context, _ formats.Tx, repoID int64, keyID string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.keys = append(t.keys, repoKey(repoID, keyID))
	return nil
}

func (t *twin) Mapped(_ context.Context, _ formats.Tx, repoID int64, paths []string) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, p := range paths {
		if t.mapped[repoKey(repoID, p)] {
			out = append(out, p)
		}
	}
	return out, nil
}

// mapPath notes a URL map row of a stored path.
func (t *twin) mapPath(repoID int64, path string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.mapped[repoKey(repoID, path)] = true
}

// storeDocument stores a document as the engine stores what it fetched.
func (t *twin) storeDocument(repoID int64, path string, doc []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.documents[repoKey(repoID, path)] = slices.Clone(doc)
}

// file is the row of a stored .vsix.
func (t *twin) file(repoID int64, folded, version, platform string) (rows.File, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f, ok := t.files[repoKey(repoID, folded, version, platform)]
	return f, ok
}

// hostOptions are the kit's host of a repository of the format: a remote over the kit's upstream, the twin as its data port. The class
// remote is the format's only class until VSX-11 and VSX-12.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{
		Data: newTwin(), Class: formats.Remote, RemoteURL: kitUpstream, Remote: kitRemote(kitKept, kitRefused),
	}
}

// testHost is a remote over up with a fresh twin.
func testHost(up *formattest.MemRemote) *formattest.Host { return testHostOver(up, newTwin()) }

// testHostOver is a remote over up whose data port is tw, so that a second host reads what the first one's fills wrote.
func testHostOver(up *formattest.MemRemote, tw *twin) *formattest.Host {
	o := hostOptions()
	o.Remote, o.Data = up, tw
	return formattest.NewHost(New(), o)
}

// codeOf is the code of an error of errs, "" for none.
func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}
