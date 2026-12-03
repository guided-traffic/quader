package httpserver

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// slowPeer opens a connection whose receive window stays tiny until it reads, so
// whatever the server writes stays in the server's send queue, unacknowledged.
func slowPeer(t *testing.T, addr string) net.Conn {
	t.Helper()
	d := net.Dialer{Control: func(_, _ string, rc syscall.RawConn) error {
		var serr error
		if err := rc.Control(func(fd uintptr) {
			serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4096)
		}); err != nil {
			return err
		}
		return serr
	}}
	c, err := d.DialContext(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: test\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	return c
}

// bigBody answers with n bytes, written at once: they fit into the send buffer, so
// the handler returns while the peer has taken none of them.
func bigBody(n int, entered chan<- struct{}, release <-chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		_, _ = w.Write(make([]byte, n))
	})
}

// holdLog records the attributes of the shutdown's hold line.
type holdLog struct {
	mu    sync.Mutex
	attrs map[string]int64
}

func (l *holdLog) Enabled(context.Context, slog.Level) bool { return true }
func (l *holdLog) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l *holdLog) WithGroup(string) slog.Handler            { return l }
func (l *holdLog) Handle(_ context.Context, r slog.Record) error {
	if r.Message != "connections held open until the peer acknowledged their last bytes" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.attrs = map[string]int64{}
	r.Attrs(func(a slog.Attr) bool {
		if a.Value.Kind() == slog.KindInt64 {
			l.attrs[a.Key] = a.Value.Int64()
		}
		return true
	})
	return nil
}

// ends returns the counts of the hold line, nil if none was logged.
func (l *holdLog) ends() map[string]int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.attrs
}

// wantEnds fails unless the hold line counts exactly these ends (the others zero).
func wantEnds(t *testing.T, l *holdLog, want map[string]int64) {
	t.Helper()
	got := l.ends()
	if got == nil {
		t.Fatal("no hold was logged")
	}
	for _, k := range []string{"acknowledged", "closed_by_peer", "reset_stalled", "reset_at_bound"} {
		if got[k] != want[k] {
			t.Errorf("%s = %d, want %d (all: %v)", k, got[k], want[k], got)
		}
	}
}

// heldIdle starts a plain listener whose send queue is the given fake, and leaves one
// kept-alive connection idle on it, so the shutdown closes it as idle and holds it.
func heldIdle(t *testing.T, queue func(*net.TCPConn) (sendQueue, bool)) (*Server, *holdLog) {
	t.Helper()
	log := &holdLog{}
	s, addr := start(t, ServerConfig{Log: slog.New(log), Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})})
	s.queue, s.stall = queue, 100*time.Millisecond
	tr := &http.Transport{}
	t.Cleanup(tr.CloseIdleConnections)
	resp, err := (&http.Client{Transport: tr}).Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return s, log
}

// draining is a fake send queue that starts with 1000 bytes and loses 100 every 50 ms.
func draining() func(*net.TCPConn) (sendQueue, bool) {
	var once sync.Once
	var begin time.Time
	return func(*net.TCPConn) (sendQueue, bool) {
		once.Do(func() { begin = time.Now() })
		return sendQueue{bytes: max(0, 1000-100*int(time.Since(begin)/(50*time.Millisecond)))}, true
	}
}

