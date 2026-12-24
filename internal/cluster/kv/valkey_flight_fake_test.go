package kv

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// memServer is a small in-memory Valkey for the tests of the mechanisms built
// on keys and channels: GET, SET with NX, PX, IFEQ and GET, DELIFEQ, PUBLISH and
// SUBSCRIBE with RESP3 pushes. Expiry uses the wall clock, or the manual clock
// of useClock. The tests reach into it to lose a key, drop messages, cut the
// Pub/Sub connection or hold a reply on its way.
type memServer struct {
	ln net.Listener
	// closed ends with the test: a reply held for it is let go.
	closed chan struct{}

	mu    sync.Mutex
	now   func() time.Time
	data  map[string]memValue
	subs  map[string]map[*memConn]bool
	conns map[*memConn]bool
	cmds  [][]string
	held  map[string]*heldReply

	dropPublish atomic.Bool
}

// heldReply is the reply of one command that took effect and waits for the
// test to let it go: an answer on its way while its caller's context ends.
type heldReply struct {
	// applied is closed once the command took effect; its reply waits.
	applied chan struct{}
	// release is closed by the test to send the reply.
	release chan struct{}
}

type memValue struct {
	val string
	exp time.Time
}

type memConn struct {
	c  net.Conn
	mu sync.Mutex
	n  int // channels subscribed
}

func (c *memConn) write(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, _ = io.WriteString(c.c, s)
}

func newMemServer(t *testing.T) *memServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &memServer{
		ln: ln, closed: make(chan struct{}), now: time.Now, data: map[string]memValue{}, subs: map[string]map[*memConn]bool{},
		conns: map[*memConn]bool{}, held: map[string]*heldReply{},
	}
	t.Cleanup(func() {
		close(s.closed)
		_ = ln.Close()
		s.mu.Lock()
		for c := range s.conns {
			_ = c.c.Close()
		}
		s.mu.Unlock()
	})
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			c := &memConn{c: nc}
			s.mu.Lock()
			s.conns[c] = true
			s.mu.Unlock()
			go s.serve(c)
		}
	}()
	return s
}

func (s *memServer) addr() string { return s.ln.Addr().String() }

// useClock expires the keys by c: a key written with PX d lives until the test
// has advanced c past d, however long the machine takes meanwhile.
func (s *memServer) useClock(c *manualClock) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = c.Now
}

func (s *memServer) serve(c *memConn) {
	defer func() {
		_ = c.c.Close()
		s.mu.Lock()
		delete(s.conns, c)
		for _, m := range s.subs {
			delete(m, c)
		}
		s.mu.Unlock()
	}()
	r := bufio.NewReader(c.c)
	for {
		args, err := readCommand(r)
		if err != nil {
			return
		}
		reply := s.handle(c, args)
		if h := s.heldFor(args); h != nil {
			close(h.applied)
			select {
			case <-h.release:
			case <-s.closed:
			}
		}
		if reply != "" {
			c.write(reply)
		}
	}
}

// holdReply holds the reply of the next command name that names key as its
// first argument: the command takes effect, and its reply waits until the test
// closes release. The connection answers nothing else meanwhile, as a reply
// stuck on the wire would.
func (s *memServer) holdReply(name, key string) *heldReply {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := &heldReply{applied: make(chan struct{}), release: make(chan struct{})}
	s.held[strings.ToUpper(name)+" "+key] = h
	return h
}

// heldFor takes the hold of a command, nil for one nobody holds.
func (s *memServer) heldFor(args []string) *heldReply {
	if len(args) < 2 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := strings.ToUpper(args[0]) + " " + args[1]
	h := s.held[k]
	delete(s.held, k)
	return h
}

const respNull = "_\r\n"

func (s *memServer) live(key string) (memValue, bool) {
	v, ok := s.data[key]
	if ok && !v.exp.IsZero() && s.now().After(v.exp) {
		delete(s.data, key)
		return memValue{}, false
	}
	return v, ok
}

func (s *memServer) handle(c *memConn, args []string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Recorded under the lock that evaluates the command, so a command that is
	// counted has also taken effect.
	s.cmds = append(s.cmds, args)
	switch strings.ToUpper(args[0]) {
	case "HELLO":
		return helloReplyFor("valkey", "9.1.3")
	case "ROLE":
		return roleMasterReply
	case "PING":
		return "+PONG\r\n"
	case "CLIENT":
		return "+OK\r\n"
	case "GET":
		if v, ok := s.live(args[1]); ok {
			return bulk(v.val)
		}
		return respNull
	case "SET":
		return s.set(args)
	case "DELIFEQ":
		if v, ok := s.live(args[1]); ok && v.val == args[2] {
			delete(s.data, args[1])
			return ":1\r\n"
		}
		return ":0\r\n"
	case "PUBLISH":
		if s.dropPublish.Load() {
			return ":0\r\n"
		}
		n := 0
		for sub := range s.subs[args[1]] {
			sub.write(fmt.Sprintf(">3\r\n%s%s%s", bulk("message"), bulk(args[1]), bulk(args[2])))
			n++
		}
		return ":" + strconv.Itoa(n) + "\r\n"
	case "SUBSCRIBE":
		for _, ch := range args[1:] {
			if s.subs[ch] == nil {
				s.subs[ch] = map[*memConn]bool{}
			}
			if !s.subs[ch][c] {
				s.subs[ch][c] = true
				c.n++
			}
			c.write(fmt.Sprintf(">3\r\n%s%s:%d\r\n", bulk("subscribe"), bulk(ch), c.n))
		}
		return ""
	case "UNSUBSCRIBE":
		for _, ch := range args[1:] {
			if s.subs[ch][c] {
				delete(s.subs[ch], c)
				c.n--
			}
			c.write(fmt.Sprintf(">3\r\n%s%s:%d\r\n", bulk("unsubscribe"), bulk(ch), c.n))
		}
		return ""
	}
	return "-ERR unknown command\r\n"
}

