package conan

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// twin is the in-memory twin of the data port. What the queries read of an item (its path, digest, size and whether it is live or in the
// trash) the noting format tells it, and a hook that fails leaves it as it was, as the rolled back transaction does.
type twin struct {
	mu        sync.Mutex
	lastID    int64
	revisions []*twinRevision
	items     map[int64]rows.File // what the noting format said of an item
	trashed   map[int64]bool      // the items in the trash
	published []rows.Published
	// documents and contents are what a remote's blobs hold, by path: the upstream's documents and the stored files.
	documents, contents map[string][]byte
	// unchecked is the stored path of an archive with the mark of one.
	unchecked string
	// notes are what the last copy said of its version.
	notes []string
	// repos are the qualified names of the repositories by their id, which FolderBinaries asks by.
	repos map[int64]string
}

type twinRevision struct {
	key       rows.Key
	row       rows.Revision // Held is computed
	conaninfo []byte
	recipe    []byte      // the facts of a recipe revision's recipe
	files     []rows.File // of live items and of items in the trash
	goneAt    time.Time   // the mark of a revision the upstream no longer lists
	arrivals  int         // how often TakeRevision noted the arrival of a file
}

var _ Store = (*twin)(nil)

func newTwin() *twin {
	return &twin{items: map[int64]rows.File{}, trashed: map[int64]bool{}, documents: map[string][]byte{}, contents: map[string][]byte{}}
}

// live are the files of live items.
func (t *twin) live(r *twinRevision) []rows.File {
	return slices.DeleteFunc(slices.Clone(r.files), func(f rows.File) bool { return t.trashed[f.ItemID] })
}

func (t *twin) held(r *twinRevision) bool {
	return r.row.Complete && slices.ContainsFunc(t.live(r), func(f rows.File) bool { return f.Path == manifest.FileName })
}

func (t *twin) read(r *twinRevision) rows.Revision {
	out := r.row
	out.Held = t.held(r)
	return out
}

func (t *twin) at(k rows.Key) *twinRevision {
	i := slices.IndexFunc(t.revisions, func(r *twinRevision) bool { return r.key == k })
	if i < 0 {
		return nil
	}
	return t.revisions[i]
}

func (t *twin) byID(id int64) *twinRevision {
	return t.revisions[slices.IndexFunc(t.revisions, func(r *twinRevision) bool { return r.row.ID == id })]
}

func (t *twin) Revision(_ context.Context, _ formats.Tx, k rows.Key) (rows.Revision, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if r := t.at(k); r != nil {
		return t.read(r), true, nil
	}
	return rows.Revision{}, false, nil
}

func (t *twin) TakeRevision(ctx context.Context, tx formats.Tx, k rows.Key) (rows.Revision, error) {
	return t.TakeFetched(ctx, tx, k, false)
}

func (t *twin) TakeFetched(_ context.Context, _ formats.Tx, k rows.Key, unlisted bool) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.at(k)
	if r == nil {
		t.lastID++
		r = &twinRevision{key: k, row: rows.Revision{ID: t.lastID}}
		t.revisions = append(t.revisions, r)
	}
	switch {
	case !unlisted:
		r.goneAt = time.Time{}
	case r.goneAt.IsZero():
		r.goneAt = time.Now().UTC()
	}
	r.arrivals++
	return t.read(r), nil
}

func (t *twin) HoldDocumentDigest(_ context.Context, tx formats.Tx, _ int64, path string) ([32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.HeldDigest(tx, t.documents[path])
}

// UpstreamRevisions marks and clears as the statements ConanUpstreamMark and ConanUpstreamClear do.
func (t *twin) UpstreamRevisions(_ context.Context, _ formats.Tx, k rows.Key, listed []string, gone bool) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.revisions {
		rev := r.key.PRev
		if r.key.IsRecipe() {
			rev = r.key.RRev
		}
		switch {
		case r.key.RepoID != k.RepoID || r.key.Name != k.Name || r.key.Version != k.Version || r.key.PackageID != k.PackageID,
			k.RRev != "" && r.key.RRev != k.RRev, k.PRev != "" && r.key.PRev != k.PRev:
		case slices.Contains(listed, rev):
			r.goneAt = time.Time{}
		case gone && r.goneAt.IsZero():
			r.goneAt = time.Now().UTC()
		}
	}
	return nil
}

func (t *twin) StoredDocument(ctx context.Context, _ int64, path string, limit int64) ([]byte, [32]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDocument(ctx, t.documents[path], limit)
}

