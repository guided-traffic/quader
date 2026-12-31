package mirror

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// limited is a rate-limit answer for the tests.
type limited struct {
	after  time.Duration
	hinted bool
}

func (l *limited) Error() string                     { return "limited" }
func (l *limited) RetryAfter() (time.Duration, bool) { return l.after, l.hinted }
func (l *limited) RateLimitReason() string           { return "retry_after" }

func newTestWindow(c Clock, ceiling int) *Window { return NewWindow(c, fixedJitter(0.5), ceiling) }

func okRequest(context.Context) error { return nil }

func failing(err error) func(context.Context) error {
	return func(context.Context) error { return err }
}

func sleptTotal(c *fakeClock) (total time.Duration) {
	for _, d := range c.slept() {
		total += d
	}
	return total
}

func TestR_REPO_054_AWindowOutsideAPassStartsAtOneAndGrowsByDoubling(t *testing.T) {
	w := newTestWindow(newClock(), 8)
	if w.Size() != 1 {
		t.Fatalf("start window = %d", w.Size())
	}
	for i, want := range []int{2, 2, 4, 4, 4, 4, 8} {
		if err := w.Do(t.Context(), okRequest); err != nil {
			t.Fatal(err)
		}
		if w.Size() != want {
			t.Fatalf("after success %d the window is %d, want %d", i+1, w.Size(), want)
		}
	}
	for range 10 {
		_ = w.Do(t.Context(), okRequest)
	}
	if w.Size() != 8 {
		t.Fatalf("the window passed its ceiling: %d", w.Size())
	}
}

func TestR_REPO_054_ARateLimitAnswerWaitsItsHintHalvesTheWindowAndRepeatsTheRequest(t *testing.T) {
	c := newClock()
	w := newTestWindow(c, 8)
	for range 3 {
		_ = w.Do(t.Context(), okRequest) // window 1 -> 2 -> 4
	}
	if w.Size() != 4 {
		t.Fatalf("window = %d", w.Size())
	}
	var calls atomic.Int32
	err := w.Do(t.Context(), func(context.Context) error {
		if calls.Add(1) == 1 {
			return &limited{after: 7 * time.Second, hinted: true}
		}
		return nil
	})
	if err != nil || calls.Load() != 2 {
		t.Fatalf("err %v after %d calls", err, calls.Load())
	}
	if got := sleptTotal(c); got != 7*time.Second {
		t.Fatalf("slept %v, want the hint of 7s", got)
	}
	if w.Size() != 2 {
		t.Fatalf("the window is %d, want it halved to 2", w.Size())
	}
}

