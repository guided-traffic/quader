package httpserver

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

func TestStallDeadlineOverHTTP2(t *testing.T) {
	const stall = 300 * time.Millisecond
	client := func(ca *tlstest.CA) *http.Client {
		tr := &http.Transport{
			ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: ca.Pool()},
			HTTP2: &http.HTTP2Config{MaxReceiveBufferPerStream: 64 << 10},
		}
		t.Cleanup(tr.CloseIdleConnections)
		return &http.Client{Transport: tr}
	}
	for _, tc := range []struct {
		name, method string
		body         io.Reader
	}{
		{"an upload whose post-body work outlasts the stall timeout", http.MethodPost, strings.NewReader("abc")},
		{"a request without a body whose first byte outlasts the stall timeout", http.MethodGet, nil},
	} {
		t.Run("R-ARCH-005 over HTTP/2 "+tc.name+" keeps its stream and its request context", func(t *testing.T) {
			type outcome struct {
				proto string
				err   error
			}
			got := make(chan outcome, 1)
			_, addr, ca := h2ServerStall(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				time.Sleep(3 * stall)
				got <- outcome{r.Proto, r.Context().Err()}
				_, _ = w.Write([]byte("ok"))
			}), stall)
			req, _ := http.NewRequest(tc.method, "https://"+addr+"/", tc.body)
			resp, err := client(ca).Do(req)
			if err != nil {
				t.Fatalf("the client saw %v, want a response", err)
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			o := <-got
			if o.proto != "HTTP/2.0" || o.err != nil || resp.StatusCode != 200 || string(b) != "ok" {
				t.Fatalf("proto %s, context %v, status %d, body %q; want HTTP/2.0, a live context and 200 \"ok\"", o.proto, o.err, resp.StatusCode, b)
			}
		})
	}

	t.Run("R-ARCH-005 over HTTP/2 a client that reads nothing after the handler returned has its stream reset within the stall timeout, and the connection stays usable", func(t *testing.T) {
		// The client's stream window is 64 KiB. The handler fills it with one write and leaves 1 KiB in
		// net/http's buffer, which can only be sent once the client reads: that is the rest of a
		// response written after the handler returned. A client that reads nothing is cut by the
		// write deadline armed at the handler's return; without it the read below completes. The window
		// fits the sockets' buffers, so the connection never waits and its own bound does not end it.
		const window = 64 << 10
		_, addr, ca := h2ServerStall(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/ok" {
				_, _ = w.Write([]byte("ok"))
				return
			}
			_, _ = w.Write(make([]byte, window))
			_, _ = w.Write(make([]byte, 1024))
		}), stall)
		c := client(ca)
		resp, err := c.Get("https://" + addr + "/big")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		time.Sleep(4 * stall) // reads nothing; the armed deadline expires
		n, err := io.Copy(io.Discard, resp.Body)
		if err == nil {
			t.Fatalf("read all %d bytes of a response the client did not read for %v, want the stream reset", n, 4*stall)
		}
		if !strings.Contains(err.Error(), "INTERNAL_ERROR") {
			t.Fatalf("the read ended with %v after %d bytes, want the stream reset with INTERNAL_ERROR", err, n)
		}
		resp2, err := c.Get("https://" + addr + "/ok")
		if err != nil {
			t.Fatalf("the connection is not usable after the reset: %v", err)
		}
		b, _ := io.ReadAll(resp2.Body)
		resp2.Body.Close()
		if string(b) != "ok" {
			t.Fatalf("body %q", b)
		}
	})
}

