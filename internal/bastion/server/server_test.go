package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/cache"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// syncBuffer is a log sink the server and the test may both touch.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// harness is a running Bastion replica on loopback.
type harness struct {
	srv  *Server
	logs *syncBuffer
	dir  string
}

func writeTokenFile(t *testing.T, dir string) string {
	t.Helper()
	raw, err := token.Generate(token.TypeBST)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "token")
	if err := os.WriteFile(path, []byte(raw+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// signingKeyFile writes the signing key every replica needs (R-BAS-032) into dir and returns its path.
func signingKeyFile(dir string) string {
	path := filepath.Join(dir, "signing-key")
	if err := os.WriteFile(path, bytes.Repeat([]byte{5}, cache.MinKeyBytes), 0o600); err != nil {
		panic(err)
	}
	return path
}

func load(t *testing.T, file string, env ...string) (*config.BastionLoaded, error) {
	t.Helper()
	return config.LoadBastion(config.Options{
		File: "/etc/quader/quader.yaml", Environ: env, Command: config.CommandServe,
		ReadFile: func(name string) ([]byte, error) {
			if name == "/etc/quader/quader.yaml" {
				return []byte(file), nil
			}
			return nil, os.ErrNotExist
		},
	})
}

// minimal is the configuration of the acceptance of R-BAS-001: the keys of the role, the main URL, the token
// file and the signing key's file, listening on loopback with kernel-chosen ports.
func minimal(tokenFile string, extra string) string {
	return fmt.Sprintf(`
server:
  listen: 127.0.0.1:0
  ops_listen: localhost:0
  base_url: https://packages.example.com
%s
bastion:
  signing_key_file: %s
  cache:
    volume:
      dir: %s
  main:
    url: https://quader.example.com
    token_file: %s
`, extra, signingKeyFile(filepath.Dir(tokenFile)), filepath.Join(filepath.Dir(tokenFile), "cache"), tokenFile)
}

func start(t *testing.T, cfgYAML string) *harness {
	t.Helper()
	loaded, err := load(t, cfgYAML)
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	logs := &syncBuffer{}
	srv, err := New(Options{Loaded: loaded, Environ: []string{"QUADER_POD_NAME=quader-bastion-test"}, LogWriter: logs, DrainDelay: 10 * time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := srv.Start(ctx); err != nil {
		cancel()
		srv.abort()
		t.Fatalf("Start: %v\n%s", err, logs.String())
	}
	t.Cleanup(func() {
		cancel()
		if err := srv.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})
	return &harness{srv: srv, logs: logs, dir: filepath.Dir(loaded.Config.Bastion.Main.TokenFile)}
}

func get(t *testing.T, url string, header ...string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "packages.example.com" // server.base_url of the configurations below
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(b)
}

func waitReady(t *testing.T, h *harness) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !h.srv.Health().Ready() {
		if time.Now().After(deadline) {
			t.Fatalf("not ready:\n%s", h.logs.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestR_BAS_100_TheLegalPagesAreRenderedAtStartAndServedByTheWebInterface: the role renders its own chart's imprint and privacy
// notice when it starts, and its web interface serves them at its own data path, also while the replica has no catalogue to show
// (R-BAS-118); the main installation's address of them is not served (Q-BAS-342).
func TestR_BAS_100_TheLegalPagesAreRenderedAtStartAndServedByTheWebInterface(t *testing.T) {
	h := start(t, minimal(writeTokenFile(t, t.TempDir()), "ui:\n  legal:\n    imprint:\n      de: \"# Impressum\\n\\nBeispiel GmbH\"\n"))
	waitReady(t, h)
	de, en := h.srv.Legal().Pages("de"), h.srv.Legal().Pages("en")
	if de.Imprint == nil || !strings.Contains(de.Imprint.HTML, "Beispiel GmbH") || de.Imprint.Lang != "de" || de.Privacy != nil {
		t.Fatalf("de = %+v", de)
	}
	if en.Imprint == nil || en.Imprint.Lang != "de" {
		t.Fatalf("en = %+v, want the German text marked de", en)
	}
	client := "http://" + h.srv.ClientAddr().String()
	if code, _, body := get(t, client+"/ui/data/v1/legal?locale=en"); code != 200 || !strings.Contains(body, "Beispiel GmbH") ||
		!strings.Contains(body, `"lang":"de"`) {
		t.Errorf("GET /ui/data/v1/legal = %d %s", code, body)
	}
	if code, _, body := get(t, client+"/api/v1/legal?locale=de"); code != 404 || !strings.Contains(body, iface.CodeNotFound) {
		t.Errorf("GET /api/v1/legal = %d %s", code, body)
	}
}

// TestR_BAS_001_TheRoleServesItsTwoListenersAndAnswersWithItsOwnProblems: with the keys of the acceptance the
// role starts, becomes ready, and the client listener answers as the engine does: 404 not_found as
// problem details to the paths the spec names, 421 to another host, and 503 unavailable to a read that
// needs a main installation that is not reachable, in npm's shape for npm from the built-in format table (R-BAS-001, R-BAS-003,
// R-BAS-027, R-BAS-095).
func TestR_BAS_001_TheRoleServesItsTwoListenersAndAnswersWithItsOwnProblems(t *testing.T) {
	h := start(t, minimal(writeTokenFile(t, t.TempDir()), ""))
	waitReady(t, h)
	ops, client := "http://"+h.srv.OpsAddr().String(), "http://"+h.srv.ClientAddr().String()

	for _, p := range []string{"/healthz", "/readyz"} {
		if code, _, body := get(t, ops+p); code != 200 {
			t.Errorf("%s = %d %s", p, code, body)
		}
	}
	const problem = "application/problem+json"
	for path, want := range map[string]struct {
		status int
		code   string
		typ    string
	}{
		"/api/v1/system/ping": {404, iface.CodeNotFound, problem}, "/auth/oidc/corp/start": {404, iface.CodeNotFound, problem},
		"/.well-known/x": {404, iface.CodeNotFound, problem}, "/ui/data/v1/state": {503, errs.CodeNotReady, problem},
		"/api/npm/web/npm-all/lodash": {503, "unavailable", "application/json"}, "/files/web/raw/x": {503, "unavailable", problem},
	} {
		code, header, body := get(t, client+path)
		var p struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal([]byte(body), &p)
		if code != want.status || p.Code != want.code || !strings.HasPrefix(header.Get("Content-Type"), want.typ) {
			t.Errorf("GET %s = %d %s %s", path, code, header.Get("Content-Type"), body)
		}
		if header.Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s: Cache-Control %q", path, header.Get("Cache-Control"))
		}
	}
	// The registry root is a family of the Bastion: its version check without a credential is the Bastion's own 401 in the
	// distribution's shape, before any handshake (R-BAS-051).
	if code, header, _ := get(t, client+"/v2/"); code != 401 || header.Get("Docker-Distribution-Api-Version") != "registry/2.0" || header.Get("Cache-Control") != "no-store" {
		t.Errorf("GET /v2/ = %d %v", code, header)
	}
	// Another host is not this Bastion's (R-BAS-018 step 1).
	req, _ := http.NewRequest(http.MethodGet, client+"/api/npm/web/npm-all/lodash", nil)
	req.Host = "other.example.com"
	if resp, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	} else {
		resp.Body.Close()
		if resp.StatusCode != http.StatusMisdirectedRequest {
			t.Errorf("another host = %d", resp.StatusCode)
		}
	}
	// A write is refused by the Bastion itself, without the main installation (R-BAS-095).
	req, _ = http.NewRequest(http.MethodPut, client+"/api/npm/web/npm-all/x", strings.NewReader("{}"))
	req.Host = "packages.example.com"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("PUT = %d", resp.StatusCode)
	}
}

// requestRecord is the request record of path, which the server writes after its answer: the test waits for the line.
func requestRecord(t *testing.T, h *harness, path string) map[string]any {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		for line := range strings.Lines(h.logs.String()) {
			var rec map[string]any
			if json.Unmarshal([]byte(line), &rec) == nil && rec["log"] == "request" && rec["path"] == path {
				return rec
			}
		}
	}
	t.Fatalf("no request record of %s", path)
	return nil
}

// TestR_BAS_042_TheRequestLogNamesTheHostOfTheRequest: the record of the client listener names the host a request was sent to, for
// a path of the engine, a page of the web interface and a request refused because of its host; the host of X-Forwarded-Host counts
// from a trusted proxy alone. Unit, two servers on loopback, bytes.
func TestR_BAS_042_TheRequestLogNamesTheHostOfTheRequest(t *testing.T) {
	ask := func(h *harness, path, host, forwarded string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, "http://"+h.srv.ClientAddr().String()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		if forwarded != "" {
			req.Header.Set("X-Forwarded-Host", forwarded)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	direct := start(t, minimal(writeTokenFile(t, t.TempDir()), ""))
	waitReady(t, direct)
	proxied := start(t, minimal(writeTokenFile(t, t.TempDir()), "  trusted_proxies: [127.0.0.1/32]\n"))
	waitReady(t, proxied)
	for _, tc := range []struct {
		name                  string
		h                     *harness
		path, host, forwarded string
		status                int
		want                  string
	}{
		{"a path of the engine", direct, "/v2/", "Packages.example.com:443", "", 401, "packages.example.com"},
		{"a page's data", direct, "/ui/data/v1/state", "packages.example.com", "", 503, "packages.example.com"},
		{"another host", direct, "/api/npm/web/other/x", "other.example.com", "", 421, "other.example.com"},
		{"a header of a caller that is no proxy", direct, "/api/npm/web/header/x", "other.example.com", "packages.example.com", 421, "other.example.com"},
		{"a trusted proxy's header", proxied, "/v2/", "internal.example.com", "packages.example.com", 401, "packages.example.com"},
		{"a trusted proxy's other host", proxied, "/api/npm/web/other/x", "packages.example.com", "other.example.com", 421, "other.example.com"},
	} {
		if got := ask(tc.h, tc.path, tc.host, tc.forwarded); got != tc.status {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.status)
		}
		if rec := requestRecord(t, tc.h, tc.path); rec["host"] != tc.want {
			t.Errorf("%s: host %v, want %s", tc.name, rec["host"], tc.want)
		}
	}
}

// TestR_BAS_001_TheOpsListenerExportsTheBastionMetricsFromTheStart: /metrics holds every metric of the table of
// R-BAS-040 at start, the constants of the configuration, and the interface version of the Bastion.
func TestR_ARCH_005_TheBastionsClientListenerHoldsAtMostFourConnectionsPerRequestOfItsInFlightLimit(t *testing.T) {
	h := start(t, minimal(writeTokenFile(t, t.TempDir()), ""))
	if got := h.srv.client.MaxConnections(); got != 4*1024 {
		t.Errorf("client listener: connection cap %d, want %d (four times server.max_in_flight)", got, 4*1024)
	}
	if got := h.srv.ops.MaxConnections(); got != 0 {
		t.Errorf("ops listener: connection cap %d, want none", got)
	}
	before := debug.SetMemoryLimit(-1) // the replica sets its share of the 256 MiB (R-HA-036)
	t.Cleanup(func() { debug.SetMemoryLimit(before) })
	small := start(t, minimal(writeTokenFile(t, t.TempDir()), "")+"runtime:\n  memory_limit_bytes: 256MiB\n")
	if got := small.srv.client.MaxConnections(); got != 675 {
		t.Errorf("client listener with 256 MiB: connection cap %d, want the 675 its memory holds", got)
	}
}

func TestR_BAS_001_TheOpsListenerExportsTheBastionMetricsFromTheStart(t *testing.T) {
	h := start(t, minimal(writeTokenFile(t, t.TempDir()), ""))
	waitReady(t, h)
	_, _, body := get(t, "http://"+h.srv.OpsAddr().String()+"/metrics")
	for _, want := range []string{
		"quader_bastion_requests_total", "quader_bastion_main_reachable 0", "quader_bastion_answer_period_seconds 300",
		"quader_bastion_grace_period_seconds 900", "quader_bastion_token_warn_before_seconds 2.592e+06",
		fmt.Sprintf(`quader_bastion_interface_version{side="bastion"} %d`, iface.InterfaceVersion), `quader_bastion_token_reloads_total{outcome="loaded"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics lack %q", want)
		}
	}
	// A client request leaves its mark in the Bastion's own counters.
	get(t, "http://"+h.srv.ClientAddr().String()+"/api/v1/system/ping")
	_, _, body = get(t, "http://"+h.srv.OpsAddr().String()+"/metrics")
	if !strings.Contains(body, `quader_bastion_refused_total{reason="not_served"} 1`) {
		t.Errorf("not_served not counted:\n%s", grepLines(body, "quader_bastion_refused_total"))
	}
}

// TestR_BAS_006_AMalformedTokenFileStopsStartup: at start the token file is read with R-AUTH-022's syntax and
// checksum; a defect stops startup, names the file and never shows the content.
func TestR_BAS_006_AMalformedTokenFileStopsStartup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	secret := "qdr_bst_" + strings.Repeat("A", 49)
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := load(t, minimal(path, ""))
	if err != nil {
		t.Fatal(err)
	}
	_, err = New(Options{Loaded: loaded, LogWriter: &syncBuffer{}})
	if err == nil || !strings.Contains(err.Error(), "bastion.main.token_file") || !strings.Contains(err.Error(), path) {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("the error shows the token: %v", err)
	}
	loaded, _ = load(t, minimal(filepath.Join(dir, "missing"), ""))
	if _, err = New(Options{Loaded: loaded, LogWriter: &syncBuffer{}}); err == nil {
		t.Fatal("a missing token file did not stop startup")
	}
	// The same token written in a wrong prefix is refused too.
	if err := os.WriteFile(path, []byte(strings.Replace(secret, "bst", "pat", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = New(Options{Loaded: loaded, LogWriter: &syncBuffer{}}); err == nil {
		t.Fatal("a token of another type did not stop startup")
	}
}

// TestR_BAS_040_StaticAuthenticationProtectsTheMetricsAndLeavesTheProbesOpen: with metrics.auth static the ops listener answers
// /metrics to the bearer token of the file alone, read at every scrape, and the probes to everyone. In process, milliseconds.
func TestR_BAS_040_StaticAuthenticationProtectsTheMetricsAndLeavesTheProbesOpen(t *testing.T) {
	dir := t.TempDir()
	tokenFile := filepath.Join(dir, "metrics-token")
	writeToken := func(v string) {
		if err := os.WriteFile(tokenFile, []byte(v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeToken("scrape-1")
	h := start(t, minimal(writeTokenFile(t, dir), "metrics:\n  auth: static\n  bearer_token_file: "+tokenFile+"\n"))
	waitReady(t, h)
	ops := "http://" + h.srv.OpsAddr().String()
	code, hd, body := get(t, ops+"/metrics")
	if code != http.StatusUnauthorized || !strings.HasPrefix(hd.Get("WWW-Authenticate"), "Bearer") || strings.Contains(body, "quader_") {
		t.Errorf("/metrics without the token = %d %v %.80q", code, hd, body)
	}
	if code, _, _ := get(t, ops+"/metrics", "Authorization", "Bearer other"); code != http.StatusUnauthorized {
		t.Errorf("/metrics with another token = %d", code)
	}
	if code, _, body := get(t, ops+"/metrics", "Authorization", "Bearer scrape-1"); code != 200 || !strings.Contains(body, "quader_bastion_") {
		t.Errorf("/metrics with the token = %d %.80q", code, body)
	}
	writeToken("scrape-2")
	if code, _, _ := get(t, ops+"/metrics", "Authorization", "Bearer scrape-2"); code != 200 {
		t.Errorf("/metrics with the replaced token = %d", code)
	}
	for _, probe := range []string{"/healthz", "/readyz"} {
		if code, _, body := get(t, ops+probe); code != 200 {
			t.Errorf("%s without a token = %d %s", probe, code, body)
		}
	}
}

// TestR_BAS_032_ATooShortSigningKeyStopsStartup: the key of the signed entries is at least 32 bytes.
func TestR_BAS_032_ATooShortSigningKeyStopsStartup(t *testing.T) {
	dir := t.TempDir()
	loaded, err := load(t, minimal(writeTokenFile(t, dir), ""))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(loaded.Config.Bastion.SigningKeyFile, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Options{Loaded: loaded, LogWriter: &syncBuffer{}}); err == nil || !strings.Contains(err.Error(), "signing_key_file") {
		t.Fatalf("error = %v", err)
	}
}

// TestR_BAS_044_TLSMaterialIsServedAndReloadedWithoutARestart: the client and the ops listener serve TLS from
// server.tls, and a rotated pair serves the next handshake (R-BAS-044, R-ARCH-035); a plaintext request's broken handshake leaves no
// line at the role's log level (R-BAS-042).
func TestR_BAS_044_TLSMaterialIsServedAndReloadedWithoutARestart(t *testing.T) {
	ca := tlstest.NewCA(t, "bastion test ca")
	dir := t.TempDir()
	certFile, keyFile := ca.Issue(t, tlstest.Options{Serial: big.NewInt(11)}).Files(t, dir, "tls")
	tlsYAML := fmt.Sprintf("  tls:\n    reload_interval: 1s\n    certificates:\n      - cert_file: %s\n        key_file: %s\n", certFile, keyFile)
	h := start(t, minimal(writeTokenFile(t, dir), tlsYAML))
	waitReady(t, h)

	serial := func(addr string) int64 {
		c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
			DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: ca.Pool(), MinVersion: tls.VersionTLS12},
		}}
		resp, err := c.Get("https://" + addr + "/healthz")
		if err != nil {
			t.Fatalf("https://%s: %v", addr, err)
		}
		defer resp.Body.Close()
		return resp.TLS.PeerCertificates[0].SerialNumber.Int64()
	}
	if s := serial(h.srv.OpsAddr().String()); s != 11 {
		t.Fatalf("ops serial = %d", s)
	}
	if s := serial(h.srv.ClientAddr().String()); s != 11 {
		t.Fatalf("client serial = %d", s)
	}
	if resp, err := (&http.Client{Timeout: 2 * time.Second}).Get("http://" + h.srv.ClientAddr().String() + "/"); err == nil {
		resp.Body.Close()
		if resp.StatusCode == 404 && resp.Header.Get("X-Request-Id") != "" {
			t.Error("plaintext reached the TLS client listener")
		}
	}
	// The plaintext request broke the client listener's handshake: a DEBUG line below the role's level, never a WARN with the
	// client's address (Q-OPS-493).
	time.Sleep(50 * time.Millisecond)
	if l := grepLines(h.logs.String(), "TLS handshake error"); l != "" {
		t.Errorf("the broken handshake is logged at the role's level: %s", l)
	}
	ca.Issue(t, tlstest.Options{Serial: big.NewInt(12)}).Write(t, certFile, keyFile)
	deadline := time.Now().Add(10 * time.Second)
	for serial(h.srv.ClientAddr().String()) != 12 {
		if time.Now().After(deadline) {
			t.Fatal("the rotated certificate is not served")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if s := serial(h.srv.OpsAddr().String()); s != 12 {
		t.Errorf("ops serial after rotation = %d", s)
	}
}

func grepLines(s, sub string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
