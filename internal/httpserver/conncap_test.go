package httpserver

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"log/slog"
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

// closedByServer reports whether the server closed the connection: a read ends with EOF or a reset, not a timeout.
func (k capClient) closedByServer() bool {
	_ = k.c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err := k.r.ReadByte()
	var ne net.Error
	return err != nil && (!errors.As(err, &ne) || !ne.Timeout())
}

// capServer serves "/" with 204 at once and "/hold" with 204 once release is closed, with a cap of two connections.
func capServer(t *testing.T) (dial func() capClient, held chan struct{}, release chan struct{}, logs *syncBuffer) {
	held, release, logs = make(chan struct{}, 4), make(chan struct{}), &syncBuffer{}
	_, addr := start(t, ServerConfig{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/hold" {
				held <- struct{}{}
				<-release
			}
			w.WriteHeader(http.StatusNoContent)
		}),
		ReadHeaderTimeout: time.Minute, IdleTimeout: time.Minute, MaxConnections: 2,
		Log: slog.New(slog.NewTextHandler(logs, nil)),
	})
	dial = func() capClient {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return capClient{c, bufio.NewReader(c)}
	}
	return dial, held, release, logs
}

func TestR_ARCH_005_TheClientListenerCapsItsConnections(t *testing.T) {
	if got := ConnectionCap(4096); got != 16384 {
		t.Fatalf("ConnectionCap(4096) = %d, want 16384", got)
	}

	t.Run("at the cap a new connection takes the place of the oldest idle one at once", func(t *testing.T) {
		dial, _, release, _ := capServer(t)
		defer close(release)
		oldest, younger := dial(), dial()
		oldest.get(t, "/", 2*time.Second, "the first connection")
		younger.get(t, "/", 2*time.Second, "the second connection")

		dial().get(t, "/", 2*time.Second, "the connection beyond the cap, with two idle ones open")
		if !oldest.closedByServer() {
			t.Error("the connection idle longest is still open")
		}
		younger.get(t, "/", 2*time.Second, "the younger idle connection after the eviction")
	})

	t.Run("a connection with a request in flight is never closed for it, an idle one is", func(t *testing.T) {
		dial, held, release, _ := capServer(t)
		busy, idle := dial(), dial()
		busy.send(t, "/hold")
		<-held
		idle.get(t, "/", 2*time.Second, "the idle connection")

		dial().get(t, "/", 2*time.Second, "the connection beyond the cap, with one idle one open")
		if !idle.closedByServer() {
			t.Error("the idle connection is still open")
		}
		close(release)
		_ = busy.c.SetReadDeadline(time.Now().Add(2 * time.Second))
		if st, err := busy.answer(); err != nil || st != http.StatusNoContent {
			t.Fatalf("the request in flight at the eviction: %d %v", st, err)
		}
	})

	t.Run("without an idle connection the new one waits, refused by none, until one turns idle", func(t *testing.T) {
		dial, held, release, logs := capServer(t)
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