// R-ARCH-005: the stall timeout bounds a write the client does not take, never the pause between two writes, over HTTP/1.1 and HTTP/2; a
// deadline a handler sets itself holds for its next write where it is the earlier one. Loopback, a stall timeout of 300 ms; what a client
// does not read never leaves the server. The case of the whole connection takes up to 5 s more, the time
// crypto/tls gives its last alert.
func TestR_ARCH_005_TheStallTimeoutBoundsAWriteAndNoPause(t *testing.T) {
	const stall = 300 * time.Millisecond
	// ask sends a GET to h and returns the response's body unread, closed at the test's end: over HTTP/2 with a window of 64 KiB, over HTTP/1.1 with a small receive buffer.
	ask := func(t *testing.T, proto string, stall time.Duration, h http.HandlerFunc) io.Reader {
		t.Helper()
		var (
			c   *http.Client
			url string
		)
		if proto == "HTTP/2.0" {
			_, addr, ca := h2ServerStall(t, h, stall)
			tr := &http.Transport{
				ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: ca.Pool()},
				HTTP2: &http.HTTP2Config{MaxReceiveBufferPerStream: 64 << 10},
			}
			t.Cleanup(tr.CloseIdleConnections)
			c, url = &http.Client{Transport: tr}, "https://"+addr
		} else {
			_, addr := start(t, ServerConfig{Handler: h, StallTimeout: stall})
			tr := &http.Transport{DialContext: func(ctx context.Context, network, a string) (net.Conn, error) {
				conn, err := (&net.Dialer{}).DialContext(ctx, network, a)
				if err == nil {
					_ = conn.(*net.TCPConn).SetReadBuffer(4096)
				}
				return conn, err
			}}
			t.Cleanup(tr.CloseIdleConnections)
			c, url = &http.Client{Transport: tr}, "http://"+addr
		}
		resp, err := c.Get(url + "/")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		if resp.Proto != proto {
			t.Fatalf("the response is %s, want %s", resp.Proto, proto)
		}
		return resp.Body
	}

	t.Run("HTTP/2.0 a pause of the server between two writes", func(t *testing.T) {
		t.Parallel()
		body := ask(t, "HTTP/2.0", stall, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(make([]byte, 1024))
			w.(http.Flusher).Flush()
			time.Sleep(3 * stall)
			_, _ = w.Write(make([]byte, 1024))
		})
		if n, err := io.Copy(io.Discard, body); n != 2048 || err != nil {
			t.Fatalf("the client read %d bytes and %v, want 2048", n, err)
		}
	})

	for _, c := range []struct {
		proto, name string
		stall, own  time.Duration
	}{
		{"HTTP/2.0", "the server's deadline", stall, 0},
		{"HTTP/2.0", "the handler's earlier deadline", time.Minute, stall},
		{"HTTP/1.1", "the handler's earlier deadline", time.Minute, stall},
	} {
		t.Run(c.proto+" a client that stops reading in the middle of a write is cut at "+c.name, func(t *testing.T) {
			t.Parallel()
			type end struct {
				after time.Duration
				err   error
			}
			ended := make(chan end, 1)
			ask(t, c.proto, c.stall, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("x"))
				w.(http.Flusher).Flush()
				if c.own > 0 {
					if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(c.own)); err != nil {
						t.Error(err)
					}
				}
				began := time.Now()
				_, err := w.Write(make([]byte, 8<<20)) // more than the buffers of a loopback connection hold
				ended <- end{time.Since(began), err}
			})
			select {
			case e := <-ended:
				if e.err == nil || e.after < stall/2 {
					t.Errorf("the write ended with %v after %v, want it cut after %v", e.err, e.after, stall)
				}
			case <-time.After(20 * time.Second):
				t.Fatal("the write of a client that reads nothing was not cut")
			}
		})
	}

	t.Run("HTTP/2.0 a client that reads nothing of its connection is cut as well", func(t *testing.T) {
		t.Parallel()
		held := &unreadConn{closed: make(chan struct{})}
		full := make(chan struct{})
		ended := make(chan error, 1)
		_, addr, ca := h2ServerStall(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			<-full
			_, err := w.Write(make([]byte, 8<<20))
			ended <- err
		}), stall)
		const window = 16 << 20 // the windows of HTTP/2 stop no byte
		tr := &http.Transport{
			ForceAttemptHTTP2: true,
			HTTP2:             &http.HTTP2Config{MaxReceiveBufferPerStream: window, MaxReceiveBufferPerConnection: window},
			DialTLSContext: func(ctx context.Context, network, a string) (net.Conn, error) {
				raw, err := (&net.Dialer{}).DialContext(ctx, network, a)
				if err != nil {
					return nil, err
				}
				_ = raw.(*net.TCPConn).SetReadBuffer(4096)
				held.Conn = raw
				c := tls.Client(held, &tls.Config{RootCAs: ca.Pool(), NextProtos: []string{"h2"}, ServerName: "127.0.0.1"})
				return c, c.HandshakeContext(ctx)
			},
		}
		t.Cleanup(tr.CloseIdleConnections)
		resp, err := (&http.Client{Transport: tr}).Get("https://" + addr + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		defer held.Close()
		if resp.ProtoMajor != 2 {
			t.Fatalf("the response is %s", resp.Proto)
		}
		held.unread.Store(true)
		close(full)
		select {
		case err := <-ended:
			if err == nil {
				t.Fatal("the write ended whole")
			}
		case <-time.After(20 * time.Second):
			t.Fatal("the write to a connection that takes no byte was not cut")
		}
	})

	t.Run("a handler's deadline is its next write's, and none stays after a write", func(t *testing.T) {
		rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		w := &stallWriter{ResponseWriter: rec, stall: time.Minute}
		rc := http.NewResponseController(w)
		began := time.Now()
		write := func() { _, _ = w.Write([]byte("x")) }
		_ = rc.SetWriteDeadline(began.Add(time.Second))
		write()
		write()
		_ = rc.SetWriteDeadline(began.Add(time.Hour))
		write()
		_ = rc.Flush()
		var got []time.Duration
		for _, d := range rec.writes {
			if d.IsZero() {
				got = append(got, 0)
				continue
			}
			got = append(got, d.Sub(began).Truncate(time.Second))
		}
		if want := []time.Duration{time.Second, 0, time.Minute, 0, time.Minute, 0, time.Minute, 0}; !slices.Equal(got, want) {
			t.Fatalf("the deadlines are %v from the start, want %v", got, want)
		}
	})
	t.Run("the answer to a request whose body was not read goes out under a deadline of its own", func(t *testing.T) {
		s, err := NewServer(ServerConfig{StallTimeout: time.Hour})
		if err != nil {
			t.Fatal(err)
		}
		rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("abc"))
		s.track(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) })).ServeHTTP(rec, r)
		var armed []bool
		for _, d := range rec.writes {
			armed = append(armed, !d.IsZero())
		}
		// The wait for the body, the write and its end, the flush and its end, the handler's return.
		if want := []bool{true, true, false, true, false, true}; !slices.Equal(armed, want) || !rec.Flushed {
			t.Fatalf("the write deadlines are armed %v, want %v and the answer flushed", armed, want)
		}
	})
	t.Run("a handler's deadline holds without one of the server's", func(t *testing.T) {
		rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		w := &stallWriter{ResponseWriter: rec}
		until := time.Now().Add(time.Second)
		_ = http.NewResponseController(w).SetWriteDeadline(until)
		_, _ = w.Write([]byte("x"))
		_, _ = w.Write([]byte("x"))
		if !slices.Equal(rec.writes, []time.Time{until, {}}) {
			t.Fatalf("the deadlines are %v, want the handler's and its end", rec.writes)
		}
	})
}