func TestLingerHoldEnds(t *testing.T) {
	t.Run("R-ARCH-024 a held connection whose peer acknowledges nothing is reset after the stall bound, not held to the deadline", func(t *testing.T) {
		s, log := heldIdle(t, func(*net.TCPConn) (sendQueue, bool) { return sendQueue{bytes: 24}, true })
		begin := time.Now()
		if err := s.ShutdownBy(t.Context(), begin.Add(10*time.Second)); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begin); took < 100*time.Millisecond || took > 2*time.Second {
			t.Errorf("Shutdown took %s, want about the 100 ms stall bound (the deadline is 10 s)", took)
		}
		wantEnds(t, log, map[string]int64{"reset_stalled": 1})
	})

	t.Run("R-ARCH-024 a queue that drains slowly is held past the stall bound until it is empty", func(t *testing.T) {
		s, log := heldIdle(t, draining())
		begin := time.Now()
		if err := s.ShutdownBy(t.Context(), begin.Add(10*time.Second)); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begin); took < 450*time.Millisecond || took > 3*time.Second {
			t.Errorf("Shutdown took %s, want the 500 ms the queue needs to drain", took)
		}
		wantEnds(t, log, map[string]int64{"acknowledged": 1})
	})

	t.Run("R-ARCH-024 a queue that still drains at the deadline is reset there and not before", func(t *testing.T) {
		s, log := heldIdle(t, draining())
		begin := time.Now()
		if err := s.ShutdownBy(t.Context(), begin.Add(300*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begin); took < 280*time.Millisecond || took > 2*time.Second {
			t.Errorf("Shutdown took %s, want the 300 ms deadline", took)
		}
		wantEnds(t, log, map[string]int64{"reset_at_bound": 1})
	})

	t.Run("R-ARCH-024 a connection the peer has reset ends its hold at once", func(t *testing.T) {
		var looks atomic.Int32
		s, log := heldIdle(t, func(*net.TCPConn) (sendQueue, bool) {
			// Open when it is closed, reset by the peer at the first look of the hold.
			return sendQueue{bytes: 24, closed: looks.Add(1) > 1}, true
		})
		// "At once" is against the stall bound, here a minute: the guard of 10 s tells the end at the first look from a wait for the
		// stall whatever the host's load, where 90 ms against a bound of 100 ms measured the load.
		s.stall = time.Minute
		begin := time.Now()
		if err := s.ShutdownBy(t.Context(), begin.Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begin); took > 10*time.Second {
			t.Errorf("Shutdown took %s, want no wait (the stall bound is a minute)", took)
		}
		wantEnds(t, log, map[string]int64{"closed_by_peer": 1})
	})
}

