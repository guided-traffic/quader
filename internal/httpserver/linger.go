package httpserver

import (
	"net"
	"sync"
	"time"
)

// Why a connection is not closed at once during the shutdown (Q-ARCH-187).
//
// When a handler returns, its last bytes are in the kernel's send queue, not at the
// peer: a slow reader (an edge proxy relaying to a client at a few MB/s) has not
// taken them. net/http closes the connection at that point, and the process exits
// a moment later. The pod's network namespace goes with its containers, and the
// sockets that close() left behind in the background, with their unsent bytes,
// die with it without a FIN or an RST. The peer has a response that stops a few
// MiB short and waits for the rest until its own timeout.
//
// So during the shutdown a connection that closes with bytes still unacknowledged
// is held open (lingering) while the peer takes them. The hold ends by one of four
// rules, and the shutdown's log line counts each:
//
//   - acknowledged: the queue is empty, the tail has arrived;
//   - closed by the peer: the socket is no longer open (the peer reset it, as a
//     peer does that closed first and then receives our TLS close_notify, the
//     usual end of an idle HTTP/2 connection after GOAWAY); the kernel's count of
//     unacknowledged bytes no longer moves and nothing more can arrive;
//   - stalled: the queue has not shrunk for lingerStall (a peer that is gone,
//     unreachable, or takes nothing through a zero window) and is reset;
//   - at the bound: the queue still drains when the commit bound passes, and is
//     reset.
//
// The same mechanism in reverse serves the connections that are cut at the
// deadline: they are closed with SO_LINGER 0, so the peer receives an RST at once
// and learns of the end now, not at its own timeout.

// phase is where the listener is in its shutdown.
type phase int32

const (
	// The zero value is normal operation: a closing connection closes at once.
	_ phase = iota
	// phaseDraining holds a connection that closes with unacknowledged bytes.
	phaseDraining
	// phaseCutting resets every connection that closes: the deadline has passed.
	phaseCutting
)

// lingerPoll is how often the lingering connections are looked at.
const lingerPoll = 10 * time.Millisecond

// lingerStall is how long a held connection may go without its peer acknowledging a
// byte before it is reset (Q-ARCH-187). A living peer acknowledges within a round
// trip, and a reader that reads slowly still shrinks the queue every time it reads.
// Five seconds cover four retransmissions of a lost segment in a row (Linux backs
// off from a 200 ms timeout: 0.2 + 0.4 + 0.8 + 1.6 s) plus an internet round trip.
// A peer that takes nothing for that long is gone, unreachable, or holds a zero
// window; waiting longer would only spend the pod's grace period.
const lingerStall = 5 * time.Second

// sendQueue is what the kernel says about a connection's send queue.
type sendQueue struct {
	// bytes is the count the peer has not acknowledged (SIOCOUTQ).
	bytes int
	// closed is true when the socket is no longer open (TCP_CLOSE): the peer reset
	// it, or the kernel gave up. bytes then no longer moves.
	closed bool
}

// lingerListener wraps the accepted TCP connections in lingerConn.
type lingerListener struct {
	net.Listener
	s *Server
}

func (l *lingerListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	if tc, ok := c.(*net.TCPConn); ok {
		if n := l.s.cfg.SendBuffer; n > 0 {
			if err := tc.SetWriteBuffer(n); err != nil && l.s.cfg.Log != nil {
				l.s.cfg.Log.Warn("SO_SNDBUF of an accepted connection could not be set: the kernel may hold more of its responses than the memory guard charges", "error", err)
			}
		}
		return &lingerConn{Conn: tc, tcp: tc, s: l.s}, nil
	}
	return c, nil
}

// lingerConn is an accepted TCP connection whose Close is decided by the phase of
// the server.
type lingerConn struct {
	net.Conn
	tcp  *net.TCPConn
	s    *Server
	once sync.Once
	err  error
}

// Close closes the connection now, resets it, or hands it to the lingering set,
// depending on the phase.
func (c *lingerConn) Close() error {
	c.once.Do(func() { c.err = c.s.closeConn(c) })
	return c.err
}

// held is a lingering connection: the bytes the peer had not acknowledged when it
// was last looked at, and when that count last shrank.
type held struct {
	bytes int
	moved time.Time
}

// closeConn is Close of a lingerConn.
func (s *Server) closeConn(c *lingerConn) error {
	switch phase(s.phase.Load()) {
	case phaseCutting:
		reset(c.tcp)
	case phaseDraining:
		if q, ok := s.queue(c.tcp); ok && q.bytes > 0 && !q.closed {
			s.mu.Lock()
			// The phase can have moved on between the check and the lock; a cut
			// that already ran would never look at this connection.
			if phase(s.phase.Load()) == phaseDraining {
				now := time.Now()
				s.lingering[c] = &held{bytes: q.bytes, moved: now}
				if s.heldConns == 0 {
					s.heldSince = now
				}
				s.heldConns++
				s.heldBytes += q.bytes
				s.mu.Unlock()
				return nil
			}
			s.mu.Unlock()
			reset(c.tcp)
		}
	}
	return c.Conn.Close()
}

// holdEnd is the rule by which a held connection was let go.
type holdEnd int

const (
	stillHeld holdEnd = iota
	endAcknowledged
	endClosedByPeer
	endStalled
)

// holdEnds counts the held connections by the rule that ended their hold.
type holdEnds struct {
	acknowledged, closedByPeer, stalled, atBound int
}

func (e *holdEnds) add(end holdEnd) {
	switch end {
	case endAcknowledged:
		e.acknowledged++
	case endClosedByPeer:
		e.closedByPeer++
	case endStalled:
		e.stalled++
	}
}

// look decides whether the hold of c ends now.
func (s *Server) look(c *lingerConn, h *held, now time.Time) holdEnd {
	q, ok := s.queue(c.tcp)
	switch {
	case !ok || q.bytes == 0:
		return endAcknowledged
	case q.closed:
		return endClosedByPeer
	case q.bytes < h.bytes:
		h.bytes, h.moved = q.bytes, now
		return stillHeld
	case now.Sub(h.moved) >= s.stall:
		return endStalled
	}
	return stillHeld
}

// flushLingering closes the lingering connections as their holds end (see the top
// of this file). At by it resets the rest: their peer was still taking the bytes,
// but waiting further would spend the grace period of the pod.
func (s *Server) flushLingering(by time.Time) holdEnds {
	var ends holdEnds
	for {
		now := time.Now()
		s.mu.Lock()
		for c, h := range s.lingering {
			end := s.look(c, h, now)
			if end == stillHeld {
				continue
			}
			delete(s.lingering, c)
			ends.add(end)
			if end == endStalled {
				reset(c.tcp)
			}
			_ = c.Conn.Close()
		}
		left := len(s.lingering)
		s.mu.Unlock()
		if left == 0 {
			return ends
		}
		if !now.Before(by) {
			break
		}
		time.Sleep(lingerPoll)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ends.atBound = len(s.lingering)
	for c := range s.lingering {
		delete(s.lingering, c)
		reset(c.tcp)
		_ = c.Conn.Close()
	}
	return ends
}

// reset makes the next Close of c send an RST instead of a FIN.
func reset(c *net.TCPConn) {
	if resetOnClose {
		_ = c.SetLinger(0)
	}
}
