package httpserver

import (
	"bufio"
	"bytes"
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

// getOn sends one GET on c and returns its status, or the read's error.
func getOn(c net.Conn, r *bufio.Reader) (int, error) {
	if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		return 0, err
	}
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		return 0, err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

func TestR_ARCH_005_TheClientListenerCapsItsConnections(t *testing.T) {
	t.Run("a listener at its cap answers the next connection only once a kept-alive one closes, and refuses none", func(t *testing.T) {
		if got := ConnectionCap(4096); got != 16384 {
			t.Fatalf("ConnectionCap(4096) = %d, want 16384", got)
		}
		var logs syncBuffer
		_, addr := start(t, ServerConfig{
			Handler:           http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }),
			ReadHeaderTimeout: time.Minute, IdleTimeout: time.Minute, MaxConnections: 2,
			Log: slog.New(slog.NewTextHandler(&logs, nil)),
		})
		dial := func() (net.Conn, *bufio.Reader) {
			c, err := net.DialTimeout("tcp", addr, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Close() })
			return c, bufio.NewReader(c)
		}
		// Two connections fill the cap and stay open between requests, as a client's kept-alive connections do.
		first, firstR := dial()
		second, secondR := dial()
		for _, c := range []struct {
			c net.Conn
			r *bufio.Reader
		}{{first, firstR}, {second, secondR}} {
			if st, err := getOn(c.c, c.r); err != nil || st != http.StatusNoContent {
				t.Fatalf("a connection below the cap: %d %v", st, err)
			}
		}

		// The third connects (the kernel completes its handshake in the accept queue) but is not served.
		third, thirdR := dial()
		answered := make(chan error, 1)
		go func() {
			st, err := getOn(third, thirdR)
			if err == nil && st != http.StatusNoContent {
				err = io.ErrUnexpectedEOF
			}
			answered <- err
		}()
		select {
		case err := <-answered:
			t.Fatalf("the connection beyond the cap was served at once (%v): the listener has no cap", err)
		case <-time.After(300 * time.Millisecond):
		}
		if !strings.Contains(logs.String(), "client listener at its connection cap") {
			t.Errorf("no log line when the cap was reached:\n%s", logs.String())
		}

		// One kept-alive connection closes; its place goes to the waiting one, which is answered, not refused.
		_ = first.Close()
		select {
		case err := <-answered:
			if err != nil {
				t.Fatalf("the waiting connection after a place freed: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the waiting connection was not served after a place freed")
		}
	})
}
