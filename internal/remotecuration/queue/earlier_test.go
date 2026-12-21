package queue

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// R-CUR-035, Q-CUR-313: a row's failure carries the attempts before it, newest first and at most ten, across a person's Retry; a row
// that ends done keeps none; a client's failed fetch carries its download's failure before it. Unit tier, milliseconds: the memory
// store and a fixed clock, failures of a few dozen bytes.

func TestR_CUR_035_TheEarlierAttemptsAreKeptAndBounded(t *testing.T) {
	fx := newFixture(t, Settings{PerRepository: 1, MaxWaiting: 100, MaxAttempts: 20})
	r := fx.add("a", remotecuration.OriginPerson)
	fail := func(class remotecuration.FailureClass, status int) settlement {
		t.Helper()
		cur := fx.store.byID(r.ID)
		if cur.State != remotecuration.StateRunning {
			t.Fatalf("the row is %s, not running", cur.State)
		}
		return fx.finish(cur, Result{Failed: true, Failure: &remotecuration.Failure{
			Class: class, Step: remotecuration.StepStatus, Code: "a_code", Status: status, Attempt: cur.Attempts, At: fx.now,
		}})
	}
	// again makes the waiting row due and starts it.
	again := func() {
		t.Helper()
		fx.now = fx.now.Add(2 * time.Hour)
		fx.dispatch()
	}

	t.Run("twelve failures keep ten, newest first", func(t *testing.T) {
		for i := 1; i <= 12; i++ {
			if s := fail(remotecuration.ClassUpstreamError, 503); s.State != remotecuration.StateWaiting {
				t.Fatalf("attempt %d: %s", i, s.State)
			}
			again()
		}
		f := fx.store.byID(r.ID).Failure
		if f == nil || f.Attempt != 12 || len(f.Earlier) != remotecuration.FailureMaxEarlier {
			t.Fatalf("the row's failure %+v", f)
		}
		for i, e := range f.Earlier {
			if e.Attempt != 11-i || e.Class != remotecuration.ClassUpstreamError || e.Status != 503 || e.Code != "a_code" ||
				e.Side != remotecuration.SideUpstream || e.Step != remotecuration.StepStatus || e.At.IsZero() {
				t.Errorf("earlier[%d] %+v, want attempt %d", i, e, 11-i)
			}
		}
	})

	t.Run("a held attempt is no earlier attempt", func(t *testing.T) {
		s := fx.finish(fx.store.byID(r.ID), Result{Failed: true, Failure: &remotecuration.Failure{
			Class: remotecuration.ClassUpstreamRateLimited, Code: errs.CodeUpstreamRateLimited, RetryAfter: 60, Attempt: 13, At: fx.now,
		}})
		if !s.Limited || s.Failure.Earlier[0].Attempt != 12 {
			t.Fatalf("limited %v, earlier %+v", s.Limited, s.Failure.Earlier)
		}
		again()
		f := fail(remotecuration.ClassUpstreamError, 502).Failure
		if f.Earlier[0].Attempt != 12 || f.Earlier[0].Status != 503 || len(f.Earlier) != remotecuration.FailureMaxEarlier {
			t.Errorf("after the hold, earlier %+v", f.Earlier)
		}
		again()
	})

	t.Run("a person's Retry keeps them", func(t *testing.T) {
		if s := fail(remotecuration.ClassUpstreamAuth, 401); s.State != remotecuration.StateFailed {
			t.Fatalf("an auth failure: %s", s.State)
		}
		if _, err := fx.svc.Retry(context.Background(), nil, 1, r.ID, "", nil); err != nil {
			t.Fatal(err)
		}
		if f := fx.store.byID(r.ID).Failure; f == nil || f.Status != 401 || len(f.Earlier) != remotecuration.FailureMaxEarlier {
			t.Fatalf("after the Retry, the row's failure %+v", f)
		}
		f := fail(remotecuration.ClassUpstreamError, 503).Failure
		if f.Attempt != 1 || f.Earlier[0].Status != 401 || f.Earlier[0].Class != remotecuration.ClassUpstreamAuth || f.Earlier[1].Status != 502 {
			t.Errorf("the first attempt after the Retry: attempt %d, earlier %+v", f.Attempt, f.Earlier)
		}
		again()
	})

	t.Run("a cancelled run keeps the row's failure and its earlier attempts", func(t *testing.T) {
		before := fx.store.byID(r.ID).Failure
		if s := fx.finish(fx.store.byID(r.ID), Result{Cancelled: true}); s.State != remotecuration.StateCancelled {
			t.Fatalf("%s", s.State)
		}
		f := fx.store.byID(r.ID).Failure
		if f == nil || f.Status != before.Status || f.Attempt != before.Attempt || len(f.Earlier) != len(before.Earlier) || len(f.Earlier) == 0 {
			t.Fatalf("after the cancel, the row's failure %+v, before %+v", f, before)
		}
		if _, err := fx.svc.Retry(context.Background(), nil, 1, r.ID, "", nil); err != nil {
			t.Fatal(err)
		}
		again()
	})

	t.Run("done drops the failure", func(t *testing.T) {
		if s := fx.finish(fx.store.byID(r.ID), Result{Files: 1, Stored: 1, Bytes: 100}); s.State != remotecuration.StateDone {
			t.Fatalf("%s", s.State)
		}
		if f := fx.store.byID(r.ID).Failure; f != nil {
			t.Errorf("a done row keeps %+v", f)
		}
	})

	t.Run("a client's failed fetch carries its download's failure before it", func(t *testing.T) {
		for i, status := range []int{502, 503} {
			fx.svc.ClientFailure(context.Background(), 1, "left-pad", "1.0.0", "left-pad/-/left-pad-1.0.0.tgz", remotecuration.Failure{
				Class: remotecuration.ClassUpstreamError, Side: remotecuration.SideUpstream, Step: remotecuration.StepStatus, Code: "upstream_error", Status: status,
			})
			if len(fx.store.written) != i+1 {
				t.Fatalf("written %d, want %d", len(fx.store.written), i+1)
			}
			fx.now = fx.now.Add(2 * time.Minute)
		}
		first, second := fx.store.written[0].Failure, fx.store.written[1].Failure
		if len(first.Earlier) != 0 || len(second.Earlier) != 1 || second.Earlier[0].Status != 502 || !second.Earlier[0].At.Equal(first.At) {
			t.Errorf("first %+v, second %+v", first.Earlier, second.Earlier)
		}
	})
}