func (t *twin) DocumentDigest(_ context.Context, _ formats.Tx, _ int64, path string) ([32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDigest(t.documents[path]), nil
}

func (t *twin) StoredMetadata(_ context.Context, _ formats.Tx, _ int64, folder string) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for p := range t.documents {
		if strings.HasPrefix(p, folder+"/") {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (t *twin) StoredFile(ctx context.Context, _ int64, path string, limit int64) ([]byte, [32]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDocument(ctx, t.contents[path], limit)
}

func (t *twin) FileDigest(_ context.Context, _ formats.Tx, _ int64, path string) ([32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDigest(t.contents[path]), nil
}

func (t *twin) VersionFiles(_ context.Context, _ formats.Tx, repoID int64, name, version string) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.File
	for _, r := range t.revisions {
		if r.key.RepoID == repoID && r.key.Name == name && r.key.Version == version {
			out = append(out, t.live(r)...)
		}
	}
	slices.SortFunc(out, func(a, b rows.File) int { return cmp.Compare(a.Stored, b.Stored) })
	return out, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, revisionID, itemID int64, path string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.byID(revisionID)
	f := t.items[itemID]
	f.ItemID, f.Path = itemID, path
	// The item the new one replaces is live no more; one in the trash keeps its row.
	r.files = slices.DeleteFunc(r.files, func(f rows.File) bool { return f.Path == path && !t.trashed[f.ItemID] })
	r.files = append(r.files, f)
	sort.Slice(r.files, func(i, j int) bool { return r.files[i].Path < r.files[j].Path })
	return nil
}

// note sets what the queries read of a file's item.
func (t *twin) note(itemID int64, stored string, sha256 []byte, size int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.items[itemID] = rows.File{Stored: stored, SHA256: [32]byte(sha256), Size: size}
}

// itemAt is the live item a repository stores at a path.
func (t *twin) itemAt(repoID int64, stored string) int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.revisions {
		for _, f := range t.live(r) {
			if r.key.RepoID == repoID && f.Stored == stored {
				return f.ItemID
			}
		}
	}
	return 0
}

// gone notes that an item went to the trash, or away for good, which takes its file's row.
func (t *twin) gone(itemID int64, trash bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if trash {
		t.trashed[itemID] = true
		return
	}
	delete(t.trashed, itemID)
	for _, r := range t.revisions {
		r.files = slices.DeleteFunc(r.files, func(f rows.File) bool { return f.ItemID == itemID })
	}
}

func (t *twin) back(itemID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.trashed, itemID)
}

// atomically runs a hook and undoes what it wrote when it fails.
func (t *twin) atomically(hook func() error) error {
	t.mu.Lock()
	lastID, published, trashed := t.lastID, slices.Clone(t.published), maps.Clone(t.trashed)
	revisions := make([]*twinRevision, len(t.revisions))
	for i, r := range t.revisions {
		c := *r
		c.files = slices.Clone(r.files)
		revisions[i] = &c
	}
	t.mu.Unlock()
	err := hook()
	if err != nil {
		t.mu.Lock()
		t.lastID, t.published, t.trashed, t.revisions = lastID, published, trashed, revisions
		t.mu.Unlock()
	}
	return err
}

func (t *twin) Files(_ context.Context, _ formats.Tx, revisionID int64) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.live(t.byID(revisionID)), nil
}

func (t *twin) Complete(_ context.Context, _ formats.Tx, revisionID int64, at time.Time, conaninfo, recipe []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.byID(revisionID)
	r.row.Complete, r.row.RevisedAt, r.conaninfo, r.recipe = true, at, conaninfo, recipe
	return nil
}

func (t *twin) CompleteCopy(ctx context.Context, tx formats.Tx, revisionID, sourceID int64, at time.Time) error {
	t.mu.Lock()
	src := t.byID(sourceID)
	conaninfo, recipe := src.conaninfo, src.recipe
	t.mu.Unlock()
	return t.Complete(ctx, tx, revisionID, at, conaninfo, recipe)
}

// newest is the newest held revision of a version's recipe, and how many it holds.
func (t *twin) newest(k rows.ViewKey) (*twinRevision, int) {
	var out *twinRevision
	n := 0
	for _, r := range t.revisions {
		if r.key.RepoID != k.RepoID || r.key.Name != k.Name || r.key.Version != k.Version || !r.key.IsRecipe() || !t.held(r) {
			continue
		}
		n++
		if out == nil || cmp.Or(r.row.RevisedAt.Compare(out.row.RevisedAt), cmp.Compare(r.key.RRev, out.key.RRev)) > 0 {
			out = r
		}
	}
	return out, n
}

func (t *twin) hasUnchecked(r *twinRevision) bool {
	return t.unchecked != "" && slices.ContainsFunc(t.live(r), func(f rows.File) bool { return f.Stored == t.unchecked })
}

