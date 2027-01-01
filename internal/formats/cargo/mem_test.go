package cargo

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/cargotest"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// twin is the in-memory twin of the data port: the version rows in the order of their publishes, the published events and a remote's
// stored index files.
type twin struct {
	mu        sync.Mutex
	versions  []rows.Version
	published []rows.Published
	indexes   map[indexKey][]byte
	// ids are the rows of package versions by their ids: PutVersionFacts names the id, and the PutVersion or CopyVersion that follows it
	// in the same commit (pending) the row.
	ids     map[int64]rowKey
	pending int64
	// copied are the versions ("<canonical>@<version>") a search answers as copies of an upstream's.
	copied map[string]bool
}

// rowKey names a version row.
type rowKey struct {
	repo                    int64
	canonical, versionCanon string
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

// indexKey is a remote's stored index file.
type indexKey struct {
	repo int64
	path string
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{} }

func (t *twin) find(repoID int64, canonical, versionCanon string) int {
	return slices.IndexFunc(t.versions, func(v rows.Version) bool {
		return v.RepoID == repoID && v.Canonical == canonical && v.VersionCanon == versionCanon
	})
}

func (t *twin) Version(_ context.Context, _ formats.Tx, repoID int64, canonical, versionCanon string) (rows.Version, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(repoID, canonical, versionCanon); i >= 0 {
		return t.versions[i], true, nil
	}
	return rows.Version{}, false, nil
}

func (t *twin) Spelling(_ context.Context, _ formats.Tx, repoID int64, canonical string) (string, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, v := range t.versions {
		if v.RepoID == repoID && v.Canonical == canonical {
			return v.Name, true, nil
		}
	}
	return "", false, nil
}

func (t *twin) PutVersion(_ context.Context, _ formats.Tx, v rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now().UTC().Truncate(time.Microsecond)
	v.State, v.PublishedAt, v.ChangedAt = rows.StateLive, now, now
	if i := t.find(v.RepoID, v.Canonical, v.VersionCanon); i >= 0 {
		if t.versions[i].State == rows.StateLive {
			return fmt.Errorf("twin: %s %s is live", v.Canonical, v.VersionCanon)
		}
		t.versions = slices.Delete(t.versions, i, i+1)
	}
	t.versions = append(t.versions, v)
	t.bind(rowKey{v.RepoID, v.Canonical, v.VersionCanon})
	return nil
}

func (t *twin) RemoveVersion(_ context.Context, _ formats.Tx, repoID int64, canonical, versionCanon, state string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(repoID, canonical, versionCanon)
	if i < 0 || t.versions[i].State == rows.StateDeleted {
		return false, nil
	}
	t.versions[i].State = state
	return true, nil
}

func (t *twin) RestoreVersion(_ context.Context, _ formats.Tx, repoID int64, canonical, versionCanon string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(repoID, canonical, versionCanon)
	if i < 0 || t.versions[i].State != rows.StateTrashed {
		return false, nil
	}
	t.versions[i].State, t.versions[i].ChangedAt = rows.StateLive, time.Now().UTC().Truncate(time.Microsecond)
	return true, nil
}

func (t *twin) CopyVersion(_ context.Context, _ formats.Tx, fromRepoID, toRepoID int64, canonical, versionCanon string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(fromRepoID, canonical, versionCanon)
	if i < 0 || t.versions[i].State != rows.StateLive {
		return false, nil
	}
	v := t.versions[i]
	now := time.Now().UTC().Truncate(time.Microsecond)
	v.RepoID, v.PublishedAt, v.ChangedAt = toRepoID, now, now
	if j := t.find(toRepoID, canonical, versionCanon); j >= 0 {
		t.versions = slices.Delete(t.versions, j, j+1)
	}
	t.versions = append(t.versions, v)
	t.bind(rowKey{toRepoID, canonical, versionCanon})
	return true, nil
}

func (t *twin) Lines(_ context.Context, _ formats.Tx, repoID int64, canonical string) ([]rows.Line, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Line
	for _, v := range t.versions {
		if v.RepoID == repoID && v.Canonical == canonical && v.State == rows.StateLive {
			out = append(out, rows.Line{Name: v.Name, Version: v.Version, Line: v.Line, ChangedAt: v.ChangedAt})
		}
	}
	return out, nil
}

func (t *twin) SetRemoteLines(_ context.Context, _ formats.Tx, repoID int64, canonical string, lines []rows.RemoteLine) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed := false
	for _, l := range lines {
		i := t.find(repoID, canonical, l.VersionCanon)
		if i < 0 || t.versions[i].State != rows.StateLive || bytes.Equal(t.versions[i].Line, l.Line) {
			continue
		}
		v := &t.versions[i]
		v.Line, v.Yanked, v.YankReason, v.ChangedAt = l.Line, l.Yanked, "", time.Now().UTC().Truncate(time.Microsecond)
		changed = true
	}
	return changed, nil
}

