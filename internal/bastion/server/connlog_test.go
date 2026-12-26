package server

import (
	"bytes"
	"crypto/tls"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/tlsfiles"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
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

// TestR_BAS_042_ARefusedClientCertificateIsCountedAndItsLineKeepsItsForm: the listener reads net/http's line for its counter and hands it
// on, so the Bastion still writes it at DEBUG without the address. One handshake on the loopback without a certificate.
func TestR_BAS_042_ARefusedClientCertificateIsCountedAndItsLineKeepsItsForm(t *testing.T) {
	var out lockedBuffer
	reg := prometheus.NewRegistry()
	m, err := tlsfiles.NewMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	ca, dir := tlstest.NewCA(t, "ca"), t.TempDir()
	cert, key := ca.Issue(t, tlstest.Options{}).Files(t, dir, "tls")
	l, err := httpserver.NewListenerTLS("client", config.ServerTLS{
		Certificates: []config.TLSCertificate{{CertFile: cert, KeyFile: key}}, ClientCAFile: ca.WriteCA(t, dir, "ca.crt"),
		ClientAuth: config.ClientAuthRequire, ReloadInterval: time.Hour,
	}, tlsfiles.WithMetrics(m))
	if err != nil {
		t.Fatal(err)
	}
	lines := connLines{log: slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	srv, err := httpserver.NewServer(httpserver.ServerConfig{
		Name: "client", Addr: "127.0.0.1:0", Handler: http.NotFoundHandler(), TLS: l, ErrorLog: log.New(lines, "", 0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Bind(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve() }()
	defer func() { _ = srv.Close() }()

	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: ca.Pool(), ServerName: "localhost", MinVersion: tls.VersionTLS12}}}
	if resp, err := c.Get("https://" + srv.Addr().String() + "/"); err == nil {
		_ = resp.Body.Close()
		t.Fatal("a client without a certificate was admitted")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "TLS handshake error") && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := out.String(); !strings.Contains(got, `"level":"DEBUG"`) ||
		!strings.Contains(got, `"detail":"http: TLS handshake error from a client: tls: client didn't provide a certificate"`) {
		t.Errorf("the line: %s", got)
	}
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	counted := map[string]float64{}
	for _, f := range families {
		if f.GetName() == tlsfiles.FamilyClientRefused {
			for _, series := range f.GetMetric() {
				counted[series.GetLabel()[1].GetValue()] = series.GetCounter().GetValue()
			}
		}
	}
	if counted[tlsfiles.RefusedNone] != 1 || counted[tlsfiles.RefusedUnknownCA] != 0 {
		t.Errorf("counted by reason: %v", counted)
	}
}
