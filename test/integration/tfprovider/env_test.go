//go:build integration

package tfprovider

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/buildinfo"
	quaderprovider "github.com/guided-traffic/quader/internal/tfprovider"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// env is one installation with one replica of the role api, which serves the management API, and an administrator's
// personal token with admin, the static token of R-TFP-003.
type env struct {
	t       *testing.T
	stack   *testenv.Stack
	replica *testenv.Replica
	token   string
}

// newEnv creates the installation. people are users the test needs besides the administrator, created before the replica
// starts.
func newEnv(t *testing.T, people ...string) *env {
	t.Helper()
	s := testenv.NewStack(t, testenv.StackOptions{Name: "tfp"})
	admin := s.User("tf-admin")
	s.Bind("admin", admin)
	for _, p := range people {
		s.User(p)
	}
	e := &env{t: t, stack: s, token: s.Token(admin, scope.Scope{Inherit: true, Admin: true})}
	e.replica = s.Start(t, testenv.ReplicaOptions{Name: "tfp-api", Role: "api"})
	return e
}

// endpoint is the base URL of the replica.
func (e *env) endpoint() string { return e.stack.Origin(e.replica.Addr("default")) }

// providers are the provider factories of a test case: the provider of this build, in process.
func providers() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"quader": providerserver.NewProtocol6WithError(quaderprovider.New(buildinfo.Get().Version)()),
	}
}

// config is a configuration with the provider block for the endpoint and the token, and the body.
func config(endpoint, token, body string) string {
	return fmt.Sprintf("provider \"quader\" {\n  endpoint = %q\n  token    = %q\n  retries  = 2\n}\n\n%s", endpoint, token, body)
}

// do sends a request of the management API as the administrator, the way the screen or a script changes something outside
// Terraform.
func (e *env) do(method, path string, body any, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.stack.Do(e.replica, method, path, e.token, body, hdr...)
}

// project reads a project through the API; a status other than 200 is returned with an empty map.
func (e *env) project(key string) (int, map[string]any) {
	e.t.Helper()
	a := e.do("GET", "/api/v1/projects/"+key, nil)
	if a.Status != http.StatusOK {
		return a.Status, map[string]any{}
	}
	return a.Status, a.JSON(e.t)
}

// exchange is one request the proxy forwarded and the answer it got.
type exchange struct {
	method, path string
	request      http.Header
	status       int
	answer       http.Header
	dropped      bool
}

// proxy stands between the provider and the replica. before runs ahead of forwarding a request and may act on the
// installation; drop says whether the answer is lost: the proxy then closes the connection without answering, a network
// error after the server processed the request.
type proxy struct {
	t      *testing.T
	target string
	srv    *httptest.Server
	mu     sync.Mutex
	log    []exchange
	before func(r *http.Request)
	drop   func(r *http.Request, n int) bool // n counts the requests of the same method and path, from 1
}

func newProxy(t *testing.T, target string) *proxy {
	t.Helper()
	p := &proxy{t: t, target: target}
	p.srv = httptest.NewUnstartedServer(p)
	// Every request on a connection of its own: net/http repeats a request with an Idempotency-Key by itself when a reused
	// connection fails, which would hide whether the provider repeats it.
	p.srv.Config.SetKeepAlivesEnabled(false)
	p.srv.Start()
	t.Cleanup(p.srv.Close)
	return p
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if p.before != nil {
		p.before(r)
	}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, p.target+r.URL.RequestURI(), bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	out.Header = r.Header.Clone()
	res, err := testenv.Client.Do(out)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	answer, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	p.mu.Lock()
	n := 1
	for _, x := range p.log {
		if x.method == r.Method && x.path == r.URL.Path {
			n++
		}
	}
	dropped := p.drop != nil && p.drop(r, n)
	p.log = append(p.log, exchange{method: r.Method, path: r.URL.Path, request: r.Header.Clone(), status: res.StatusCode, answer: res.Header.Clone(), dropped: dropped})
	p.mu.Unlock()
	if dropped {
		if conn, _, err := http.NewResponseController(w).Hijack(); err == nil {
			_ = conn.Close()
		}
		return
	}
	for k, vs := range res.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(answer)
}

// exchanges are the forwarded requests of a method whose path has the prefix.
func (p *proxy) exchanges(method, prefix string) []exchange {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []exchange
	for _, x := range p.log {
		if x.method == method && strings.HasPrefix(x.path, prefix) {
			out = append(out, x)
		}
	}
	return out
}
