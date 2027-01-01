// Package workmem charges the memory a request's or a job's own work holds, a parse or a decode, to the replica's memory guard
// (architecture.md R-ARCH-005 step 4, Q-ARCH-1080). The guard's ticket of the request, or of the job's run, rides in its context; the
// formats and the avatar processor, which may not import the edge, charge it through this leaf. The standard library only.
package workmem

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// Charger is what charges a request's work memory: the request's ticket of the memory guard (httpserver.Ticket).
type Charger interface {
	// ChargeWork charges n bytes until release is called, waiting for room while the replica's memory is taken; it
	// returns the refusal of the request when no room comes in time, or the context's error. Where there is room it
	// charges without looking at the context.
	ChargeWork(ctx context.Context, n int64) (release func(), err error)
}

// HolderCharger is a Charger that also bounds what all charges made in one holder's name hold together, whichever request makes them
// (httpserver.Ticket, Q-BAS-37540).
type HolderCharger interface {
	Charger
	// ChargeWorkFor is ChargeWork in the name of holder.
	ChargeWorkFor(ctx context.Context, holder string, n int64) (release func(), err error)
}

// NowCharger is a Charger that also answers at once (httpserver.Ticket, [ChargeNow]).
type NowCharger interface {
	Charger
	// ChargeWorkNow is ChargeWork without the wait: ok is false, and the request counts as refused, when there is no room now.
	ChargeWorkNow(n int64) (release func(), ok bool)
}

// ScopeCharger is a Charger of work that is long and made of steps, a job's run or a remote's fetch, which hands out parts of itself
// (httpserver.Ticket, [Scope]).
type ScopeCharger interface {
	Charger
	// ChargeScope returns the charger of one step. end gives back what is still charged to it, may be called more than once, and later
	// charges count nothing; the end of the charger it is a part of ends it too. A charger whose work is one step answers itself.
	ChargeScope() (part Charger, end func())
}

type key struct{}

// carried is what a context carries of a request: its Charger, and with until the context a wait for room ends with in place of the one
// a charge is made under ([WaitUntil]). took is how long the charges of the request, or of the job's step, took so far, before what that
// was when the time of ctx began.
type carried struct {
	charger Charger
	until   context.Context //nolint:containedctx // the request's own, for the wait alone
	took    *clock
	before  time.Duration
	timed   bool
}

// clock adds up how long charges take, one that still waits included.
type clock struct {
	of   *clock // the clock of the work a step is a part of, which its charges run too
	from time.Time

	mu   sync.Mutex
	open int64         // the charges that have not ended
	sum  time.Duration // of the charges that ended; one that has not counts here with its start, below zero
}

func newClock(of *clock) *clock { return &clock{of: of, from: time.Now()} }

// start counts a charge from now until stop is called.
func (c *clock) start() (stop func()) {
	c.add(1)
	return func() { c.add(-1) }
}

func (c *clock) add(open int64) {
	for ; c != nil; c = c.of {
		c.mu.Lock()
		c.open += open
		c.sum -= time.Duration(open) * time.Since(c.from)
		c.mu.Unlock()
	}
}

func (c *clock) read() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sum + time.Duration(c.open)*time.Since(c.from)
}

func of(ctx context.Context) carried {
	c, _ := ctx.Value(key{}).(carried)
	if c.until == nil {
		c.until = ctx
	}
	return c
}

// With returns ctx carrying c.
func With(ctx context.Context, c Charger) context.Context {
	return context.WithValue(ctx, key{}, carried{charger: c, took: newClock(nil)})
}

// WaitUntil returns ctx, made of request with a time of its own, with the charger of request, whose waits for room end with request and
// not with ctx: a wait is the replica's state and says nothing of what the time of ctx bounds (architecture.md R-ARCH-028). Below another
// such context the waits end with the outermost request.
func WaitUntil(ctx, request context.Context) context.Context {
	c := of(request)
	if c.took != nil && !c.timed {
		c.before, c.timed = c.took.read(), true
	}
	return context.WithValue(ctx, key{}, c)
}

// Waited is how long the charges of the request, or of the job's step ([Scope]), took since the time of ctx began ([WaitUntil], the
// outermost), one that still waits included: next to nothing unless one waited for room. Zero for a request without a charger.
func Waited(ctx context.Context) time.Duration {
	c := of(ctx)
	if c.took == nil {
		return 0
	}
	return c.took.read() - c.before
}

// From returns the Charger of ctx, nil when it carries none: the request's or the job's own below a [Gather] or a [Take].
func From(ctx context.Context) Charger {
	c := of(ctx).charger
	for {
		g, ok := c.(*gathering)
		if !ok {
			return c
		}
		c = g.to
	}
}

