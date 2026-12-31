package server

import (
	"bytes"
	"crypto/tls"
	"log"
	"log/slog"
	"math/big"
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
// on, so the Bastion writes it without the address: a handshake without a certificate at DEBUG, one whose certificate it refuses at WARN
// with the reason, its own (a name) as Go's (another authority). Three handshakes on the loopback; milliseconds.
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
		ClientAuth: config.ClientAuthRequire, ClientDNSNames: []string{"*.partners.example"}, ReloadInterval: time.Hour,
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

	for i, h := range []struct {
		name, level string
		leaf        *tlstest.Leaf
		detail      []string
	}{
		{"no certificate", "DEBUG", nil, []string{"tls: client didn't provide a certificate"}},
		{"another authority", "WARN", tlstest.NewCA(t, "other").Issue(t, tlstest.Options{DNSNames: []string{"a.partners.example"}}), []string{"unknown authority"}},
		{"another name", "WARN", ca.Issue(t, tlstest.Options{DNSNames: []string{"a.other.example"}, Serial: big.NewInt(0xbeef)}), []string{"a.other.example", "serial beef"}},
	} {
		conf := &tls.Config{RootCAs: ca.Pool(), ServerName: "localhost", MinVersion: tls.VersionTLS12}
		if h.leaf != nil {
			// Handed over whatever authorities the listener names.
			conf.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &h.leaf.TLS, nil }
		}
		c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: conf, DisableKeepAlives: true}}
		if resp, err := c.Get("https://" + srv.Addr().String() + "/"); err == nil {
			_ = resp.Body.Close()
			t.Fatalf("%s: the client was admitted", h.name)
		}
		var all []string
		for deadline := time.Now().Add(5 * time.Second); len(all) <= i && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			all = strings.Split(strings.TrimSpace(out.String()), "\n")
			if all[0] == "" {
				all = nil
			}
		}
		if len(all) != i+1 {
			t.Fatalf("%s: %d lines, want one more than before: %q", h.name, len(all), all)
		}
		for _, want := range append(h.detail, `"level":"`+h.level+`"`, `"detail":"http: TLS handshake error from a client: `) {
			if !strings.Contains(all[i], want) {
				t.Errorf("%s: the line holds no %q: %s", h.name, want, all[i])
			}
		}
		if strings.Contains(all[i], "127.0.0.1") {
			t.Errorf("%s: the line names the address: %s", h.name, all[i])
		}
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
	if counted[tlsfiles.RefusedNone] != 1 || counted[tlsfiles.RefusedUnknownCA] != 1 || counted[tlsfiles.RefusedName] != 1 {
		t.Errorf("counted by reason: %v", counted)
	}
}
