package pub

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// twin is the in-memory twin of the data port: the packages by their fold, the versions in the order of their publishes, the published
// events and the listings a remote stores (remote_conformance_test.go).
type twin struct {
	mu        sync.Mutex
	packages  []rows.Package
	versions  []rows.Version
	published []rows.Published
	listings  map[string][]byte
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{} }

func (t *twin) pkg(repoID int64, fold string) int {
	return slices.IndexFunc(t.packages, func(p rows.Package) bool { return p.RepoID == repoID && p.Fold == fold })
}

func (t *twin) Package(_ context.Context, _ formats.Tx, repoID int64, fold string) (rows.Package, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.pkg(repoID, fold); i >= 0 {
		return t.packages[i], true, nil
	}
	return rows.Package{}, false, nil
}

func (t *twin) LockPackage(_ context.Context, _ formats.Tx, repoID int64, fold, name string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.pkg(repoID, fold); i >= 0 {
		return t.packages[i].Name, nil
	}
	t.packages = append(t.packages, rows.Package{RepoID: repoID, Fold: fold, Name: name})
	return name, nil
}

func (t *twin) Versions(_ context.Context, _ formats.Tx, repoID int64, fold string) ([]rows.Version, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Version
	for _, v := range t.versions {
		if v.RepoID == repoID && v.Fold == fold {
			v.Readme, v.Changelog, v.License = nil, nil, nil
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b rows.Version) int { return bytes.Compare(a.SortKey, b.SortKey) })
	return out, nil
}

func (t *twin) PutVersion(_ context.Context, _ formats.Tx, v rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pkg(v.RepoID, v.Fold) < 0 {
		return fmt.Errorf("twin: no package %s", v.Fold)
	}
	t.versions = slices.DeleteFunc(t.versions, func(x rows.Version) bool {
		return x.RepoID == v.RepoID && x.Fold == v.Fold && x.Canonical == v.Canonical
	})
	v.State = rows.StateLive
	t.versions = append(t.versions, v)
	return nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, fold string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.versions) - 1; i >= 0 && len(out) < limit; i-- {
		if v := t.versions[i]; v.RepoID == repoID && v.Fold == fold && v.State == rows.StateLive {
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

func (t *twin) SetRetracted(_ context.Context, _ formats.Tx, c rows.Retraction) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := slices.IndexFunc(t.versions, func(v rows.Version) bool {
		return v.RepoID == c.RepoID && v.Fold == c.Fold && v.Canonical == c.Canonical && v.State == rows.StateLive
	})
	if i < 0 || (t.versions[i].Retracted == c.Retracted && t.versions[i].RetractReason == c.Reason) {
		return false, nil
	}
	t.versions[i].Retracted, t.versions[i].RetractReason = c.Retracted, c.Reason
	return true, nil
}

func (t *twin) SetDiscontinued(_ context.Context, _ formats.Tx, c rows.Discontinuation) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.pkg(c.RepoID, c.Fold)
	if i < 0 || (t.packages[i].Discontinued == c.Discontinued && t.packages[i].ReplacedBy == c.ReplacedBy) {
		return false, nil
	}
	t.packages[i].Discontinued, t.packages[i].ReplacedBy = c.Discontinued, c.ReplacedBy
	return true, nil
}

// row finds the row of a version as written.
func (t *twin) row(repoID int64, fold, canonical, version string) int {
	return slices.IndexFunc(t.versions, func(v rows.Version) bool {
		return v.RepoID == repoID && v.Fold == fold && v.Canonical == canonical && v.Version == version
	})
}

func (t *twin) RemoveVersion(_ context.Context, _ formats.Tx, repoID int64, fold, canonical, version, state string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.row(repoID, fold, canonical, version)
	if i < 0 || t.versions[i].State == rows.StateDeleted {
		return false, nil
	}
	if t.versions[i].State != state {
		t.versions[i].State, t.versions[i].RemovedAt = state, time.Now()
	}
	return true, nil
}

func (t *twin) RestoreVersion(_ context.Context, _ formats.Tx, repoID int64, fold, canonical, version string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.row(repoID, fold, canonical, version)
	if i < 0 || t.versions[i].State != rows.StateTrashed {
		return false, nil
	}
	t.versions[i].State, t.versions[i].RemovedAt = rows.StateLive, time.Time{}
	return true, nil
}

func (t *twin) CopyVersion(_ context.Context, _ formats.Tx, c rows.CopiedVersion) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := slices.IndexFunc(t.versions, func(v rows.Version) bool {
		return v.RepoID == c.FromRepoID && v.Fold == c.Fold && v.Canonical == c.Canonical && v.State == rows.StateLive
	})
	if i < 0 {
		return false, nil
	}
	if t.pkg(c.ToRepoID, c.Fold) < 0 {
		return false, fmt.Errorf("twin: no package %s", c.Fold)
	}
	v := t.versions[i]
	t.versions = slices.DeleteFunc(t.versions, func(x rows.Version) bool {
		return x.RepoID == c.ToRepoID && x.Fold == c.Fold && x.Canonical == c.Canonical
	})
	v.RepoID, v.State, v.RemovedAt = c.ToRepoID, rows.StateLive, time.Time{}
	t.versions = append(t.versions, v)
	return true, nil
}

// DiscontinuedVersions knows no package version ids: the filter is the database's, an integration case.
func (t *twin) DiscontinuedVersions(context.Context, []string, int) ([]int64, error) { return nil, nil }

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

// uploadArchive sends an archive as dart pub publish uploads it.
func uploadArchive(h *formattest.Host, archive []byte) (*formattest.Response, error) {
	return uploadArchiveWith(h, archive)
}

// uploadArchiveWith is uploadArchive with further changes of the request.
func uploadArchiveWith(h *formattest.Host, archive []byte, opts ...func(*http.Request)) (*formattest.Response, error) {
	body, ct := pubtest.Form(archive)
	return send(h, http.MethodPost, pathUpload, body, append(opts, func(r *http.Request) { r.Header.Set("Content-Type", ct) })...)
}

// published is a seed step: the upload of a package that must store it.
func published(s pubtest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := uploadArchive(h, pubtest.Archive(s))
		if err == nil && r.Code != http.StatusNoContent {
			err = fmt.Errorf("upload %s %s: %d %s", s.Name, s.Version, r.Code, r.Body.String())
		}
		return err
	}
}
