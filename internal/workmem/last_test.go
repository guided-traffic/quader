package workmem

import (
	"context"
	"errors"
	"testing"
)

// R-ARCH-005 step 4 (Q-ARCH-192350): what a work is handed stays charged until it is handed the next, says its reading is over, or fails to
// read it; what a part of a request's work gathers ends with that part. Unit tier, numbers only.
func TestR_ARCH_005_WhatAWorkIsHandedLastStaysCharged(t *testing.T) {
	hand := func(ctx context.Context, n int64) error {
		return Take(ctx, func(ctx context.Context) error { return Hold(ctx, n) })
	}
	t.Run("one at a time, also a charge its reader gave back itself, and none after Release", func(t *testing.T) {
		l := &ledger{limit: 100}
		ctx := WithLast(With(t.Context(), l))
		for range 3 {
			if err := hand(ctx, 60); err != nil || l.held != 60 {
				t.Fatalf("%v, %d held, want 60", err, l.held)
			}
		}
		if err := Take(ctx, func(ctx context.Context) error {
			release, err := Charge(ctx, 30)
			if err == nil {
				release()
				release()
			}
			return errors.Join(err, Hold(ctx, 5))
		}); err != nil || l.held != 5 {
			t.Fatalf("%v, %d held, want 5", err, l.held)
		}
		Last(ctx).Release()
		Last(ctx).Release()
		if l.held != 0 {
			t.Errorf("%d held after the reading", l.held)
		}
	})
	t.Run("a read that fails or panics leaves nothing", func(t *testing.T) {
		l := &ledger{limit: 100}
		ctx := WithLast(With(t.Context(), l))
		err := Take(ctx, func(ctx context.Context) error { return errors.Join(Hold(ctx, 60), Hold(ctx, 60)) })
		if !errors.Is(err, errFull) || l.held != 0 {
			t.Errorf("%v, %d held", err, l.held)
		}
		func() {
			defer func() { _ = recover() }()
			_ = Take(ctx, func(ctx context.Context) error { _ = Hold(ctx, 60); panic("a reader") })
		}()
		if l.held != 0 {
			t.Errorf("%d held after a panic", l.held)
		}
	})
	t.Run("a step of a work hands out to the work, and what is kept beside it is charged to the step", func(t *testing.T) {
		job := &parts{ledger: ledger{limit: 100}}
		step, end := Scope(WithLast(With(t.Context(), job)))
		defer end()
		err := errors.Join(hand(step, 10), hand(LastOf(step, t.Context()), 20), hand(step, 30))
		if part, ok := From(step).(*parts); err != nil || !ok || job.held != 30 || part.held != 20 {
			t.Errorf("%v, the job holds %d of the 30 it was handed last, its step %+v of the 20 it keeps", err, job.held, part)
		}
	})
	t.Run("a part of a request's work ends its own charges alone", func(t *testing.T) {
		l := &ledger{limit: 100}
		request := With(t.Context(), l)
		part, end := Gather(request)
		if err := errors.Join(Hold(request, 1), Hold(part, 10), hand(WithLast(part), 20)); err != nil || l.held != 31 {
			t.Fatalf("%v, %d held, want 31", err, l.held)
		}
		if From(part) != Charger(l) {
			t.Error("the part hides the request's own charger")
		}
		end()
		if err := Hold(part, 10); err != nil || l.held != 1 {
			t.Errorf("%v, %d held after the part, want the request's 1", err, l.held)
		}
	})
	t.Run("a charge of a part that may not wait is the request's own, refused and counted by its charger", func(t *testing.T) {
		l := &atOnce{ledger: ledger{limit: 100}}
		part, end := Gather(With(t.Context(), l))
		if release, ok := ChargeNow(part, 101); ok || release != nil || l.refused != 1 || l.held != 0 {
			t.Errorf("taken %v, %d refusals counted, %d held; want one refusal and nothing held", ok, l.refused, l.held)
		}
		if _, ok := ChargeNow(part, 60); !ok || l.held != 60 {
			t.Errorf("taken %v, %d held, want 60", ok, l.held)
		}
		end()
		if release, ok := ChargeNow(part, 101); !ok || release == nil || l.held != 0 || l.refused != 1 {
			t.Errorf("after the part: taken %v, %d held, %d refusals; want a charge that counts nothing", ok, l.held, l.refused)
		}
	})
	t.Run("a work without a charger is read as it is", func(t *testing.T) {
		if ctx := WithLast(t.Context()); ctx != t.Context() || Last(ctx) != nil || hand(ctx, 10) != nil {
			t.Error("a work without a charger charges")
		}
		Last(t.Context()).Release()
	})
}

// atOnce is a ledger that also answers a charge at once and counts what it refuses then.
type atOnce struct {
	ledger
	refused int
}

func (a *atOnce) ChargeWorkNow(n int64) (release func(), ok bool) {
	release, err := a.ChargeWork(context.Background(), n)
	if err != nil {
		a.refused++
		return nil, false
	}
	return release, true
}