// set implements SET key value [NX] [PX ms] [IFEQ old] [GET]. An option it does not know is an error, so that no test passes on an
// option the server ignored.
func (s *memServer) set(args []string) string {
	key, val := args[1], args[2]
	var nx, get bool
	var px time.Duration
	var ifeq *string
	for i := 3; i < len(args); i++ {
		switch strings.ToUpper(args[i]) {
		case "NX":
			nx = true
		case "GET":
			get = true
		case "PX":
			i++
			ms, _ := strconv.Atoi(args[i])
			px = time.Duration(ms) * time.Millisecond
		case "IFEQ":
			i++
			ifeq = &args[i]
		default:
			return "-ERR syntax error\r\n"
		}
	}
	cur, exists := s.live(key)
	done, refused := "+OK\r\n", respNull
	if get { // the reply is the value the key held, whether or not it was replaced
		done = respNull
		if exists {
			done = bulk(cur.val)
		}
		refused = done
	}
	if (nx && exists) || (ifeq != nil && (!exists || cur.val != *ifeq)) {
		return refused
	}
	nv := memValue{val: val}
	if px > 0 {
		nv.exp = s.now().Add(px)
	}
	s.data[key] = nv
	return done
}

// count is the number of commands seen whose name is name.
func (s *memServer) count(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int
	for _, c := range s.cmds {
		if strings.EqualFold(c[0], name) {
			n++
		}
	}
	return n
}

// keyCommands is the number of commands seen that name key as an argument.
func (s *memServer) keyCommands(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int
	for _, c := range s.cmds {
		if slices.Contains(c[1:], key) {
			n++
		}
	}
	return n
}

// commands returns the commands seen whose name is name.
func (s *memServer) commands(name string) [][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out [][]string
	for _, c := range s.cmds {
		if strings.EqualFold(c[0], name) {
			out = append(out, c)
		}
	}
	return out
}

// value returns the live value of key.
func (s *memServer) value(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.live(key)
	return v.val, ok
}

// lose deletes key without telling anyone, as a failover that lost a write.
func (s *memServer) lose(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
}

// plant stores raw under key with an expiry, as another writer would.
func (s *memServer) plant(key, raw string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = memValue{val: raw, exp: s.now().Add(ttl)}
}

// subscribers is the number of connections subscribed to ch.
func (s *memServer) subscribers(ch string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs[ch])
}

// cutSubscribers closes every connection that is subscribed to something.
func (s *memServer) cutSubscribers() {
	s.mu.Lock()
	var cut []*memConn
	for c := range s.conns {
		if c.n > 0 {
			cut = append(cut, c)
		}
	}
	s.mu.Unlock()
	for _, c := range cut {
		_ = c.c.Close()
	}
}

// manualClock is a [flightClock] whose time moves only when a test advances it.
// A lock and its memServer on one manualClock share one time: a waiter polls, a
// hold extends and a key expires when the test moves the clock, never because
// the machine was slow, so a bound such as TTL + poll is asserted in that time.
// As with package time, a channel holds at most one tick, and a ticker that
// missed several periods delivers one.
type manualClock struct {
	mu     sync.Mutex
	now    time.Time
	timers map[*manualTimer]bool
}

type manualTimer struct {
	c      *manualClock
	tick   chan time.Time
	at     time.Time     // when it fires; zero while stopped
	period time.Duration // a ticker's period; zero for a timer
}

func newManualClock() *manualClock {
	return &manualClock{now: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), timers: map[*manualTimer]bool{}}
}

// Now is the clock's time.
func (c *manualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *manualClock) newTimer(d time.Duration) flightTimer  { return c.start(d, 0) }
func (c *manualClock) newTicker(d time.Duration) flightTimer { return c.start(d, d) }

func (c *manualClock) start(d, period time.Duration) *manualTimer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &manualTimer{c: c, tick: make(chan time.Time, 1), at: c.now.Add(d), period: period}
	c.timers[t] = true
	return t
}

// armed is the number of timers and tickers that fire when the clock reaches
// them: a test waits for the one it is about to drive to exist.
func (c *manualClock) armed() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	var n int
	for t := range c.timers {
		if !t.at.IsZero() {
			n++
		}
	}
	return n
}

// Advance moves the clock by d and fires every timer and ticker it reaches.
func (c *manualClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for t := range c.timers {
		if t.at.IsZero() || t.at.After(c.now) {
			continue
		}
		select {
		case t.tick <- c.now:
		default:
		}
		if t.period == 0 {
			t.at = time.Time{}
			continue
		}
		for !t.at.After(c.now) {
			t.at = t.at.Add(t.period)
		}
	}
}

func (t *manualTimer) ch() <-chan time.Time { return t.tick }

// reset arms the timer d from now and drops a tick not yet received, as
// time.Timer.Reset does since Go 1.23.
func (t *manualTimer) reset(d time.Duration) {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	t.drain()
	t.at = t.c.now.Add(d)
	if t.period != 0 {
		t.period = d
	}
	t.c.timers[t] = true
}

func (t *manualTimer) stop() {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	t.drain()
	t.at = time.Time{}
	delete(t.c.timers, t)
}

func (t *manualTimer) drain() {
	select {
	case <-t.tick:
	default:
	}
}