func TestLingerShutdown(t *testing.T) {
	t.Run("R-ARCH-024 an idle HTTP/2 connection ends its hold at once when the peer resets the close", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("the send queue is read with SIOCOUTQ and TCP_INFO, which the pods have (Linux)")
		}
		// The owner's installation, 2026-12-01: a Bastion's kept HTTP/2 connection held an api pod for 113 s. The shutdown's
		// GOAWAY makes the client close first; the server's TLS close_notify (24 bytes) then reaches a closed socket, which
		// answers with a reset, and SIOCOUTQ keeps counting the 24 bytes on the reset socket.
		ca := tlstest.NewCA(t, "linger ca")
		certFile, keyFile := ca.Issue(t, tlstest.Options{}).Files(t, t.TempDir(), "tls")
		l, err := NewListenerTLS("client", config.ServerTLS{Certificates: pairOf(certFile, keyFile), ReloadInterval: time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		log := &holdLog{}
		s, addr := start(t, ServerConfig{Log: slog.New(log), TLS: l, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})})
		tr := &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: ca.Pool(), ServerName: "localhost"}}
		defer tr.CloseIdleConnections()
		resp, err := (&http.Client{Transport: tr}).Get("https://" + addr + "/")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.ProtoMajor != 2 {
			t.Fatalf("served over %s, want HTTP/2", resp.Proto)
		}
		begin := time.Now()
		if err := s.ShutdownBy(t.Context(), begin.Add(10*time.Second)); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begin); took > time.Second {
			t.Errorf("Shutdown took %s with an idle HTTP/2 peer, want well under the 5 s stall bound (the deadline is 10 s)", took)
		}
		// Held or not depends on whether the peer's reset arrives before or after the server closes; neither may wait.
		if got := log.ends(); got != nil && (got["reset_stalled"] != 0 || got["reset_at_bound"] != 0) {
			t.Errorf("the idle connection's hold ended by a reset: %v", got)
		}
	})

	t.Run("R-ARCH-024 a peer behind a zero window is reset at the stall bound", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("the send queue is read with SIOCOUTQ, which the pods have (Linux)")
		}
		entered, release := make(chan struct{}, 1), make(chan struct{})
		close(release)
		log := &holdLog{}
		s, addr := start(t, ServerConfig{Log: slog.New(log), Handler: bigBody(64<<10, entered, release)})
		s.stall = 200 * time.Millisecond
		c := slowPeer(t, addr)
		<-entered
		time.Sleep(50 * time.Millisecond) // the response is written and the peer's window is closed

		begin := time.Now()
		if err := s.ShutdownBy(t.Context(), begin.Add(10*time.Second)); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(begin); took < 150*time.Millisecond || took > 2*time.Second {
			t.Errorf("Shutdown took %s, want about the 200 ms stall bound (the deadline is 10 s)", took)
		}
		wantEnds(t, log, map[string]int64{"reset_stalled": 1})
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.Copy(io.Discard, c); !errors.Is(err, syscall.ECONNRESET) {
			t.Errorf("the peer saw %v, want a reset", err)
		}
	})

	t.Run("R-ARCH-024 the shutdown waits until the peer has acknowledged the bytes of a finished response", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("the send queue is read with SIOCOUTQ, which the pods have (Linux)")
		}
		const size = 1 << 20
		entered, release := make(chan struct{}, 1), make(chan struct{})
		s, addr := start(t, ServerConfig{Handler: bigBody(size, entered, release)})
		c := slowPeer(t, addr)
		<-entered

		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		begin := time.Now()
		shut := make(chan error, 1)
		go func() { shut <- s.Shutdown(ctx) }()
		close(release)

		const hold = 400 * time.Millisecond
		time.Sleep(hold)
		select {
		case err := <-shut:
			t.Fatalf("Shutdown returned after %s with %v while the peer had read nothing", time.Since(begin), err)
		default:
		}
		// The peer takes its time, then reads everything and sees a clean end.
		br := bufio.NewReader(c)
		resp, err := http.ReadResponse(br, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		n, err := io.Copy(io.Discard, resp.Body)
		if err != nil || n != size {
			t.Fatalf("read %d of %d bytes, error %v", n, size, err)
		}
		select {
		case err := <-shut:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Shutdown did not return after the peer had read the response")
		}
		if got := len(s.lingering); got != 0 {
			t.Errorf("%d connections still lingering", got)
		}
	})

	t.Run("R-ARCH-024 a peer that never reads is reset at the bound, not waited for", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("the send queue is read with SIOCOUTQ, which the pods have (Linux)")
		}
		entered, release := make(chan struct{}, 1), make(chan struct{})
		close(release)
		s, addr := start(t, ServerConfig{Handler: bigBody(1<<20, entered, release)})
		c := slowPeer(t, addr)
		<-entered

		begin := time.Now()
		err := s.ShutdownBy(t.Context(), begin.Add(300*time.Millisecond))
		took := time.Since(begin)
		if err != nil {
			t.Fatal(err)
		}
		if took < 250*time.Millisecond || took > 3*time.Second {
			t.Errorf("Shutdown took %s, want about the 300 ms bound", took)
		}
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, err = io.Copy(io.Discard, c)
		if !errors.Is(err, syscall.ECONNRESET) {
			t.Errorf("the peer saw %v, want a reset", err)
		}
	})

	t.Run("R-ARCH-024 a transfer cut at the deadline is reset at once, so the peer hears of the end", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("the reset is sent on Linux, where the pods run")
		}
		entered := make(chan struct{}, 1)
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1073741824")
			entered <- struct{}{}
			for r.Context().Err() == nil {
				if _, err := w.Write(make([]byte, 1024)); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				time.Sleep(10 * time.Millisecond)
			}
		})
		s, addr := start(t, ServerConfig{Handler: h, CommitGrace: 50 * time.Millisecond})
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: test\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		<-entered
		resp, err := http.ReadResponse(bufio.NewReader(c), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		if err := s.Shutdown(ctx); !errors.Is(err, ErrCut) {
			t.Fatalf("Shutdown returned %v, want a cut", err)
		}
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, err = io.Copy(io.Discard, resp.Body)
		if !errors.Is(err, syscall.ECONNRESET) {
			t.Errorf("the peer saw %v, want a reset", err)
		}
	})
}
