package queue

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// A run that ended while it waited for its turn is no attempt (remote-curation.md R-CUR-011, R-CUR-034), over the store in memory and a
// fixed clock. Unit tier, milliseconds, no data.

func TestR_CUR_011_ARunThatWaitedForItsTurnIsNoAttempt(t *testing.T) {
	for _, c := range []struct {
		name    string
		failure remotecuration.Failure
		wait    time.Duration
	}{
		{"no turn free under the remote's pace", remotecuration.Failure{
			Class: remotecuration.ClassBound, Step: remotecuration.StepRequest, Code: errs.CodeUpstreamPaced, RetryAfter: 20,
		}, 20 * time.Second},
		{"a client's fetch went first", remotecuration.Failure{
			Class: remotecuration.ClassInternal, Step: remotecuration.StepRequest, Code: remotecuration.CodePreempted,
		}, 30 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, Settings{PerRepository: 1, MaxWaiting: 100, MaxAttempts: 5})
			r, other := f.add("a", remotecuration.OriginPerson), f.add("b", remotecuration.OriginBulk)
			for i := range 6 {
				cur := f.store.byID(r.ID)
				if cur.State != remotecuration.StateRunning || cur.Attempts != 1 {
					t.Fatalf("run %d: %s with %d attempts, want running with 1", i+1, cur.State, cur.Attempts)
				}
				s := f.finish(cur, Result{Failed: true, Failure: &c.failure, Stored: 1})
				got, next := f.store.byID(r.ID), f.now.Add(c.wait)
				if got.State != remotecuration.StateWaiting || got.Attempts != 0 || !s.NotBefore.Equal(next) {
					t.Fatalf("run %d: %s with %d attempts, next at %s; want waiting with none, next at %s", i+1, got.State, got.Attempts, s.NotBefore, next)
				}
				if got.Failure == nil || got.Failure.Code != c.failure.Code || len(got.Failure.Earlier) != 0 {
					t.Fatalf("run %d: the row keeps %+v", i+1, got.Failure)
				}
				if y := got.Failure.Retry; y == nil || y.Decision != remotecuration.RetryHeld || y.Reason != remotecuration.RetryTurnWaits || y.At == nil || !y.At.Equal(next) {
					t.Fatalf("run %d: the retry %+v", i+1, y)
				}
				// The row holds nobody: the repository has no limit, and the next row runs in its place.
				if _, found, _ := f.svc.Limit(context.Background(), 1); found {
					t.Fatalf("run %d: the wait of one row holds the repository's queue", i+1)
				}
				if i == 0 {
					if f.state(other) != remotecuration.StateRunning {
						t.Fatalf("the next row is %s", f.state(other))
					}
					f.finish(f.store.byID(other.ID), Result{Outcome: remotecuration.OutcomeCompleted})
				}
				f.now = next
				f.dispatch()
			}
			// A failure of the upstream counts as before: the row ends with its fifth.
			for i := 1; i <= 5; i++ {
				f.finish(f.store.byID(r.ID), Result{Failed: true, Failure: &remotecuration.Failure{Class: remotecuration.ClassUpstreamError, Code: errs.CodeUpstreamError}})
				if got := f.store.byID(r.ID); got.Attempts != i || (got.State == remotecuration.StateFailed) != (i == 5) {
					t.Fatalf("failure %d: %s with %d attempts", i, got.State, got.Attempts)
				}
				f.now = f.now.Add(time.Hour)
				f.dispatch()
			}
		})
	}
}

// R-CUR-011: a run that the job's time ended while it waited for its turn is an attempt where it stored and staged nothing: the row waits
// with the queue's growing back-off, whatever the pace named, and ends failed with its last attempt. One that stored a file, or staged a
// part of one, is none.
func TestR_CUR_011_ARunThatOnlyWaitedThroughTheJobsTimeIsAnAttempt(t *testing.T) {
	for _, k := range []struct {
		failure remotecuration.Failure
		turn    time.Duration // the wait of a run that is no attempt
	}{
		{remotecuration.Failure{Class: remotecuration.ClassBound, Step: remotecuration.StepRequest, Code: errs.CodeUpstreamPaced, RetryAfter: 20}, 20 * time.Second},
		{remotecuration.Failure{Class: remotecuration.ClassInternal, Step: remotecuration.StepRequest, Code: remotecuration.CodePreempted}, 30 * time.Second},
	} {
		failure := k.failure
		t.Run(failure.Code, func(t *testing.T) {
			f := newFixture(t, Settings{PerRepository: 1, MaxWaiting: 100, MaxAttempts: 3})
			r := f.add("a", remotecuration.OriginPerson)
			for i, c := range []struct {
				res      Result
				attempts int
				wait     time.Duration
			}{
				{Result{}, 1, 30 * time.Second},
				{Result{Stored: 1}, 1, k.turn},
				{Result{Kept: 512}, 1, k.turn},
				{Result{}, 2, time.Minute},
				{Result{}, 3, 0},
			} {
				c.res.Failed, c.res.Failure, c.res.TimedOut = true, &failure, true
				s := f.finish(r, c.res)
				got := f.store.byID(r.ID)
				if got.Attempts != c.attempts || got.Failure == nil || got.Failure.Code != failure.Code || got.Failure.Retry == nil {
					t.Fatalf("run %d: %d attempts, want %d; the failure %+v", i+1, got.Attempts, c.attempts, got.Failure)
				}
				want := remotecuration.Retry{Decision: remotecuration.RetryAgain, Reason: remotecuration.RetryMayPass}
				state := remotecuration.StateWaiting
				switch {
				case c.res.Progressed():
					want = remotecuration.Retry{Decision: remotecuration.RetryHeld, Reason: remotecuration.RetryTurnWaits}
				case c.attempts == 3:
					state, want = remotecuration.StateFailed, remotecuration.Retry{Decision: remotecuration.RetryNone, Reason: remotecuration.RetryAttemptsSpent}
				}
				y := got.Failure.Retry
				if got.State != state || y.Decision != want.Decision || y.Reason != want.Reason {
					t.Fatalf("run %d: %s with the retry %+v, want %s with %+v", i+1, got.State, y, state, want)
				}
				if state == remotecuration.StateFailed {
					return
				}
				if next := f.now.Add(c.wait); !s.NotBefore.Equal(next) {
					t.Fatalf("run %d: next at %s, want %s", i+1, s.NotBefore, next)
				}
				f.now = s.NotBefore
				f.dispatch()
			}
		})
	}
}
