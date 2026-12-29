package formathost

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
)

// byIDReader serves one repository by its id.
type byIDReader struct {
	repository.Reader
	repo repository.Repository
}

func (r byIDReader) ByID(_ context.Context, id int64) (repository.Repository, error) {
	if id != 7 {
		return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no such repository")
	}
	return r.repo, nil
}

func backgroundTestRepo(t *testing.T, budget, concurrency string) repository.Repository {
	t.Helper()
	doc := `{"remote":{"url":"https://registry.example.org/","mode":"mirror","availability":{"mode":"online","failureThreshold":3,"circuitOpenSeconds":30},` +
		`"limits":{"maxConcurrentFetches":` + budget + `},"mirror":{"concurrency":` + concurrency + `}}}`
	r, err := repository.Build(7, 1, qr("npm-remote"), repository.Remote, "npm", []byte(doc), nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func backgroundTestHost(t *testing.T, eng RemoteEngine, repos repository.Reader) *Host {
	t.Helper()
	pk, err := packages.NewStore(nopRunner{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Options{Runner: nopRunner{}, Decider: &recordingDecider{}, Items: (*items.Store)(nil), Packages: pk, Engine: eng, Repos: repos})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestR_REPO_055_BackgroundUpstreamNeedsTheEngineAndTheRepositoryReader(t *testing.T) {
	ref := formats.RepoRef{ID: 7}
	repo := backgroundTestRepo(t, "16", "4")
	t.Run("a host without a remote engine answers not_implemented", func(t *testing.T) {
		_, err := backgroundTestHost(t, nil, byIDReader{repo: repo}).BackgroundUpstream(t.Context(), ref)
		if errs.KindOf(err) != errs.NotImplemented {
			t.Fatalf("%v", err)
		}
	})
	t.Run("an engine that cannot fill or get answers not_implemented", func(t *testing.T) {
		_, err := backgroundTestHost(t, plainEngine{}, byIDReader{repo: repo}).BackgroundUpstream(t.Context(), ref)
		if errs.KindOf(err) != errs.NotImplemented {
			t.Fatalf("%v", err)
		}
	})
	t.Run("a host without a repository reader answers not_implemented", func(t *testing.T) {
		_, err := backgroundTestHost(t, &getEngine{}, nil).BackgroundUpstream(t.Context(), ref)
		if errs.KindOf(err) != errs.NotImplemented {
			t.Fatalf("%v", err)
		}
	})
	t.Run("a repository that does not exist is the reader's not_found", func(t *testing.T) {
		_, err := backgroundTestHost(t, &getEngine{}, byIDReader{repo: repo}).BackgroundUpstream(t.Context(), formats.RepoRef{ID: 8})
		if errs.KindOf(err) != errs.NotFound {
			t.Fatalf("%v", err)
		}
	})
	t.Run("a repository that is no remote is refused", func(t *testing.T) {
		local, err := repository.Build(7, 1, qr("npm-local"), repository.Local, "npm", []byte(`{}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := backgroundTestHost(t, &getEngine{}, byIDReader{repo: local}).BackgroundUpstream(t.Context(), ref); err == nil {
			t.Fatal("a local repository got a background upstream")
		}
	})
}

// plainEngine is a RemoteEngine that is not a MirrorEngine.
type plainEngine struct{ RemoteEngine }

func TestR_REPO_055_BackgroundUpstreamRequestsCarryTheShareAndTheJob(t *testing.T) {
	eng := &getEngine{res: &proxy.GetResult{Status: 200, Header: http.Header{}, Body: []byte("ok")}}
	// min(concurrency 4, max(1, 16/4)) = 4; min(8, max(1, 8/4)) = 2.
	for _, tc := range []struct {
		budget, concurrency string
		want                int
	}{{"16", "4", 4}, {"8", "8", 2}, {"2", "4", 1}} {
		h := backgroundTestHost(t, eng, byIDReader{repo: backgroundTestRepo(t, tc.budget, tc.concurrency)})
		u, err := h.BackgroundUpstream(WithJobID(t.Context(), "job-9"), formats.RepoRef{ID: 7})
		if err != nil {
			t.Fatal(err)
		}
		target, _ := url.Parse("https://registry.example.org/x")
		if _, err := u.Get(t.Context(), target, "", 0); err != nil {
			t.Fatal(err)
		}
		if eng.got.Ceiling != tc.want || eng.got.JobID != "job-9" {
			t.Fatalf("budget %s concurrency %s: ceiling %d job %q, want %d job-9", tc.budget, tc.concurrency, eng.got.Ceiling, eng.got.JobID, tc.want)
		}
	}
}

// TestR_SIG_067_TheUpstreamOfTheSignatureFetchIgnoresTheYield: the upstream of a run a gated download waits for marks its GET, its
// HEAD and the fills of its artifacts and documents as ignoring the signal mirror_yield (Q-SIG-501); a background run's marks none.
// Unit, microseconds, no payload.
func TestR_SIG_067_TheUpstreamOfTheSignatureFetchIgnoresTheYield(t *testing.T) {
	eng := &getEngine{res: &proxy.GetResult{Status: 200, Header: http.Header{}, Body: []byte("ok")}}
	repo := backgroundTestRepo(t, "16", "4")
	h := backgroundTestHost(t, eng, byIDReader{repo: repo})
	target, _ := url.Parse("https://registry.example.org/x")
	for _, tc := range []struct {
		name string
		open func(context.Context, formats.RepoRef) (discover.Upstream, error)
		want bool
	}{{"a background run", h.BackgroundUpstream, false}, {"the signature fetch", h.BackgroundUpstreamIgnoringYield, true}} {
		u, err := tc.open(t.Context(), formats.RepoRef{ID: 7})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := u.Get(t.Context(), target, "", 0); err != nil || eng.got.IgnoresYield != tc.want {
			t.Fatalf("%s: the GET ignores the yield %v (%v), want %v", tc.name, eng.got.IgnoresYield, err, tc.want)
		}
		if _, err := u.(discover.Header).Head(t.Context(), target, ""); err != nil || eng.got.IgnoresYield != tc.want {
			t.Fatalf("%s: the HEAD ignores the yield %v (%v), want %v", tc.name, eng.got.IgnoresYield, err, tc.want)
		}
		var preq proxy.Request
		u.(*backgroundUpstream).now().facts().apply(t.Context(), &preq, &formats.Request{Repo: &repo}, formats.PathInfo{}, formats.Path{Path: "x"})
		if preq.Priority != proxy.PriorityBackground || preq.IgnoresYield != tc.want {
			t.Fatalf("%s: a fill's request is of priority %v and ignores the yield %v, want %v", tc.name, preq.Priority, preq.IgnoresYield, tc.want)
		}
	}
}

func TestR_REPO_054_BackgroundUpstreamRepeatsARequestTheUpstreamRateLimited(t *testing.T) {
	limit := &upstream.RateLimitError{RateLimit: upstream.RateLimit{Status: 429, Reason: upstream.ReasonTooManyRequests, Wait: 0, Hinted: false}, Repo: "r"}
	eng := &flakyEngine{getEngine: getEngine{res: &proxy.GetResult{Status: 200, Header: http.Header{}, Body: []byte("ok")}}, failFirst: limit}
	h := backgroundTestHost(t, eng, byIDReader{repo: backgroundTestRepo(t, "16", "4")})
	u, err := h.BackgroundUpstream(t.Context(), formats.RepoRef{ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := u.(discover.Bounded); !ok {
		t.Fatal("the background upstream tells its bounds as a pass's does")
	}
	target, _ := url.Parse("https://registry.example.org/x")
	res, err := u.Get(t.Context(), target, "", 0)
	if err != nil || string(res.Body) != "ok" || eng.calls != 2 {
		t.Fatalf("%v %v after %d calls", res, err, eng.calls)
	}
}

func TestR_REPO_054_BackgroundUpstreamEndsTheRunAfterALongWait(t *testing.T) {
	limit := &upstream.RateLimitError{RateLimit: upstream.RateLimit{Status: 429, Reason: upstream.ReasonRetryAfter, Wait: 3600e9, Hinted: true}, Repo: "r"}
	eng := &flakyEngine{getEngine: getEngine{res: &proxy.GetResult{Status: 200}}, failFirst: limit}
	h := backgroundTestHost(t, eng, byIDReader{repo: backgroundTestRepo(t, "16", "4")})
	u, err := h.BackgroundUpstream(t.Context(), formats.RepoRef{ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	target, _ := url.Parse("https://registry.example.org/x")
	var d *mirror.DeferredError
	if _, err := u.Get(t.Context(), target, "", 0); !errors.As(err, &d) || eng.calls != 1 {
		t.Fatalf("%v after %d calls", err, eng.calls)
	}
}

// flakyEngine fails its first Get with failFirst.
type flakyEngine struct {
	getEngine
	failFirst error
	calls     int
}

func (f *flakyEngine) Get(ctx context.Context, in proxy.Get) (*proxy.GetResult, error) {
	f.calls++
	if f.calls == 1 {
		return nil, f.failFirst
	}
	return f.getEngine.Get(ctx, in)
}

// docEngine answers every read of a document with one stored document, stored by the call or not.
type docEngine struct {
	getEngine
	body   []byte
	stored bool
}

func (d *docEngine) EnsureCurrent(context.Context, proxy.Request, time.Time) (*proxy.Document, proxy.Currency, error) {
	return &proxy.Document{
		Digest: sha256.Sum256(d.body), Size: int64(len(d.body)), MediaType: "application/json",
		Bytes: func(context.Context) ([]byte, error) { return d.body, nil }, Status: proxy.CacheStatus{Stored: d.stored},
	}, proxy.Current, nil
}

// txRunner runs a transaction's function without a database.
type txRunner struct{}

func (txRunner) InTx(_ context.Context, fn func(meta.Tx) error) error { return fn(nil) }

// detector is the capability of a run's upstream the job signature-fetch asserts.
type detector interface {
	DetectedDocument(ctx context.Context, path, variant string) ([]byte, bool, error)
	DetectStored(ctx context.Context, path, variant string) ([]byte, bool, error)
}

// TestR_SIG_026_ARunDetectsAgainADocumentItDidNotStore: the upstream of the job signature-fetch detects a signature document again when
// the run's read did not store it (current, or a 304), since a client may have stored it before the file it names (formats/pypi.md
// R-PYPI-029's Order, npm's attestations alike); one the read stored was detected by its fill and is not detected twice; a run with the
// fetch switched off detects the stored document with no request. Unit, milliseconds, a document of a few bytes.
func TestR_SIG_026_ARunDetectsAgainADocumentItDidNotStore(t *testing.T) {
	const path = "acme/-/acme-1.0.0" + testformat.SignatureSuffix
	for _, tc := range []struct {
		name    string
		stored  bool
		without bool // the fetch switched off: the stored document, read with no request
		want    int
	}{
		{"a document the read did not store is detected again", false, false, 1},
		{"a document the read stored is not detected twice", true, false, 0},
		{"a run without the fetch detects the stored document", false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &batchRecorder{}
			pk, err := packages.NewStore(nopRunner{})
			if err != nil {
				t.Fatal(err)
			}
			h, err := New(Options{
				Runner: txRunner{}, Decider: &recordingDecider{}, Items: (*items.Store)(nil), Packages: pk,
				Engine: &docEngine{body: []byte("a signature"), stored: tc.stored}, Repos: byIDReader{repo: backgroundTestRepo(t, "16", "4")},
				Deps: Deps{Signatures: rec, Formats: func(string) (formats.Format, bool) { return testformat.New(), true }},
			})
			if err != nil {
				t.Fatal(err)
			}
			u, err := h.BackgroundUpstream(t.Context(), formats.RepoRef{ID: 7})
			if err != nil {
				t.Fatal(err)
			}
			d, ok := u.(detector)
			if !ok {
				t.Fatal("the upstream of a background run does not detect the documents it reads")
			}
			read := d.DetectedDocument
			if tc.without {
				read = d.DetectStored
			}
			body, found, err := read(t.Context(), path, "")
			if err != nil || !found || string(body) != "a signature" {
				t.Fatalf("%q %v %v", body, found, err)
			}
			if len(rec.got) != tc.want {
				t.Fatalf("%d batches, want %d", len(rec.got), tc.want)
			}
			if tc.want > 0 && (rec.got[0].Document != path || rec.got[0].RepoID != 7) {
				t.Errorf("the batch %+v, want the document %s of repository 7", rec.got[0], path)
			}
		})
	}
}
