package formathost

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/queue"
	"github.com/guided-traffic/quader/internal/repository"
)

// storedRow is the stored row of repository 7: the reader's answer, and the version the engine compares a request with.
type storedRow struct {
	repository.Reader
	repo  repository.Repository
	gone  bool
	reads int
}

func (s *storedRow) ByID(context.Context, int64) (repository.Repository, error) {
	s.reads++
	if s.gone {
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
	}
	return s.repo, nil
}

// versionEngine refuses a request for another version than the one it holds as stored, as upstream.Clients.For does, and records the
// version of each request.
type versionEngine struct {
	MirrorEngine
	stored int64
	asked  []int64
	hosts  []string
	filled []string
}

func (e *versionEngine) admit(rem proxy.Remote) error {
	e.asked = append(e.asked, rem.Repo.Version)
	e.hosts = append(e.hosts, rem.Settings.URL)
	if rem.Repo.Version != e.stored {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The configuration of the repository changed while the request ran; send the request again.",
			errs.WithRetryAfter(time.Second), errs.WithCause(upstream.ErrVersionNotStored))
	}
	return nil
}

func (e *versionEngine) Get(_ context.Context, g proxy.Get) (*proxy.GetResult, error) {
	if err := e.admit(g.Remote); err != nil {
		return nil, err
	}
	return &proxy.GetResult{Status: http.StatusOK, Header: http.Header{}, Body: []byte("ok")}, nil
}

func (e *versionEngine) Cached(context.Context, proxy.Request) (items.Item, bool, error) {
	return items.Item{}, false, nil
}

func (e *versionEngine) Fill(_ context.Context, rq proxy.Request) (proxy.FillOutcome, error) {
	if err := e.admit(rq.Remote); err != nil {
		return proxy.FillOutcome{}, err
	}
	e.filled = append(e.filled, rq.Path)
	return proxy.FillOutcome{Bytes: 3}, nil
}

