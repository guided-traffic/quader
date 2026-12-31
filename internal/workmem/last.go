package workmem

import (
	"context"
	"errors"
	"sync"
)

// What a step of a job hands out, the answer of a request, a document or an artifact read back whole, is held by the job after the step
// ended: while it parses it, until it asks its upstream for the next. A [LastRead] charges it for as long (architecture.md Q-ARCH-192350):
//
//	WithLast(run) ──▶ upstream asked: Release ──▶ wait, fetch ──▶ Take: charged, handed out ──▶ parsed ──▶ upstream asked: Release ──▶ ...
//	                                                                                              └──▶ the reading is over: Release
//
// It gives back when the work asks and not when the next arrives, so a work holds nothing it was handed while it waits for room, for a
// place in a window or for another's fetch.

type lastKey struct{}

// LastRead charges what a work was handed last. Its methods are safe for concurrent use and on nil.
type LastRead struct {
	to Charger // of the work, above the scopes of its steps

	mu   sync.Mutex
	held []func()
}

// WithLast returns ctx with a [LastRead] of its own, which charges to the charger ctx has now: for a work that reads one thing after the
// other. Works that run side by side have one each. A context without a charger comes back as it is.
func WithLast(ctx context.Context) context.Context {
	c := of(ctx).charger
	if c == nil {
		return ctx
	}
	return context.WithValue(ctx, lastKey{}, &LastRead{to: c})
}

// Last returns the [LastRead] of ctx, nil for none.
func Last(ctx context.Context) *LastRead {
	l, _ := ctx.Value(lastKey{}).(*LastRead)
	return l
}

// LastOf returns ctx with the [LastRead] of the work of, or without one where of has none: for a step whose answer outlives the scope it is
// read under, and for what is kept beside the next one.
func LastOf(ctx, of context.Context) context.Context {
	return context.WithValue(ctx, lastKey{}, Last(of))
}

// Release gives back what the work was handed last. The work calls it where its reading is over and it goes on, before it writes what it
// built; an upstream calls it when it is asked for the next.
func (l *LastRead) Release() {
	if l == nil {
		return
	}
	l.mu.Lock()
	held := l.held
	l.held = nil
	l.mu.Unlock()
	for _, release := range held {
		release()
	}
}

// Take gives back what the work of ctx was handed last and runs read, which reads the next: what read charges under its context stays
// charged when it returns, until the work is handed another or [LastRead.Release]. An error gives it back. A context without a [LastRead]
// charges to its charger, until the work ends.
func Take(ctx context.Context, read func(ctx context.Context) error) error {
	l := Last(ctx)
	if l == nil {
		return read(ctx)
	}
	l.Release()
	c, _ := ctx.Value(key{}).(carried)
	ctx, end := c.gather(ctx, l.to)
	done := false
	defer func() {
		if !done { // a panic of a reader too
			end()
		}
	}()
	if err := read(ctx); err != nil {
		return err
	}
	done = true
	l.mu.Lock()
	defer l.mu.Unlock()
	l.held = append(l.held, end)
	return nil
}

// Gather returns ctx under which charges are made as under ctx and end with end, or with the work: [Scope] also for a request, whose
// ticket is one step, where a part of its work reads and lets go. Charges after end count nothing.
func Gather(ctx context.Context) (_ context.Context, end func()) {
	c, _ := ctx.Value(key{}).(carried)
	if c.charger == nil {
		return ctx, func() {}
	}
	return c.gather(ctx, c.charger)
}

func (c carried) gather(ctx context.Context, to Charger) (context.Context, func()) {
	g := &gathering{to: to}
	c.charger = g
	return context.WithValue(ctx, key{}, c), g.end
}

// gathering charges to another charger and remembers what was not given back.
type gathering struct {
	to Charger

	mu    sync.Mutex
	open  map[int]func()
	n     int
	ended bool
}

var (
	_ HolderCharger = (*gathering)(nil)
	_ ScopeCharger  = (*gathering)(nil)
)

// ChargeWork implements [Charger].
func (g *gathering) ChargeWork(ctx context.Context, n int64) (func(), error) {
	return g.charge(func() (func(), error) { return g.to.ChargeWork(ctx, n) })
}

// ChargeWorkFor implements [HolderCharger].
func (g *gathering) ChargeWorkFor(ctx context.Context, holder string, n int64) (func(), error) {
	h, ok := g.to.(HolderCharger)
	if !ok {
		return g.ChargeWork(ctx, n)
	}
	return g.charge(func() (func(), error) { return h.ChargeWorkFor(ctx, holder, n) })
}

// errNoRoomNow is the refusal of a charge that may not wait, on its way through charge.
var errNoRoomNow = errors.New("no room for the charge now")

// chargeNow is [ChargeNow] of the charger behind it, which counts what it refuses.
func (g *gathering) chargeNow(ctx context.Context, n int64) (release func(), ok bool) {
	release, err := g.charge(func() (func(), error) {
		if release, ok := chargeNow(ctx, g.to, n); ok {
			return release, nil
		}
		return nil, errNoRoomNow
	})
	return release, err == nil
}

func (g *gathering) charge(charge func() (func(), error)) (func(), error) {
	g.mu.Lock()
	ended := g.ended
	g.mu.Unlock()
	if ended {
		return func() {}, nil
	}
	release, err := charge() // may wait: not under the lock
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ended {
		release()
		return func() {}, nil
	}
	if g.open == nil {
		g.open = map[int]func(){}
	}
	g.n++
	id := g.n
	g.open[id] = release
	return func() { g.release(id) }, nil
}

func (g *gathering) release(id int) {
	g.mu.Lock()
	release := g.open[id]
	delete(g.open, id)
	g.mu.Unlock()
	if release != nil {
		release()
	}
}

func (g *gathering) end() {
	g.mu.Lock()
	open := g.open
	g.open, g.ended = nil, true
	g.mu.Unlock()
	for _, release := range open {
		release()
	}
}

// ChargeScope implements [ScopeCharger]: a part of the charger behind it, itself where that is one step.
func (g *gathering) ChargeScope() (Charger, func()) {
	if s, ok := g.to.(ScopeCharger); ok {
		if part, end := s.ChargeScope(); part != g.to {
			return part, end
		}
	}
	return g, func() {}
}
