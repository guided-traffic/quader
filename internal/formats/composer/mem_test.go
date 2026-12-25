package composer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/archive"
	"github.com/guided-traffic/quader/internal/formats/composer/composertest"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// twin is the in-memory twin of the data port: the version rows in the order of their uploads, the published events, the abandoned
// marks with their metadata_changed events, a remote's stored documents by repository and path, and the archives the seeds uploaded by
// their SHA-256, which the README is read from as the port reads it from the blob store.
type twin struct {
	mu        sync.Mutex
	versions  []rows.Version
	published []rows.Published
	abandoned map[rows.PackageKey]rows.Abandoned
	changes   []string
	docs      map[docKey][]byte
	archives  map[[32]byte][]byte
	// ids are the rows of package versions by their ids: PutVersionFacts names the id, and the PutVersion, PutRemoteVersion or CopyVersion
	// that follows it in the same commit (pending) the row.
	ids     map[int64]rowKey
	pending int64
	// now is the clock of a version's row, the Host's (formattest.Clocked).
	now func() time.Time
}

// rowKey names a version row.
type rowKey struct {
	repo             int64
	name, normalized string
}

// bind gives the pending package version id the row; the caller holds the lock.
func (t *twin) bind(k rowKey) {
	if t.pending == 0 {
		return
	}
	if t.ids == nil {
		t.ids = map[int64]rowKey{}
	}
	t.ids[t.pending], t.pending = k, 0
}

// keepArchive keeps an archive a seed uploads, for the README.
func (t *twin) keepArchive(b []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.archives == nil {
		t.archives = map[[32]byte][]byte{}
	}
	t.archives[sha256.Sum256(b)] = b
}

// docKey names a remote's stored document.
type docKey struct {
	repo int64
	path string
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{now: time.Now} }

// UseClock implements formattest.Clocked.
func (t *twin) UseClock(now func() time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.now = now
}

func (t *twin) find(repoID int64, name, normalized string) int {
	return slices.IndexFunc(t.versions, func(v rows.Version) bool {
		return v.RepoID == repoID && v.Name == name && v.Normalized == normalized
	})
}

func (t *twin) Version(_ context.Context, _ formats.Tx, repoID int64, name, normalized string) (rows.Version, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(repoID, name, normalized); i >= 0 {
		return t.versions[i], true, nil
	}
	return rows.Version{}, false, nil
}

func (t *twin) PutVersion(_ context.Context, _ formats.Tx, v rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	v.State, v.PublishedAt = rows.StateLive, t.now().UTC().Truncate(time.Microsecond)
	if i := t.find(v.RepoID, v.Name, v.Normalized); i >= 0 {
		if t.versions[i].State == rows.StateLive {
			return fmt.Errorf("twin: %s %s is live", v.Name, v.Normalized)
		}
		t.versions = slices.Delete(t.versions, i, i+1)
	}
	t.versions = append(t.versions, v)
	t.bind(rowKey{v.RepoID, v.Name, v.Normalized})
	return nil
}

func (t *twin) Entries(_ context.Context, repoID int64, name string, visit func(*rows.Version) error) error {
	t.mu.Lock()
	var live []rows.Version
	for _, v := range t.versions {
		if v.RepoID == repoID && v.Name == name && v.State == rows.StateLive {
			live = append(live, v)
		}
	}
	t.mu.Unlock()
	slices.SortStableFunc(live, func(a, b rows.Version) int { return bytes.Compare(b.SortKey, a.SortKey) })
	for i := range live {
		if err := visit(&live[i]); err != nil {
			return err
		}
	}
	return nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.versions) - 1; i >= 0 && len(out) < limit; i-- {
		if v := t.versions[i]; v.RepoID == repoID && v.Name == name && v.State == rows.StateLive {
			out = append(out, v.Version)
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

func (t *twin) RemoveVersion(_ context.Context, _ formats.Tx, repoID int64, name, normalized, state string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(repoID, name, normalized)
	if i < 0 || t.versions[i].State == rows.StateDeleted {
		return false, nil
	}
	t.versions[i].State = state
	return true, nil
}

func (t *twin) RestoreVersion(_ context.Context, _ formats.Tx, repoID int64, name, normalized string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(repoID, name, normalized)
	if i < 0 || t.versions[i].State != rows.StateTrashed {
		return false, nil
	}
	t.versions[i].State = rows.StateLive
	return true, nil
}

func (t *twin) CopyVersion(_ context.Context, _ formats.Tx, fromRepo, toRepo int64, name, normalized string, entry []byte) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(fromRepo, name, normalized)
	if i < 0 || t.versions[i].State != rows.StateLive {
		return false, nil
	}
	if t.find(toRepo, name, normalized) >= 0 {
		return false, fmt.Errorf("twin: %s %s is in repository %d", name, normalized, toRepo)
	}
	v := t.versions[i]
	v.RepoID = toRepo
	if entry != nil {
		v.Entry = entry
	}
	t.versions = append(t.versions, v)
	t.bind(rowKey{toRepo, name, normalized})
	return true, nil
}

func (t *twin) PutRemoteVersion(_ context.Context, _ formats.Tx, v rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	v.State = rows.StateLive
	if v.PublishedAt.IsZero() {
		v.PublishedAt = t.now().UTC().Truncate(time.Microsecond)
	}
	t.bind(rowKey{v.RepoID, v.Name, v.Normalized})
	if i := t.find(v.RepoID, v.Name, v.Normalized); i >= 0 {
		t.versions[i] = v
		return nil
	}
	t.versions = append(t.versions, v)
	return nil
}

func (t *twin) VersionsBySHA256(_ context.Context, _ formats.Tx, repoID int64, name string, sum [32]byte) ([]rows.Named, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Named
	for _, v := range t.versions {
		if v.RepoID == repoID && v.Name == name && v.SHA256 == sum && v.State != rows.StateDeleted {
			out = append(out, rows.Named{Normalized: v.Normalized, Version: v.Version})
		}
	}
	slices.SortFunc(out, func(a, b rows.Named) int { return strings.Compare(a.Normalized, b.Normalized) })
	return out, nil
}

// storeDocument stores a remote's document as the engine stores what it fetched: the kit's fake upstream runs no fill of a document.
func (t *twin) storeDocument(repoID int64, path string, doc []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.docs == nil {
		t.docs = map[docKey][]byte{}
	}
	t.docs[docKey{repo: repoID, path: path}] = doc
}

func (t *twin) StoredDocument(_ context.Context, _ formats.Tx, repoID int64, path string, limit int64) ([]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	doc, ok := t.docs[docKey{repo: repoID, path: path}]
	if !ok || int64(len(doc)) > limit {
		return nil, false, nil
	}
	return bytes.Clone(doc), true, nil
}

func (t *twin) MirrorAbandoned(_ context.Context, _ formats.Tx, repoID int64, name string, a *rows.Abandoned) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := rows.PackageKey{RepoID: repoID, Name: name}
	held, ok := t.abandoned[k]
	switch {
	case a == nil && !ok, a != nil && ok && held.Replacement == a.Replacement:
		return false, nil
	case a == nil:
		delete(t.abandoned, k)
	default:
		if t.abandoned == nil {
			t.abandoned = map[rows.PackageKey]rows.Abandoned{}
		}
		t.abandoned[k] = *a
	}
	return true, nil
}

