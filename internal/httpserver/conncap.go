package httpserver

import (
	"container/list"
	"log/slog"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// ConnectionsPerRequest is how many connections a client listener holds open for every request its in-flight limit admits
// (R-ARCH-005, Q-ARCH-1081): a client keeps connections alive between its requests (npm about 15, docker 3), so most open
// connections carry no request at a given moment. 16,384 with the default server.max_in_flight.
const ConnectionsPerRequest = 4

// connectionBytes is what an open connection holds of the Go heap at most: 32.8 KiB measured for a TLS connection after its handshake
// (Q-ARCH-1081), rounded up.
const connectionBytes = 33 << 10

// connectionShare is the share of the Go memory limit that open connections may hold: what lies between the heap gate's marks, so
// connections beside a replica's retained memory, which stays below the low-water mark (Q-HA-508), do not close the gate
// (Q-ARCH-40690).
const connectionShare = memoryHighWater - MemoryLowWater

// ConnectionBudget bounds the connections all client listeners of a process hold open together by its memory (Q-ARCH-40690). At the
// bound a new connection takes the place of the oldest idle one of its own listener, else of another's, else it waits.
type ConnectionBudget struct {
	sem chan struct{}
	// turn is held by the listener that takes a place, so the place of a connection it closed goes to its own new one.
	turn chan struct{}
	mu   sync.Mutex
	from []*capListener // the listeners that draw on the budget
}

// NewConnectionBudget returns the budget of a process whose Go memory limit is goLimit; nil when none is known, which bounds nothing.
func NewConnectionBudget(goLimit int64) *ConnectionBudget {
	if goLimit <= 0 || goLimit == math.MaxInt64 {
		return nil
	}
	n := max(1, int(connectionShare*float64(goLimit)/connectionBytes))
	return &ConnectionBudget{sem: make(chan struct{}, n), turn: make(chan struct{}, 1)}
}

// Connections is the most connections the budget holds open; 0 for a nil budget.
func (b *ConnectionBudget) Connections() int {
	if b == nil {
		return 0
	}
	return cap(b.sem)
}

// ConnectionCap is the most connections a client listener whose in-flight limit is maxInFlight holds open at once: four for each
// request, and no more than the process's memory holds (b, nil without a known limit).
func ConnectionCap(maxInFlight int, b *ConnectionBudget) int {
	n := ConnectionsPerRequest * maxInFlight
	if b != nil {
		n = min(n, b.Connections())
	}
	return n
}

// take takes a place for a connection l has accepted.
func (b *ConnectionBudget) take(l *capListener) error {
	select {
	case b.turn <- struct{}{}:
		defer func() { <-b.turn }()
	case <-l.done:
		return net.ErrClosed
	}
	return l.take(b.sem, func() bool { return b.evictFor(l) })
}

// evictFor closes the oldest idle connection of l, else of another listener, and reports whether there was one.
func (b *ConnectionBudget) evictFor(l *capListener) bool {
	if l.evict() {
		return true
	}
	for _, o := range b.listeners() {
		if o != l && o.evict() {
			return true
		}
	}
	return false
}

func (b *ConnectionBudget) join(l *capListener) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.from = append(b.from, l)
}

func (b *ConnectionBudget) listeners() []*capListener {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.from // only ever appended to
}

// capListener accepts at most cap connections that are open at once (Q-ARCH-1081). At the cap a new connection takes the place
// of the connection that has been idle longest: an idle kept-alive connection costs its client a reconnect, a waiting client up to
// server.idle_timeout. A connection with a request in flight is never closed for it. Without an idle connection the new one waits
// until one closes or turns idle; nothing is refused. Meanwhile the next connections wait in the kernel's accept queue: their
// handshake completes there, and once that queue is full too the kernel drops their SYN and the client retries it.
type capListener struct {
	net.Listener
	sem    chan struct{}
	budget *ConnectionBudget // nil: the listener's own cap alone
	done   chan struct{}
	once   sync.Once
	// evict closes the connection that has been idle longest and reports whether there was one (Server.closeOldestIdle);
	// idle is signalled when a connection turns idle, so a waiting Accept tries again.
	evict func() bool
	idle  chan struct{}
	log   *slog.Logger
	name  string
	// full is set while Accept waits at the cap without an idle connection to close; it logs the start and the end of such a
	// period once each, however many connections wait during it.
	full      atomic.Bool
	fullSince time.Time
}

