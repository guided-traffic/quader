package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// lateCtx is a context past its deadline from the moment late is called: the end of a caller's own time, without a clock.
type lateCtx struct {
	context.Context
	done chan struct{}
	once sync.Once
}

func newLateCtx() *lateCtx { return &lateCtx{Context: context.Background(), done: make(chan struct{})} }

func (c *lateCtx) late()                 { c.once.Do(func() { close(c.done) }) }
func (c *lateCtx) Done() <-chan struct{} { return c.done }

func (c *lateCtx) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

// silent is an upstream that takes a request, calls asked and never answers.
func silent(asked func()) http.HandlerFunc {
	return func(_ http.ResponseWriter, r *http.Request) {
		asked()
		<-r.Context().Done()
	}
}

// unmappedRunner answers the engine's first transaction, a probe's read of the URL map, with no address; every later one is a failure
// the repository's circuit records, counted as countingRunner counts it.
type unmappedRunner struct {
	*countingRunner
	read bool
}

func (r *unmappedRunner) InTx(ctx context.Context, fn func(meta.Tx) error) error {
	if !r.read {
		r.read = true
		return nil
	}
	return r.countingRunner.InTx(ctx, fn)
}

// failures is what the circuits counted: the transactions of the repository's circuit and the URLs of its queries'.
func (w *queryWorld) failures() int {
	n := int(w.run.n.Load())
	w.e.qcircuit.mu.Lock()
	defer w.e.qcircuit.mu.Unlock()
	if qc := w.e.qcircuit.m[w.rem.id]; qc != nil {
		n += qc.failures
	}
	return n
}

// probe probes a name under ctx and holds the outcome to undetermined.
func (w *queryWorld) probe(ctx context.Context, t *testing.T) {
	t.Helper()
	w.e.o.Runner = &unmappedRunner{countingRunner: w.run}
	if res, err := w.e.Probe(ctx, w.rem, "x", sharingAdapter{}); err != nil || res.Outcome != Undetermined {
		t.Errorf("%+v, %v; want undetermined", res, err)
	}
}

// ask sends a query under ctx.
func (w *queryWorld) ask(ctx context.Context, t *testing.T) error {
	t.Helper()
	_, err := w.e.Query(ctx, w.search(0))
	return err
}

// search is the query ask sends, its answer kept for ttl.
func (w *queryWorld) search(ttl time.Duration) QueryRequest {
	return QueryRequest{Remote: w.rem, Path: "search", TTL: ttl, Populate: systemPopulate{}, Build: func(ctx context.Context, b UpstreamBase) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, b.URL.String()+"search?q=x", nil)
	}}
}

// R-REPO-029 (Q-REPO-53350): a request its caller ended counts toward no circuit, however the caller ended it, and is not called the
// upstream's failure; what ran into the engine's own bounds under a caller that waits counts. A stub on loopback; milliseconds.
func TestR_REPO_029_ARequestItsCallerEndedCountsTowardNoCircuit(t *testing.T) {
	errBound := errors.New("a bound of the caller's own work")
	for _, end := range []struct {
		name  string
		begin func() (ctx context.Context, end func())
		cause error
	}{
		{"a cancel with a cause", func() (context.Context, func()) {
			ctx, cancel := context.WithCancelCause(context.Background())
			return ctx, func() { cancel(errBound) }
		}, errBound},
		{"a deadline", func() (context.Context, func()) {
			ctx := newLateCtx()
			return ctx, ctx.late
		}, context.DeadlineExceeded},
		{"a plain cancel", func() (context.Context, func()) {
			ctx, cancel := context.WithCancel(context.Background())
			return ctx, cancel
		}, context.Canceled},
	} {
		t.Run("a query, "+end.name, func(t *testing.T) {
			ctx, stop := end.begin()
			defer stop()
			w := newQueryWorld(t, silent(stop))
			rec := &recordedFailures{}
			w.e.o.ClientFailures = rec
			err := w.ask(ctx, t)
			ee, ok := errs.As(err)
			if !ok || ee.Kind != errs.Unavailable || ee.Code != errs.CodeUnavailable || ee.Detail != "The request ended before the upstream answered." {
				t.Errorf("the answer is %v", err)
			}
			if !errors.Is(err, end.cause) {
				t.Errorf("the answer %v does not carry the cause %v", err, end.cause)
			}
			if d := Describe(ctx, err); d.Side != remotecuration.SideQuader || len(rec.got) != 0 {
				t.Errorf("the failure is %s's, recorded as a failed download %d times; want Quader's and never", d.Side, len(rec.got))
			}
			if n := w.failures(); n != 0 {
				t.Errorf("%d failures counted, want none", n)
			}
		})
		t.Run("a probe, "+end.name, func(t *testing.T) {
			ctx, stop := end.begin()
			defer stop()
			w := newQueryWorld(t, silent(stop))
			w.probe(ctx, t)
			if ctx.Err() == nil {
				t.Error("the probe ended before its caller did")
			}
			if n := w.failures(); n != 0 {
				t.Errorf("%d failures counted, want none", n)
			}
		})
	}

	short := func(s *repository.RemoteSettings) { s.ReadTimeoutMs = 50 }
	t.Run("a silent upstream counts under a caller that waits: a query", func(t *testing.T) {
		w := newQueryWorld(t, silent(func() {}), short)
		if ee, ok := errs.As(w.ask(context.Background(), t)); !ok || ee.Code != errs.CodeUpstreamTimeout || w.failures() != 1 {
			t.Fatalf("%v, %d counted; want %s and one", ee, w.failures(), errs.CodeUpstreamTimeout)
		}
	})
	t.Run("a silent upstream counts under a caller that waits: a probe", func(t *testing.T) {
		w := newQueryWorld(t, silent(func() {}), short)
		if w.probe(context.Background(), t); w.failures() != 1 {
			t.Fatalf("%d counted, want one", w.failures())
		}
	})
	t.Run("the probe's own bound counts", func(t *testing.T) {
		w := newQueryWorld(t, silent(func() {}))
		// The bound is the sum of the two timeouts and 5 s; the client was built with the usual ones, so the bound alone ends the probe.
		w.rem.Settings.ConnectTimeoutMs = 50 - 5000 - w.rem.Settings.ReadTimeoutMs
		if w.probe(context.Background(), t); w.failures() != 1 {
			t.Fatalf("%d counted, want one", w.failures())
		}
	})
}