// Scope returns ctx for one step of a long work, a package of a mirror's pass or an archive of a reindex: end gives back what was charged
// under it and not released, so that the charges of a job do not add up over its steps. The waits for room end as they do under ctx. What
// the step returns is not charged any more; a step inside a step is a part of it. A context without a charger, or with a request's, comes
// back as it is: what a request charges ends with it.
func Scope(ctx context.Context) (_ context.Context, end func()) {
	c, _ := ctx.Value(key{}).(carried) // as it is stored, so that a wait under the step ends with the step's own context
	s, ok := c.charger.(ScopeCharger)
	if !ok {
		return ctx, func() {}
	}
	part, end := s.ChargeScope()
	if part == c.charger {
		return ctx, end
	}
	c.charger = part
	if !c.timed {
		c.took = newClock(c.took) // a step that runs beside others tells its own waits from theirs
	}
	return context.WithValue(ctx, key{}, c), end
}

// Charge charges n bytes of work memory to the request or the job of ctx (Charger.ChargeWork). Work outside both, or on a replica
// without a guard, charges nothing.
func Charge(ctx context.Context, n int64) (release func(), err error) {
	if c := of(ctx); c.charger != nil {
		defer c.took.start()()
		return c.charger.ChargeWork(c.until, n)
	}
	return func() {}, nil
}

// Hold charges n bytes that stay charged until the work of ctx ends, or its step ([Scope]): for what a step builds and leaves behind,
// such as what a format hands from the read of a fetched document to the fetch's commit (Q-ARCH-1566).
func Hold(ctx context.Context, n int64) error {
	if n <= 0 {
		return nil
	}
	_, err := Charge(ctx, n)
	return err
}

// textCost is what a text of a list costs beside its bytes: its string header and its place in a slice or a map that grows by copying.
const textCost = 64

// Texts is what a list of texts is charged with [Hold].
func Texts(list []string) int64 {
	n := textCost * int64(len(list))
	for _, s := range list {
		n += int64(len(s))
	}
	return n
}

// ChargeNow is Charge for work that must not wait, a transaction's: it takes n bytes when there is room now, and ok is false when there
// is none. A charger that is no NowCharger tries before it looks at its context, so it is asked with one that has ended already.
func ChargeNow(ctx context.Context, n int64) (release func(), ok bool) {
	c := of(ctx).charger
	if c == nil {
		return func() {}, true
	}
	return chargeNow(ctx, c, n)
}

func chargeNow(ctx context.Context, c Charger, n int64) (release func(), ok bool) {
	switch now := c.(type) {
	case *gathering:
		return now.chargeNow(ctx, n)
	case NowCharger:
		return now.ChargeWorkNow(n)
	}
	ended, cancel := context.WithCancel(ctx)
	cancel()
	release, err := c.ChargeWork(ended, n)
	return release, err == nil
}

// AtOnce returns ctx for work that must not wait and charges by itself, such as a decoder a transaction opens: each charge takes its bytes
// when there is room now ([ChargeNow]) and is answered with refused when there is none. A context without a charger comes back as it is.
func AtOnce(ctx context.Context, refused error) context.Context {
	c, _ := ctx.Value(key{}).(carried)
	if c.charger == nil {
		return ctx
	}
	c.charger = &unwaiting{to: c.charger, refused: refused}
	return context.WithValue(ctx, key{}, c)
}

type unwaiting struct {
	to      Charger
	refused error
}

func (a *unwaiting) ChargeWork(ctx context.Context, n int64) (release func(), err error) {
	release, ok := chargeNow(ctx, a.to, n)
	if !ok {
		return nil, a.refused
	}
	return release, nil
}

// ChargeFor is Charge in the name of holder, whose charges hold at most a share of the replica's work memory together: for reads one
// caller may have many of open. A charger that knows no holders charges as Charge does.
func ChargeFor(ctx context.Context, holder string, n int64) (release func(), err error) {
	c := of(ctx)
	if h, ok := c.charger.(HolderCharger); ok {
		defer c.took.start()()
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

// readStep is the step an answer without an announced length is charged in while it is read ([Meter.ReadAll]).
const readStep = 64 << 10

// ReadAll reads r to its end and charges what it holds of it before it holds it (Q-ARCH-1566): the announced length at once, within which
// r is read into a buffer of that size, and what goes beyond, or all of a reader that announces none (announced below 0), as the buffer
// grows. An announced 0 charges nothing. The guard's refusal is returned as it is. What was read stays charged until the meter is released.
func (m *Meter) ReadAll(r io.Reader, announced int64) ([]byte, error) {
	size := announced
	if size < 0 {
		size = readStep
	}
	if err := m.Add(size); err != nil {
		return nil, err
	}
	buf := make([]byte, 0, size)
	for {
		if len(buf) == cap(buf) {
			var next [1]byte // an answer of the announced length ends here, without a larger buffer
			n, err := r.Read(next[:])
			if n > 0 {
				more := cap(buf)
				if more == 0 {
					more = readStep
				}
				if grown := m.Add(int64(more)); grown != nil {
					return nil, grown
				}
				buf = append(append(make([]byte, 0, cap(buf)+more), buf...), next[0])
			}
			if done, err := ended(err); done {
				return buf, err
			}
			continue
		}
		n, err := r.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if done, err := ended(err); done {
			return buf, err
		}
	}
}

// ended says whether a read's error ends the reading, and with which error.
func ended(err error) (bool, error) {
	if errors.Is(err, io.EOF) {
		return true, nil
	}
	return err != nil, err
}
