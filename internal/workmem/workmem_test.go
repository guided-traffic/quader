package workmem

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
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

// parts is a ledger that hands out parts of itself.
type parts struct {
	ledger
	ended int
}

func (p *parts) ChargeScope() (Charger, func()) {
	part := &parts{ledger: ledger{limit: p.limit}}
	return part, func() { p.ended++ }
}

// R-ARCH-005 (Q-ARCH-179560): a step of a long work charges the part its charger hands out, a step inside it a part of that part, and
// its waits for room end as they did; a request, whose charger hands out no part, and work without a charger go on as they are. Unit
// tier, numbers only.
func TestR_ARCH_005_AStepChargesAPartOfItsWork(t *testing.T) {
	job := &parts{ledger: ledger{limit: 10}}
	request, cancel := context.WithCancel(With(t.Context(), job))
	timed, stop := context.WithCancel(request)
	step, end := Scope(WaitUntil(timed, request))
	if _, err := Charge(step, 7); err != nil {
		t.Fatal(err)
	}
	part, ok := From(step).(*parts)
	if !ok || part == job || part.held != 7 || job.held != 0 {
		t.Fatalf("the step charged %+v and the job %+v, want the part alone", part, job)
	}
	inner, endInner := Scope(step)
	if p := From(inner); p == Charger(part) || p == Charger(job) {
		t.Errorf("a step inside a step charges %v, want a part of its own", p)
	}
	endInner()
	end()
	if part.ended != 1 || job.ended != 1 {
		t.Errorf("%d inner and %d outer steps ended, want one of each", part.ended, job.ended)
	}
	stop()
	if of(step).until.Err() != nil {
		t.Error("the step's own time ends its waits for room")
	}
	cancel()
	if of(step).until.Err() == nil {
		t.Error("the end of the request does not end the step's waits for room")
	}
	for name, ctx := range map[string]context.Context{"a request": With(t.Context(), &ledger{limit: 10}), "no charger": t.Context()} {
		if got, end := Scope(ctx); got != ctx {
			t.Errorf("%s: a context of its own", name)
		} else {
			end()
		}
	}
	ctx, leave := context.WithCancel(With(t.Context(), job))
	step, end = Scope(ctx)
	defer end()
	leave()
	if of(step).until.Err() == nil {
		t.Error("the step of a work without a time of its own waits on after the work has ended")
	}
}

// slow is a charger that hands out parts and answers each charge after a second.
type slow struct{ step bool }

func (slow) ChargeWork(context.Context, int64) (func(), error) {
	time.Sleep(time.Second)
	return func() {}, nil
}

func (slow) ChargeScope() (Charger, func()) { return slow{step: true}, func() {} }

// R-ARCH-028: how long the charges of a work took counts a charge that still waits; a step tells its own from those of the steps beside
// it, and the work it is a part of counts them all. Unit tier, a clock of the test's own.
func TestR_ARCH_028_AStepTellsItsOwnWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		job := With(t.Context(), slow{})
		one, _ := Scope(job)
		other, _ := Scope(job)
		go func() { _, _ = Charge(one, 1) }()
		time.Sleep(500 * time.Millisecond)
		if got := []time.Duration{Waited(one), Waited(other), Waited(job)}; !slices.Equal(got, []time.Duration{500 * time.Millisecond, 0, 500 * time.Millisecond}) {
			t.Errorf("while the charge waits the step, the one beside it and the job waited %v", got)
		}
		time.Sleep(time.Minute)
		if got := []time.Duration{Waited(one), Waited(other), Waited(job)}; !slices.Equal(got, []time.Duration{time.Second, 0, time.Second}) {
			t.Errorf("after the charge the step, the one beside it and the job waited %v", got)
		}
	})
}

// R-ARCH-005: an answer read whole is charged by the length its sender states, nothing for a stated 0, and what comes beyond it, or all of
// one that states none, before it is held. Unit tier, bytes.
func TestR_ARCH_005_AnAnswerIsChargedByItsStatedLength(t *testing.T) {
	for _, tc := range []struct {
		announced int64
		body      string
		want      []int64
	}{
		{announced: 5, body: "12345", want: []int64{5}},
		{announced: 0},
		{announced: 0, body: "1", want: []int64{readStep}},
		{announced: 5, body: "123456", want: []int64{5, 5}},
		{announced: -1, body: "1", want: []int64{readStep}},
	} {
		l := &ledger{limit: 1 << 20}
		b, err := NewMeter(With(t.Context(), l), 1).ReadAll(strings.NewReader(tc.body), tc.announced)
		if err != nil || string(b) != tc.body || !slices.Equal(l.charges, tc.want) {
			t.Errorf("%d announced, %q arrives: read %q, %v, charged %v; want %v", tc.announced, tc.body, b, err, l.charges, tc.want)
		}
	}
}

// R-ARCH-005 step 4 (architecture.md Q-ARCH-219300): under AtOnce a charge takes room there is now and is refused with the caller's own
// error where there is none, without a wait; the work it is part of holds it. Microseconds.
func TestR_ARCH_005_AWorkThatMustNotWaitIsRefusedAtOnce(t *testing.T) {
	refused := errors.New("no room now")
	l := &atOnce{ledger: ledger{limit: 100}}
	ctx := AtOnce(With(t.Context(), l), refused)
	release, err := Charge(ctx, 60)
	if err != nil || l.held != 60 {
		t.Fatalf("%d held, %v", l.held, err)
	}
	m := NewMeter(ctx, 1)
	if err := m.Add(41); !errors.Is(err, refused) || l.refused != 1 || l.held != 60 {
		t.Errorf("a charge past the room: %v, %d refusals, %d held", err, l.refused, l.held)
	}
	if release(); l.held != 0 {
		t.Errorf("%d held after the release", l.held)
	}
	if ctx := AtOnce(t.Context(), refused); ctx != t.Context() || Hold(ctx, 1000) != nil {
		t.Error("a work without a charger is refused")
	}
}