func (t *twin) Abandoned(_ context.Context, _ formats.Tx, repoID int64, name string) (rows.Abandoned, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	a, ok := t.abandoned[rows.PackageKey{RepoID: repoID, Name: name}]
	return a, ok, nil
}

func (t *twin) SetAbandoned(_ context.Context, _ formats.Tx, repoID int64, _, name string, a *rows.Abandoned, _ string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := rows.PackageKey{RepoID: repoID, Name: name}
	held, ok := t.abandoned[k]
	switch {
	case a == nil && !ok, a != nil && ok && held.Replacement == a.Replacement:
		return false, nil
	case a == nil:
		delete(t.abandoned, k)
		t.changes = append(t.changes, "undeprecate "+name)
	default:
		if t.abandoned == nil {
			t.abandoned = map[rows.PackageKey]rows.Abandoned{}
		}
		t.abandoned[k] = *a
		t.changes = append(t.changes, "deprecate "+name+" "+a.Replacement)
	}
	return true, nil
}

func (t *twin) AbandonedOf(_ context.Context, keys []rows.PackageKey) (map[rows.PackageKey]rows.Abandoned, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[rows.PackageKey]rows.Abandoned{}
	for _, k := range keys {
		if a, ok := t.abandoned[k]; ok {
			out[k] = a
		}
	}
	return out, nil
}

// ViewAbandoned is the PostgreSQL port's join of the abandoned marks with the platform's versions, which the twin does not hold: the
// unit tests read Describe and the documents, the integration tier the package list's filter.
func (t *twin) ViewAbandoned(context.Context, []string, int) ([]int64, error) { return nil, nil }

// PutVersionFacts names the package version whose row the next PutVersion, PutRemoteVersion or CopyVersion writes.
func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, versionID int64, _ []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending = versionID
	return nil
}

func (t *twin) ViewVersions(_ context.Context, ids []int64) ([]rows.ViewVersion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewVersion
	for _, id := range ids {
		k, ok := t.ids[id]
		i := t.find(k.repo, k.name, k.normalized)
		if !ok || i < 0 || t.versions[i].State != rows.StateLive {
			continue
		}
		v := t.versions[i]
		size := int64(len(t.archives[v.SHA256]))
		out = append(out, rows.ViewVersion{ID: id, Entry: v.Entry, SHA1: v.SHA1, SHA256: v.SHA256, Size: size})
	}
	return out, nil
}

// ViewFind finds nothing: the twin keeps no package version's attributes; the search is the integration tier's.
func (t *twin) ViewFind(context.Context, []string, string, string, int) ([]int64, error) {
	return nil, nil
}

// ViewReadme reads the README out of the archive a seed uploaded, by archive.ReadReadme as the port does.
func (t *twin) ViewReadme(ctx context.Context, v rows.ViewVersion, named string, lim untrusted.Limits) (rows.Readme, bool, error) {
	t.mu.Lock()
	b, ok := t.archives[v.SHA256]
	t.mu.Unlock()
	if !ok {
		return rows.Readme{}, false, nil
	}
	rd, found, err := archive.ReadReadme(ctx, bytes.NewReader(b), int64(len(b)), lim, named)
	return rows.Readme(rd), found, err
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

// send sends a request of the format's routes.
func send(h *formattest.Host, method, p string, body []byte, opts ...func(*http.Request)) (*formattest.Response, error) {
	return h.Serve(context.Background(), method, p, bytes.NewReader(body), false, append([]func(*http.Request){func(r *http.Request) {
		r.ContentLength = int64(len(body))
	}}, opts...)...)
}

// stored is a seed step: the upload of the archive of s as version v, which must store it.
func stored(s composertest.Spec, v string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		b := composertest.Archive(s)
		if t, ok := h.FormatData(ID).(*twin); ok {
			t.keepArchive(b)
		}
		r, err := send(h, http.MethodPut, composertest.Path(s.Name, v), b)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("upload %s %s: %d %s", s.Name, v, r.Code, r.Body.String())
		}
		return err
	}
}
