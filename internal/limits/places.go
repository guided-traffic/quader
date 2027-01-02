package limits

import (
	"context"
	"slices"
	"sync"
	"time"
)

// handOnFor is how long a lease is handed on after it was first taken (R-LIM-024, Q-LIM-316): then the flush drops it, and the place is
// the budget key's next question's, on whichever replica.
const handOnFor = 5 * time.Second

// places hand the lease of a transfer that ended to the next transfer of the same budget key on the replica (R-LIM-024, Q-LIM-316):
// to the one that waits longest, else to the next that begins. Who gets a lease takes it over by a take under its name, which Valkey or
// the replica's share counts and decides as every other; a take that is refused drops it. What nobody takes the next flush drops.
//
// A lease has one owner at any time: a charge, the channel of a waiting transfer, these lists, or the drops of a flush. The lock is
// taken under a charge's, never the reverse, and nothing blocks under it.
type places struct {
	mu sync.Mutex
	// ended are the leases to hand on, by budget key; a key without one has no entry.
	ended map[string][]lease
	// aged are the leases first taken handOnFor ago: they wait for the flush alone.
	aged []lease
	// waiting are the transfers that wait for a place, by budget key, in the order of their turns; a key without one has no entry.
	waiting map[string][]*waiter
	turns   uint64
}

// waiter is a transfer that waits for a place.
type waiter struct {
	key string
	// turn is its place in the order in which the transfers began to wait, 0 before it does. It keeps it while it asks.
	turn uint64
	// handed holds the one lease it was given and has not asked with.
	handed chan lease
}

func newPlaces() places {
	return places{ended: map[string][]lease{}, waiting: map[string][]*waiter{}}
}

func newWaiter(key string) *waiter { return &waiter{key: key, handed: make(chan lease, 1)} }

// give hands a lease on.
func (p *places) give(l lease, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if aged(l, now) {
		p.aged = append(p.aged, l)
		return
	}
	if ws := p.waiting[l.key]; len(ws) > 0 {
		first := ws[0]
		p.unlist(first)
		first.handed <- l // empty: a transfer with a lease is not listed
		return
	}
	p.ended[l.key] = append(p.ended[l.key], l)
}

func aged(l lease, now time.Time) bool { return now.Sub(l.taken) >= handOnFor }

// take is a lease of the key to take over, if there is one.
func (p *places) take(key string, now time.Time) (lease, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.next(key, now)
}

// next is take under the lock.
func (p *places) next(key string, now time.Time) (lease, bool) {
	ls := p.ended[key]
	defer func() {
		if p.ended[key] = ls; len(ls) == 0 {
			delete(p.ended, key)
		}
	}()
	for len(ls) > 0 {
		l := ls[len(ls)-1]
		ls = ls[:len(ls)-1]
		if !aged(l, now) {
			return l, true
		}
		p.aged = append(p.aged, l)
	}
	return lease{}, false
}

// wait lists a transfer that found no place, in its turn, or hands it a lease that ended meanwhile. It changes nothing for a transfer
// that is listed or was handed a lease.
func (p *places) wait(w *waiter, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(w.handed) > 0 || slices.Contains(p.waiting[w.key], w) {
		return
	}
	if w.turn == 0 {
		p.turns++
		w.turn = p.turns
	}
	if l, ok := p.next(w.key, now); ok {
		w.handed <- l
		return
	}
	ws := p.waiting[w.key]
	i := len(ws)
	for i > 0 && ws[i-1].turn > w.turn {
		i--
	}
	p.waiting[w.key] = slices.Insert(ws, i, w)
}

// leave ends a wait and passes on the lease the transfer was handed and did not ask with.
func (p *places) leave(w *waiter, now time.Time) {
	p.mu.Lock()
	p.unlist(w)
	p.mu.Unlock()
	select {
	case l := <-w.handed:
		p.give(l, now)
	default:
	}
}

// unlist takes a transfer out of the waiting ones, if it is listed.
func (p *places) unlist(w *waiter) {
	ws := slices.DeleteFunc(p.waiting[w.key], func(o *waiter) bool { return o == w })
	if p.waiting[w.key] = ws; len(ws) == 0 {
		delete(p.waiting, w.key)
	}
}

// drain takes every lease that nobody took over, for the drops of a flush.
func (p *places) drain() []lease {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.aged
	for _, ls := range p.ended {
		out = append(out, ls...)
	}
	p.ended, p.aged = map[string][]lease{}, nil
	return out
}

// next waits for the transfer's next question: with a lease it was handed, or after a second without one. ok is false at the deadline,
// where only a lease handed before is still asked with.
func (w *waiter) next(ctx context.Context, e *Engine, deadline time.Time) (l *lease, ok bool, err error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	select {
	case got := <-w.handed:
		return &got, true, nil
	default:
	}
	if !e.now().Before(deadline) {
		return nil, false, nil
	}
	t := time.NewTimer(time.Second)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return nil, false, ctx.Err()
	case got := <-w.handed:
		if err := ctx.Err(); err != nil {
			w.handed <- got // leave passes it on
			return nil, false, err
		}
		return &got, true, nil
	case <-t.C:
		return nil, true, nil
	}
}

// handOn gives the lease of a transfer on once its request has ended and no fetch holds its charge, at no round trip. A transfer that
// was answered by a signed link or handed to a Bastion keeps it until the flush that charges its size (R-LIM-040).
func (c *Charge) handOn() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.e == nil || c.lease == nil || !c.finished.Load() || c.holds.Load() > 0 || c.linked.Load() {
		return
	}
	l := *c.lease
	c.lease = nil
	c.id = c.e.nextID() // the name goes with the lease: a take of this charge after its end is another lease
	c.e.places.give(l, c.e.now())
}