func newCapListener(l net.Listener, n int, b *ConnectionBudget, name string, log *slog.Logger, evict func() bool) *capListener {
	c := &capListener{
		Listener: l, sem: make(chan struct{}, n), budget: b, done: make(chan struct{}), evict: evict, idle: make(chan struct{}, 1),
		log: log, name: name,
	}
	if b != nil {
		b.join(c)
	}
	return c
}

// turnedIdle wakes the Accept that may take the place of a connection of this listener that turned idle: its own, or that of any
// listener of the same budget.
func (l *capListener) turnedIdle() {
	if l.budget == nil {
		l.wake()
		return
	}
	for _, o := range l.budget.listeners() {
		o.wake()
	}
}

// wake tells a waiting Accept that a connection turned idle.
func (l *capListener) wake() {
	select {
	case l.idle <- struct{}{}:
	default:
	}
}

// Accept takes a place for each connection it accepts. It evicts only for a connection that has arrived: net/http calls Accept
// again at once, and a place taken ahead of the connection would close an idle one for nobody. The one connection beyond the cap
// is held here unanswered while it waits; the ones after it stay in the kernel's queue, because nothing accepts meanwhile.
func (l *capListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if err := l.place(); err != nil {
		_ = c.Close()
		return nil, err
	}
	return &capConn{Conn: c, release: l.release}, nil
}

// place takes a place of the listener's own cap and one of the process's budget.
func (l *capListener) place() error {
	if err := l.take(l.sem, l.evict); err != nil || l.budget == nil {
		return err
	}
	if err := l.budget.take(l); err != nil {
		<-l.sem
		return err
	}
	return nil
}

// release gives the places of a closed connection back.
func (l *capListener) release() {
	if l.budget != nil {
		<-l.budget.sem
	}
	<-l.sem
}

// take takes a free place of sem, at its cap the place of the idle connection that evict closes, or waits for one.
func (l *capListener) take(sem chan struct{}, evict func() bool) error {
	select {
	case sem <- struct{}{}:
		l.endFull()
		return nil
	default:
	}
	for {
		select { // a signal from before this round is spent: the eviction below looks at the idle connections now
		case <-l.idle:
		default:
		}
		if !evict() && l.full.CompareAndSwap(false, true) {
			l.fullSince = time.Now()
			l.log.Warn("client listener at its connection cap without an idle connection: new connections wait until one closes or turns idle",
				"listener", l.name, "cap", cap(sem))
		}
		select {
		case sem <- struct{}{}: // the evicted connection's place, or one that closed
			l.endFull()
			return nil
		case <-l.idle:
		case <-l.done:
			return net.ErrClosed
		}
	}
}

func (l *capListener) endFull() {
	if l.full.CompareAndSwap(true, false) {
		l.log.Info("client listener below its connection cap again", "listener", l.name, "cap", cap(l.sem),
			"waited", time.Since(l.fullSince).Round(time.Millisecond).String())
	}
}

// Close closes the listener and ends an Accept that waits for a place.
func (l *capListener) Close() error {
	err := l.Listener.Close()
	l.once.Do(func() { close(l.done) })
	return err
}

// capConn gives its place back when it is closed.
type capConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *capConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}

// idleConns orders the idle connections of a listener by the time they turned idle, oldest first. Server.mu guards it.
type idleConns struct {
	order *list.List
	at    map[net.Conn]*list.Element
}

func (q *idleConns) add(c net.Conn) {
	if q.order == nil {
		q.order, q.at = list.New(), map[net.Conn]*list.Element{}
	}
	q.remove(c)
	q.at[c] = q.order.PushBack(c)
}

func (q *idleConns) remove(c net.Conn) {
	if e, ok := q.at[c]; ok {
		q.order.Remove(e)
		delete(q.at, c)
	}
}

// oldest takes the connection that has been idle longest out of the set; nil when none is idle.
func (q *idleConns) oldest() net.Conn {
	if q.order == nil || q.order.Len() == 0 {
		return nil
	}
	c := q.order.Remove(q.order.Front()).(net.Conn)
	delete(q.at, c)
	return c
}

// closeOldestIdle closes the connection that has been idle longest, so a new connection takes its place at the cap. A request
// that arrives on it in the same moment fails as on a connection the idle timeout closes, and its client retries it.
func (s *Server) closeOldestIdle() bool {
	s.mu.Lock()
	c := s.idle.oldest()
	s.mu.Unlock()
	if c == nil {
		return false
	}
	_ = c.Close() // outside s.mu: a lingerConn's Close takes it while the shutdown drains
	return true
}
