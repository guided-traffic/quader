package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// syncBuffer is the process's standard error, read while the server writes.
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

// TestR_ARCH_039_TheServerStartsOnATemporaryCertificate: the command builds the release's site, serves it and the probes with
// TLS from the mounted pair, shows the imprint of its file, takes a renewed certificate without a restart, logs no client address,
// and stops on its context.
func TestR_ARCH_039_TheServerStartsOnATemporaryCertificate(t *testing.T) {
	dir := t.TempDir()
	ca := tlstest.NewCA(t, "docs-test")
	cert, key := ca.Issue(t, tlstest.Options{}).Files(t, dir, "tls")
	imprint := filepath.Join(dir, "imprint.md")
	if err := os.WriteFile(imprint, []byte("# Impressum\n\nExample Operations GmbH\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var stderr syncBuffer
	got := make(chan addrs, 1)
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{
			"--listen", "127.0.0.1:0", "--ops-listen", "127.0.0.1:0", "--tls-cert", cert, "--tls-key", key,
			"--tls-reload-interval", "1s", "--imprint-file", imprint, "--url", "https://docs.example.com/", "--shutdown-delay", "0",
		},
			&stderr, func(a addrs) { got <- a })
	}()
	var a addrs
	select {
	case a = <-got:
	case err := <-done:
		t.Fatalf("run ended: %v\n%s", err, stderr.String())
	case <-time.After(30 * time.Second):
		t.Fatal("no start within 30 s")
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: ca.Pool(), ServerName: "localhost"}}}
	fetch := func(url string) (status int, header http.Header, body string) {
		t.Helper()
		res, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header, string(b)
	}
	for path, want := range map[string]int{"/": 200, "/operate/installation": 200, "/imprint": 200, "/privacy": 404, "/no/such/page": 404, "/sitemap.xml": 200} {
		status, header, body := fetch("https://" + a.site + path)
		if status != want {
			t.Errorf("%s: %d, want %d", path, status, want)
		}
		if header.Get("Set-Cookie") != "" {
			t.Errorf("%s sets a cookie", path)
		}
		if path == "/imprint" && !strings.Contains(body, "<h1>Impressum</h1>") {
			t.Errorf("the imprint page:\n%s", body)
		}
	}
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 200, "/": 404} {
		if status, _, _ := fetch("https://" + a.ops + path); status != want {
			t.Errorf("ops %s: %d, want %d", path, status, want)
		}
	}
	// A renewed pair serves new handshakes within the interval, without a restart.
	renewed := ca.Issue(t, tlstest.Options{})
	renewed.Write(t, cert, key)
	deadline := time.Now().Add(10 * time.Second)
	for {
		conn, err := tls.Dial("tcp", a.site, &tls.Config{RootCAs: ca.Pool(), ServerName: "localhost"})
		if err != nil {
			t.Fatal(err)
		}
		serial := conn.ConnectionState().PeerCertificates[0].SerialNumber
		_ = conn.Close()
		if serial.Cmp(renewed.Cert.SerialNumber) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the renewed certificate is not served after 10 s")
		}
		time.Sleep(200 * time.Millisecond)
	}
	// A handshake that fails is logged without the peer's address.
	if conn, err := tls.Dial("tcp", a.site, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS11}); err == nil { // #nosec G402 -- a handshake the server must refuse
		_ = conn.Close()
		t.Error("a TLS 1.1 handshake was accepted")
	}
	// The client sees the refusal before the server's connection goroutine logs it: wait for the line before the stop.
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(stderr.String(), "handshake error from a client:") && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no stop within 20 s")
	}
	logs := stderr.String()
	for _, want := range []string{`"msg":"serving the documentation"`, `"path":"/imprint"`, `"msg":"stopped"`, "handshake error from a client:"} {
		if !strings.Contains(logs, want) {
			t.Errorf("the log lacks %s:\n%s", want, logs)
		}
	}
	// The listeners are bound to 127.0.0.1, so the address appears in the start line; no other line may name it.
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, "127.0.0.1") && !strings.Contains(line, `"msg":"serving the documentation"`) {
			t.Errorf("a line keeps a client address: %s", line)
		}
	}
}

func TestR_ARCH_039_TheFlagsRequireTLSUnlessAPlainRunIsAsked(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"--tls-cert", "c.pem"},
		{"--plain-http", "--tls-cert", "c.pem", "--tls-key", "k.pem"},
		{"--plain-http", "--tls-reload-interval", "10ms"},
		{"--plain-http", "extra"},
	} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
	if o, err := parse([]string{"--plain-http"}, io.Discard); err != nil || o.listen != ":8443" || o.opsListen != ":8081" || o.base != "/" {
		t.Errorf("defaults: %+v, %v", o, err)
	}
}
