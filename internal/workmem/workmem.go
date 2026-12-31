// Package workmem charges the memory a request's own work holds, a parse or a decode, to the replica's memory guard
// (architecture.md R-ARCH-005 step 4, Q-ARCH-1080). The guard's ticket of the request rides in its context; the formats and
// the avatar processor, which may not import the edge, charge it through this leaf. The standard library only.
package workmem

import (
	"context"
	"sync/atomic"
	"time"
)

// Charger is what charges a request's work memory: the request's ticket of the memory guard (httpserver.Ticket).
type Charger interface {
	// ChargeWork charges n bytes until release is called, waiting for room while the replica's memory is taken; it
	// returns the refusal of the request when no room comes in time, or the context's error. Where there is room it
	// charges without looking at the context, which ChargeNow relies on.
	ChargeWork(ctx context.Context, n int64) (release func(), err error)
}

// HolderCharger is a Charger that also bounds what all charges made in one holder's name hold together, whichever request makes them
// (httpserver.Ticket, Q-BAS-37540).
type HolderCharger interface {
	Charger
	// ChargeWorkFor is ChargeWork in the name of holder.
	ChargeWorkFor(ctx context.Context, holder string, n int64) (release func(), err error)
}

type key struct{}

// carried is what a context carries of a request: its Charger, and with until the context a wait for room ends with in place of the one
// a charge is made under ([WaitUntil]). took is the nanoseconds all charges of the request took so far, before what they were when the
// time of ctx began.
type carried struct {
	charger Charger
	until   context.Context //nolint:containedctx // the request's own, for the wait alone
	took    *atomic.Int64
	before  int64
	timed   bool
}

// since adds the time from start to what the request's charges took.
func (c carried) since(start time.Time) { c.took.Add(int64(time.Since(start))) }

func of(ctx context.Context) carried {
	c, _ := ctx.Value(key{}).(carried)
	if c.until == nil {
		c.until = ctx
	}
	return c
}

// With returns ctx carrying c.
func With(ctx context.Context, c Charger) context.Context {
	return context.WithValue(ctx, key{}, carried{charger: c, took: new(atomic.Int64)})
}

// WaitUntil returns ctx, made of request with a time of its own, with the charger of request, whose waits for room end with request and
// not with ctx: a wait is the replica's state and says nothing of what the time of ctx bounds (architecture.md R-ARCH-028). Below another
// such context the waits end with the outermost request.
func WaitUntil(ctx, request context.Context) context.Context {
	c := of(request)
	if c.took != nil && !c.timed {
		c.before, c.timed = c.took.Load(), true
	}
	return context.WithValue(ctx, key{}, c)
}

// Waited is how long the charges of the request took since the time of ctx began ([WaitUntil], the outermost): next to nothing unless one
// waited for room. Zero for a request without a charger.
func Waited(ctx context.Context) time.Duration {
	c := of(ctx)
	if c.took == nil {
		return 0
	}
	return time.Duration(c.took.Load() - c.before)
}

// From returns the Charger of ctx, nil when it carries none.
func From(ctx context.Context) Charger { return of(ctx).charger }

// Charge charges n bytes of work memory to the request of ctx (Charger.ChargeWork). Work outside a request, or on a
// replica without a guard, charges nothing.
func Charge(ctx context.Context, n int64) (release func(), err error) {
	if c := of(ctx); c.charger != nil {
		defer c.since(time.Now())
		return c.charger.ChargeWork(c.until, n)
	}
	return func() {}, nil
}

// ChargeNow is Charge for work that must not wait, a transaction's: it takes n bytes when there is room now, and ok is false when there
// is none. A charger tries before it looks at its context, so the charge is asked with one that has ended already.
func ChargeNow(ctx context.Context, n int64) (release func(), ok bool) {
	c := From(ctx)
	if c == nil {
		return func() {}, true
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	release, err := c.ChargeWork(ended, n)
	return release, err == nil
}

// ChargeFor is Charge in the name of holder, whose charges hold at most a share of the replica's work memory together: for reads one
// caller may have many of open. A charger that knows no holders charges as Charge does.
func ChargeFor(ctx context.Context, holder string, n int64) (release func(), err error) {
	c := of(ctx)
	if h, ok := c.charger.(HolderCharger); ok {
		defer c.since(time.Now())
		return h.ChargeWorkFor(c.until, holder, n)
	}
	return Charge(ctx, n)
}

// Meter charges what a reader builds while it reads, for a reader that does not know beforehand how much that will be: the reader adds
// what it is about to build, and the meter charges it in steps, so the guard is asked once per step and not once per entry. A meter is
// for one goroutine.
type Meter struct {
	ctx      context.Context
	step     int64
	room     int64 // charged and not yet added
	releases []func()
	err      error
}

// NewMeter returns a meter that charges the work memory of ctx (Charge) in steps of step bytes.
func NewMeter(ctx context.Context, step int64) *Meter { return &Meter{ctx: ctx, step: step} }

// Add says that the reader is about to build n more bytes. It returns the guard's refusal, or the error of the context its waits end with
// ([WaitUntil]), which it also looks at once per step where nothing is charged. The reader stops there: every later Add returns the same
// error.
func (m *Meter) Add(n int64) error {
	if m.err != nil || n <= 0 {
		return m.err
	}
	if n <= m.room {
		m.room -= n
		return nil
	}
	charge := max(m.step, n-m.room)
	if m.err = of(m.ctx).until.Err(); m.err != nil {
		return m.err
	}
	release, err := Charge(m.ctx, charge)
	if err != nil {
		m.err = err
		return err
	}
	m.releases = append(m.releases, release)
	m.room += charge - n
	return nil
}

// Err is what ended the meter, the guard's refusal or the context's error; nil while there is none.
func (m *Meter) Err() error { return m.err }

// Release gives back all the meter charged, once what the reader built is garbage. A second call gives nothing back.
func (m *Meter) Release() {
	for _, release := range m.releases {
		release()
	}
	m.releases, m.room = nil, 0
}
