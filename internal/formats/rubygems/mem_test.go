package rubygems

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// twin is the in-memory twin of the data port: the gems by their fold, the files in the order of their publishes, the published events and
// the package versions whose facts were written.
type twin struct {
	mu        sync.Mutex
	gems      []rows.Gem
	files     []rows.File
	published []rows.Published
	// docs are the documents a remote stored, by repository and path, as the engine stores them.
	docs map[docKey][]byte
	// versions are the package versions PutVersionFacts named, by id: the twin's way from a version to its files.
	versions map[int64]twinVersion
}

// twinVersion is a package version of a repository.
type twinVersion struct {
	repoID        int64
	fold, version string
}

// docKey names a stored document of a remote.
type docKey struct {
	repo int64
	path string
}

// storeDocument stores a remote's document as the engine stores what it fetched.
func (t *twin) storeDocument(repoID int64, path string, doc []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.docs == nil {
		t.docs = map[docKey][]byte{}
	}
	t.docs[docKey{repo: repoID, path: path}] = bytes.Clone(doc)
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

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{} }

func (t *twin) gem(repoID int64, fold string) int {
	return slices.IndexFunc(t.gems, func(g rows.Gem) bool { return g.RepoID == repoID && g.Fold == fold })
}

func (t *twin) Gem(_ context.Context, _ formats.Tx, repoID int64, fold string) (rows.Gem, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.gem(repoID, fold); i >= 0 {
		return t.gems[i], true, nil
	}
	return rows.Gem{}, false, nil
}

func (t *twin) LockGem(_ context.Context, _ formats.Tx, repoID int64, fold, name string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.gem(repoID, fold); i >= 0 {
		return t.gems[i].Name, nil
	}
	t.gems = append(t.gems, rows.Gem{RepoID: repoID, Fold: fold, Name: name})
	return name, nil
}

func (t *twin) Files(_ context.Context, _ formats.Tx, repoID int64, fold string) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.File
	for _, f := range t.files {
		if f.RepoID == repoID && f.Fold == fold {
			f.Spec = nil
			out = append(out, f)
		}
	}
	return out, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, f rows.File) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := slices.IndexFunc(t.files, func(x rows.File) bool {
		return x.RepoID == f.RepoID && x.Fold == f.Fold && x.Version == f.Version && x.Platform == f.Platform
	})
	if i >= 0 {
		if t.files[i].State == rows.StateLive {
			return fmt.Errorf("twin: %s %s %s is live", f.Fold, f.Version, f.Platform)
		}
		t.files = slices.Delete(t.files, i, i+1)
	}
	f.State = rows.StateLive
	t.files = append(t.files, f)
	return nil
}

func (t *twin) SetInfoMD5(_ context.Context, _ formats.Tx, repoID int64, fold, md5 string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := t.gem(repoID, fold); i >= 0 {
		t.gems[i].InfoMD5 = md5
		return nil
	}
	return fmt.Errorf("twin: no gem %s", fold)
}

func (t *twin) SetYank(_ context.Context, _ formats.Tx, c rows.YankChange) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed := false
	for i := range t.files {
		f := &t.files[i]
		if f.RepoID != c.RepoID || f.Fold != c.Fold || f.Version != c.Version || f.State != rows.StateLive {
			continue
		}
		if f.Yanked != c.Yanked || f.YankReason != c.Reason {
			f.Yanked, f.YankReason, changed = c.Yanked, c.Reason, true
		}
	}
	return changed, nil
}

