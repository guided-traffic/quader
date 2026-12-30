package httpserver

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// smallAnswer is an answer net/http keeps whole in its buffer (4 KiB with the head) and writes after the handler has returned.
const smallAnswer = 3 << 10

// fullConn is a connection whose peer takes no byte: a write waits until the connection is closed, here or, by gone, at the peer. The
// buffers of a real socket take an answer's last KiB late on some hosts, and a stall that ends is none.
type fullConn struct {
	net.Conn
	writes chan struct{}
	gone   chan struct{}
	closed sync.Once
	done   chan struct{}
}

func (c *fullConn) Write([]byte) (int, error) {
	c.writes <- struct{}{}
	select {
	case <-c.gone:
		return 0, errors.New("the peer is gone")
	case <-c.done:
		return 0, net.ErrClosed
	}
}

func (c *fullConn) Close() error {
	c.closed.Do(func() { close(c.done) })
	return c.Conn.Close()
}

// fullListener hands out connections whose peers take no byte.
type fullListener struct {
	net.Listener
	writes, gone chan struct{}
}

func (l fullListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &fullConn{Conn: c, writes: l.writes, gone: l.gone, done: make(chan struct{})}, nil
}

// stalledAnswer serves cfg to one peer that takes no byte, sends it the request and returns once the server writes the answer, whose
// handler has returned.
func stalledAnswer(t *testing.T, cfg ServerConfig, request string) (*Server, fullListener) {
	t.Helper()
	cfg.Name, cfg.Addr = "test", "127.0.0.1:0"
	s, err := NewServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bind(); err != nil {
		t.Fatal(err)
	}
	l := fullListener{Listener: s.ln, writes: make(chan struct{}, 8), gone: make(chan struct{})}
	s.ln = l
	go func() { _ = s.Serve() }()
	t.Cleanup(func() { _ = s.Close() })
	send(t, s.Addr().String(), request)
	select {
	case <-l.writes:
	case <-time.After(10 * time.Second):
		t.Fatal("the server writes no answer")
	}
	if n := s.Active(); n != 0 {
		t.Fatalf("%d handlers run while the answer is written, want it written after the handler returned", n)
	}
	return s, l
}

func send(t *testing.T, addr, request string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := io.WriteString(c, request); err != nil {
		t.Fatal(err)
	}
	return c
}

// awaitNoFlushing waits until no handler runs and no connection is held as flushing.
func awaitNoFlushing(t *testing.T, s *Server) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); s.Active() != 0 || flushingLen(s) != 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d requests run and %d connections are held as flushing, want none", s.Active(), flushingLen(s))
		}
	}
}

// TestR_ARCH_024_AnAnswerCutAfterItsHandlerReturnedIsCounted (Q-ARCH-150080): net/http writes the last KiB of an answer after the handler
// has returned. An answer whose peer has not taken them at the shutdown's deadline is reset, so it is a cut request, with its direction,
// and only a committing one is waited for; an answer that went out whole is none, and a connection that ended or that its handler took
// over leaves no entry. Loopback, 0.1 s, answers of 3 KiB.
func TestR_ARCH_024_AnAnswerCutAfterItsHandlerReturnedIsCounted(t *testing.T) {
	const get = "GET / HTTP/1.1\r\nHost: x\r\n\r\n"
	answer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = w.Write(make([]byte, smallAnswer))
	})
	shutdown := func(t *testing.T, s *Server, grace time.Duration) error {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		return s.ShutdownBy(ctx, time.Now().Add(20*time.Millisecond+grace))
	}

	for _, c := range []struct {
		name, request, direction string
		committing               bool
	}{
		{"a download", get, DirectionDownload, false},
		{"an upload", "PUT / HTTP/1.1\r\nHost: x\r\nContent-Length: 1\r\n\r\nx", DirectionUpload, true},
	} {
		t.Run("a peer that takes no byte, "+c.name, func(t *testing.T) {
			var cuts []string
			s, _ := stalledAnswer(t, ServerConfig{Handler: answer, OnTransferCut: func(d string) { cuts = append(cuts, d) }}, c.request)
			if got := s.anyCommitting(); got != c.committing {
				t.Errorf("anyCommitting = %v, want %v: the shutdown waits for a commit's answer alone", got, c.committing)
			}
			err := shutdown(t, s, 30*time.Millisecond)
			if !errors.Is(err, ErrCut) || !strings.Contains(err.Error(), "1 request(s) cut") {
				t.Errorf("ShutdownBy = %v, want one request cut", err)
			}
			if len(cuts) != 1 || cuts[0] != c.direction {
				t.Errorf("the cuts counted: %q, want one %s", cuts, c.direction)
			}
		})
	}

	t.Run("a keep-alive connection whose answer went out whole", func(t *testing.T) {
		cuts := 0
		s, addr := start(t, ServerConfig{Handler: answer, OnTransferCut: func(string) { cuts++ }})
		resp, err := http.ReadResponse(bufio.NewReader(send(t, addr, get)), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if n, err := io.Copy(io.Discard, resp.Body); err != nil || n != smallAnswer {
			t.Fatalf("the answer: %d bytes, %v", n, err)
		}
		awaitNoFlushing(t, s)
		if err := shutdown(t, s, 0); err != nil || cuts != 0 {
			t.Errorf("ShutdownBy = %v with %d cuts, want nil and none", err, cuts)
		}
	})

	t.Run("a connection that dies after its handler returned", func(t *testing.T) {
		s, l := stalledAnswer(t, ServerConfig{Handler: answer}, get)
		if n := flushingLen(s); n != 1 {
			t.Errorf("%d connections are held as flushing while the answer is written, want one", n)
		}
		close(l.gone)
		awaitNoFlushing(t, s)
	})

	t.Run("a connection its handler took over", func(t *testing.T) {
		s, addr := start(t, ServerConfig{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			c, _, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = io.WriteString(c, "taken")
			_ = c.Close()
		})})
		if b, err := io.ReadAll(send(t, addr, get)); err != nil || string(b) != "taken" {
			t.Fatalf("the peer read %q, %v", b, err)
		}
		awaitNoFlushing(t, s)
	})
}
