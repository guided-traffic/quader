package formathost

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// refreshEngine answers every read of a document with read.
type refreshEngine struct {
	getEngine
	read func(ctx context.Context) (*proxy.Document, error)
}

func (e *refreshEngine) EnsureCurrent(ctx context.Context, _ proxy.Request, _ time.Time) (*proxy.Document, proxy.Currency, error) {
	d, err := e.read(ctx)
	return d, proxy.Current, err
}

// renewing is the capability of a run's upstream a copy's closure asserts.
type renewing interface {
	Renew(ctx context.Context, path, variant string) (found bool, err error)
}

// copyTime is the time a copy gives its request, ended by what the run does and by no clock: when the run begins to wait on it after the
// engine answered. A run that waits for nothing never ends it, and the engine's answer is always read while it lasts.
type copyTime struct {
	context.Context
	mu              sync.Mutex
	answered, ended bool
	done            chan struct{}
}

func (c *copyTime) Done() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.answered && !c.ended {
		c.ended = true
		close(c.done)
	}
	return c.done
}

func (c *copyTime) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ended {
		return context.DeadlineExceeded
	}
	return nil
}

// answer records that the engine answered.
func (c *copyTime) answer() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.answered = true
}

// renewWith renews a document of a remote whose engine answers with read, for as long as ctx lasts.
func renewWith(ctx context.Context, t *testing.T, read func(context.Context) (*proxy.Document, error)) (bool, error) {
	t.Helper()
	pk, err := packages.NewStore(nopRunner{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Options{
		Runner: nopRunner{}, Decider: &recordingDecider{}, Items: (*items.Store)(nil), Packages: pk, Engine: &refreshEngine{read: read},
		Repos: byIDReader{repo: backgroundTestRepo(t, "16", "4")},
		Deps:  Deps{Formats: func(string) (formats.Format, bool) { return testformat.New(), true }},
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := h.BackgroundUpstream(ctx, formats.RepoRef{ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	return u.(renewing).Renew(ctx, "acme", "")
}

// failsWith is an engine's read that ends with err.
func failsWith(err error) func(context.Context) (*proxy.Document, error) {
	return func(context.Context) (*proxy.Document, error) { return nil, err }
}

// TestR_STOR_019_ADocumentACopyCouldNotRenewSaysWhoseFailureItWas: the failure of a copy's own request to the upstream is classified as a
// file's failed fetch is, and put on the closure's item under the format's refusal: its code and sentence, then why, then whether another
// copy can help, with the failure beside it. What waits inside Quader (the remote's pace, its circuit, a client's download) until the copy's
// time is over is Quader's own, never the upstream's. Unit tier, an engine that returns each error, no upstream and no wait on a clock,
// milliseconds.
func TestR_STOR_019_ADocumentACopyCouldNotRenewSaysWhoseFailureItWas(t *testing.T) {
	const again, repeats = " Copy it again later.", " Copying it again ends the same until that is changed."
	limit := &upstream.RateLimitError{RateLimit: upstream.RateLimit{Status: 429, Reason: upstream.ReasonRetryAfter, Wait: time.Hour, Hinted: true}, Repo: "r"}
	for _, tc := range []struct {
		name  string
		read  func(context.Context) (*proxy.Document, error)
		class remotecuration.FailureClass
		side  remotecuration.FailureSide
		code  string
		wait  int
		retry remotecuration.RetryReason
		says  string
	}{
		{
			"the upstream's error", failsWith(errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream of main/npm-remote answered 502.",
				errs.WithCause(&proxy.Exchange{Step: remotecuration.StepStatus, Status: 502}))),
			remotecuration.ClassUpstreamError, remotecuration.SideUpstream, errs.CodeUpstreamError, 0, remotecuration.RetryMayPass, "The upstream of main/npm-remote answered 502." + again,
		},
		{
			"the upstream's rate limit", failsWith(limit),
			remotecuration.ClassUpstreamRateLimited, remotecuration.SideUpstream, errs.CodeUpstreamRateLimited, 3600, remotecuration.RetryMayPass,
			"The upstream is rate limiting Quader. Copy it again in 3600 s.",
		},
		{
			"an offline remote", failsWith(errs.E(errs.NotFound, errs.CodeNotCachedOffline, "main/npm-remote is offline.")),
			remotecuration.ClassCircuitOpen, remotecuration.SideQuader, errs.CodeNotCachedOffline, 0, remotecuration.RetryRepeats,
			"main/npm-remote is offline. No request was sent." + repeats,
		},
		{
			"the circuit is open", failsWith(&proxy.BackgroundWait{Reason: proxy.WaitCircuitOpen, After: time.Minute}),
			remotecuration.ClassCircuitOpen, remotecuration.SideQuader, errs.CodeUpstreamAssumedOffline, 0, remotecuration.RetryMayPass,
			"Quader holds the upstream as unavailable for now, after repeated failures." + again,
		},
		{
			"a pause the upstream asked for", failsWith(&proxy.BackgroundWait{Reason: proxy.WaitUpstreamPause, After: time.Minute}),
			remotecuration.ClassCircuitOpen, remotecuration.SideQuader, errs.CodeUpstreamPause, 0, remotecuration.RetryMayPass,
			"The upstream asked Quader to wait before it asks again. Nothing was sent." + again,
		},
		{
			"the remote's pace", failsWith(&proxy.BackgroundWait{Reason: proxy.WaitPace, After: time.Minute}),
			remotecuration.ClassBound, remotecuration.SideQuader, errs.CodeUpstreamPaced, 60, remotecuration.RetryMayPass, "none was free in time. Copy it again in 60 s.",
		},
		{
			"no room in the spool", failsWith(&proxy.BackgroundWait{Reason: proxy.WaitSpoolBusy, After: time.Minute}),
			remotecuration.ClassInternal, remotecuration.SideQuader, errs.CodeServerBusy, 0, remotecuration.RetryMayPass, "This replica had no room for the answer in the time a copy waits." + again,
		},
		{
			"a client's download took the turn", failsWith(proxy.ErrPreempted),
			remotecuration.ClassInternal, remotecuration.SideQuader, errs.CodeServerBusy, 0, remotecuration.RetryMayPass, "Clients' downloads took the turn of the copy's request to it/npm-remote." + again,
		},
		{
			"a request without an answer", failsWith(unanswered()),
			remotecuration.ClassNetwork, remotecuration.SideConnection, errs.CodeUpstreamTimeout, 0, remotecuration.RetryMayPass, "The upstream had not answered when the time was over that Quader gives this request in a copy; it may only be slow." + again,
		},
		{
			"no turn at all", nil,
			remotecuration.ClassInternal, remotecuration.SideQuader, errs.CodeServerBusy, 0, remotecuration.RetryMayPass, "this one was not sent." + again,
		},
		{
			"an error inside Quader", failsWith(errors.New("the row of registry.example.org is broken")),
			remotecuration.ClassInternal, remotecuration.SideQuader, errs.CodeInternal, 0, remotecuration.RetryMayPass, "The fetch failed inside Quader;",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left := &copyTime{Context: t.Context(), done: make(chan struct{})}
			_, err := renewWith(left, t, func(ctx context.Context) (*proxy.Document, error) {
				left.answer()
				if tc.read == nil { // the time ends while the request waits for its turn
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return tc.read(ctx)
			})
			p := closurePath(formats.ClosureItem{Source: "a", Target: "b", Refusal: errs.E(errs.Conflict, errs.CodePyPIPageStale, "The page is old.", errs.WithCause(err))})
			ee, ok := errs.As(p.Refusal)
			if !ok || ee.Kind != errs.Conflict || ee.Code != errs.CodePyPIPageStale || !strings.HasPrefix(ee.Detail, "The page is old. ") ||
				!strings.Contains(ee.Detail, tc.says) || strings.Contains(ee.Detail, "example.org") {
				t.Fatalf("the refusal: %v, want %q", p.Refusal, tc.says)
			}
			f := p.Fetch
			if f == nil || f.Class != tc.class || f.Side != tc.side || f.Code != tc.code || f.RetryAfter != tc.wait ||
				f.Retry.Decision != remotecuration.RetryNone || f.Retry.Reason != tc.retry {
				t.Errorf("the failure: %+v", f)
			}
		})
	}

	t.Run("a refusal without a request carries none", func(t *testing.T) {
		refusal := errs.E(errs.Conflict, errs.CodeOCINotCached, "not cached")
		if p := closurePath(formats.ClosureItem{Source: "a", Refusal: refusal}); p.Fetch != nil || !errors.Is(p.Refusal, refusal) {
			t.Errorf("%+v", p)
		}
	})
	t.Run("a renewed document, and one the upstream does not have", func(t *testing.T) {
		stored := &proxy.Document{Bytes: func(context.Context) ([]byte, error) { return []byte("{}"), nil }}
		if found, err := renewWith(t.Context(), t, func(context.Context) (*proxy.Document, error) { return stored, nil }); !found || err != nil {
			t.Errorf("renewed: %v, %v", found, err)
		}
		if found, err := renewWith(t.Context(), t, failsWith(errs.NotFoundBecause("x"))); found || err != nil {
			t.Errorf("absent: %v, %v", found, err)
		}
	})
	t.Run("a copy given up is no failure of anybody", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		_, err := renewWith(ctx, t, func(c context.Context) (*proxy.Document, error) { cancel(); <-c.Done(); return nil, c.Err() })
		var failed *copyAskFailed
		if !errors.Is(err, context.Canceled) || errors.As(err, &failed) {
			t.Errorf("%v", err)
		}
	})
}
