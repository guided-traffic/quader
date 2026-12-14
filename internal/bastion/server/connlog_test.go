package server

import (
	"bytes"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// lockedBuffer is a buffer two goroutines write and read.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// TestR_BAS_042_ABrokenTLSHandshakeIsLoggedAtDebugWithoutTheAddress: a client that breaks off the TLS handshake of the client listener
// is one DEBUG line without its address (Q-OPS-493); net/http's other lines stay WARN, also without the address. A TLS server of the
// standard library on the loopback, one connection that sends a line of plain text.
func TestR_BAS_042_ABrokenTLSHandshakeIsLoggedAtDebugWithoutTheAddress(t *testing.T) {
	var out lockedBuffer
	lines := connLines{log: slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	srv := httptest.NewUnstartedServer(http.NotFoundHandler())
	srv.Config.ErrorLog = log.New(lines, "", 0)
	srv.StartTLS()
	defer srv.Close()

	c, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	peer := c.LocalAddr().String()
	_, _ = c.Write([]byte("GET / HTTP/1.1\r\n\r\n"))
	_ = c.Close()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "TLS handshake error") {
		if time.Now().After(deadline) {
			t.Fatalf("no handshake line: %q", out.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	got := out.String()
	host, _, _ := net.SplitHostPort(peer)
	if !strings.Contains(got, `"level":"DEBUG"`) || !strings.Contains(got, "TLS handshake error from a client:") || strings.Contains(got, peer) ||
		strings.Contains(got, host+":") {
		t.Fatalf("the handshake line: %s", got)
	}

	_, _ = lines.Write([]byte("http: panic serving 203.0.113.7:51234: boom\n"))
	if last := out.String()[len(got):]; !strings.Contains(last, `"level":"WARN"`) || !strings.Contains(last, "panic serving a client: boom") ||
		strings.Contains(last, "203.0.113.7") {
		t.Fatalf("another line: %s", last)
	}
}
