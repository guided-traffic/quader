package upstream

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// stageOf is the stage of the result with the name; the test fails without one.
func stageOf(t *testing.T, res outbound.TestResult, name string) outbound.Stage {
	t.Helper()
	for _, s := range res.Stages {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no stage %s in %+v", name, res.Stages)
	return outbound.Stage{}
}

// factOf is the value of a stage's fact, "" without one.
func factOf(s outbound.Stage, name string) string {
	for _, f := range s.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// failedAt is the failed stage of a result, the zero stage for a test that passed.
func failedAt(res outbound.TestResult) outbound.Stage {
	for _, s := range res.Stages {
		if s.State == outbound.StageFailed {
			return s
		}
	}
	return outbound.Stage{}
}

// wantFailure fails the test unless the result failed at the stage with the reason.
func wantFailure(t *testing.T, res outbound.TestResult, stage, reason string) outbound.Stage {
	t.Helper()
	f := failedAt(res)
	if res.Passed || f.Name != stage || f.Reason != reason {
		t.Fatalf("failed at %q with %q (%s), want %s with %s; stages %+v", f.Name, f.Reason, f.Detail, stage, reason, res.Stages)
	}
	return f
}

// wantPassed fails the test unless every stage of the result passed or was skipped.
func wantPassed(t *testing.T, res outbound.TestResult) {
	t.Helper()
	if f := failedAt(res); !res.Passed {
		t.Fatalf("failed at %q with %q (%s); stages %+v", f.Name, f.Reason, f.Detail, res.Stages)
	}
}

// recorded is a test's progress: the planned stages, then each stage as it is decided.
type recorded struct {
	planned []string
	stages  []string
}

func (r *recorded) Planned(names []string) { r.planned = names }
func (r *recorded) Stage(s outbound.Stage) { r.stages = append(r.stages, s.Name) }

// proxies is a proxy source of one named proxy.
type proxies map[string]*url.URL

func (p proxies) Named(name string) (outbound.Proxy, bool) {
	u, ok := p[name]
	return outbound.Proxy{Name: name, URL: u}, ok
}
func (proxies) Default(string) (outbound.Proxy, bool) { return outbound.Proxy{}, false }

// connectProxy is an outbound proxy that opens a tunnel to the target of a CONNECT, or refuses every one with refuse.
func connectProxy(t *testing.T, refuse int) *httptest.Server {
	t.Helper()
	var wg sync.WaitGroup
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case refuse != 0:
			w.WriteHeader(refuse)
			return
		case r.Method != http.MethodConnect:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		target, err := net.Dial("tcp", r.Host)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
		conn, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			_ = target.Close()
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = io.Copy(target, buf)
			_ = target.Close()
		}()
		_, _ = io.Copy(conn, target)
		_ = conn.Close()
	}))
	t.Cleanup(func() { p.Close(); wg.Wait() })
	return p
}