// unreadConn is a client's connection that reads nothing more once unread is set.
type unreadConn struct {
	net.Conn
	unread atomic.Bool
	once   sync.Once
	closed chan struct{}
}

func (c *unreadConn) Read(p []byte) (int, error) {
	if c.unread.Load() {
		<-c.closed
		return 0, net.ErrClosed
	}
	return c.Conn.Read(p)
}

func (c *unreadConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

// closeConn tells when the server closes the connection.
type closeConn struct {
	net.Conn
	once   sync.Once
	closed chan struct{}
}

func (c *closeConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

type closeListener struct {
	net.Listener
	closed chan struct{}
}

func (l *closeListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &closeConn{Conn: c, closed: l.closed}, nil
}

func TestStallDeadlineCutsAClientThatNeverReads(t *testing.T) {
	t.Run("R-ARCH-005 a client that pipelines requests and reads nothing is cut after the stall timeout, also for what net/http writes after the handler returned", func(t *testing.T) {
		const stall = 300 * time.Millisecond
		s, err := NewServer(ServerConfig{Name: "test", Addr: "127.0.0.1:0", StallTimeout: stall, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(strings.Repeat("x", 1024))) // buffered by net/http, written after the handler returns
		})})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Bind(); err != nil {
			t.Fatal(err)
		}
		closed := make(chan struct{})
		s.ln = &closeListener{Listener: s.ln, closed: closed}
		go func() { _ = s.Serve() }()
		t.Cleanup(func() { _ = s.Close() })
		c, err := net.Dial("tcp", s.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.(*net.TCPConn).SetReadBuffer(4096)
		go func() {
			w := bufio.NewWriter(c)
			for range 20000 {
				fmt.Fprint(w, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
			}
			_ = w.Flush()
		}()
		select {
		case <-closed:
		case <-time.After(time.Minute): // only the failure waits this long: without the armed deadline nothing cuts the connection
			t.Fatal("the connection of a client that reads nothing was not closed")
		}
	})
}
