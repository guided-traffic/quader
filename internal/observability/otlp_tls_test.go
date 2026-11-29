package observability

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/tlsfiles"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// TestR_OPS_018_ARotatedCollectorCAIsTrustedWithoutARestart: the trace exporter's TLS configuration verifies the collector against
// tracing.ca_file as it is at the handshake. A collector whose CA is not in the file is refused, the next handshake after the file
// names its CA succeeds, and a certificate of the trusted CA for another host name is refused. Data: three certificates.
func TestR_OPS_018_ARotatedCollectorCAIsTrustedWithoutARestart(t *testing.T) {
	oldCA, newCA := tlstest.NewCA(t, "old collector ca"), tlstest.NewCA(t, "new collector ca")
	caFile := filepath.Join(t.TempDir(), "ca.crt")
	tlstest.WriteFile(t, caFile, oldCA.PEM)

	collector := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	collector.TLS = &tls.Config{Certificates: []tls.Certificate{newCA.Issue(t, tlstest.Options{DNSNames: []string{"localhost"}}).TLS}}
	collector.StartTLS()
	defer collector.Close()
	wrongName := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	wrongName.TLS = &tls.Config{Certificates: []tls.Certificate{newCA.Issue(t, tlstest.Options{DNSNames: []string{"other.example"}, IPs: []net.IP{}}).TLS}}
	wrongName.StartTLS()
	defer wrongName.Close()

	var mu sync.Mutex
	now := time.Now()
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	roots := tlsfiles.New(tlsfiles.Spec{CAFiles: []string{caFile}}, tlsfiles.Labels{Kind: tlsfiles.KindTracing}, tlsfiles.WithClock(clock))
	if err := roots.Loaded(); err != nil {
		t.Fatal(err)
	}
	get := func(srv *httptest.Server) error {
		c := &http.Client{Transport: &http.Transport{TLSClientConfig: collectorTLS(roots), DisableKeepAlives: true}, Timeout: 5 * time.Second}
		resp, err := c.Get(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1))
		if resp != nil {
			_ = resp.Body.Close()
		}
		return err
	}
	if err := get(collector); err == nil {
		t.Fatal("a collector of a CA not in the file was trusted")
	}
	tlstest.WriteFile(t, caFile, newCA.PEM)
	mu.Lock()
	now = now.Add(2 * time.Second)
	mu.Unlock()
	if err := get(collector); err != nil {
		t.Fatalf("the rotated CA is not trusted: %v", err)
	}
	if err := get(wrongName); err == nil {
		t.Fatal("a certificate for another host name was trusted")
	}
}
