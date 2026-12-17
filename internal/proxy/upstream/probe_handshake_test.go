package upstream

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// tokenService is a test registry's token service: it answers a login of the right Basic credential with a token, a wrong one
// with 401, and keeps every request it got.
type tokenService struct {
	srv    *httptest.Server
	mu     sync.Mutex
	got    []*http.Request
	status int    // when not 0, every answer
	body   string // when not "", the body of every answer
}

func (s *tokenService) requests() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.got...)
}

// handshakeRig is a registry on 127.0.0.1 whose challenge names a token service reached as example.com, a second host (the
// test certificate is valid for that name), with the right credential ci / right.
type handshakeRig struct {
	f      *fixture
	ts     *tokenService
	reg    *httptest.Server
	realmH string
}

func newHandshakeRig(t *testing.T) *handshakeRig {
	t.Helper()
	ts := &tokenService{}
	ts.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ts.mu.Lock()
		ts.got = append(ts.got, r.Clone(r.Context()))
		status, body := ts.status, ts.body
		ts.mu.Unlock()
		user, pass, ok := r.BasicAuth()
		switch {
		case status != 0:
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		case !ok || user != "ci" || pass != "right":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"tkn","expires_in":300}`))
		}
	}))
	t.Cleanup(ts.srv.Close)
	_, port, _ := net.SplitHostPort(ts.srv.Listener.Addr().String())
	realmHost := "example.com:" + port
	reg := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Www-Authenticate", `Bearer realm="https://`+realmHost+`/jwt/auth",service="registry.test",scope="repository:x:pull"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(reg.Close)
	f := newFixture(t, fixtureOpts{
		servers: []*httptest.Server{reg, ts.srv},
		factory: factoryWith(t, map[string]string{realmHost: ts.srv.Listener.Addr().String()}, reg, ts.srv),
	})
	return &handshakeRig{f: f, ts: ts, reg: reg, realmH: realmHost}
}

// unsaved runs the unsaved test of a remote of the handshake format with the given hosts and credential.
func (h *handshakeRig) unsaved(t *testing.T, mode, user, password string, hosts ...repository.ExtraHost) outbound.TestResult {
	t.Helper()
	s := settings(h.reg.URL+"/", mode)
	s.Password = nil
	s.Username = user
	if hosts != nil {
		s.ExtraHosts = hosts
	}
	p := repository.UnsavedProbe{Format: "handshakefmt", Settings: s}
	if password != "" {
		pw := observability.Secret(password)
		p.Password = &pw
	}
	return h.f.clients.TestUnsaved(t.Context(), p, nil)
}