func TestR_REPO_054_ARateLimitAnswerWithoutAHintWaitsTheBackoff(t *testing.T) {
	c := newClock()
	w := newTestWindow(c, 4)
	var calls atomic.Int32
	err := w.Do(t.Context(), func(context.Context) error {
		if calls.Add(1) <= 2 {
			return &limited{}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// d = 1 s then 2 s; the draw 0.5 gives 0.75 d, and a wait is at least one second.
	got := c.slept()
	if len(got) != 2 || got[0] != time.Second || got[1] != 1500*time.Millisecond {
		t.Fatalf("waits %v", got)
	}
	if w.Size() != 2 { // halved to 1 by the first answer, then one step of the linear growth after the success
		t.Fatalf("window %d", w.Size())
	}
}

func TestR_REPO_054_AWaitBeyondTheLongWaitEndsTheRunWithADeferredError(t *testing.T) {
	c := newClock()
	w := newTestWindow(c, 4)
	var calls atomic.Int32
	err := w.Do(t.Context(), func(context.Context) error {
		calls.Add(1)
		return &limited{after: 3600 * time.Second, hinted: true}
	})
	var d *DeferredError
	if !errors.As(err, &d) {
		t.Fatalf("%v", err)
	}
	if want := c.Now().Add(time.Hour); !d.Until.Equal(want) {
		t.Fatalf("until %v, want %v", d.Until, want)
	}
	if _, ok := discover.AsRateLimited(err); !ok {
		t.Fatal("the deferred error hides the rate-limit answer")
	}
	if len(c.slept()) != 0 {
		t.Fatalf("slept through a long wait: %v", c.slept())
	}
	// Every later call gets the same answer and sends nothing.
	if err := w.Do(t.Context(), okRequest); !errors.As(err, &d) || calls.Load() != 1 {
		t.Fatalf("%v after %d calls", err, calls.Load())
	}
}

func TestR_REPO_055_APreemptionAndAWaitAreRepeatedAndAnyOtherErrorIsReturned(t *testing.T) {
	c := newClock()
	w := newTestWindow(c, 4)
	var calls atomic.Int32
	err := w.Do(t.Context(), func(context.Context) error {
		switch calls.Add(1) {
		case 1:
			return ErrPreempted
		case 2:
			return &WaitError{After: 3 * time.Second, Reason: WaitCircuitOpen}
		}
		return nil
	})
	if err != nil || calls.Load() != 3 {
		t.Fatalf("%v after %d calls", err, calls.Load())
	}
	if got := c.slept(); len(got) != 2 || got[0] != PreemptRetry || got[1] != 3*time.Second {
		t.Fatalf("waits %v", got)
	}
	boom := errors.New("boom")
	if err := w.Do(t.Context(), failing(boom)); !errors.Is(err, boom) {
		t.Fatalf("%v", err)
	}
	if err := w.Do(t.Context(), failing(ErrShuttingDown)); !errors.Is(err, ErrShuttingDown) {
		t.Fatalf("%v", err)
	}
	// A failed request leaves the window as it is and later requests are still sent.
	if err := w.Do(t.Context(), okRequest); err != nil {
		t.Fatal(err)
	}
}

func TestR_REPO_054_AWindowOfOneSendsOneRequestAtATime(t *testing.T) {
	w := newTestWindow(newClock(), 1)
	var inflight, peak atomic.Int32
	done := make(chan error, 6)
	for range 6 {
		go func() {
			done <- w.Do(t.Context(), func(context.Context) error {
				n := inflight.Add(1)
				for {
					p := peak.Load()
					if n <= p || peak.CompareAndSwap(p, n) {
						break
					}
				}
				time.Sleep(2 * time.Millisecond)
				inflight.Add(-1)
				return nil
			})
		}()
	}
	for range 6 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if peak.Load() != 1 {
		t.Fatalf("peak in flight %d", peak.Load())
	}
}

func TestR_REPO_054_ACallWaitingForTheWindowEndsWithItsContext(t *testing.T) {
	w := newTestWindow(newClock(), 1)
	hold, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = w.Do(context.Background(), func(context.Context) error {
			close(hold)
			<-release
			return nil
		})
	}()
	<-hold
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := w.Do(ctx, okRequest); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
	close(release)
}

// A run of the download queue waits out a short rate limit and hands a longer one back to the queue (remote-curation.md R-CUR-011):
// a hint of 7 s is slept and the request sent again; a hint of 30 s ends the run at once with the time the upstream named; an answer
// without a hint ends it at once after one request, so that the queue's back-off times the next probe.
func TestR_CUR_011_ARunOfTheQueueWaitsOutOnlyAShortRateLimit(t *testing.T) {
	c := newClock()
	w := newTestWindow(c, 4).EndAfter(10 * time.Second)
	var calls atomic.Int32
	if err := w.Do(t.Context(), func(context.Context) error {
		if calls.Add(1) == 1 {
			return &limited{after: 7 * time.Second, hinted: true}
		}
		return nil
	}); err != nil || calls.Load() != 2 || sleptTotal(c) != 7*time.Second {
		t.Fatalf("a short hint: %v after %d calls, slept %v", err, calls.Load(), sleptTotal(c))
	}
	err := w.Do(t.Context(), failing(&limited{after: 30 * time.Second, hinted: true}))
	var d *DeferredError
	if !errors.As(err, &d) || !d.Until.Equal(c.Now().Add(30*time.Second)) || sleptTotal(c) != 7*time.Second {
		t.Fatalf("a long hint: %v, slept %v", err, sleptTotal(c))
	}

	c2 := newClock()
	w2 := newTestWindow(c2, 4).EndAfter(10 * time.Second)
	calls.Store(0)
	err = w2.Do(t.Context(), func(context.Context) error {
		calls.Add(1)
		return &limited{}
	})
	if !errors.As(err, &d) || calls.Load() != 1 || len(c2.slept()) != 0 {
		t.Fatalf("no hint: %v after %d calls, waits %v", err, calls.Load(), c2.slept())
	}
	if rl, ok := discover.AsRateLimited(err); !ok {
		t.Fatal("the deferred error hides the rate-limit answer")
	} else if _, hinted := rl.RetryAfter(); hinted {
		t.Fatal("the deferred error names a time the upstream did not")
	}
}

// R-ARCH-005 step 4 (Q-ARCH-179560): a request whose reading finds no room in the replica's memory is repeated after a wait and is no
// failure, in a pass and in any other run, and what a request charged and left open ends with it, so a pass over many packages holds one
// document of one package at a time (Q-ARCH-192350). Unit tier, milliseconds; a charge is a number.
func TestR_ARCH_005_ARequestOfAPassWaitsForMemoryAndGivesItBack(t *testing.T) {
	busy := errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.")
	t.Run("a window", func(t *testing.T) {
		c, calls := newClock(), 0
		job := &formattest.JobLedger{}
		err := newTestWindow(c, 1).Do(job.In(t.Context()), func(ctx context.Context) error {
			if _, err := workmem.Charge(ctx, 10); err != nil {
				return err
			}
			if calls++; calls == 1 {
				return busy
			}
			return nil
		})
		if err != nil || calls != 2 || sleptTotal(c) != memoryWait || job.Most != 10 || job.Held != 0 {
			t.Fatalf("%v after %d calls and %v, at most %d and now %d held", err, calls, sleptTotal(c), job.Most, job.Held)
		}
	})
	t.Run("a pass of three packages", func(t *testing.T) {
		g := newRig(t, nil, "")
		names := []string{"a", "b", "c"}
		g.names(names...)
		for _, n := range names {
			g.plan(n, "1.0.0")
		}
		job := &formattest.JobLedger{}
		g.lister.planHook = func(ctx context.Context, _ string) {
			for range 3 { // a plan of three documents
				if err := workmem.Take(ctx, func(ctx context.Context) error { return workmem.Hold(ctx, 10) }); err != nil {
					t.Error(err)
				}
			}
		}
		g.lister.planErr = func(name string, call int) error {
			if name == "b" && call == 1 {
				return busy
			}
			return nil
		}
		args, _ := json.Marshal(PassArgs{Repository: qr("npm-mirror"), RepositoryID: rigRepoID})
		if err := g.eng.RunPass(job.In(t.Context()), "00000000-0000-0000-0000-000000000001", args, &result{}); err != nil {
			t.Fatal(err)
		}
		mustContain(t, "stored", g.host.stored(), "a/-/1.0.0.tgz", "b/-/1.0.0.tgz", "c/-/1.0.0.tgz")
		if job.Charged != 120 || job.Most != 10 || job.Held != 0 {
			t.Errorf("four plans charged %d, at most %d at once, and left %d", job.Charged, job.Most, job.Held)
		}
		if n := g.item(ResultFailed); n != 0 {
			t.Errorf("%v items failed for want of room", n)
		}
	})
}