func storedRepo(t *testing.T, version int64, rawURL string) repository.Repository {
	t.Helper()
	doc := `{"remote":{"url":"` + rawURL + `","mode":"pull","availability":{"mode":"online","failureThreshold":3,"circuitOpenSeconds":30},` +
		`"cache":{"storeArtifacts":true},"limits":{"maxConcurrentFetches":16},"mirror":{"concurrency":4}}}`
	r, err := repository.Build(7, version, qr("npm-remote"), repository.Remote, "npm", []byte(doc), nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestR_REPO_033_ARunGoesOnWithTheStoredVersion: a background run whose request is refused because another version of its repository is
// stored reads the repository again and repeats the request once with the stored row; a repository that is gone, being deleted, disabled
// or no remote any more ends the run; a request that names an address of the URL before is not repeated, and its step starts again; the
// refusal is no failure of an item and no attempt of a download (Q-REPO-8400). Unit tier, fakes, milliseconds, bytes.
func TestR_REPO_033_ARunGoesOnWithTheStoredVersion(t *testing.T) {
	const (
		before = "https://registry.example.org/"
		after  = "https://registry.example.net/"
	)
	target, _ := url.Parse(before + "x")
	start := func(t *testing.T) (*backgroundUpstream, *storedRow, *versionEngine, *MirrorHost) {
		t.Helper()
		row, eng := &storedRow{repo: storedRepo(t, 1, before)}, &versionEngine{stored: 1}
		pk, err := packages.NewStore(nopRunner{})
		if err != nil {
			t.Fatal(err)
		}
		h, err := New(Options{
			Runner: nopRunner{}, Decider: &recordingDecider{}, Items: (*items.Store)(nil), Packages: pk, Engine: eng, Repos: row,
			Deps: Deps{Formats: func(string) (formats.Format, bool) { return testformat.New(), true }},
		})
		if err != nil {
			t.Fatal(err)
		}
		u, err := h.BackgroundUpstream(t.Context(), formats.RepoRef{ID: 7})
		if err != nil {
			t.Fatal(err)
		}
		m, err := NewMirrorHost(h, eng)
		if err != nil {
			t.Fatal(err)
		}
		row.reads = 0
		return u.(*backgroundUpstream), row, eng, m
	}
	byPath := func(ctx context.Context, b *backgroundUpstream, eng *versionEngine) error {
		return b.do(ctx, false, func(_ context.Context, u *passUpstream) error { return mapFill(eng.admit(u.rem)) })
	}

	t.Run("the request is repeated once with the stored row, and the run keeps it", func(t *testing.T) {
		b, row, eng, _ := start(t)
		row.repo, eng.stored = storedRepo(t, 2, before), 2
		res, err := b.Get(t.Context(), target, "", 0)
		if err != nil || string(res.Body) != "ok" || !slices.Equal(eng.asked, []int64{1, 2}) || row.reads != 1 {
			t.Fatalf("%v, %v: versions asked %v after %d reads", res, err, eng.asked, row.reads)
		}
		if _, err := b.Get(t.Context(), target, "", 0); err != nil || !slices.Equal(eng.asked, []int64{1, 2, 2}) {
			t.Fatalf("%v: versions asked %v", err, eng.asked)
		}
	})

	t.Run("after a change of the URL a path is asked of the new upstream, an address is not", func(t *testing.T) {
		b, row, eng, _ := start(t)
		row.repo, eng.stored = storedRepo(t, 2, after), 2
		_, err := b.Get(t.Context(), target, "", 0)
		if ee, ok := errs.As(err); !errors.Is(err, mirror.ErrRepositoryChanged) || !ok || ee.Code != errs.CodeUnavailable || !slices.Equal(eng.asked, []int64{1}) {
			t.Fatalf("%v: versions asked %v", err, eng.asked)
		}
		if b.Base().String() != after {
			t.Fatalf("the run goes on with %s", b.Base())
		}
		b, row, eng, _ = start(t)
		row.repo, eng.stored = storedRepo(t, 2, after), 2
		if err := byPath(t.Context(), b, eng); err != nil || !slices.Equal(eng.hosts, []string{before, after}) {
			t.Fatalf("%v: asked %v", err, eng.hosts)
		}
	})

	t.Run("a step that reads addresses starts again after a change of the URL", func(t *testing.T) {
		b, row, eng, _ := start(t)
		row.repo, eng.stored = storedRepo(t, 2, after), 2
		var asked []string
		err := b.fromStart(t.Context(), func() error {
			u := b.Base().JoinPath("index")
			asked = append(asked, u.String())
			_, err := b.Get(t.Context(), u, "", 0)
			return err
		})
		if err != nil || !slices.Equal(asked, []string{before + "index", after + "index"}) {
			t.Fatalf("%v: asked %v", err, asked)
		}
	})

	t.Run("a reader that has the refused version still ends the request, not in a loop", func(t *testing.T) {
		b, _, eng, _ := start(t)
		eng.stored = 2
		_, err := b.Get(t.Context(), target, "", 0)
		if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeUnavailable || !slices.Equal(eng.asked, []int64{1, 1}) {
			t.Fatalf("%v: versions asked %v", err, eng.asked)
		}
	})

	deleting, disabled := storedRepo(t, 2, before), storedRepo(t, 2, before)
	deleting.Lifecycle, disabled.Disabled = repository.Deleting, true
	local, err := repository.Build(7, 2, qr("npm-remote"), repository.Local, "npm", []byte(`{}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		repo repository.Repository
		gone bool
	}{{"gone", repository.Repository{}, true}, {"being deleted", deleting, false}, {"disabled", disabled, false}, {"no remote", local, false}} {
		t.Run("a repository that is "+tc.name+" ends the run", func(t *testing.T) {
			b, row, eng, _ := start(t)
			row.repo, row.gone, eng.stored = tc.repo, tc.gone, 2
			if err := byPath(t.Context(), b, eng); !errors.Is(err, errRunOver) || len(eng.asked) != 1 {
				t.Fatalf("%v: versions asked %v", err, eng.asked)
			}
			// The same for a download of the queue: it has nothing to do, as one that starts now.
			_, row, eng, m := start(t)
			m.h.o.Repos, eng.stored = &changing{storedRow: *row, then: tc.repo, gone: tc.gone}, 2
			res, err := m.RunDownload(t.Context(), downloadRow(), "job-1", DownloadOptions{})
			if err != nil || res.Outcome != remotecuration.OutcomeSkipped || res.Failed || res.Failure != nil {
				t.Fatalf("%+v, %v", res, err)
			}
		})
	}

	t.Run("a download goes on with the stored row and counts no failure", func(t *testing.T) {
		_, row, eng, m := start(t)
		m.h.o.Repos, eng.stored = &changing{storedRow: *row, then: storedRepo(t, 2, after)}, 2
		res, err := m.RunDownload(t.Context(), downloadRow(), "job-1", DownloadOptions{})
		if err != nil || res.Outcome != remotecuration.OutcomeCompleted || res.Failed || res.Refused != 0 || res.Stored != 2 || len(eng.filled) != 2 {
			t.Fatalf("%+v, %v: filled %v", res, err, eng.filled)
		}
		if !slices.Equal(eng.asked, []int64{1, 2, 2}) {
			t.Fatalf("versions asked %v", eng.asked)
		}
	})

	t.Run("the refusal is no failure of an item, and a caller of the API reads it as 503", func(t *testing.T) {
		refusal := (&versionEngine{stored: 2}).admit(proxy.Remote{})
		for name, mapped := range map[string]error{"a fill": mapFill(refusal), "a gate": mapGate(refusal), "a document": mapBackground(refusal)} {
			var refused *mirror.RefusedError
			var permanent *mirror.PermanentError
			if !errors.Is(mapped, mirror.ErrRepositoryChanged) || errors.As(mapped, &refused) || errors.As(mapped, &permanent) {
				t.Errorf("%s: %v", name, mapped)
			}
			if ee, ok := errs.As(catalogueError(repository.Repository{}, mapped)); !ok || ee.Status() != http.StatusServiceUnavailable || ee.RetryAfter <= 0 {
				t.Errorf("%s: the catalogue answers %v", name, ee)
			}
		}
	})
}

// changing is a reader whose repository changes after the run read it once.
type changing struct {
	storedRow
	then repository.Repository
	gone bool
}

func (c *changing) ByID(ctx context.Context, id int64) (repository.Repository, error) {
	repo, err := c.storedRow.ByID(ctx, id)
	c.repo, c.storedRow.gone = c.then, c.gone
	return repo, err
}

// downloadRow is a row of the queue that names its two files.
func downloadRow() queue.Row {
	return queue.Row{ID: "row", RepoID: 7, Name: "acme", Version: "1.0.0", Origin: remotecuration.OriginRequest, Attempts: 1, Probe: &queue.Probe{
		Files: []string{"acme/-/acme-1.0.0.tgz", "acme/-/acme-1.0.0.tgz.sig"}, Download: true,
	}}
}