func (t *twin) SetRemoteFacts(_ context.Context, _ formats.Tx, repoID int64, canonical, versionCanon string, facts []byte, readme rows.Readme) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.find(repoID, canonical, versionCanon); i >= 0 && t.versions[i].State == rows.StateLive {
		t.versions[i].Facts, t.versions[i].Readme = facts, readme
	}
	return nil
}

// storeIndex stores a remote's index file as the engine stores what it fetched.
func (t *twin) storeIndex(repoID int64, path string, doc []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.indexes == nil {
		t.indexes = map[indexKey][]byte{}
	}
	t.indexes[indexKey{repo: repoID, path: path}] = doc
}

// StoredIndex answers the index files a test stored in the twin: the kit's fake upstream runs no fill.
func (t *twin) StoredIndex(ctx context.Context, repoID int64, path string, limit int64) ([]byte, [32]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDocument(ctx, t.indexes[indexKey{repo: repoID, path: path}], limit)
}

func (t *twin) IndexDigest(_ context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.HeldDigest(tx, t.indexes[indexKey{repo: repoID, path: path}])
}

func (t *twin) SetYank(_ context.Context, _ formats.Tx, c rows.YankChange) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.find(c.RepoID, c.Canonical, c.VersionCanon)
	if i < 0 || t.versions[i].State != rows.StateLive || t.versions[i].Yanked == c.Yanked && t.versions[i].YankReason == c.Reason {
		return false, nil
	}
	v := &t.versions[i]
	v.Yanked, v.YankReason, v.Line, v.ChangedAt = c.Yanked, c.Reason, c.Line, time.Now().UTC().Truncate(time.Microsecond)
	return true, nil
}

func (t *twin) ViewVersions(_ context.Context, ids []int64, line, readme bool) ([]rows.ViewVersion, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewVersion
	for _, id := range ids {
		k, ok := t.ids[id]
		i := t.find(k.repo, k.canonical, k.versionCanon)
		if !ok || i < 0 || t.versions[i].State != rows.StateLive {
			continue
		}
		v := t.versions[i]
		r := rows.ViewVersion{
			ID: id, Facts: v.Facts, Yanked: v.Yanked, YankReason: v.YankReason, HasReadme: len(v.Readme.Text) > 0,
			Readme: rows.Readme{Cut: v.Readme.Cut},
		}
		if line {
			r.Line = v.Line
		}
		if readme {
			r.Readme.Text = v.Readme.Text
		}
		out = append(out, r)
	}
	return out, nil
}

// ViewFind finds nothing: the twin keeps no package version's attributes; the search is the integration tier's.
func (t *twin) ViewFind(context.Context, []string, string, string, int) ([]int64, error) {
	return nil, nil
}

// PutVersionFacts names the package version whose row the next PutVersion or CopyVersion writes.
func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, versionID int64, _ []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending = versionID
	return nil
}

func (t *twin) Search(_ context.Context, repoID int64, query string, limit int) ([]rows.Crate, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Crate
	for _, v := range t.versions {
		if v.RepoID != repoID || v.State != rows.StateLive || !strings.Contains(v.Canonical, query) {
			continue
		}
		i := slices.IndexFunc(out, func(c rows.Crate) bool { return c.Canonical == v.Canonical })
		if i < 0 {
			out, i = append(out, rows.Crate{Canonical: v.Canonical, Name: v.Name}), len(out)
		}
		out[i].Versions = append(out[i].Versions, rows.CrateVersion{Version: v.Version, Yanked: v.Yanked, Copied: t.copied[v.Canonical+"@"+v.Version], Description: description(v.Facts)})
	}
	slices.SortFunc(out, func(a, b rows.Crate) int {
		if (a.Canonical == query) != (b.Canonical == query) {
			if a.Canonical == query {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Canonical, b.Canonical)
	})
	return out[:min(len(out), limit)], nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, canonical string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.versions) - 1; i >= 0 && len(out) < limit; i-- {
		if v := t.versions[i]; v.RepoID == repoID && v.Canonical == canonical && v.State == rows.StateLive {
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

// description is the description of a version's facts.
func description(facts []byte) string {
	const key = `"description":"`
	_, rest, ok := bytes.Cut(facts, []byte(key))
	if !ok {
		return ""
	}
	d, _, _ := bytes.Cut(rest, []byte(`"`))
	return string(d)
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every publish through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

// send sends a request of the format's routes.
func send(h *formattest.Host, method, p string, body []byte, opts ...func(*http.Request)) (*formattest.Response, error) {
	return h.Serve(context.Background(), method, p, bytes.NewReader(body), false, append([]func(*http.Request){func(r *http.Request) {
		r.ContentLength = int64(len(body))
	}}, opts...)...)
}

// published is a seed step: the publish of a crate that must store it.
func published(s cargotest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := send(h, http.MethodPut, pathPublish, cargotest.Publish(s))
		if err == nil && r.Code != http.StatusOK {
			err = fmt.Errorf("publish %s@%s: %d %s", s.Name, s.Version, r.Code, r.Body.String())
		}
		return err
	}
}
