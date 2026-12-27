package app

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
)

// packageRoutes stands in for the package formats that do not exist yet: one
// generic route of the packages family.
func packageRoutes(r *httpserver.Router) {
	r.HandleFunc("GET /api/npm/{projectKey}/{repoKey}/{rest...}", func(w http.ResponseWriter, req *http.Request) {
		info := httpserver.InfoFrom(req.Context())
		_ = json.NewEncoder(w).Encode(map[string]string{
			"endpoint": httpserver.EndpointFrom(req.Context()).Name(), "base": info.BaseURL, "root": httpserver.RootRepository(req.Context()).String(),
		})
	})
	holdRoutes(r)
}

func startEndpoints(t *testing.T, role string, extra map[string]string) *harness {
	t.Helper()
	env := baseEnv(t, extra)
	loaded := loadCfg(t, role, env)
	logs := &syncBuffer{}
	a, err := New(Options{Loaded: loaded, Role: role, Environ: env, LogWriter: logs, Extra: packageRoutes, SkipInfrastructure: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &harness{app: a, cancel: cancel, logs: logs, done: make(chan error, 1)}
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.Started():
	case err := <-a.fatal:
		t.Fatalf("start-up failed: %v\n%s", err, logs.String())
	case <-time.After(startGuard):
		t.Fatalf("not started\n%s", logs.String())
	}
	h.ops = "http://" + a.OpsAddr().String()
	t.Cleanup(func() {
		cancel()
		_ = a.Shutdown(context.WithoutCancel(ctx))
	})
	return h
}

// endpointsJSON configures the endpoint customers. The routing tests send no
// credential, so the endpoint admits anonymous requests; a further endpoint
// refuses them by default (R-EP-010 item 4), which
// TestEndpointRefusesAnonymousByDefault covers.
func endpointsJSON(listen string, more string) string {
	return fmt.Sprintf(`{"customers":{"listen":%q,"base_url":"https://packages.example.com","hosts":["pkgs.example.org"],"wildcard_host":"*.registry.example.com","host_roots":{"pkgs.example.org":"web/docker-hub"},"auth":{"anonymous":true}%s}}`, listen, more)
}

// sameRefusal checks that every path answers a request without a credential with one and the same 401.
func sameRefusal(t *testing.T, addr, host string, paths ...string) {
	t.Helper()
	var want string
	for _, p := range paths {
		code, body := hostGet(t, addr, host, p)
		var pr map[string]any
		_ = json.Unmarshal([]byte(body), &pr)
		if code != 401 || pr["code"] != "credentials_required" {
			t.Errorf("%s: %d %s", p, code, body)
		}
		delete(pr, "instance")
		delete(pr, "requestId")
		b, _ := json.Marshal(pr)
		if want == "" {
			want = string(b)
		} else if string(b) != want {
			t.Errorf("%s: body %s differs from the first path's %s", p, b, want)
		}
	}
}

func TestEndpointRefusesAnonymousByDefault(t *testing.T) {
	h := startEndpoints(t, "web", map[string]string{
		"QUADER_SERVER_ENDPOINTS": fmt.Sprintf(`{"default":{"auth":{"anonymous":false}},"customers":{"listen":%q,"base_url":"https://packages.example.com"}}`, anyPort),
	})
	t.Run("R-EP-010 R-EP-005 a further endpoint answers every request without a credential with the same 401", func(t *testing.T) {
		sameRefusal(t, h.app.EndpointAddr("customers"), "packages.example.com",
			"/does-not-exist", "/ui/", "/auth/oidc/corp/start", "/api/v1/auth/login-options", "/api/v1/system/ping", "/api/npm/it/npm-customers/")
	})
	t.Run("R-EP-010 R-AUTH-037 the closed default endpoint opens its sign-in and nothing else", func(t *testing.T) {
		def := h.app.EndpointAddr("default")
		for _, p := range []string{"/", "/ui/", "/auth/oidc/corp/start", "/api/v1/auth/login-options"} {
			if code, body := hostGet(t, def, "quader.test", p); code == 401 {
				t.Errorf("%s: %d %s", p, code, body)
			}
		}
		sameRefusal(t, def, "quader.test", "/does-not-exist", "/api/v1/system/ping", "/api/v1/projects", "/api/npm/it/npm-customers/")
	})
}

// hostGet sends a request to addr with the given Host.
func hostGet(t *testing.T, addr, host, path string, hdr ...string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://"+addr+path, nil)
	req.Host = host
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		t.Fatalf("GET %s%s: %v", addr, path, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func requestRecords(logs *syncBuffer) []map[string]any {
	var out []map[string]any
	for _, line := range strings.Split(logs.String(), "\n") {
		var rec map[string]any
		if json.Unmarshal([]byte(line), &rec) == nil && rec["log"] == "request" {
			out = append(out, rec)
		}
	}
	return out
}

func TestEndpointsOnOneReplica(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(before) })
	h := startEndpoints(t, "web", map[string]string{"QUADER_SERVER_ENDPOINTS": endpointsJSON(anyPort, ""), "QUADER_RUNTIME_MEMORY_LIMIT_BYTES": "4GiB"})
	def := h.app.EndpointAddr("default")
	cust := h.app.EndpointAddr("customers")
	if def == "" || cust == "" {
		t.Fatalf("addresses: default %q customers %q", def, cust)
	}

	t.Run("R-EP-002 a replica opens the listener of every endpoint of its pool", func(t *testing.T) {
		if got := h.app.EndpointNames(); len(got) != 2 || got[0] != "default" || got[1] != "customers" {
			t.Fatalf("endpoints = %v", got)
		}
	})

	t.Run("R-ARCH-005 each client listener holds at most four connections per request of its in-flight limit and no more than the memory holds, the ops listener is uncapped", func(t *testing.T) {
		want := map[string]int{"default": 10803, "customers": 4 * 1024} // a tenth of 0.85 × 4 GiB at 33 KiB each, below 4 × 4096
		for _, rt := range h.app.eps {
			if got := rt.srv.MaxConnections(); got != want[rt.cfg.Name] {
				t.Errorf("endpoint %s: connection cap %d, want %d", rt.cfg.Name, got, want[rt.cfg.Name])
			}
		}
		if got := h.app.ops.MaxConnections(); got != 0 {
			t.Errorf("ops listener: connection cap %d, want none", got)
		}
	})

	t.Run("R-EP-003 a request on the second listener with the host of the default endpoint answers 421", func(t *testing.T) {
		code, body := hostGet(t, cust, "quader.example.com", "/api/npm/it/npm-all/")
		var p map[string]any
		_ = json.Unmarshal([]byte(body), &p)
		if code != 421 || p["code"] != "misdirected_request" {
			t.Fatalf("%d %s", code, body)
		}
		if code, _ := hostGet(t, cust, "packages.example.com", "/api/npm/it/npm-all/"); code != 200 {
			t.Fatalf("own host: %d", code)
		}
	})

	t.Run("R-EP-002 R-EP-009 the endpoint in the request log and the metrics comes from the listener, not from Host or a forwarded host", func(t *testing.T) {
		hostGet(t, def, "packages.example.com", "/api/v1/system/ping", "X-Forwarded-Host", "packages.example.com")
		hostGet(t, cust, "quader.example.com", "/api/npm/it/xx/", "X-Forwarded-Host", "quader.example.com")
		hostGet(t, cust, "pkgs.example.org", "/api/npm/it/xx/")
		deadline := time.Now().Add(startGuard)
		var onDefault, mis, own map[string]any
		for time.Now().Before(deadline) && (onDefault == nil || mis == nil || own == nil) {
			for _, r := range requestRecords(h.logs) {
				switch {
				case r["path"] == "/api/v1/system/ping" && r["endpoint"] == "default":
					onDefault = r
				case r["path"] == "/api/npm/it/xx/" && r["status"] == float64(421):
					mis = r
				case r["path"] == "/api/npm/it/xx/" && r["status"] == float64(200):
					own = r
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		if onDefault == nil || onDefault["host"] != "packages.example.com" {
			t.Errorf("default record = %v", onDefault)
		}
		if mis == nil || mis["endpoint"] != "customers" || mis["host"] != "quader.example.com" {
			t.Errorf("misdirected record = %v", mis)
		}
		if own == nil || own["endpoint"] != "customers" || own["host"] != "pkgs.example.org" {
			t.Errorf("own-host record = %v", own)
		}
		_, _, metrics := get(t, h.ops+"/metrics")
		for _, want := range []string{
			`quader_http_requests_total{code="200",endpoint="default",handler="GET /api/v1/system/ping",listener="client",method="GET"}`,
			`quader_http_requests_total{code="200",endpoint="customers",handler="GET /api/npm/{projectKey}/{repoKey}/{rest...}",listener="client",method="GET"}`,
			`quader_endpoint_misdirected_total{endpoint="customers"} 2`,
			`quader_endpoint_misdirected_total{endpoint="default"} 0`,
			`quader_endpoint_listener_up{endpoint="customers"} 1`,
			`quader_endpoint_listener_up{endpoint="default"} 1`,
		} {
			if !strings.Contains(metrics, want) {
				t.Errorf("metrics lack %s\n%s", want, grepLines(metrics, "quader_http_requests_total"))
			}
		}
		if strings.Contains(metrics, `listener="ops",endpoint`) || strings.Contains(metrics, `endpoint="customers",handler="GET /readyz"`) {
			t.Error("an ops series carries an endpoint")
		}
	})

	t.Run("R-EP-003 a forwarded host from a peer outside the trusted proxies is not read", func(t *testing.T) {
		code, _ := hostGet(t, cust, "quader.example.com", "/api/npm/it/xx/", "X-Forwarded-Host", "packages.example.com", "X-Forwarded-Proto", "https")
		if code != 421 {
			t.Fatalf("%d", code)
		}
	})

	t.Run("R-EP-005 the second endpoint serves packages only: ui, api and the management API answer 404, /v2/ stays reserved", func(t *testing.T) {
		for _, p := range []string{"/ui/", "/", "/auth/oidc/corp/start", "/api/v1/system/ping", "/api/v1/system/info", "/api/v1/openapi.json", "/files/it/generic-local/x", "/v2/", "/.well-known/terraform.json", "/does-not-exist"} {
			code, body := hostGet(t, cust, "packages.example.com", p)
			var pr map[string]any
			_ = json.Unmarshal([]byte(body), &pr)
			if code != 404 || pr["code"] != "not_found" {
				t.Errorf("%s: %d %s", p, code, body)
			}
		}
		if code, _ := hostGet(t, cust, "packages.example.com", "/api/npm/it/npm-customers/"); code != 200 {
			t.Errorf("package route: %d", code)
		}
		// the default endpoint keeps every family
		if code, _ := hostGet(t, def, "quader.example.com", "/api/v1/system/info"); code != 200 && code != 401 && code != 403 {
			t.Errorf("default api: %d", code)
		}
		if code, _ := hostGet(t, def, "quader.example.com", "/api/v1/system/ping"); code != 200 {
			t.Errorf("default ping: %d", code)
		}
	})

	t.Run("R-EP-006 a configured host-root binding is accepted and reserved: no route uses it", func(t *testing.T) {
		code, body := hostGet(t, cust, "pkgs.example.org", "/api/npm/it/xx/")
		var got map[string]string
		_ = json.Unmarshal([]byte(body), &got)
		if code != 200 || got["root"] != "web/docker-hub" || got["base"] != "https://pkgs.example.org" {
			t.Fatalf("bound host: %d %s", code, body)
		}
		for _, p := range []string{"/v2/", "/.well-known/terraform.json"} {
			if code, _ := hostGet(t, cust, "pkgs.example.org", p); code != 404 {
				t.Errorf("%s on the bound host: %d", p, code)
			}
		}
		_, body = hostGet(t, cust, "packages.example.com", "/api/npm/it/xx/")
		_ = json.Unmarshal([]byte(body), &got)
		if got["root"] != "" {
			t.Errorf("unbound host has a binding: %v", got)
		}
	})

	t.Run("R-EP-003 the default endpoint answers 421 once hosts are configured for it", func(t *testing.T) {
		h := startEndpoints(t, "web", map[string]string{
			"QUADER_SERVER_ENDPOINTS": fmt.Sprintf(`{"default":{"hosts":["quader.example.com"]},"customers":{"listen":%q,"base_url":"https://packages.example.com","auth":{"anonymous":true}}}`, anyPort),
		})
		def := h.app.EndpointAddr("default")
		if code, _ := hostGet(t, def, "packages.example.com", "/api/v1/system/ping"); code != 421 {
			t.Errorf("foreign host on :8080: %d", code)
		}
		if code, _ := hostGet(t, def, "quader.example.com", "/api/v1/system/ping"); code != 200 {
			t.Errorf("own host on :8080: %d", code)
		}
	})
}

func TestEndpointProcesses(t *testing.T) {
	// A listener a process must open binds anyPort and is read back; a listener it must not open is a port the test holds, so a
	// bind attempt fails the start-up (F-109: no port is picked first and bound later).
	pooled := func(custListen string, extra map[string]string) map[string]string {
		m := map[string]string{"QUADER_SERVER_ENDPOINTS": endpointsJSON(custListen, `,"pool":"ep-customers"`)}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	listening := func(addr string) bool {
		if addr == "" {
			return false
		}
		c, err := net.DialTimeout("tcp", addr, startGuard) // a refusal is immediate; the bound only guards a starved connect
		if err == nil {
			c.Close()
		}
		return err == nil
	}

	t.Run("R-EP-002 a process of the endpoint's pool opens that endpoint's listener and not :8080", func(t *testing.T) {
		h := startEndpoints(t, "web", pooled(anyPort, map[string]string{"QUADER_POOL_NAME": "ep-customers", "QUADER_SERVER_LISTEN": heldPort(t)}))
		if got := h.app.EndpointNames(); len(got) != 1 || got[0] != "customers" {
			t.Fatalf("endpoints = %v", got)
		}
		cust := h.app.EndpointAddr("customers")
		if !listening(cust) || h.app.EndpointAddr("default") != "" {
			t.Fatalf("customers at %q listening %v, default at %q", cust, listening(cust), h.app.EndpointAddr("default"))
		}
		if code, _ := hostGet(t, cust, "packages.example.com", "/api/npm/it/xx/"); code != 200 {
			t.Fatalf("pool process: %d", code)
		}
	})

	t.Run("R-EP-002 the main web Deployment opens :8080 and not the pooled endpoint", func(t *testing.T) {
		h := startEndpoints(t, "web", pooled(heldPort(t), nil))
		if got := h.app.EndpointNames(); len(got) != 1 || got[0] != "default" {
			t.Fatalf("endpoints = %v", got)
		}
		if def := h.app.EndpointAddr("default"); !listening(def) || h.app.EndpointAddr("customers") != "" {
			t.Fatalf("default at %q listening %v, customers at %q", def, listening(def), h.app.EndpointAddr("customers"))
		}
	})

	t.Run("R-EP-002 a process in a pool that no endpoint names serves the endpoints without a pool", func(t *testing.T) {
		h := startEndpoints(t, "web", pooled(heldPort(t), map[string]string{"QUADER_POOL_NAME": "path-pool"}))
		if got := h.app.EndpointNames(); len(got) != 1 || got[0] != "default" {
			t.Fatalf("endpoints = %v", got)
		}
	})

	t.Run("R-EP-002 the development role all opens every listener, a worker none", func(t *testing.T) {
		h := startEndpoints(t, "all", pooled(anyPort, nil))
		// The role all builds no scanner of its own (Q-ARCH-563), so it opens no scan listener unless server.scan_listen names one.
		if got := h.app.EndpointNames(); len(got) != 2 || !listening(h.app.EndpointAddr("customers")) || h.app.EndpointAddr("scan") != "" {
			t.Fatalf("all: %v", got)
		}
		w := startEndpoints(t, "worker", pooled(heldPort(t), map[string]string{"QUADER_SERVER_LISTEN": heldPort(t)}))
		if w.app.EndpointAddr("customers") != "" || w.app.EndpointAddr("default") != "" {
			t.Fatal("a worker opened an endpoint listener")
		}
	})

	t.Run("R-EP-002 a listener that cannot bind stops startup and names the endpoint", func(t *testing.T) {
		busy, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer busy.Close()
		env := baseEnv(t, map[string]string{"QUADER_SERVER_ENDPOINTS": endpointsJSON(busy.Addr().String(), "")})
		a, err := New(Options{Loaded: loadCfg(t, "web", env), Role: "web", Environ: env, LogWriter: io.Discard, SkipInfrastructure: true})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if err := a.Start(ctx); err != nil {
			t.Fatal(err)
		}
		defer a.Shutdown(context.Background())
		select {
		case err := <-a.fatal:
			if !strings.Contains(err.Error(), "endpoint customers") {
				t.Fatalf("error does not name the endpoint: %v", err)
			}
		case <-time.After(startGuard):
			t.Fatal("start-up did not fail")
		}
	})
}

func TestEndpointListenerTLS(t *testing.T) {
	ca := tlstest.NewCA(t, "endpoint app ca")
	dir := t.TempDir()
	exact, exactKey := ca.Issue(t, tlstest.Options{DNSNames: []string{"packages.example.com"}, Serial: big.NewInt(1001)}).Files(t, dir, "exact")
	wild, wildKey := ca.Issue(t, tlstest.Options{DNSNames: []string{"*.packages.example.com"}, Serial: big.NewInt(1002)}).Files(t, dir, "wild")
	def, defKey := ca.Issue(t, tlstest.Options{DNSNames: []string{"quader.example.com", "localhost"}, IPs: []net.IP{net.IPv4(127, 0, 0, 1)}, Serial: big.NewInt(1003)}).Files(t, dir, "default")
	h := startEndpoints(t, "web", map[string]string{
		"QUADER_SERVER_TLS_CERTIFICATES":    certificatesEnv(def, defKey),
		"QUADER_SERVER_TLS_RELOAD_INTERVAL": "1s",
		"QUADER_SERVER_ENDPOINTS": fmt.Sprintf(`{"customers":{"listen":%q,"base_url":"https://packages.example.com","tls":{"certificates":[{"cert_file":%q,"key_file":%q},{"cert_file":%q,"key_file":%q}]}}}`,
			anyPort, exact, exactKey, wild, wildKey),
	})
	def8080 := h.app.EndpointAddr("default")
	custAddr := h.app.EndpointAddr("customers")

	served := func(addr, sni string) (int64, int, error) {
		c := &tls.Config{RootCAs: ca.Pool(), ServerName: sni, InsecureSkipVerify: true, MinVersion: tls.VersionTLS12} //nolint:gosec // the test reads which certificate arrives
		conn, err := tls.Dial("tcp", addr, c)
		if err != nil {
			return 0, 0, err
		}
		defer conn.Close()
		return conn.ConnectionState().PeerCertificates[0].SerialNumber.Int64(), 0, nil
	}

	t.Run("R-EP-004 SNI picks the endpoint's certificate incl. a wildcard, the same names on the default listener get server.tls", func(t *testing.T) {
		for sni, want := range map[string]int64{"packages.example.com": 1001, "a.packages.example.com": 1002, "other.example": 1001, "": 1001} {
			if got, _, err := served(custAddr, sni); err != nil || got != want {
				t.Errorf("customers SNI %q: %d %v, want %d", sni, got, err, want)
			}
		}
		for _, sni := range []string{"packages.example.com", "a.packages.example.com", "quader.example.com"} {
			if got, _, err := served(def8080, sni); err != nil || got != 1003 {
				t.Errorf("default SNI %q: %d %v", sni, got, err)
			}
		}
	})

	t.Run("R-EP-004 the endpoint's TLS series name the listener and the pair", func(t *testing.T) {
		_, m, _, err := httpsGet(t, ca, "https://"+h.app.OpsAddr().String()+"/metrics")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{exact, wild} {
			want := fmt.Sprintf(`quader_tls_certificate_expiry_timestamp_seconds{kind="listener",listener="client:customers",name=%q}`, f)
			if !strings.Contains(m, want) {
				t.Errorf("metrics lack %s\n%s", want, grepLines(m, "quader_tls_certificate"))
			}
		}
	})

	t.Run("R-EP-004 a rotation of the second listener's pair is served within the reload interval, a broken one keeps the old pair and is counted", func(t *testing.T) {
		ca.Issue(t, tlstest.Options{DNSNames: []string{"*.packages.example.com"}, Serial: big.NewInt(1004)}).Write(t, wild, wildKey)
		deadline := time.Now().Add(startGuard)
		for {
			if got, _, err := served(custAddr, "a.packages.example.com"); err == nil && got == 1004 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("rotated pair not served")
			}
			time.Sleep(100 * time.Millisecond)
		}
		tlstest.WriteFile(t, wildKey, ca.Issue(t, tlstest.Options{}).KeyPEM)
		time.Sleep(2200 * time.Millisecond)
		if got, _, err := served(custAddr, "a.packages.example.com"); err != nil || got != 1004 {
			t.Errorf("after the broken rotation: %d %v", got, err)
		}
		_, m, _, err := httpsGet(t, ca, "https://"+h.app.OpsAddr().String()+"/metrics")
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(`quader_tls_reload_errors_total{kind="listener",listener="client:customers",name=%q} 1`, wild)
		if !strings.Contains(m, want) {
			t.Errorf("the refused rotation is not counted\n%s", grepLines(m, "quader_tls_reload"))
		}
		if got, _, _ := served(def8080, "quader.example.com"); got != 1003 {
			t.Errorf("default listener changed: %d", got)
		}
	})
}

// TestR_EP_004_AnEndpointNarrowsItsClientCertificates: the two keys of an endpoint's block reach its listener, and its metrics carry the
// listener client:<endpoint>. One process, three handshakes; what the listener checks is tested in internal/httpserver.
func TestR_EP_004_AnEndpointNarrowsItsClientCertificates(t *testing.T) {
	ca, hosts := tlstest.NewCA(t, "endpoint app ca"), tlstest.NewCA(t, "hosts ca")
	dir := t.TempDir()
	def, defKey := ca.Issue(t, tlstest.Options{}).Files(t, dir, "default")
	admitted, revoked := hosts.Issue(t, tlstest.Options{DNSNames: []string{"scan-1.hosts.example"}}), hosts.Issue(t, tlstest.Options{DNSNames: []string{"scan-2.hosts.example"}})
	crl := filepath.Join(dir, "ca.crl")
	tlstest.WriteFile(t, crl, tlstest.ListPEM(hosts.Revoke(t, tlstest.List{Serials: []*big.Int{revoked.Cert.SerialNumber}})))
	h := startEndpoints(t, "web", map[string]string{
		"QUADER_SERVER_TLS_CERTIFICATES": certificatesEnv(def, defKey),
		"QUADER_SERVER_ENDPOINTS": fmt.Sprintf(`{"clamav":{"listen":%q,"base_url":"https://clamav.example.com","tls":{"client_ca_file":%q,"client_dns_names":["*.hosts.example"],"client_crl_file":%q}}}`,
			anyPort, hosts.WriteCA(t, dir, "hosts.crt"), crl),
	})
	call := func(leaf *tlstest.Leaf) error {
		c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{
			RootCAs: ca.Pool(), ServerName: "localhost", MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{leaf.TLS},
		}}}
		resp, err := c.Get("https://" + h.app.EndpointAddr("clamav") + "/")
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	if err := call(admitted); err != nil {
		t.Errorf("a certificate with an admitted name: %v", err)
	}
	if call(revoked) == nil {
		t.Error("a revoked certificate was admitted")
	}
	if call(hosts.Issue(t, tlstest.Options{DNSNames: []string{"mail.example"}})) == nil {
		t.Error("a certificate without an admitted name was admitted")
	}
	want := []string{
		`quader_tls_client_certificates_refused_total{listener="client:clamav",reason="name"} 1`,
		`quader_tls_client_certificates_refused_total{listener="client:clamav",reason="revoked"} 1`,
		`quader_tls_client_certificates_refused_total{listener="client:clamav",reason="expired"} 0`,
		fmt.Sprintf(`quader_tls_revocation_list_next_update_timestamp_seconds{kind="listener",listener="client:clamav",name=%q}`, crl),
	}
	deadline := time.Now().Add(startGuard)
	for {
		_, m, _, err := httpsGet(t, ca, "https://"+h.app.OpsAddr().String()+"/metrics")
		if err != nil {
			t.Fatal(err)
		}
		lacks := slices.DeleteFunc(slices.Clone(want), func(series string) bool { return strings.Contains(m, series) })
		if len(lacks) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("metrics lack %q\n%s", lacks, grepLines(m, "quader_tls_"))
		}
		time.Sleep(10 * time.Millisecond) // the client learns of a refusal before the listener's line is written
	}
}

// TestR_API_086_TheRegistryAddressesOfTheInstallation: the host of a chart's dependency at oci:// is ours when it is a host of any
// endpoint, with the port of its address and in either case, and carries the repository host_roots binds it to (Q-OCI-13060). Unit, strings.
func TestR_API_086_TheRegistryAddressesOfTheInstallation(t *testing.T) {
	a := &App{cfg: &config.Config{Server: config.Server{
		Listen: ":8080", OpsListen: ":8081", BaseURL: "https://quader.example.com",
		Endpoints: map[string]config.Endpoint{"customers": {
			Listen: ":8443", BaseURL: "https://packages.example.com:8443", Hosts: []string{"charts.example.com"},
			HostRoots: map[string]string{"charts.example.com": "web/charts"},
		}},
	}}}
	registry, err := a.ociRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]string{
		"quader.example.com": "true ", "QUADER.example.com": "true ", "packages.example.com:8443": "true ", "packages.example.com": "false ",
		"charts.example.com:8443": "true web/charts", "registry.example.org": "false ", "": "false ", "a b": "false ",
	} {
		ours, bound := registry(host)
		got := fmt.Sprint(ours, " ")
		if !bound.IsZero() {
			got += bound.String()
		}
		if got != want {
			t.Errorf("%q: %q, want %q", host, got, want)
		}
	}
}

// Every process knows the addresses of all endpoints, those another role or pool serves included (endpoints.md Q-EP-3280).
func TestR_EP_003_TheOriginsOfEveryEndpoint(t *testing.T) {
	a := &App{cfg: &config.Config{Server: config.Server{
		Listen: ":8080", OpsListen: ":8081", BaseURL: "https://quader.example.com",
		Endpoints: map[string]config.Endpoint{"customers": {Listen: ":8443", BaseURL: "https://packages.example.com"}},
	}}}
	known, err := a.endpointOrigins()
	if err != nil {
		t.Fatal(err)
	}
	for origin, want := range map[string]bool{
		"https://quader.example.com": true, "https://packages.example.com": true, "https://index.example.org": false,
	} {
		if got := known(origin); got != want {
			t.Errorf("%s: %v, want %v", origin, got, want)
		}
	}
}