func (t *twin) ViewVersions(_ context.Context, keys []rows.ViewKey) ([]rows.ViewVersion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewVersion
	for i, k := range keys {
		r, n := t.newest(k)
		if r == nil {
			continue
		}
		v := rows.ViewVersion{At: i, RRev: r.key.RRev, RevisedAt: r.row.RevisedAt, Recipe: r.recipe, Revisions: n}
		for _, o := range t.revisions {
			if o.key.RepoID == k.RepoID && o.key.Name == k.Name && o.key.Version == k.Version && t.hasUnchecked(o) {
				v.Unchecked = true
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func (t *twin) ViewBinaries(_ context.Context, k rows.Key, limit int, maxBytes int64) ([]rows.ViewBinary, int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	byID := map[string]*rows.ViewBinary{}
	for _, r := range t.revisions {
		if r.key.IsRecipe() || r.key.Recipe() != k || !t.held(r) {
			continue
		}
		b := byID[r.key.PackageID]
		if b == nil {
			b = &rows.ViewBinary{PackageID: r.key.PackageID}
			byID[r.key.PackageID] = b
		}
		b.Revisions++
		if b.PRev == "" || cmp.Or(r.row.RevisedAt.Compare(b.RevisedAt), cmp.Compare(r.key.PRev, b.PRev)) > 0 {
			b.PRev, b.RevisedAt, b.Conaninfo, b.Unchecked, b.Size, b.GoneAt = r.key.PRev, r.row.RevisedAt, r.conaninfo, t.hasUnchecked(r), 0, r.goneAt
			for _, f := range t.live(r) {
				if strings.HasPrefix(f.Path, "conan_package.") {
					b.Size += f.Size
				}
			}
		}
	}
	out := make([]rows.ViewBinary, 0, len(byID))
	for _, b := range byID {
		out = append(out, *b)
	}
	slices.SortFunc(out, func(a, b rows.ViewBinary) int { return cmp.Compare(a.PackageID, b.PackageID) })
	total := len(out)
	for i, n := 0, int64(0); i < len(out); i++ {
		if i == limit || n > maxBytes {
			return out[:i], total, nil
		}
		n += int64(len(out[i].Conaninfo))
	}
	return out, total, nil
}

func (t *twin) FolderBinaries(_ context.Context, recipes []rows.RecipeRef, limit int, maxBytes int64) ([]rows.FolderBinary, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	first := map[rows.Key]*twinRevision{}
	facts := map[rows.Key][]byte{}
	for _, r := range t.revisions {
		if r.key.IsRecipe() {
			facts[r.key] = r.recipe
			continue
		}
		b := r.key
		b.PRev = ""
		if r.row.Complete && len(t.live(r)) > 0 && (first[b] == nil || r.row.RevisedAt.Before(first[b].row.RevisedAt)) {
			first[b] = r
		}
	}
	keys := slices.SortedFunc(maps.Keys(first), func(a, b rows.Key) int {
		return cmp.Or(cmp.Compare(a.RRev, b.RRev), first[a].row.RevisedAt.Compare(first[b].row.RevisedAt), cmp.Compare(a.PackageID, b.PackageID))
	})
	var out []rows.FolderBinary
	n := int64(0)
	for _, k := range keys {
		ref := rows.RecipeRef{Repo: t.repos[k.RepoID], Name: k.Name, Version: k.Version, RRev: k.RRev}
		if !slices.Contains(recipes, ref) {
			continue
		}
		if len(out) == limit || n > maxBytes {
			break
		}
		n += int64(len(first[k].conaninfo))
		out = append(out, rows.FolderBinary{RecipeRef: ref, PackageID: k.PackageID, Conaninfo: first[k].conaninfo, Recipe: facts[k.Recipe()]})
	}
	return out, nil
}

// ViewFind, ViewDeprecated and PutDependencies work on the version rows, which the kit's host keeps to itself: test/integration/conanlocal
// tests them.
func (t *twin) ViewFind(context.Context, []string, string, string, int) ([]int64, error) {
	return nil, nil
}

func (t *twin) ViewDeprecated(context.Context, []string, int) ([]int64, error) { return nil, nil }

func (t *twin) PutDependencies(context.Context, formats.Tx, int64) error { return nil }

func (t *twin) Pending(_ context.Context, itemID int64) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range t.revisions {
		if slices.ContainsFunc(r.files, func(f rows.File) bool { return f.ItemID == itemID }) {
			return !t.held(r), nil
		}
	}
	return false, nil
}

func (t *twin) FilesBelow(_ context.Context, _ formats.Tx, k rows.Key) ([]rows.FileBelow, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.FileBelow
	for _, r := range t.revisions {
		if r.key == k || k.IsRecipe() && r.key.Recipe() == k {
			for _, f := range t.live(r) {
				out = append(out, rows.FileBelow{Stored: f.Stored, Complete: r.row.Complete})
			}
		}
	}
	slices.SortFunc(out, func(a, b rows.FileBelow) int { return cmp.Compare(a.Stored, b.Stored) })
	return out, nil
}

func (t *twin) HeldRevisions(_ context.Context, _ formats.Tx, repoID int64, ref rows.Reference) ([]rows.HeldRevision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.HeldRevision
	for _, r := range t.revisions {
		if r.key.RepoID == repoID && r.key.Name == ref.Name && r.key.Version == ref.Version && t.held(r) {
			h := rows.HeldRevision{ID: r.row.ID, Key: r.key, RevisedAt: r.row.RevisedAt, Files: t.live(r)}
			if slices.ContainsFunc(h.Files, func(f rows.File) bool { return f.Stored == t.unchecked }) {
				h.Unchecked = t.unchecked
			}
			out = append(out, h)
		}
	}
	slices.SortFunc(out, func(a, b rows.HeldRevision) int {
		return cmp.Or(a.RevisedAt.Compare(b.RevisedAt), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

func (t *twin) DropEmptied(_ context.Context, _ formats.Tx, repoID int64, ref rows.Reference) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.revisions = slices.DeleteFunc(t.revisions, func(r *twinRevision) bool {
		return r.key.RepoID == repoID && r.key.Name == ref.Name && r.key.Version == ref.Version && len(r.files) == 0
	})
	return nil
}

// Adopt and EmptiedVersions work on the version rows of trashed items, which the kit's host keeps to itself: test/integration/conanlocal
// tests them.
func (t *twin) Adopt(context.Context, formats.Tx, int64, rows.Reference, int64) error { return nil }

func (t *twin) EmptiedVersions(context.Context, formats.Tx, int64, rows.Reference) ([]int64, error) {
	return nil, nil
}

func (t *twin) ViewPending(_ context.Context, k rows.ViewKey, limit int) ([]rows.Pending, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Pending
	for _, r := range slices.Backward(t.revisions) {
		if r.key.RepoID != k.RepoID || r.key.Name != k.Name || r.key.Version != k.Version || r.row.Complete || len(t.live(r)) == 0 {
			continue
		}
		out = append(out, rows.Pending{RRev: r.key.RRev, PackageID: r.key.PackageID, LastFileAt: r.row.LastFileAt, Files: len(t.live(r))})
	}
	return out[:min(len(out), limit)], nil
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
		if at == k && t.held(r) {
			out = append(out, rows.Dated{Revision: rev, RevisedAt: r.row.RevisedAt, GoneAt: r.goneAt})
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
		if !r.key.IsRecipe() && r.key.Recipe() == k && t.held(r) && !slices.ContainsFunc(out, func(b rows.Binary) bool { return b.PackageID == r.key.PackageID }) {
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
		if r.key.RepoID == repoID && r.key.IsRecipe() && t.held(r) && x.Name < to && order(x, after) > 0 {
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
		if r.key.RepoID == repoID && r.key.Name == name && r.key.IsRecipe() && t.held(r) && !slices.Contains(out, r.key.Version) {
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

// noting is the format whose hooks tell the twin what the database reads of an item, before the format's own runs.
type noting struct {
	*Format
}

func (f noting) OnCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	t, ok := c.Data.(*twin)
	if !ok {
		return f.Format.OnCommit(ctx, tx, c)
	}
	return t.atomically(func() error {
		t.note(c.Item.ID, c.Path.Path, c.Digests.SHA256, c.Size)
		return f.Format.OnCommit(ctx, tx, c)
	})
}

func (f noting) OnItemsRemoved(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	t := e.Data.(*twin)
	return t.atomically(func() error {
		for _, it := range e.Items {
			t.gone(it.Item.ID, e.Reason == "trash")
		}
		return f.Format.OnItemsRemoved(ctx, tx, e)
	})
}

func (f noting) OnItemsRestored(ctx context.Context, tx formats.Tx, e formats.ItemsEvent) error {
	t := e.Data.(*twin)
	return t.atomically(func() error {
		for _, it := range e.Items {
			t.back(it.Item.ID)
		}
		return f.Format.OnItemsRestored(ctx, tx, e)
	})
}

func (f noting) OnItemsCopied(ctx context.Context, tx formats.Tx, e formats.CopyEvent) error {
	t := e.Data.(*twin)
	return t.atomically(func() error {
		for _, it := range e.Items {
			t.note(it.Target.ID, it.Target.Path, it.SHA256, it.Size)
		}
		return f.Format.OnItemsCopied(ctx, tx, e)
	})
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