// TestR_UI_288_TheStagesOfAnUpstreamTest: the upstream test shows the connection's stages and its own (api-and-ui.md R-UI-288,
// R-REPO-024): HTTP, the probe's answer; Credential, how the credential was carried and whether it was accepted; Format, the format's
// probe and what it found. Each stage reaches the progress as it is decided; a probe that finds nothing fails the stage Format with
// the upstream's answer, a credential header the upstream echoes redacted; a named outbound proxy and its answer to CONNECT are the
// stages Address and TCP. In-process upstreams on 127.0.0.1, bytes of payload; about 0.1 s.
func TestR_UI_288_TheStagesOfAnUpstreamTest(t *testing.T) {
	const pw = "s3cret-pw" // the stub's password, assembled for the Basic header below
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/basic/-/ping":
			if user, pass, ok := r.BasicAuth(); !ok || user != "ci" || pass != pw {
				w.Header().Set("Www-Authenticate", `Basic realm="registry"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = io.WriteString(w, "{}")
		case "/-/ping":
			_, _ = io.WriteString(w, "{}")
		default:
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "no registry here; you sent "+r.Header.Get("Authorization"))
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	basic := func(id int64, rawURL, password string) outbound.TestResult {
		s := settings(rawURL, repository.AuthBasic)
		s.Username = "ci"
		f.seal(id, password)
		return f.clients.TestSaved(t.Context(), repo(id, "basic", 1), s, "", nil)
	}

	t.Run("R-UI-288 R-REPO-033 a basic credential is carried and accepted, each stage reaching the progress in order", func(t *testing.T) {
		s := settings(srv.URL+"/basic/", repository.AuthBasic)
		s.Username = "ci"
		f.seal(401, pw)
		got := &recorded{}
		res := f.clients.TestSaved(t.Context(), repo(401, "basic", 1), s, "", got)
		wantPassed(t, res)
		want := []string{"address", "dns", "tcp", "tls", "http", "credential", "format"}
		if !slices.Equal(got.planned, want) || !slices.Equal(got.stages, []string{"address", "dns", "tcp", "tls", "http", "credential", "format"}) {
			t.Fatalf("planned %v, decided %v", got.planned, got.stages)
		}
		if dns := stageOf(t, res, "dns"); dns.State != outbound.StageSkipped || dns.Reason != outbound.ReasonIPAddress {
			t.Fatalf("dns of an address: %+v", dns)
		}
		h := stageOf(t, res, "http")
		if factOf(h, "request") != "GET "+srv.URL+"/basic/-/ping" || factOf(h, "status") != "200 OK" {
			t.Fatalf("http: %+v", h)
		}
		if c := stageOf(t, res, "credential"); factOf(c, "credential") != repository.AuthBasic {
			t.Fatalf("credential: %+v", c)
		}
		if fm := stageOf(t, res, "format"); factOf(fm, "probePath") != "-/ping" {
			t.Fatalf("format: %+v", fm)
		}
	})

	t.Run("R-UI-288 R-REPO-033 a refused basic credential fails the stage Credential with the upstream's answer", func(t *testing.T) {
		res := basic(402, srv.URL+"/basic/", "wrong-pw")
		c := wantFailure(t, res, "credential", ReasonCredentialRefused)
		if c.Exchange == nil || c.Exchange.Status != http.StatusUnauthorized || stageOf(t, res, "format").State != outbound.StageNotReached {
			t.Fatalf("credential: %+v, exchange %+v", c, c.Exchange)
		}
	})

	t.Run("R-UI-288 R-REPO-024 a probe that answers 404 fails the stage Format with the answer, the credential redacted", func(t *testing.T) {
		res := basic(403, srv.URL+"/nothing/", pw)
		fm := wantFailure(t, res, "format", ReasonProbeNotFound)
		ex := fm.Exchange
		if ex == nil || ex.Status != http.StatusNotFound || !strings.HasPrefix(ex.Body, "no registry here; you sent ") ||
			!strings.Contains(fm.Detail, srv.URL+"/nothing/-/ping") || factOf(fm, "contentType") != "text/plain" {
			t.Fatalf("format: %+v, exchange %+v", fm, ex)
		}
		basicValue := base64.StdEncoding.EncodeToString([]byte("ci:" + pw))
		if b, _ := json.Marshal(res); strings.Contains(string(b), pw) || strings.Contains(string(b), basicValue) {
			t.Fatalf("the result carries the credential: %s", b)
		}
		if stageOf(t, res, "http").State != outbound.StagePassed || stageOf(t, res, "credential").State != outbound.StagePassed {
			t.Fatalf("stages %+v", res.Stages)
		}
	})

	t.Run("R-UI-288 R-REPO-037 a named outbound proxy is named on Address and its answer to CONNECT on TCP", func(t *testing.T) {
		open := connectProxy(t, 0)
		refusing := connectProxy(t, http.StatusForbidden)
		fac := factoryTrusting(t, srv)
		pu, _ := url.Parse(open.URL)
		ru, _ := url.Parse(refusing.URL)
		fac.UseProxies(proxies{"corp": pu, "closed": ru})
		pf := newFixture(t, fixtureOpts{factory: fac})
		s := settings(srv.URL+"/", repository.AuthNone)
		s.OutboundProxy = repository.OutboundProxy{Mode: repository.ProxyNamed, Name: new("corp")}
		res := pf.clients.TestSaved(t.Context(), repo(404, "via-proxy", 1), s, "", nil)
		wantPassed(t, res)
		addr, tcp := stageOf(t, res, "address"), stageOf(t, res, "tcp")
		if factOf(addr, "proxy") != pu.Host || factOf(addr, "proxyName") != "corp" || !strings.HasPrefix(factOf(tcp, "proxyConnect"), "200") {
			t.Fatalf("address %+v, tcp %+v", addr, tcp)
		}
		s.OutboundProxy.Name = new("closed")
		res = pf.clients.TestSaved(t.Context(), repo(405, "via-closed", 1), s, "", nil)
		if tcp := wantFailure(t, res, "tcp", outbound.ReasonProxyRefused); factOf(tcp, "proxyConnect") != "403 Forbidden" {
			t.Fatalf("tcp %+v", tcp)
		}
	})
}