// R-REPO-029 (Q-REPO-53350): whose end a request met is asked of the caller's context, the engine's shutdown and the idle cut, in one
// place. Contexts in memory; the exchanges ask a stub on loopback; milliseconds.
func TestR_REPO_029_WhoEndedARequestIsAskedInOnePlace(t *testing.T) {
	ended, end := context.WithCancelCause(context.Background())
	end(errors.New("a bound of the caller's own work"))
	alive := context.Background()
	target := &url.URL{Scheme: "https", Host: "up.example", Path: "/x"}
	broken := errors.New("read: connection reset")
	for _, c := range []struct {
		name  string
		asked context.Context
		err   error
		idle  bool
		down  bool
		code  string
		count bool
	}{
		{"the caller ended, whatever the transport says", ended, broken, false, false, errs.CodeUnavailable, false},
		{"the idle cut fired before", ended, broken, true, false, errs.CodeUpstreamTimeout, true},
		{"the replica shuts down", ended, broken, false, true, errs.CodeShuttingDown, false},
		{"a fill stopped for the shutdown", alive, errShuttingDown, false, true, errs.CodeShuttingDown, false},
		{"the upstream broke off while the replica shuts down and the caller waits", alive, broken, false, true, errs.CodeUpstreamUnreachable, true},
		{"the upstream broke off under a caller that waits", alive, broken, false, false, errs.CodeUpstreamUnreachable, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := &Engine{}
			e.base, e.cancel = context.WithCancel(context.Background())
			defer e.cancel()
			if c.down {
				e.cancel()
			}
			if f := e.classifyError(c.asked, testRemote(), target, c.err, c.idle); f.err.Code != c.code || f.count != c.count {
				t.Errorf("%s count=%v, want %s %v", f.err.Code, f.count, c.code, c.count)
			}
		})
	}

	// An exchange outside the cache is bounded by its context's deadline: the silence it meets is the service's.
	exchange := func(t *testing.T, ctx context.Context, end func()) string {
		w := newQueryWorld(t, silent(end))
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.rem.Settings.URL+"audit", http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		_, err = w.e.Exchange(ctx, w.rem, req, CallerFacts{}) //nolint:bodyclose // no answer comes
		ee, _ := errs.As(err)
		if ee == nil {
			t.Fatalf("the exchange ended with %v", err)
		}
		return ee.Code
	}
	t.Run("an exchange its caller left", func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		if code := exchange(t, ctx, stop); code != errs.CodeUnavailable {
			t.Errorf("%s, want %s", code, errs.CodeUnavailable)
		}
	})
	t.Run("an exchange past its bound", func(t *testing.T) {
		ctx := newLateCtx()
		if code := exchange(t, ctx, ctx.late); code != errs.CodeUpstreamTimeout {
			t.Errorf("%s, want %s", code, errs.CodeUpstreamTimeout)
		}
	})
}