// TestR_REPO_064_TheUpstreamTestRunsTheRegistrysLogin: a Bearer challenge's token service on a host the repository does not list
// fails the stage Credential and is not asked; an allowed one that receives the credential is asked once without a scope, as a
// client's login does, and its answer decides the stage; without a credential it is not asked and the stage passes, on a host that
// receives none it is not asked and the stage fails; authMode bearer runs no handshake; a token service's answer of 200 that fails
// shows no body; and the saved test answers the same with the stored credential (api-and-ui.md R-UI-288).
func TestR_REPO_064_TheUpstreamTestRunsTheRegistrysLogin(t *testing.T) {
	h := newHandshakeRig(t)
	allowed := repository.ExtraHost{Pattern: "example.com", SendCredentials: true}

	t.Run("R-REPO-064 a token service on a foreign host is named and not asked", func(t *testing.T) {
		res := h.unsaved(t, repository.AuthBasic, "ci", "right")
		c := wantFailure(t, res, "credential", ReasonTokenServiceNotAllowed)
		if !strings.Contains(c.Detail, "example.com") || factOf(c, "tokenService") != "example.com" || factOf(c, "tokenServiceAllowed") != "no" ||
			factOf(c, "receivesCredential") != "" || factOf(c, "extraHost") != "" || factOf(c, "login") != "" ||
			factOf(c, "realm") != "https://"+h.realmH+"/jwt/auth" || factOf(c, "service") != "registry.test" {
			t.Fatalf("credential = %+v", c)
		}
		if n := len(h.ts.requests()); n != 0 {
			t.Fatalf("the token service got %d requests", n)
		}
	})
	t.Run("R-REPO-064 the right password is accepted by one login without a scope", func(t *testing.T) {
		res := h.unsaved(t, repository.AuthBasic, "ci", "right", allowed)
		wantPassed(t, res)
		c := stageOf(t, res, "credential")
		if factOf(c, "credential") != repository.AuthBasic || factOf(c, "tokenService") != "example.com" || factOf(c, "tokenServiceAllowed") != "yes" ||
			factOf(c, "extraHost") != "example.com" || factOf(c, "receivesCredential") != "yes" || factOf(c, "login") != "200 OK" {
			t.Fatalf("credential = %+v", c)
		}
		// The address the probe asked, without a query; the answer holds no token and no credential (Q-REPO-489).
		if r := factOf(stageOf(t, res, "http"), "request"); r != "GET "+h.reg.URL+"/v2/" {
			t.Fatalf("probe %q", r)
		}
		if b, _ := json.Marshal(res); strings.Contains(string(b), "tkn") || strings.Contains(string(b), "right") {
			t.Fatalf("the answer carries the token or the password: %s", b)
		}
		got := h.ts.requests()
		if len(got) != 1 {
			t.Fatalf("the token service got %d requests", len(got))
		}
		r := got[0]
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("ci:right"))
		if r.URL.Path != "/jwt/auth" || r.URL.Query().Get("service") != "registry.test" || r.URL.Query().Has("scope") ||
			r.Header.Get("Authorization") != want {
			t.Fatalf("the login was %s %s, Authorization %q", r.Method, r.URL, r.Header.Get("Authorization"))
		}
	})
	t.Run("R-REPO-064 a wrong password is refused, with the token service's answer", func(t *testing.T) {
		res := h.unsaved(t, repository.AuthBasic, "ci", "wrong", allowed)
		c := wantFailure(t, res, "credential", ReasonCredentialRefused)
		if factOf(c, "login") != "401 Unauthorized" || c.Exchange == nil || c.Exchange.Status != http.StatusUnauthorized ||
			!strings.Contains(c.Exchange.URL, "/jwt/auth") {
			t.Fatalf("credential = %+v, exchange %+v", c, c.Exchange)
		}
		if b, _ := json.Marshal(res); strings.Contains(string(b), "wrong") {
			t.Fatalf("the answer carries the password: %s", b)
		}
	})
	t.Run("R-REPO-064 a host that receives no credential is not asked", func(t *testing.T) {
		before := len(h.ts.requests())
		res := h.unsaved(t, repository.AuthBasic, "ci", "right", repository.ExtraHost{Pattern: "example.com"})
		if c := wantFailure(t, res, "credential", ReasonCredentialWithheld); factOf(c, "tokenServiceAllowed") != "yes" || factOf(c, "receivesCredential") != "no" ||
			factOf(c, "login") != "" {
			t.Fatalf("credential = %+v", c)
		}
		if len(h.ts.requests()) != before {
			t.Fatal("the token service was asked")
		}
	})
	t.Run("R-REPO-064 without a credential the token service is not asked", func(t *testing.T) {
		before := len(h.ts.requests())
		res := h.unsaved(t, repository.AuthNone, "", "", allowed)
		wantPassed(t, res)
		if c := stageOf(t, res, "credential"); factOf(c, "credential") != repository.AuthNone || factOf(c, "tokenServiceAllowed") != "yes" || factOf(c, "login") != "" {
			t.Fatalf("credential = %+v", c)
		}
		if len(h.ts.requests()) != before {
			t.Fatal("the token service was asked")
		}
	})
	t.Run("R-REPO-064 authMode bearer runs no handshake", func(t *testing.T) {
		before := len(h.ts.requests())
		res := h.unsaved(t, repository.AuthBearer, "", "static", allowed)
		if c := wantFailure(t, res, "credential", ReasonCredentialRefused); factOf(c, "tokenService") != "" {
			t.Fatalf("credential = %+v", c)
		}
		if len(h.ts.requests()) != before {
			t.Fatal("the token service was asked")
		}
	})
	t.Run("R-REPO-064 another answer of the token service is no verdict", func(t *testing.T) {
		h.ts.mu.Lock()
		h.ts.status = http.StatusInternalServerError
		h.ts.mu.Unlock()
		defer func() { h.ts.mu.Lock(); h.ts.status = 0; h.ts.mu.Unlock() }()
		res := h.unsaved(t, repository.AuthBasic, "ci", "right", allowed)
		if c := wantFailure(t, res, "credential", ReasonTokenServiceFailed); !strings.Contains(c.Detail, "example.com") {
			t.Fatalf("credential = %+v", c)
		}
	})
	t.Run("R-REPO-064 R-UI-288 a token service's answer of 200 that fails shows its head and not its body", func(t *testing.T) {
		h.ts.mu.Lock()
		h.ts.status, h.ts.body = http.StatusOK, `{"token":"half-a-tkn-value`
		h.ts.mu.Unlock()
		defer func() { h.ts.mu.Lock(); h.ts.status, h.ts.body = 0, ""; h.ts.mu.Unlock() }()
		res := h.unsaved(t, repository.AuthBasic, "ci", "right", allowed)
		c := wantFailure(t, res, "credential", ReasonTokenServiceFailed)
		if c.Exchange == nil || c.Exchange.Status != http.StatusOK || c.Exchange.Body != "" {
			t.Fatalf("exchange %+v", c.Exchange)
		}
		if b, _ := json.Marshal(res); strings.Contains(string(b), "half-a-tkn") {
			t.Fatalf("the answer carries the token: %s", b)
		}
	})
	t.Run("R-REPO-064 the saved test answers the same with the stored credential", func(t *testing.T) {
		r := repo(140, "reg-saved", 1)
		r.Format = "handshakefmt"
		h.f.seal(140, "right")
		s := settings(h.reg.URL+"/", repository.AuthBasic)
		s.Username, s.ExtraHosts = "ci", []repository.ExtraHost{allowed}
		wantPassed(t, h.f.clients.TestSaved(t.Context(), r, s, "", nil))
	})
}

func TestBearerParamsReadsTheRealmAndTheService(t *testing.T) {
	for v, want := range map[string][2]string{
		`Bearer realm="https://a.example/token",service="reg",scope="repository:x:pull"`: {"https://a.example/token", "reg"},
		`bearer service=reg, realm=https://a.example/t`:                                  {"https://a.example/t", "reg"},
		`Bearer realm="https://a.example/q\"x",service=""`:                               {`https://a.example/q"x`, ""},
	} {
		h := http.Header{}
		h.Set("Www-Authenticate", v)
		realm, service, ok := bearerParams(h)
		if !ok || realm != want[0] || service != want[1] {
			t.Errorf("%s: %q %q %v", v, realm, service, ok)
		}
	}
	for _, v := range []string{`Basic realm="x"`, `Bearer`, `Bearer service="reg"`, "Bearer realm=" + strings.Repeat("x", maxChallengeBytes)} {
		h := http.Header{}
		h.Set("Www-Authenticate", v)
		if _, _, ok := bearerParams(h); ok {
			t.Errorf("%.40s reads as a Bearer challenge", v)
		}
	}
}
