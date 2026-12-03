package httpserver

import (
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// ConnectionsPerRequest is how many connections a client listener holds open for every request its in-flight limit admits
// (R-ARCH-005, Q-ARCH-1081): a client keeps connections alive between its requests (npm about 15, docker 3), so most open
// connections carry no request at a given moment. 16,384 with the default server.max_in_flight.
const ConnectionsPerRequest = 4

// ConnectionCap is the most connections a client listener whose in-flight limit is maxInFlight holds open at once.
func ConnectionCap(maxInFlight int) int { return ConnectionsPerRequest * maxInFlight }

// capListener accepts at most cap connections that are open at once (Q-ARCH-1081). At the cap Accept waits until one of them
// closes; nothing is refused. The next connections wait in the kernel's accept queue: their handshake completes there, and once
// that queue is full too the kernel drops their SYN and the client retries it. A connection counts from its accept to its
// close, a kept-alive one between its requests included.
type capListener struct {
	net.Listener
	sem  chan struct{}
	done chan struct{}
	once sync.Once
	log  *slog.Logger
	name string
	// full is set while Accept found the cap reached and has not since found room at once; it logs the start and the end of
	// such a period once each, however many connections wait during it.
	full      atomic.Bool
	fullSince time.Time
}

func newCapListener(l net.Listener, n int, name string, log *slog.Logger) *capListener {
	return &capListener{Listener: l, sem: make(chan struct{}, n), done: make(chan struct{}), log: log, name: name}
}

// Accept takes a place before it accepts, so a connection beyond the cap stays in the kernel's queue.
func (l *capListener) Accept() (net.Conn, error) {
	select {
	case l.sem <- struct{}{}:
		if l.full.CompareAndSwap(true, false) {
			l.log.Info("client listener below its connection cap again", "listener", l.name, "cap", cap(l.sem),
				"waited", time.Since(l.fullSince).Round(time.Millisecond).String())
		}
	default:
		if l.full.CompareAndSwap(false, true) {
			l.fullSince = time.Now()
			l.log.Warn("client listener at its connection cap: new connections wait until one closes", "listener", l.name,
				"cap", cap(l.sem))
		}
		select {
		case l.sem <- struct{}{}:
		case <-l.done:
			return nil, net.ErrClosed
		}
	}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.sem
		return nil, err
	}
	return &capConn{Conn: c, release: func() { <-l.sem }}, nil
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