func (t *twin) Listed(_ context.Context, repoID int64) ([]rows.Listed, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Listed
	for _, f := range t.files {
		if f.RepoID != repoID || f.State != rows.StateLive || f.Yanked {
			continue
		}
		g := t.gems[t.gem(repoID, f.Fold)]
		out = append(out, rows.Listed{
			Fold: f.Fold, Name: g.Name, InfoMD5: g.InfoMD5, Version: f.Version, Platform: f.Platform, OriginalPlatform: f.OriginalPlatform,
			Prerelease: f.Prerelease,
		})
	}
	slices.SortStableFunc(out, func(a, b rows.Listed) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

func (t *twin) Spec(_ context.Context, repoID int64, fold, version, platform string) (rows.File, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, f := range t.files {
		if f.RepoID == repoID && f.Fold == fold && f.Version == version && f.Platform == platform && f.State == rows.StateLive {
			return f, true, nil
		}
	}
	return rows.File{}, false, nil
}

// PutVersionFacts notes the version: the rows of its dependencies and runtime are internal/formatdata/rubygems's.
func (t *twin) PutVersionFacts(_ context.Context, _ formats.Tx, versionID, repoID int64, fold, version string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.versions == nil {
		t.versions = map[int64]twinVersion{}
	}
	t.versions[versionID] = twinVersion{repoID: repoID, fold: fold, version: version}
	return nil
}

// ViewFiles reads the live files of the versions PutVersionFacts named, by platform.
func (t *twin) ViewFiles(_ context.Context, versionIDs []int64, spec bool) ([]rows.ViewFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.ViewFile
	for _, id := range versionIDs {
		v, ok := t.versions[id]
		if !ok {
			continue
		}
		var fs []rows.ViewFile
		for _, f := range t.files {
			if f.RepoID != v.repoID || f.Fold != v.fold || f.Version != v.version || f.State != rows.StateLive {
				continue
			}
			var s struct {
				Summary *string `json:"summary"`
			}
			_ = json.Unmarshal(f.Spec, &s)
			vf := rows.ViewFile{
				VersionID: id, Platform: f.Platform, SHA256: f.SHA256, Size: f.Size, Attestations: f.Attestations, Yanked: f.Yanked,
				YankReason: f.YankReason,
			}
			if s.Summary != nil {
				vf.Summary = *s.Summary
			}
			if spec {
				vf.Spec = f.Spec
			}
			fs = append(fs, vf)
		}
		slices.SortFunc(fs, func(a, b rows.ViewFile) int { return cmp.Compare(a.Platform, b.Platform) })
		out = append(out, fs...)
	}
	return out, nil
}

// ViewFind finds nothing: the summary search is the PostgreSQL port's statement.
func (t *twin) ViewFind(context.Context, []string, string, int) ([]int64, error) { return nil, nil }

func (t *twin) StoredVersions(_ context.Context, repoID int64, fold string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.files) - 1; i >= 0 && len(out) < limit; i-- {
		if f := t.files[i]; f.RepoID == repoID && f.Fold == fold && f.State == rows.StateLive && !slices.Contains(out, f.Version) {
			out = append(out, f.Version)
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

func (t *twin) file(repoID int64, fold, version, platform string) int {
	return slices.IndexFunc(t.files, func(f rows.File) bool {
		return f.RepoID == repoID && f.Fold == fold && f.Version == version && f.Platform == platform
	})
}

func (t *twin) RemoveFile(_ context.Context, _ formats.Tx, repoID int64, fold, version, platform, state string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.file(repoID, fold, version, platform)
	if i < 0 || t.files[i].State == rows.StateDeleted {
		return false, nil
	}
	if t.files[i].RemovedAt.IsZero() {
		t.files[i].RemovedAt = time.Now()
	}
	t.files[i].State = state
	return true, nil
}

func (t *twin) RestoreFile(_ context.Context, _ formats.Tx, repoID int64, fold, version, platform string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.file(repoID, fold, version, platform)
	if i < 0 || t.files[i].State != rows.StateTrashed {
		return false, nil
	}
	t.files[i].State, t.files[i].RemovedAt = rows.StateLive, time.Time{}
	return true, nil
}

func (t *twin) CopyFile(_ context.Context, _ formats.Tx, c rows.CopiedFile) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := t.file(c.FromRepoID, c.Fold, c.Version, c.Platform)
	if i < 0 || t.files[i].State != rows.StateLive {
		return false, nil
	}
	f := t.files[i]
	f.RepoID, f.Yanked, f.YankReason = c.ToRepoID, c.Yanked, c.YankReason
	if j := t.file(c.ToRepoID, c.Fold, c.Version, c.Platform); j >= 0 {
		if t.files[j].State == rows.StateLive {
			return false, fmt.Errorf("twin: %s %s %s is live", c.Fold, c.Version, c.Platform)
		}
		t.files = slices.Delete(t.files, j, j+1)
	}
	t.files = append(t.files, f)
	return true, nil
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every push through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

// send sends a request of the format's routes.
func send(h *formattest.Host, method, p string, body []byte, opts ...func(*http.Request)) (*formattest.Response, error) {
	return h.Serve(context.Background(), method, p, bytes.NewReader(body), false, append([]func(*http.Request){func(r *http.Request) {
		r.ContentLength = int64(len(body))
	}}, opts...)...)
}

// octets sets the Content-Type of a raw push.
func octets(r *http.Request) { r.Header.Set("Content-Type", "application/octet-stream") }

// pushed is a seed step: the push of a gem that must store it.
func pushed(s gemtest.Spec) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := send(h, http.MethodPost, pathPush, gemtest.Gem(s), octets)
		if err == nil && r.Code != http.StatusOK {
			err = fmt.Errorf("push %s: %d %s", gemtest.Full(s), r.Code, r.Body.String())
		}
		return err
	}
}
