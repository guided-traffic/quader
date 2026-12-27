package httpserver

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer is a log sink the accept goroutine writes and the test reads.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// capClient is one client connection of the cap tests.
type capClient struct {
	c net.Conn
	r *bufio.Reader
}

// send writes a GET of path without reading the answer.
func (k capClient) send(t *testing.T, path string) {
	t.Helper()
	if _, err := io.WriteString(k.c, "GET "+path+" HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
}

// answer reads one answer's status, or the read's error.
func (k capClient) answer() (int, error) {
	resp, err := http.ReadResponse(k.r, nil)
	if err != nil {
		return 0, err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

// get sends a GET and expects 204 within d.
func (k capClient) get(t *testing.T, path string, d time.Duration, what string) {
	t.Helper()
	k.send(t, path)
	_ = k.c.SetReadDeadline(time.Now().Add(d))
	defer func() { _ = k.c.SetReadDeadline(time.Time{}) }()
	if st, err := k.answer(); err != nil || st != http.StatusNoContent {
		t.Fatalf("%s: %d %v", what, st, err)
	}
}

// closedByServer reports whether the server closed the connection: a read ends with EOF or a reset, not a timeout. The cap
// closes before it serves the new connection, so the read ends at once; the bound only ends the wait for a close that never comes.
func (k capClient) closedByServer() bool {
	_ = k.c.SetReadDeadline(time.Now().Add(atOnce))
	_, err := k.r.ReadByte()
	var ne net.Error
	return err != nil && (!errors.As(err, &ne) || !ne.Timeout())
}

// atOnce bounds what the cap does at once: far below the idle timeout of a minute, the wait a missing eviction would cause, and
// long enough for a starved host.
const atOnce = 10 * time.Second

// idleMarks counts how often the server marked each connection idle (Server.connState), keyed by the client's address. net/http
// writes an answer before it marks the connection idle, so a client that has read its answer does not know the server's order
// yet: on a loaded host a connection answered later can be marked first.
type idleMarks struct {
	mu   sync.Mutex
	n    map[string]int
	more chan struct{}
}

func (m *idleMarks) mark(c net.Conn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.n[c.RemoteAddr().String()]++
	close(m.more)
	m.more = make(chan struct{})
}

// idleOnServer waits until the server has marked k's connection idle.
func (m *idleMarks) idleOnServer(t *testing.T, k capClient) {
	t.Helper()
	deadline := time.After(atOnce)
	for {
		m.mu.Lock()
		n, more := m.n[k.c.LocalAddr().String()], m.more
		m.mu.Unlock()
		if n > 0 {
			return
		}
		select {
		case <-more:
		case <-deadline:
			t.Fatalf("the server did not mark %s idle", k.c.LocalAddr())
		}
	}
}

// capServer serves "/" with 204 at once and "/hold" with 204 once release is closed, with a cap of two connections.
func capServer(t *testing.T) (dial func() capClient, held chan struct{}, release chan struct{}, logs *syncBuffer, idle *idleMarks) {
	return budgetServer(t, nil)
}

// budgetServer is a capServer that draws on b.
func budgetServer(t *testing.T, b *ConnectionBudget) (dial func() capClient, held chan struct{}, release chan struct{}, logs *syncBuffer, idle *idleMarks) {
	held, release, logs = make(chan struct{}, 4), make(chan struct{}), &syncBuffer{}
	idle = &idleMarks{n: map[string]int{}, more: make(chan struct{})}
	s, err := NewServer(ServerConfig{
		Name: "test", Addr: "127.0.0.1:0",
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/hold" {
				held <- struct{}{}
				<-release
			}
			w.WriteHeader(http.StatusNoContent)
		}),
		ReadHeaderTimeout: time.Minute, IdleTimeout: time.Minute, MaxConnections: 2, Budget: b,
		Log: slog.New(slog.NewTextHandler(logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	connState := s.srv.ConnState
	s.srv.ConnState = func(c net.Conn, st http.ConnState) {
		connState(c, st)
		if st == http.StateIdle {
			idle.mark(c)
		}
	}
	if err := s.Bind(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Serve() }()
	t.Cleanup(func() { _ = s.Close() })
	addr := s.Addr().String()
	dial = func() capClient {
		c, err := net.DialTimeout("tcp", addr, atOnce)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return capClient{c, bufio.NewReader(c)}
	}
	return dial, held, release, logs, idle
}

func TestR_ARCH_005_TheClientListenerCapsItsConnections(t *testing.T) {
	t.Run("the cap is four connections for each request, and no more than a tenth of the Go memory limit holds at 33 KiB each", func(t *testing.T) {
		for _, c := range []struct {
			limit             int64
			maxInFlight, want int
		}{
			{0, 4096, 16384}, // no known limit
			{math.MaxInt64, 4096, 16384},
			{912680550, 4096, 2700},   // 0.85 of 1 GiB
			{1140850688, 4096, 3376},  // 0.85 of 1280 MiB, the chart's api
			{1825361100, 4096, 5401},  // 0.85 of 2 GiB, the chart's packages
			{1825361100, 1024, 4096},  // a Bastion of the chart: its in-flight limit binds
			{1825361100, 64, 256},     // the scan listener
			{7301444403, 4096, 16384}, // 0.85 of 8 GiB
			{1, 4096, 1},              // never none
		} {
			if got := ConnectionCap(c.maxInFlight, NewConnectionBudget(c.limit)); got != c.want {
				t.Errorf("Go memory limit %d, max_in_flight %d: cap %d, want %d", c.limit, c.maxInFlight, got, c.want)
			}
		}
	})

	t.Run("the listeners of a process share what its memory holds: a new connection on one takes the place of an idle one on another, and waits while none is idle", func(t *testing.T) {
		b := NewConnectionBudget(2 * connectionBytes * 10)
		if b.Connections() != 2 {
			t.Fatalf("budget of %d connections, want 2", b.Connections())
		}
		dialA, heldA, releaseA, _, idleA := budgetServer(t, b)
		dialB, heldB, releaseB, logsB, _ := budgetServer(t, b)
		defer close(releaseB)
		quiet, busy := dialA(), dialA()
		quiet.get(t, "/", atOnce, "the first listener's idle connection")
		idleA.idleOnServer(t, quiet)
		busy.send(t, "/hold")
		<-heldA

		second := dialB()
		second.send(t, "/hold")
		<-heldB // served: it took the idle connection's place
		if !quiet.closedByServer() {
			t.Error("the first listener's idle connection is still open")
		}

		third := dialB() // both places are held by requests, one on each listener
		third.send(t, "/")
		deadline := time.Now().Add(atOnce)
		for !strings.Contains(logsB.String(), "client listener at its connection cap") {
			if time.Now().After(deadline) {
				t.Fatal("the second listener did not wait at the budget")
			}
			time.Sleep(time.Millisecond)
		}
		close(releaseA) // the first listener's request ends and its connection turns idle
		_ = third.c.SetReadDeadline(time.Now().Add(atOnce))
		if st, err := third.answer(); err != nil || st != http.StatusNoContent {
			t.Fatalf("the waiting connection after one of the other listener turned idle: %d %v", st, err)
		}
	})

	t.Run("at the cap a new connection takes the place of the oldest idle one at once", func(t *testing.T) {
		dial, _, release, _, idle := capServer(t)
		defer close(release)
		oldest, younger := dial(), dial()
		oldest.get(t, "/", atOnce, "the first connection")
		idle.idleOnServer(t, oldest) // idle longest by the server's order, which the client's read of the answer does not settle
		younger.get(t, "/", atOnce, "the second connection")
		idle.idleOnServer(t, younger)

		dial().get(t, "/", atOnce, "the connection beyond the cap, with two idle ones open")
		if !oldest.closedByServer() {
			t.Error("the connection idle longest is still open")
		}
		younger.get(t, "/", atOnce, "the younger idle connection after the eviction")
	})

	t.Run("a connection with a request in flight is never closed for it, an idle one is", func(t *testing.T) {
		dial, held, release, _, _ := capServer(t)
		busy, idle := dial(), dial()
		busy.send(t, "/hold")
		<-held
		idle.get(t, "/", atOnce, "the idle connection") // if the server has not marked it idle yet, the cap waits for that mark

		dial().get(t, "/", atOnce, "the connection beyond the cap, with one idle one open")
		if !idle.closedByServer() {
			t.Error("the idle connection is still open")
		}
		close(release)
		_ = busy.c.SetReadDeadline(time.Now().Add(atOnce))
		if st, err := busy.answer(); err != nil || st != http.StatusNoContent {
			t.Fatalf("the request in flight at the eviction: %d %v", st, err)
		}
	})

	t.Run("without an idle connection the new one waits, refused by none, until one turns idle", func(t *testing.T) {
		dial, held, release, logs, _ := capServer(t)
		first, second := dial(), dial()
		first.send(t, "/hold")
		second.send(t, "/hold")
		<-held
		<-held

		third := dial()
		third.send(t, "/")
		answered := make(chan error, 1)
		go func() {
			_ = third.c.SetReadDeadline(time.Now().Add(10 * time.Second))
			st, err := third.answer()
			if err == nil && st != http.StatusNoContent {
				err = io.ErrUnexpectedEOF
			}
			answered <- err
		}()
		select {
		case err := <-answered:
			t.Fatalf("the connection beyond the cap was served while both requests ran (%v): the cap closed a busy connection or there is none", err)
		case <-time.After(300 * time.Millisecond):
		}
		if !strings.Contains(logs.String(), "client listener at its connection cap") {
			t.Errorf("no log line when the cap was reached:\n%s", logs.String())
		}

		close(release) // both requests end; their connections turn idle and the oldest gives its place
		for _, k := range []capClient{first, second} {
			_ = k.c.SetReadDeadline(time.Now().Add(5 * time.Second))
			if st, err := k.answer(); err != nil || st != http.StatusNoContent {
				t.Fatalf("a request that held a place: %d %v", st, err)
			}
		}
		select {
		case err := <-answered:
			if err != nil {
				t.Fatalf("the waiting connection after a connection turned idle: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the waiting connection was not served after a connection turned idle")
		}
	})
}
