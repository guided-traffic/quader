package mirror

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// DeferredError is returned by a [Window] once an upstream asked for a wait longer than [LongWait] (R-REPO-054), or than the window's
// own bound ([Window.EndAfter]): the run holds no slot through it, so it ends and its caller runs again at Until. Cause is the
// rate-limit answer.
type DeferredError struct {
	Until time.Time
	Cause error
}

// Error implements error.
func (e *DeferredError) Error() string {
	return fmt.Sprintf("mirror: the upstream is rate limiting; no request before %s: %v", e.Until.UTC().Format(time.RFC3339), e.Cause)
}

// Unwrap lets discover.AsRateLimited find the answer.
func (e *DeferredError) Unwrap() error { return e.Cause }

// Window is the window and the waits of R-REPO-054 (Q-REPO-138) for the requests of one run outside a mirror pass, such as a
// remote repository's background job (Q-REPO-272): it starts at 1, doubles after as many successes in a row as it is wide until
// its ceiling or the first rate-limit answer, grows by one afterwards and halves once per wait. It is the pass's throttle without
// the pass: it writes no state and no event. Safe for concurrent use.
type Window struct {
	th    *throttle
	clock Clock

	// onWait is told of each wait of a request that is no rate limit ([Window.OnWait]); nil tells nobody.
	onWait func(ctx context.Context, err error, until time.Time) (ended func())

	mu       sync.Mutex
	deferred *DeferredError
}

// NewWindow creates the window of one run. The ceiling is the repository's background share (R-REPO-055); a nil clock and a nil
// jitter are the system's.
func NewWindow(c Clock, j Jitter, ceiling int) *Window {
	if c == nil {
		c = SystemClock{}
	}
	if j == nil {
		j = SystemJitter{}
	}
	return &Window{th: newThrottle(c, j, ceiling, nil), clock: c}
}

// EndAfter makes a wait longer than d, and every wait the upstream names no time for, end the run with a *DeferredError instead of the
// window's [LongWait], and returns the window. The download queue's runs wait out only a short named limit inside the run
// (remote-curation.md R-CUR-011, Q-CUR-171): a longer one, or one without a time, hands the row back to the queue, which holds the
// repository until the upstream's time or for its own back-off. Call it before the first request.
func (w *Window) EndAfter(d time.Duration) *Window {
	w.th.mu.Lock()
	w.th.longWait = max(d, 0)
	w.th.endUnhinted = true
	w.th.mu.Unlock()
	return w
}

// OnWait has the window tell f of each request it repeats after a wait that is no rate limit: the error the request ended with (a
// *WaitError, [ErrPreempted]) and until when the window waits. f returns what the window calls once the wait has ended, by its time or
// by ctx. Call it before the first request.
func (w *Window) OnWait(f func(ctx context.Context, err error, until time.Time) (ended func())) {
	w.onWait = f
}

// Size returns the current window.
func (w *Window) Size() int { return w.th.Window() }

// Do sends one request through the window, as a pass does (pass.call): it waits while a wait is in force and while the window is
// full, sends the request again after a rate-limit answer (with the window halved), after a wait (waitOf) and, after PreemptRetry,
// when a client pre-empted it, and returns every other error as it is; one of [ErrRepositoryChanged] was not sent and counts as no
// failure. A wait longer than LongWait ends the run: Do returns a
// *DeferredError, and every later call returns it too.
func (w *Window) Do(ctx context.Context, fn func(context.Context) error) error {
	for {
		tk, err := w.th.acquire(ctx)
		if err != nil {
			if errors.Is(err, errHalted) {
				w.mu.Lock()
				defer w.mu.Unlock()
				if w.deferred != nil {
					return w.deferred
				}
			}
			return err
		}
		err = scoped(ctx, fn)
		if err == nil {
			w.th.success(tk)
			return nil
		}
		if ctx.Err() != nil || errors.Is(err, ErrShuttingDown) || errors.Is(err, ErrRepositoryChanged) {
			w.th.abandoned(tk)
			return err
		}
		after, waits := waitOf(err)
		if errors.Is(err, ErrPreempted) {
			after, waits = PreemptRetry, true
		}
		if waits {
			w.th.abandoned(tk)
			if serr := w.sleep(ctx, err, after); serr != nil {
				return serr
			}
			continue
		}
		if rl, ok := discover.AsRateLimited(err); ok {
			hint, hinted := rl.RetryAfter()
			waitFor, started := w.th.rateLimited(tk, hint, hinted)
			if started && w.endsRun(waitFor, hinted) {
				d := &DeferredError{Until: w.clock.Now().Add(waitFor), Cause: err}
				w.mu.Lock()
				w.deferred = d
				w.mu.Unlock()
				return d
			}
			continue
		}
		w.th.failed(tk)
		return err
	}
}

// sleep waits for after because of err, and tells who listens.
func (w *Window) sleep(ctx context.Context, err error, after time.Duration) error {
	if w.onWait != nil {
		defer w.onWait(ctx, err, w.clock.Now().Add(after))()
	}
	return w.clock.Sleep(ctx, after)
}

// scoped runs fn as one step of the job's reading: what it charges to the replica's memory ends with it (Q-ARCH-179560), but for what it
// hands out, where the job says until when it holds that (workmem.Take).
func scoped(ctx context.Context, fn func(context.Context) error) error {
	ctx, end := workmem.Scope(ctx)
	defer end()
	return fn(ctx)
}

// endsRun reports whether a wait ends the window's run.
func (w *Window) endsRun(wait time.Duration, hinted bool) bool {
	w.th.mu.Lock()
	defer w.th.mu.Unlock()
	return w.th.endsRun(wait, hinted)
}
