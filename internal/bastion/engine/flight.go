package engine

import (
	"sync"
	"sync/atomic"
)

// call is one in-flight operation that concurrent callers of the same key share.
type call struct {
	done chan struct{}
	once sync.Once
	// started is closed when the leader's response became a fill that the waiters follow from its spool instead of
	// waiting for its end (R-BAS-054, Q-BAS-172); run is the fill, set before started is closed.
	started   chan struct{}
	startOnce sync.Once
	run       *fillRun
	// refused is set before done is closed when the leader was refused the download it fetched ([engine.admitRead]): nothing came of the
	// fetch, and the waiters share one more (Q-BAS-182330).
	refused atomic.Bool
}

// startFill hands the waiters of the call the fill they follow; a second call changes nothing.
func (c *call) startFill(r *fillRun) {
	c.startOnce.Do(func() {
		c.run = r
		close(c.started)
	})
}

// group is a single-flight per key (R-BAS-025): the first caller of a key is the leader and runs the
// operation, the others wait for it. It is local to the replica; the cross-replica form is the fetch lock of
// shared.FlightLock.
type group struct {
	mu    sync.Mutex
	calls map[string]*call
}

func newGroup() *group { return &group{calls: map[string]*call{}} }

// join returns the call of a key and whether the caller is its leader.
func (g *group) join(key string) (*call, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if c, ok := g.calls[key]; ok {
		return c, false
	}
	c := &call{done: make(chan struct{}), started: make(chan struct{})}
	g.calls[key] = c
	return c, true
}

// running returns the call of a key that has a leader, or nil.
func (g *group) running(key string) *call {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls[key]
}

// finish ends the leader's call and wakes the waiters. A call ends once: a second finish changes nothing, and
// never removes a later call of the same key.
func (g *group) finish(key string, c *call) {
	c.once.Do(func() {
		g.mu.Lock()
		if g.calls[key] == c {
			delete(g.calls, key)
		}
		g.mu.Unlock()
		close(c.done)
	})
}

// handle is what a request that leads a fetch holds: the end of the flight, which wakes the waiters and frees the
// fetch lock of the other replicas. The request ends it before it writes a body to its client (passThrough, serveSource), at the
// latest when it returns; a fill that outlives the request takes it over ([handle.take]) and ends it at the commit, so the
// waiters never wait for a client's speed (Q-BAS-123).
type handle struct {
	mu    sync.Mutex
	end   func()
	taken bool
}

func newHandle(end func()) *handle {
	var once sync.Once
	return &handle{end: func() { once.Do(end) }}
}

// done ends the flight unless it was taken over; a second call changes nothing.
func (h *handle) done() {
	if h == nil {
		return
	}
	h.mu.Lock()
	taken := h.taken
	h.mu.Unlock()
	if !taken {
		h.end()
	}
}

// take gives the end of the flight to the caller, who must call the returned function once the result of the
// fetch is in the cache or lost. Taking from a nil handle (a request that leads no flight) gives a no-op.
func (h *handle) take() func() {
	if h == nil {
		return func() {}
	}
	h.mu.Lock()
	h.taken = true
	h.mu.Unlock()
	return h.end
}
