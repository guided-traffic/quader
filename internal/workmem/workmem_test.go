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
		if l.held != 1300 || m.Err() != nil {
			t.Fatalf("%d bytes held for 1300 added, %v", l.held, m.Err())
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
		if err := m.Add(1); !errors.Is(err, errFull) || !errors.Is(m.Err(), errFull) {
			t.Fatalf("an Add after the refusal returned %v, Err %v", err, m.Err())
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

// named is a ledger that knows holders.
type named struct {
	ledger
	holders []string
}

func (n *named) ChargeWorkFor(ctx context.Context, holder string, b int64) (func(), error) {
	n.holders = append(n.holders, holder)
	return n.ChargeWork(ctx, b)
}

// R-ARCH-005: a charge in a holder's name reaches a charger that knows holders with the name, one that knows none as any other charge, and
// charges nothing outside a request. Unit tier, numbers only.
func TestR_ARCH_005_AChargeMayNameItsHolder(t *testing.T) {
	plain, knows := &ledger{limit: 10}, &named{ledger: ledger{limit: 10}}
	for _, ctx := range []context.Context{With(t.Context(), plain), With(t.Context(), knows), t.Context()} {
		release, err := ChargeFor(ctx, "a", 7)
		if err != nil {
			t.Fatal(err)
		}
		if From(ctx) != nil {
			if _, err := ChargeFor(ctx, "a", 7); !errors.Is(err, errFull) {
				t.Errorf("a charge without room: %v, want the charger's refusal", err)
			}
		}
		release()
	}
	if want := []int64{7}; !slices.Equal(plain.charges, want) || !slices.Equal(knows.charges, want) || plain.held+knows.held != 0 {
		t.Errorf("charged %v and %v, want %v and nothing held", plain.charges, knows.charges, want)
	}
	if want := []string{"a", "a"}; !slices.Equal(knows.holders, want) {
		t.Errorf("the names %v, want %v", knows.holders, want)
	}
}
