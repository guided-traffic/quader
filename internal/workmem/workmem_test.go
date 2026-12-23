package workmem

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// ledger is a Charger that notes each charge and refuses what passes its limit.
type ledger struct {
	charges []int64
	held    int64
	limit   int64
}

var errFull = errors.New("no room")

func (l *ledger) ChargeWork(_ context.Context, n int64) (func(), error) {
	if l.held+n > l.limit {
		return nil, errFull
	}
	l.charges, l.held = append(l.charges, n), l.held+n
	return func() { l.held -= n }, nil
}

// R-ARCH-005: a reader that does not know beforehand what it will build charges it while it builds. Unit tier, numbers only.
func TestR_ARCH_005_AMeterChargesAReadersWorkInSteps(t *testing.T) {
	t.Run("many small additions are charged in steps, one above the step as a whole, and Release gives all back once", func(t *testing.T) {
		l := &ledger{limit: 1 << 20}
		m := NewMeter(With(t.Context(), l), 100)
		for range 25 {
			if err := m.Add(10); err != nil {
				t.Fatal(err)
			}
		}
		if want := []int64{100, 100, 100}; !slices.Equal(l.charges, want) {
			t.Fatalf("250 bytes in tens were charged as %v, want %v", l.charges, want)
		}
		if err := m.Add(1050); err != nil { // 50 of them are charged already
			t.Fatal(err)
		}
		if l.held != 1300 {
			t.Fatalf("%d bytes held for 1300 added", l.held)
		}
		m.Release()
		m.Release()
		if l.held != 0 {
			t.Fatalf("%d bytes held after Release", l.held)
		}
	})
	t.Run("the refusal ends the read: it is returned, by every later Add too, and what was charged before is given back", func(t *testing.T) {
		l := &ledger{limit: 250}
		m := NewMeter(With(t.Context(), l), 100)
		var added int64
		var err error
		for ; err == nil; added += 10 {
			err = m.Add(10)
		}
		if !errors.Is(err, errFull) || added != 210 {
			t.Fatalf("%v at %d bytes, want the refusal at the third step", err, added)
		}
		if err := m.Add(1); !errors.Is(err, errFull) {
			t.Fatalf("an Add after the refusal returned %v", err)
		}
		m.Release()
		if l.held != 0 {
			t.Fatalf("%d bytes held after Release", l.held)
		}
	})
	t.Run("without a guard nothing is charged, and the read still ends with its context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		m := NewMeter(ctx, 100)
		if err := m.Add(1 << 40); err != nil {
			t.Fatal(err)
		}
		cancel()
		if err := m.Add(1); !errors.Is(err, context.Canceled) {
			t.Fatalf("an Add after the end of the context returned %v", err)
		}
		m.Release()
	})
}
