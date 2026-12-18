package rubygems

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// twin is the in-memory twin of the data port: the gems by their fold, the files in the order of their publishes and the published
// events.
type twin struct {
	mu        sync.Mutex
	gems      []rows.Gem
	files     []rows.File
	published []rows.Published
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

func (t *twin) Yanks(_ context.Context, repoID int64, names []string) ([]rows.Yank, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.Yank
	for _, f := range t.files {
		g := t.gems[t.gem(f.RepoID, f.Fold)]
		y := rows.Yank{Name: g.Name, Version: f.Version, Reason: f.YankReason}
		if f.RepoID == repoID && f.State == rows.StateLive && f.Yanked && slices.Contains(names, g.Name) && !slices.Contains(out, y) {
			out = append(out, y)
		}
	}
	return out, nil
}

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
