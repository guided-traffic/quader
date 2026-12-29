package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// fakeTokens is a token validator over a table of token values.
type fakeTokens struct {
	mu     sync.Mutex
	known  map[string]token.Info
	errFor map[string]error
	calls  atomic.Int64
	noted  []string
	// throttleAfter makes Check consult the throttle like the real validator.
}

// NoteUse records the uses the stage reports as successful authentications.
func (f *fakeTokens) NoteUse(id, addr string) {
	f.mu.Lock()
	f.noted = append(f.noted, id+"@"+addr)
	f.mu.Unlock()
}

func (f *fakeTokens) Validate(ctx context.Context, raw string) (token.Info, error) {
	return f.Check(ctx, raw, token.Request{})
}

func (f *fakeTokens) Check(ctx context.Context, raw string, req token.Request) (token.Info, error) {
	if _, err := token.Check(raw); err != nil {
		return token.Info{}, token.ErrMalformed
	}
	if req.Throttle != nil && req.Throttle.Exceeded(ctx) {
		return token.Info{}, &token.ThrottledError{RetryAfter: req.RetryAfter}
	}
	f.calls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.errFor[raw]; err != nil {
		if req.Throttle != nil {
			req.Throttle.Count(ctx)
		}
		return token.Info{}, err
	}
	if info, ok := f.known[raw]; ok {
		return info, nil
	}
	if req.Throttle != nil {
		req.Throttle.Count(ctx)
	}
	return token.Info{}, token.ErrUnknown
}

type fakeStore struct {
	groups map[string][]principal.GroupRef
	byID   map[string]principal.Principal
}

func (s fakeStore) ByID(_ context.Context, id string) (principal.Principal, error) {
	if p, ok := s.byID[id]; ok {
		return p, nil
	}
	return principal.Principal{}, principal.ErrNotFound
}

func (fakeStore) ByName(context.Context, principal.Kind, string) (principal.Principal, error) {
	return principal.Principal{}, principal.ErrNotFound
}

func (s fakeStore) Groups(_ context.Context, id string) ([]principal.GroupRef, error) {
	return s.groups[id], nil
}

type fakeSessions struct {
	info    session.Info
	err     error
	csrfErr error
}

func (f fakeSessions) Check(context.Context, string, session.Request) (session.Info, error) {
	return f.info, f.err
}
func (f fakeSessions) CheckCSRF(*http.Request, session.Info) error { return f.csrfErr }

func newToken(t *testing.T, typ token.Type) string {
	t.Helper()
	s, err := token.Generate(typ)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

var alice = principal.Principal{ID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Kind: principal.KindUser, Name: "alice", Status: principal.StatusActive}

func defaultRules() EndpointRules {
	return EndpointRules{Name: "default", AcceptsSession: true, TokenTypes: []token.Type{token.TypePAT, token.TypeSAT, token.TypeCIT}, Anonymous: true}
}

// closedRules is defaultRules for an endpoint whose auth.anonymous is false: no request without a credential becomes anonymous
// there (R-EP-010), so a credential that is none of the stage's is answered 401 and the test can tell it from the anonymous
// result the open endpoint gives.
func closedRules() EndpointRules {
	ep := defaultRules()
	ep.Anonymous = false
	return ep
}

func newStage(ft *fakeTokens, o Options) *Stage {
	o.Tokens = ft
	o.Uses = ft
	if o.Principals == nil {
		o.Principals = fakeStore{groups: map[string][]principal.GroupRef{alice.ID: {{ID: "g1", Name: "team-web"}}}}
	}
	o.BasicEnabled = true
	return New(o)
}

func req(method, path string, hdr ...string) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	return r
}

func wantErr(t *testing.T, err error, status int, code string) *errs.Error {
	t.Helper()
	e, ok := errs.As(err)
	if !ok {
		t.Fatalf("error = %v, want an *errs.Error %d %s", err, status, code)
	}
	if e.Status() != status || e.Code != code {
		t.Fatalf("error = %d %s, want %d %s", e.Status(), e.Code, status, code)
	}
	return e
}

func TestR_AUTH_001_BearerAndBasicYieldThePrincipal(t *testing.T) {
	pat := newToken(t, token.TypePAT)
	ft := &fakeTokens{known: map[string]token.Info{pat: {ID: "t1", Type: token.TypePAT, Scope: token.Scope{Inherit: true}, Owner: alice}}}
	s := newStage(ft, Options{})
	for name, h := range map[string]string{
		"R-AUTH-033 bearer": "Bearer " + pat,
		"R-AUTH-033 basic":  "Basic " + base64.StdEncoding.EncodeToString([]byte("whatever:"+pat)),
	} {
		t.Run(name, func(t *testing.T) {
			res, err := s.Authenticate(req("GET", "/api/v1/auth/whoami", "Authorization", h), defaultRules())
			if err != nil {
				t.Fatal(err)
			}
			if res.Anonymous || res.Principal.Name != "alice" || res.Credential.TokenID != "t1" || res.Credential.Scope == nil || !res.Credential.Scope.Inherit {
				t.Fatalf("result %+v", res)
			}
			if len(res.Groups) != 1 || res.Groups[0].Name != "team-web" {
				t.Fatalf("groups are resolved from the principal cache at request time: %+v", res.Groups)
			}
		})
	}
	t.Run("R-AUTH-001 the Basic username is recorded and otherwise ignored", func(t *testing.T) {
		h := "Basic " + base64.StdEncoding.EncodeToString([]byte("ci:"+pat))
		res, err := s.Authenticate(req("GET", "/files/x", "Authorization", h), defaultRules())
		if err != nil || res.Credential.BasicUsername != "ci" || res.Credential.Method != MethodBasic {
			t.Fatalf("%+v %v", res, err)
		}
	})
}

func TestR_AUTH_001_PrecedenceAndNoFallThrough(t *testing.T) {
	pat := newToken(t, token.TypePAT)
	expired := newToken(t, token.TypePAT)
	ft := &fakeTokens{
		known:  map[string]token.Info{pat: {ID: "t1", Type: token.TypePAT, Owner: alice}},
		errFor: map[string]error{expired: token.ErrExpired},
	}
	other := principal.Principal{ID: "bob-id", Kind: principal.KindUser, Name: "bob", Status: principal.StatusActive}
	s := newStage(ft, Options{Sessions: fakeSessions{info: session.Info{ID: "s1", Principal: other}}})
	cookie := &http.Cookie{Name: SessionCookie, Value: "sess"}

	t.Run("R-AUTH-001 the Authorization header wins over a session cookie of another user", func(t *testing.T) {
		r := req("GET", "/api/v1/auth/whoami", "Authorization", "Bearer "+pat)
		r.AddCookie(cookie)
		res, err := s.Authenticate(r, defaultRules())
		if err != nil || res.Principal.Name != "alice" || res.Credential.Method != MethodBearer {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("R-AUTH-001 an expired token is 401 and never the anonymous response", func(t *testing.T) {
		_, err := s.Authenticate(req("GET", "/api/npm/npm-all/lodash", "Authorization", "Bearer "+expired), defaultRules())
		e := wantErr(t, err, 401, errs.CodeInvalidToken)
		if e.Challenge != `Basic realm="quader"` {
			t.Fatalf("package endpoints challenge with Basic: %q", e.Challenge)
		}
	})
	t.Run("R-AUTH-002 the management API challenge names invalid_token", func(t *testing.T) {
		_, err := s.Authenticate(req("GET", "/api/v1/tokens", "Authorization", "Bearer "+expired), defaultRules())
		e := wantErr(t, err, 401, errs.CodeInvalidToken)
		if e.Challenge != `Bearer realm="quader", error="invalid_token"` {
			t.Fatalf("challenge %q", e.Challenge)
		}
	})
	t.Run("R-AUTH-001 an identity-provider JWT as Bearer is refused without a lookup", func(t *testing.T) {
		before := ft.calls.Load()
		_, err := s.Authenticate(req("GET", "/api/v1/tokens", "Authorization", "Bearer eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ4In0.c2ln"), defaultRules())
		wantErr(t, err, 401, errs.CodeInvalidToken)
		if ft.calls.Load() != before {
			t.Fatal("a token-table query ran for a JWT")
		}
	})
	t.Run("R-AUTH-001 the break-glass password as Basic is refused without a lookup", func(t *testing.T) {
		before := ft.calls.Load()
		h := "Basic " + base64.StdEncoding.EncodeToString([]byte("breakglass:correct horse battery staple"))
		_, err := s.Authenticate(req("GET", "/api/v1/tokens", "Authorization", h), defaultRules())
		wantErr(t, err, 401, errs.CodeInvalidToken)
		if ft.calls.Load() != before {
			t.Fatal("a lookup ran for a password")
		}
	})
	t.Run("R-AUTH-001 an unknown scheme is a rejection, not anonymous", func(t *testing.T) {
		_, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Digest abc"), defaultRules())
		wantErr(t, err, 401, errs.CodeInvalidToken)
	})
	t.Run("R-AUTH-001 tokens in query parameters are not accepted", func(t *testing.T) {
		_, err := s.Authenticate(req("POST", "/api/v1/repositories?access_token="+pat), defaultRules())
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
	})
}

func TestR_AUTH_001_SessionRules(t *testing.T) {
	ft := &fakeTokens{}
	sess := session.Info{ID: "s1", Principal: alice}
	cookie := &http.Cookie{Name: SessionCookie, Value: "sess"}
	do := func(sv session.Validator, method, path string, ep EndpointRules) (Result, error) {
		s := newStage(ft, Options{Sessions: sv})
		r := req(method, path)
		r.AddCookie(cookie)
		return s.Authenticate(r, ep)
	}
	t.Run("R-AUTH-001 accepted on /api/v1 for every method", func(t *testing.T) {
		res, err := do(fakeSessions{info: sess}, "POST", "/api/v1/tokens", defaultRules())
		if err != nil || res.Credential.Method != MethodSession || res.Credential.SessionID != "s1" || len(res.Groups) != 1 {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("R-AUTH-001 accepted on /files for GET and PUT, ignored for POST", func(t *testing.T) {
		for _, m := range []string{"GET", "HEAD", "PUT", "DELETE"} {
			if res, err := do(fakeSessions{info: sess}, m, "/files/r/x", defaultRules()); err != nil || res.Credential.Method != MethodSession {
				t.Fatalf("%s: %+v %v", m, res, err)
			}
		}
		_, err := do(fakeSessions{info: sess}, "POST", "/files/r/x", closedRules())
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
		if res, err := do(fakeSessions{info: sess}, "POST", "/files/r/x", defaultRules()); err != nil || !res.Anonymous {
			t.Fatalf("POST: %+v %v, want the cookie ignored and the request anonymous", res, err)
		}
	})
	t.Run("R-AUTH-001 on /api/<format> only GET and HEAD", func(t *testing.T) {
		if res, err := do(fakeSessions{info: sess}, "GET", "/api/npm/r/x", defaultRules()); err != nil || res.Credential.Method != MethodSession {
			t.Fatalf("%+v %v", res, err)
		}
		_, err := do(fakeSessions{info: sess}, "PUT", "/api/npm/r/x", closedRules())
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
	})
	t.Run("R-AUTH-001 on the documentation site /docs only GET and HEAD", func(t *testing.T) {
		for _, m := range []string{"GET", "HEAD"} {
			if res, err := do(fakeSessions{info: sess}, m, "/docs/use/packages", defaultRules()); err != nil || res.Credential.Method != MethodSession {
				t.Fatalf("%s: %+v %v", m, res, err)
			}
		}
		if res, err := do(fakeSessions{info: sess}, "POST", "/docs/", defaultRules()); err != nil || !res.Anonymous {
			t.Fatalf("POST: %+v %v, want the cookie ignored and the request anonymous", res, err)
		}
	})
	t.Run("R-EP-010 ignored on an endpoint whose surface holds no ui", func(t *testing.T) {
		ep := closedRules()
		ep.AcceptsSession = false
		_, err := do(fakeSessions{info: sess}, "GET", "/api/v1/tokens", ep)
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
	})
	t.Run("R-AUTH-001 an ended session is 401 session_expired and never anonymous", func(t *testing.T) {
		_, err := do(fakeSessions{err: session.ErrInvalid}, "GET", "/api/v1/tokens", defaultRules())
		wantErr(t, err, 401, "session_expired")
	})
	t.Run("R-AUTH-001 the login options ignore the cookie, so an ended session leaves the sign-in screen reachable", func(t *testing.T) {
		res, err := do(fakeSessions{err: session.ErrInvalid}, "GET", "/api/v1/auth/login-options", defaultRules())
		if err != nil || !res.Anonymous {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("R-UI-225 the legal pages ignore the cookie too: an ended session does not stand before the imprint", func(t *testing.T) {
		res, err := do(fakeSessions{err: session.ErrInvalid}, "GET", "/api/v1/legal", defaultRules())
		if err != nil || !res.Anonymous {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("R-AUTH-012 a failed CSRF check is 403", func(t *testing.T) {
		_, err := do(fakeSessions{info: sess, csrfErr: session.ErrCSRF}, "POST", "/api/v1/tokens", defaultRules())
		wantErr(t, err, 403, "csrf_failed")
	})
	t.Run("R-AUTH-001 a replica without sessions ignores the cookie", func(t *testing.T) {
		s := newStage(ft, Options{})
		r := req("GET", "/api/v1/tokens")
		r.AddCookie(cookie)
		_, err := s.Authenticate(r, closedRules())
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
	})
}

func TestR_AUTH_037_AnonymousAccess(t *testing.T) {
	ft := &fakeTokens{}
	on := newStage(ft, Options{})
	// closedRules is an endpoint whose auth.anonymous is false: no request becomes anonymous there (R-EP-010), the operator's
	// ceiling of public content (R-AUTH-037).
	closedRules := func() EndpointRules {
		ep := defaultRules()
		ep.Anonymous = false
		return ep
	}
	t.Run("R-AUTH-037 a closed endpoint: a package request without credentials is 401 with the Basic challenge", func(t *testing.T) {
		_, err := on.Authenticate(req("GET", "/api/npm/npm-all/lodash"), closedRules())
		e := wantErr(t, err, 401, errs.CodeCredentialsRequired)
		if e.Challenge != `Basic realm="quader"` {
			t.Fatalf("challenge %q", e.Challenge)
		}
	})
	t.Run("R-AUTH-002 a browser never gets the Basic challenge, a package client still does", func(t *testing.T) {
		for _, tc := range []struct {
			path string
			hdr  []string
			want string
		}{
			{"/files/generic-local/a.bin", nil, `Basic realm="quader"`},
			{"/api/npm/npm-all/lodash", nil, `Basic realm="quader"`},
			{"/files/generic-local/a.bin", []string{"Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", "document"}, `Bearer realm="quader"`},
			{"/api/npm/npm-all/lodash", []string{"Sec-Fetch-Mode", "cors"}, `Bearer realm="quader"`},
			{"/favicon.ico", []string{"Sec-Fetch-Dest", "image"}, `Bearer realm="quader"`},
			{"/favicon.ico", nil, `Bearer realm="quader"`},
			{"/robots.txt", nil, `Bearer realm="quader"`},
		} {
			_, err := on.Authenticate(req("GET", tc.path, tc.hdr...), closedRules())
			e := wantErr(t, err, 401, errs.CodeCredentialsRequired)
			if e.Challenge != tc.want {
				t.Errorf("%s %v: challenge %q, want %q", tc.path, tc.hdr, e.Challenge, tc.want)
			}
		}
	})
	t.Run("R-AUTH-037 the request runs as the anonymous principal; the levels decide what it reads", func(t *testing.T) {
		res, err := on.Authenticate(req("GET", "/api/npm/npm-all/lodash"), defaultRules())
		if err != nil || !res.Anonymous || res.Principal.ID != principal.AnonymousID || res.Principal.Kind != principal.KindAnonymous {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("R-AUTH-037 anonymous never passes an unsafe method on /api/v1", func(t *testing.T) {
		_, err := on.Authenticate(req("POST", "/api/v1/repositories"), defaultRules())
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
	})
	t.Run("R-AUTH-037 the hard limit of /api/v1 holds for a path the router unescapes to /api/v1", func(t *testing.T) {
		// ServeMux routes on the unescaped segments, so /api/v%31/… reaches the management API: the limit reads the
		// path the router routes by, never the escaped one as received.
		mux := http.NewServeMux()
		for _, p := range []string{"/api/v1/", "/api/", "/"} {
			mux.Handle(p, http.NotFoundHandler())
		}
		if _, p := mux.Handler(req("POST", "/api/v%31/projects")); p != "/api/v1/" {
			t.Fatalf("the premise: ServeMux routes /api/v%%31/projects to %q", p)
		}
		for _, c := range []struct{ m, p string }{
			{"POST", "/api/v%31/projects"},
			{"DELETE", "/api/v%31/projects/it/repositories/npm-local"},
			{"PATCH", "/%61pi/v1/settings/auth"},
			{"PUT", "/api/%761/projects/it/repositories/npm-local"},
			{"POST", "/api/v%31"},
		} {
			_, err := on.Authenticate(req(c.m, c.p), defaultRules())
			e := wantErr(t, err, 401, errs.CodeCredentialsRequired)
			if e.Challenge != `Bearer realm="quader"` {
				t.Errorf("%s %s: challenge %q, the one of /api/v1", c.m, c.p, e.Challenge)
			}
		}
		// The same paths with a safe method stay anonymous, as /api/v1 does.
		if res, err := on.Authenticate(req("GET", "/api/v%31/projects"), defaultRules()); err != nil || !res.Anonymous {
			t.Fatalf("GET: %+v %v", res, err)
		}
	})
	t.Run("R-AUTH-037 an escape never opens a route: the always-open rules read the path as received", func(t *testing.T) {
		for _, c := range []struct{ m, p string }{
			{"POST", "/api/v1/tokens/revok%65"},
			{"POST", "/api/v1/auth%2Fdevice/authorize"},
		} {
			_, err := on.Authenticate(req(c.m, c.p), defaultRules())
			wantErr(t, err, 401, errs.CodeCredentialsRequired)
		}
	})
	t.Run("R-AUTH-001 the session cookie's path rule reads the path the router routes by", func(t *testing.T) {
		live := newStage(ft, Options{Sessions: fakeSessions{info: session.Info{ID: "s1", Principal: alice}}})
		ep := defaultRules()
		ep.AcceptsSession = true
		// /api/np%6d/… is a package route to the router: the cookie is ignored for an unsafe method, as on /api/npm/….
		for _, p := range []string{"/api/np%6d/it/npm-local/pkg", "/api/npm/it/npm-local/pkg"} {
			res, err := live.Authenticate(req("PUT", p, "Cookie", SessionCookie+"=sess"), ep)
			if err != nil || res.Credential.Method == MethodSession {
				t.Errorf("PUT %s: %+v %v, want the cookie ignored", p, res, err)
			}
		}
		// /api/v%31/… is the management API: the cookie is the credential for every method.
		res, err := live.Authenticate(req("POST", "/api/v%31/projects", "Cookie", SessionCookie+"=sess"), ep)
		if err != nil || res.Credential.Method != MethodSession {
			t.Errorf("POST /api/v%%31/projects: %+v %v, want the session", res, err)
		}
	})
	t.Run("R-EP-010 an endpoint with auth.anonymous false makes no request anonymous", func(t *testing.T) {
		ep := defaultRules()
		ep.Anonymous = false
		_, err := on.Authenticate(req("GET", "/api/npm/npm-all/lodash"), ep)
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
	})
	t.Run("R-AUTH-037 the always-open routes need no credential", func(t *testing.T) {
		for _, c := range []struct{ m, p string }{
			{"GET", "/api/v1/auth/login-options"},
			{"GET", "/auth/oidc/corp/start"},
			{"POST", "/auth/local/login"},
			{"POST", "/api/v1/tokens/revoke"},
			{"POST", "/api/v1/auth/device/authorize"},
			{"GET", "/-/v1/login"},
			{"GET", "/api/v1/legal"},
			{"HEAD", "/api/v1/legal"},
		} {
			res, err := on.Authenticate(req(c.m, c.p), defaultRules())
			if err != nil || !res.Anonymous {
				t.Errorf("%s %s: %+v %v", c.m, c.p, res, err)
			}
		}
		// The legal pages are open for reading only: an unsafe method stays under the hard limit of /api/v1 (R-UI-225).
		_, err := on.Authenticate(req("POST", "/api/v1/legal"), defaultRules())
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
	})
	t.Run("R-ARCH-001 a route of a family the process does not serve is not always open: it is decided like an unknown path", func(t *testing.T) {
		packagesOnly := defaultRules()
		packagesOnly.PublicRoute = func(r *http.Request) bool { return r.URL.Path == "/api/v1/system/ping" }
		packagesOnly.Served = func(r *http.Request) bool {
			p := r.URL.Path
			return p == "/files/x" || p == "/does-not-exist" || strings.HasPrefix(p, "/api/npm/")
		}
		for _, c := range []struct{ m, p string }{
			{"GET", "/"},
			{"GET", "/ui/"},
			{"GET", "/auth/oidc/corp/start"},
			{"POST", "/auth/local/login"},
			{"GET", "/api/v1/auth/login-options"},
			{"GET", "/api/v1/legal"},
			{"GET", "/api/v1/system/ping"},
			{"POST", "/api/v1/auth/oidc/token"},
			{"POST", "/api/v1/tokens/revoke"},
		} {
			// An unserved route is anonymous exactly as an unknown path of the same method is, never more and never less: the
			// hard limit of /api/v1 is a rule of the served API (Q-ARCH-306).
			res, err := on.Authenticate(req(c.m, c.p), packagesOnly)
			wantRes, wantE := on.Authenticate(req(c.m, "/does-not-exist"), packagesOnly)
			if (err == nil) != (wantE == nil) || res.Anonymous != wantRes.Anonymous {
				t.Errorf("%s %s: %+v %v; the unknown path: %+v %v", c.m, c.p, res, err, wantRes, wantE)
			}
			// On an endpoint that admits no anonymous request, the answer is the unknown path's 401 as well.
			closed := packagesOnly
			closed.Anonymous = false
			_, got := on.Authenticate(req(c.m, c.p), closed)
			wantErr(t, got, 401, errs.CodeCredentialsRequired)
			if _, want := on.Authenticate(req("GET", "/does-not-exist"), closed); want == nil || got.Error() != want.Error() {
				t.Errorf("%s %s: %v differs from the unknown path's %v", c.m, c.p, got, want)
			}
		}
		// A route it does serve stays open.
		if res, err := on.Authenticate(req("GET", "/api/npm/it/npm-all/-/v1/login"), packagesOnly); err != nil || !res.Anonymous {
			t.Errorf("the npm login start on packages: %+v %v", res, err)
		}
		// Without the rule, every family is served, as before.
		if res, err := on.Authenticate(req("GET", "/ui/"), defaultRules()); err != nil || !res.Anonymous {
			t.Errorf("served is nil: %+v %v", res, err)
		}
	})
	t.Run("R-AUTH-037 a public management operation is reachable anonymously with an unsafe method, another is not", func(t *testing.T) {
		ep := defaultRules()
		ep.PublicRoute = func(r *http.Request) bool { return r.URL.Path == "/api/v1/system/ping" }
		if res, err := on.Authenticate(req("POST", "/api/v1/system/ping"), ep); err != nil || !res.Anonymous {
			t.Fatalf("%+v %v", res, err)
		}
		_, err := on.Authenticate(req("POST", "/api/v1/system/replicas"), ep)
		wantErr(t, err, 401, errs.CodeCredentialsRequired)
	})
	t.Run("R-AUTH-001 exchange routes receive the ID token as Authorization without evaluation", func(t *testing.T) {
		for _, p := range []string{"/api/v1/auth/oidc/token", "/-/npm/v1/oidc/token/exchange/package/@acme%2Fui", "/api/npm/it/npm-all/-/npm/v1/oidc/token/exchange/package/@acme%2Fui"} {
			res, err := on.Authenticate(req("POST", p, "Authorization", "Bearer eyJhbGciOiJSUzI1NiJ9.e30.c2ln"), defaultRules())
			if err != nil || !res.Anonymous {
				t.Errorf("%s: %+v %v", p, res, err)
			}
		}
		_, err := on.Authenticate(req("GET", "/api/npm/npm-all/@acme%2Fui", "Authorization", "Bearer eyJhbGciOiJSUzI1NiJ9.e30.c2ln"), defaultRules())
		wantErr(t, err, 401, errs.CodeInvalidToken)
	})
	t.Run("R-API-087 an operation that ignores credentials reads none: an invalid token or cookie is anonymous, a closed endpoint refuses all", func(t *testing.T) {
		const badge = "/api/v1/projects/it/repositories/npm-pub/badges/malware.svg"
		ep := defaultRules()
		ep.CredentialsIgnored = func(r *http.Request) bool { return r.URL.Path == badge }
		for _, hdr := range [][]string{nil, {"Authorization", "Bearer qdr_pat_notatoken"}, {"Authorization", "Basic YTpi"}, {"Cookie", SessionCookie + "=forged"}} {
			if res, err := on.Authenticate(req("GET", badge, hdr...), ep); err != nil || !res.Anonymous {
				t.Errorf("%v: %+v %v", hdr, res, err)
			}
		}
		// Another route reads its credential as before.
		_, err := on.Authenticate(req("GET", "/api/v1/system/replicas", "Authorization", "Bearer qdr_pat_notatoken"), ep)
		wantErr(t, err, 401, errs.CodeInvalidToken)
		ep.Anonymous = false
		for _, hdr := range [][]string{nil, {"Authorization", "Bearer qdr_pat_notatoken"}} {
			_, err := on.Authenticate(req("GET", badge, hdr...), ep)
			wantErr(t, err, 401, errs.CodeCredentialsRequired)
		}
	})
}

// signInRoutes are the routes a request without a credential reaches on every endpoint that serves the web interface, whatever its
// auth.anonymous (R-AUTH-037 "Always unauthenticated"): the whole list of the sign-in, one row per rule and method.
var signInRoutes = []struct{ m, p string }{
	{"GET", "/"},
	{"HEAD", "/"},
	{"GET", "/ui"},
	{"GET", "/ui/"},
	{"HEAD", "/ui/login"},
	{"GET", "/auth/oidc/corp/start"},
	{"GET", "/auth/oidc/corp/callback"},
	{"POST", "/auth/local/login"},
	{"POST", "/auth/local/challenge"},
	{"POST", "/auth/logout"},
	{"GET", "/auth/cli/s3cret"},
	{"GET", "/api/v1/auth/login-options"},
	{"GET", "/api/v1/legal"},
	{"HEAD", "/api/v1/legal"},
	{"GET", "/api/v1/system/banner"},
	{"HEAD", "/api/v1/system/banner"},
	{"GET", "/api/v1/system/theme"},
	{"HEAD", "/api/v1/system/theme"},
	{"GET", "/api/v1/system/time-format"},
	{"HEAD", "/api/v1/system/time-format"},
	{"POST", "/api/v1/tokens/revoke"},
	{"PUT", "/api/npm/it/npm-all/-/user/org.couchdb.user:alice"},
	{"DELETE", "/api/npm/it/npm-all/-/user/token/qdr_pat_x"},
}

// pollStarts and codeStarts are the routes at which a command-line login that ends in the browser begins, npm's and the device grant's,
// and Terraform's: a request without a credential reaches them where the endpoint offers the login (R-AUTH-037).
var (
	pollStarts = []struct{ m, p string }{
		{"POST", "/api/v1/auth/device/authorize"},
		{"POST", "/api/v1/auth/device/token"},
		{"POST", "/-/v1/login"},
		{"POST", "/api/npm/it/npm-all/-/v1/login"},
	}
	codeStarts = []struct{ m, p string }{
		{"GET", "/.well-known/terraform.json"},
		{"HEAD", "/.well-known/terraform.json"},
		{"GET", "/api/v1/auth/code/authorize"},
		{"POST", "/api/v1/auth/code/token"},
	}
)

// TestR_AUTH_037_AClosedEndpointOpensTheStartOfTheLoginsItOffers: with auth.anonymous false, the start of a command-line login answers
// without a credential on the endpoint that offers it, with or without the web interface; where the endpoint does not, it is the one 401
// of an unknown path. On an endpoint that admits anonymous requests the start reaches its handler either way, which says why.
func TestR_AUTH_037_AClosedEndpointOpensTheStartOfTheLoginsItOffers(t *testing.T) {
	s := newStage(&fakeTokens{}, Options{})
	unknown := outcomeOf(s.Authenticate(req("GET", "/does-not-exist"), closedRules()))
	if unknown.Status != 401 {
		t.Fatalf("the unknown path: %+v", unknown)
	}
	check := func(what string, ep EndpointRules, m, p string, open bool) {
		t.Helper()
		got := outcomeOf(s.Authenticate(req(m, p), ep))
		want := unknown
		if strings.HasPrefix(p, "/api/npm/") {
			want.Challenge = `Basic realm="quader"` // a package client gets the Basic challenge (R-AUTH-002)
		}
		if got.Anonymous != open || !open && got != want {
			t.Errorf("%s: %s %s: %+v, want open %v", what, m, p, got, open)
		}
	}
	for _, c := range []struct {
		what                          string
		signIn, browser, code, opened bool
	}{
		{"a further endpoint that offers every login", false, true, true, false},
		{"a further endpoint without the management API", false, true, false, false},
		{"a further endpoint with its defaults", false, false, false, false},
		{"the web interface where personal tokens are refused", true, false, false, false},
		{"an endpoint that admits anonymous requests and offers none", false, false, false, true},
	} {
		ep := closedRules()
		ep.SignIn, ep.BrowserLogin, ep.CodeLogin, ep.Anonymous = c.signIn, c.browser, c.code, c.opened
		for _, r := range pollStarts {
			check(c.what, ep, r.m, r.p, c.browser || c.opened)
		}
		for _, r := range codeStarts {
			check(c.what, ep, r.m, r.p, c.code || c.opened)
		}
	}
	ep := closedRules()
	ep.BrowserLogin, ep.CodeLogin = true, true
	for _, r := range []struct{ m, p string }{
		// Only the methods of the login, the document at the host's root, and the path as received.
		{"POST", "/.well-known/terraform.json"},
		{"GET", "/.well-known/terraform%2Ejson"},
		{"GET", "/.well-known/terraform.json/x"},
		{"GET", "/.well-known/x"},
		{"POST", "/api/v1/auth/code/authorize"},
		{"GET", "/api/v1/auth/code/token"},
		{"GET", "/api/v1/auth/cod%65/authorize"},
		// The sign-in is the web interface's endpoint's.
		{"GET", "/ui/"},
		{"POST", "/auth/local/login"},
		{"POST", "/api/v1/tokens/revoke"},
		{"PUT", "/api/npm/it/npm-all/-/user/org.couchdb.user:alice"},
	} {
		check("no start of a login", ep, r.m, r.p, false)
	}
}

// TestR_AUTH_036_ALoginIsNotStoppedByTheTokenItReplaces: Terraform's login begins with the discovery document, and a client that still
// holds a token sends it there. Where the endpoint offers the login, a token the stage refuses is counted as refused and the request
// answered as the same request without a credential, on an open and on a closed endpoint. A valid token decides as before, and every
// other refusal stands.
func TestR_AUTH_036_ALoginIsNotStoppedByTheTokenItReplaces(t *testing.T) {
	const discovery = "/.well-known/terraform.json"
	valid, expired, disabled, down := newToken(t, token.TypePAT), newToken(t, token.TypePAT), newToken(t, token.TypePAT), newToken(t, token.TypePAT)
	fixture := func(o Options) (*Stage, *prometheus.Registry) {
		reg := prometheus.NewRegistry()
		m, err := principal.NewMetrics(reg)
		if err != nil {
			t.Fatal(err)
		}
		o.Metrics = m
		return newStage(&fakeTokens{
			known:  map[string]token.Info{valid: {ID: "t1", Type: token.TypePAT, Owner: alice, Scope: token.Scope{Inherit: true}}},
			errFor: map[string]error{expired: token.ErrExpired, disabled: token.ErrOwner, down: errors.New("connection reset")},
		}, o), reg
	}
	open, closed := defaultRules(), closedRules()
	open.CodeLogin, closed.CodeLogin = true, true
	s, _ := fixture(Options{})

	for what, ep := range map[string]EndpointRules{"open": open, "closed": closed} {
		for _, m := range []string{"GET", "HEAD"} {
			for name, h := range map[string]string{
				"an expired token": "Bearer " + expired, "an unknown token": "Bearer " + newToken(t, token.TypePAT),
				"a disabled owner's token": "Bearer " + disabled, "a value that is no token": "Bearer x",
			} {
				if got := outcomeOf(s.Authenticate(req(m, discovery, "Authorization", h), ep)); !got.Anonymous {
					t.Errorf("%s: %s with %s: %+v, want the anonymous result", what, m, name, got)
				}
			}
		}
		if res, err := s.Authenticate(req("GET", discovery, "Authorization", "Bearer "+valid), ep); err != nil || res.Anonymous || res.Principal.Name != "alice" {
			t.Errorf("%s: a valid token: %+v %v, want its owner", what, res, err)
		}
		_, err := s.Authenticate(req("GET", discovery, "Authorization", "Bearer "+down), ep)
		wantErr(t, err, 503, errs.CodeDatabaseUnavailable)
		for _, r := range []struct{ m, p string }{
			{"POST", discovery},
			{"GET", "/.well-known/terraform%2Ejson"},
			{"GET", "/api/terraform/infra/tf-local" + discovery},
			{"GET", "/api/terraform/infra/tf-local/v1/modules/acme/network/aws/versions"},
			{"POST", "/api/v1/auth/code/token"},
		} {
			_, err := s.Authenticate(req(r.m, r.p, "Authorization", "Bearer "+expired), ep)
			wantErr(t, err, 401, errs.CodeInvalidToken)
		}
		ep.CodeLogin = false
		_, err = s.Authenticate(req("GET", discovery, "Authorization", "Bearer "+expired), ep)
		wantErr(t, err, 401, errs.CodeInvalidToken)
	}

	t.Run("R-AUTH-038 the refused token is counted once and throttled", func(t *testing.T) {
		s, reg := fixture(Options{Limiter: NewLocalLimiter(1, time.Minute, nil, nil), ClientAddr: clientAddr("203.0.113.9")})
		if res, err := s.Authenticate(req("GET", discovery, "Authorization", "Bearer "+expired), closed); err != nil || !res.Anonymous {
			t.Fatalf("the first: %+v %v", res, err)
		}
		if got := attempts(t, reg); len(got) != 1 || got["bearer/failure/expired"] != 1 {
			t.Errorf("quader_auth_attempts_total: %v, want one refused token", got)
		}
		_, err := s.Authenticate(req("GET", discovery, "Authorization", "Bearer "+expired), closed)
		wantErr(t, err, 429, errs.CodeRateLimited)
	})
	t.Run("R-AUTH-036 the browser's start reads neither a cookie nor a header", func(t *testing.T) {
		const authorize = "/api/v1/auth/code/authorize"
		s, _ := fixture(Options{Sessions: fakeSessions{err: session.ErrInvalid}})
		for what, ep := range map[string]EndpointRules{"open": open, "closed": closed} {
			ep.CredentialsIgnored = func(r *http.Request) bool { return r.URL.Path == authorize } // declared in the API document
			for _, hdr := range [][]string{{"Cookie", SessionCookie + "=sess"}, {"Authorization", "Bearer " + expired}} {
				if got := outcomeOf(s.Authenticate(req("GET", authorize, hdr...), ep)); !got.Anonymous {
					t.Errorf("%s with %s: %+v, want the anonymous result", what, hdr[0], got)
				}
			}
		}
	})
}

// TestR_AUTH_035_TheHeaderIsNoCredentialOnTheRoutesOfNpmsLogin: npm's start, its legacy login, its logout and the poll of the web login
// carry their credential themselves, so the token line a client keeps for the registry decides nothing there: a request with one that no
// longer authenticates is answered as the same request without it, on an endpoint that is open, closed with the sign-in, or closed.
func TestR_AUTH_035_TheHeaderIsNoCredentialOnTheRoutesOfNpmsLogin(t *testing.T) {
	stale, valid := newToken(t, token.TypePAT), newToken(t, token.TypePAT)
	ft := &fakeTokens{known: map[string]token.Info{valid: {ID: "t1", Type: token.TypePAT, Owner: alice, Scope: token.Scope{Inherit: true}}}}
	s := newStage(ft, Options{Sessions: fakeSessions{err: session.ErrInvalid}})
	login, signIn := closedRules(), closedRules()
	login.BrowserLogin = true
	signIn.SignIn, signIn.BrowserLogin = true, true
	routes := []struct{ m, p string }{
		{"POST", "/api/npm/it/npm-all/-/v1/login"},
		{"POST", "/-/v1/login"},
		{"PUT", "/api/npm/it/npm-all/-/user/org.couchdb.user:alice"},
		{"DELETE", "/api/npm/it/npm-all/-/user/token/" + stale},
		{"GET", "/auth/cli/s3cret"},
	}
	for what, ep := range map[string]EndpointRules{"open": defaultRules(), "closed": closedRules(), "offers the login": login, "the web interface": signIn} {
		for _, r := range routes {
			want := outcomeOf(s.Authenticate(req(r.m, r.p), ep))
			if (what == "open" || what == "the web interface") && !want.Anonymous {
				t.Errorf("%s: %s %s without a credential: %+v, want the anonymous result", what, r.m, r.p, want)
			}
			for name, hdr := range map[string][]string{
				"a token that no longer authenticates": {"Authorization", "Bearer " + stale},
				"a valid token":                        {"Authorization", "Bearer " + valid},
				"a scheme the stage does not read":     {"Authorization", "Negotiate abc"},
				"an ended session":                     {"Cookie", SessionCookie + "=sess"},
			} {
				if got := outcomeOf(s.Authenticate(req(r.m, r.p, hdr...), ep)); got != want {
					t.Errorf("%s: %s %s with %s: %+v, without it %+v", what, r.m, r.p, name, got, want)
				}
			}
		}
	}
	// Other methods and the user document keep the header as their credential.
	for _, r := range []struct{ m, p string }{
		{"GET", "/api/npm/it/npm-all/-/user/org.couchdb.user:alice"},
		{"GET", "/api/npm/it/npm-all/-/v1/login"},
		{"GET", "/api/npm/it/npm-all/-/user/token/" + stale},
		{"DELETE", "/api/nuget/it/npm-all/-/user/token/" + stale},
	} {
		_, err := s.Authenticate(req(r.m, r.p, "Authorization", "Bearer "+stale), defaultRules())
		wantErr(t, err, 401, errs.CodeInvalidToken)
	}
	// Where the endpoint opens no route of the sign-in, the logout is opened by the token it names, as every route there is by a
	// token: one the endpoint accepts passes and is no caller of the request, one it refuses is the 401 of an unknown path.
	res, err := s.Authenticate(req("DELETE", "/api/npm/it/npm-all/-/user/token/"+valid), closedRules())
	if err != nil || !res.Anonymous {
		t.Errorf("the logout of a valid token on a closed endpoint: %+v %v", res, err)
	}
	sat := closedRules()
	sat.TokenTypes = []token.Type{token.TypeSAT}
	_, err = s.Authenticate(req("DELETE", "/api/npm/it/npm-all/-/user/token/"+valid), sat)
	wantErr(t, err, 401, errs.CodeCredentialsRequired)
}

// TestR_AUTH_037_AClosedEndpointWithTheWebInterfaceOpensTheSignInOnly: with auth.anonymous false, the endpoint whose surface holds ui
// answers the sign-in's routes without a credential and nothing that reads content, and an endpoint without ui answers every request
// without a credential with the one 401 (R-EP-010 item 4, R-EP-005).
func TestR_AUTH_037_AClosedEndpointWithTheWebInterfaceOpensTheSignInOnly(t *testing.T) {
	s := newStage(&fakeTokens{}, Options{})
	signIn := closedRules()
	signIn.SignIn = true
	// Every operation of the management API as if declared public, the reads of projects, packages and search among them.
	signIn.PublicRoute = func(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/api/v1/") }

	t.Run("R-AUTH-037 the routes of the sign-in are open", func(t *testing.T) {
		for _, c := range signInRoutes {
			if got := outcomeOf(s.Authenticate(req(c.m, c.p), signIn)); !got.Anonymous {
				t.Errorf("%s %s: %+v, want the anonymous result", c.m, c.p, got)
			}
		}
	})
	t.Run("R-EP-010 everything else is 401, a public operation and a public level too", func(t *testing.T) {
		const badge = "/api/v1/projects/it/repositories/npm-pub/badges/malware.svg"
		refusals := 0
		ep := signIn
		ep.CredentialsIgnored = func(r *http.Request) bool { return r.URL.Path == badge }
		ep.Refused = func(_ *http.Request, f Refusal) {
			if f.Reason == RefusedAnonymous {
				refusals++
			}
		}
		bearer, basic := `Bearer realm="quader"`, `Basic realm="quader"`
		probes := []struct{ m, p, challenge string }{
			{"GET", "/does-not-exist", bearer},
			{"GET", "/api/v1/projects", bearer},
			{"GET", "/api/v1/search", bearer},
			{"GET", "/api/v1/system/ping", bearer},
			{"GET", "/api/v1/auth/whoami", bearer},
			{"GET", badge, bearer},
			{"GET", "/docs/", bearer},
			{"GET", "/api/npm/it/npm-all/lodash", basic},
			{"GET", "/files/it/generic-local/a.bin", basic},
			{"GET", "/v2/", bearer},
			// Only the methods of the list, and only the path as received.
			{"POST", "/", bearer},
			{"POST", "/ui/", bearer},
			{"POST", "/api/v1/legal", bearer},
			{"PUT", "/api/v1/system/theme", bearer},
			{"GET", "/u%69/", bearer},
			{"POST", "/api/v1/tokens/revok%65", bearer},
		}
		for _, c := range probes {
			got := outcomeOf(s.Authenticate(req(c.m, c.p), ep))
			if got.Status != 401 || got.Code != errs.CodeCredentialsRequired || got.Challenge != c.challenge {
				t.Errorf("%s %s: %+v, want 401 credentials_required with %s", c.m, c.p, got, c.challenge)
			}
		}
		if refusals != len(probes) {
			t.Errorf("%d refusals counted of %d", refusals, len(probes))
		}
		if _, err := s.AuthenticateTokenRequest(req("GET", "/v2/_token"), ep, Presented{method: MethodNone}); err == nil {
			t.Error("the registry's token service hands an anonymous token out on a closed endpoint")
		}
	})
	t.Run("R-EP-005 an endpoint without the web interface answers each of them like an unknown path", func(t *testing.T) {
		want := outcomeOf(s.Authenticate(req("GET", "/does-not-exist"), closedRules()))
		if want.Status != 401 {
			t.Fatalf("the unknown path: %+v", want)
		}
		for _, c := range signInRoutes {
			got := outcomeOf(s.Authenticate(req(c.m, c.p), closedRules()))
			if strings.HasPrefix(c.p, "/api/npm/") {
				got.Challenge = want.Challenge // a package client gets the Basic challenge (R-AUTH-002)
			}
			if got != want {
				t.Errorf("%s %s: %+v, the unknown path: %+v", c.m, c.p, got, want)
			}
		}
	})
	t.Run("R-ARCH-001 a process opens only what it serves", func(t *testing.T) {
		for role, open := range map[string]func(string) bool{
			"packages": func(p string) bool {
				return p == "/-/v1/login" || strings.HasPrefix(p, "/api/npm/") || strings.HasPrefix(p, "/.well-known/")
			},
			"api": func(p string) bool {
				return p != "/-/v1/login" && !strings.HasPrefix(p, "/api/npm/") && !strings.HasPrefix(p, "/.well-known/")
			},
		} {
			ep := signIn
			ep.BrowserLogin, ep.CodeLogin = true, true
			ep.Served = servedBy(role)
			want := outcomeOf(s.Authenticate(req("GET", "/does-not-exist"), ep))
			for _, c := range slices.Concat(signInRoutes, pollStarts, codeStarts) {
				got := outcomeOf(s.Authenticate(req(c.m, c.p), ep))
				if open(c.p) != got.Anonymous || !got.Anonymous && got != want {
					t.Errorf("%s: %s %s: %+v, open %v, the unknown path: %+v", role, c.m, c.p, got, open(c.p), want)
				}
			}
		}
	})
	t.Run("R-AUTH-001 a refused credential on an open route is 401, never the anonymous result", func(t *testing.T) {
		_, err := s.Authenticate(req("GET", "/auth/oidc/corp/start", "Authorization", "Bearer "+newToken(t, token.TypePAT)), signIn)
		wantErr(t, err, 401, errs.CodeInvalidToken)
	})
}

// servedBy is the family rule of httpserver.Endpoint.ServesRequest for the default endpoint of a role: api serves ui, api
// and ci_exchange, packages serves packages and files, and a path of no family is served by both (the router decides it).
func servedBy(role string) func(*http.Request) bool {
	return func(r *http.Request) bool {
		p := r.URL.Path
		switch {
		case p == "/", p == "/ui" || strings.HasPrefix(p, "/ui/"), strings.HasPrefix(p, "/auth/"), strings.HasPrefix(p, "/api/v1/"):
			return role == "api"
		case strings.HasPrefix(p, "/files/"), strings.HasPrefix(p, "/api/"), strings.HasPrefix(p, "/v2/"), p == "/-/v1/login",
			strings.HasPrefix(p, "/.well-known/"):
			return role == "packages"
		}
		return true
	}
}

// outcome is what a client sees of the stage's verdict.
type outcome struct {
	Anonymous                      bool
	Method                         Method
	Status                         int
	Code, Detail, Challenge, Other string
}

func outcomeOf(res Result, err error) outcome {
	if err == nil {
		return outcome{Anonymous: res.Anonymous, Method: res.Credential.Method}
	}
	e, ok := errs.As(err)
	if !ok {
		return outcome{Other: err.Error()}
	}
	return outcome{Status: e.Status(), Code: e.Code, Detail: e.Detail, Challenge: e.Challenge}
}

// TestR_ARCH_001_EveryPathRuleOfTheStageAsksWhetherTheFamilyIsServed: on a role that does not serve a route's family, the
// stage's verdict on the request is the one on GET (or the same method of) /does-not-exist, whatever the request carries:
// no credential, a rejected token, a valid token, an ended or a live session cookie, from a package client or a browser,
// with the endpoint closed to anonymous requests and open (R-EP-005, Q-ARCH-302, Q-ARCH-306). The challenge (Basic on /files/ and the
// package protocols, error="invalid_token" on /api/v1), the cookie's path rule and the hard limit of /api/v1 are rules
// of the served family.
func TestR_ARCH_001_EveryPathRuleOfTheStageAsksWhetherTheFamilyIsServed(t *testing.T) {
	pat := newToken(t, token.TypePAT)
	unknownPAT := newToken(t, token.TypePAT)
	ft := &fakeTokens{known: map[string]token.Info{pat: {ID: "t1", Type: token.TypePAT, Owner: alice, Scope: token.Scope{Inherit: true}}}}
	live := fakeSessions{info: session.Info{ID: "s1", Principal: alice}}
	ended := fakeSessions{err: session.ErrInvalid}
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("alice:"+unknownPAT))
	credentials := map[string][]string{
		"no credential":    nil,
		"a valid token":    {"Authorization", "Bearer " + pat},
		"a rejected token": {"Authorization", "Bearer " + unknownPAT},
		"a rejected Basic": {"Authorization", basic},
		"a scheme of none": {"Authorization", "Negotiate abc"},
		"a session cookie": {"Cookie", SessionCookie + "=sess"},
		"a browser":        {"Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", "document"},
	}
	unserved := map[string][]struct{ m, p string }{
		"api": {
			{"GET", "/files/generic-local/a.bin"},
			{"PUT", "/files/generic-local/a.bin"},
			{"DELETE", "/files/generic-local/a.bin"},
			{"GET", "/api/npm/npm-all/lodash"},
			{"HEAD", "/api/npm/npm-all/lodash"},
			{"GET", "/v2/"},
			{"GET", "/-/v1/login"},
		},
		"packages": {
			{"GET", "/"},
			{"GET", "/ui/"},
			{"GET", "/auth/oidc/corp/start"},
			{"GET", "/api/v1/system/ping"},
			{"GET", "/api/v1/repositories"},
			{"POST", "/api/v1/repositories"},
			{"PATCH", "/api/v1/settings/auth"},
			{"POST", "/api/v1/auth/oidc/token"},
			{"GET", "/api/v1/auth/login-options"},
			{"GET", "/api/v1/legal"},
		},
	}
	for role, probes := range unserved {
		for anon, open := range map[string]bool{"off": false, "on": true} {
			for name, sessions := range map[string]fakeSessions{"live": live, "ended": ended} {
				s := newStage(ft, Options{Sessions: sessions})
				// The default endpoint of api accepts the session; the one of packages does not (R-EP-010), which the
				// cookie's answer there already shows.
				ep := defaultRules()
				ep.AcceptsSession = role == "api"
				ep.Served = servedBy(role)
				ep.Anonymous = open
				ep.PublicRoute = func(r *http.Request) bool { return r.URL.Path == "/api/v1/system/ping" }
				for cred, hdr := range credentials {
					for _, p := range probes {
						got := outcomeOf(s.Authenticate(req(p.m, p.p, hdr...), ep))
						want := outcomeOf(s.Authenticate(req(p.m, "/does-not-exist", hdr...), ep))
						if got != want {
							t.Errorf("%s, anonymous %s, %s session, %s: %s %s = %+v\nwant the unknown path's %+v", role, anon, name, cred, p.m, p.p, got, want)
						}
					}
				}
			}
		}
	}
	// The rules still hold where the family is served: the control that the comparison above compares something.
	s := newStage(ft, Options{Sessions: ended})
	ep := closedRules()
	ep.Served = servedBy("packages")
	if got := outcomeOf(s.Authenticate(req("GET", "/files/generic-local/a.bin"), ep)); got.Challenge != `Basic realm="quader"` {
		t.Errorf("/files/ on packages: %+v, want the Basic challenge", got)
	}
	r := req("GET", "/files/generic-local/a.bin")
	r.AddCookie(&http.Cookie{Name: SessionCookie, Value: "sess"})
	if got := outcomeOf(s.Authenticate(r, ep)); got.Code != "session_expired" {
		t.Errorf("an ended session on a served /files/: %+v, want session_expired", got)
	}
	ep.Served = servedBy("api")
	if got := outcomeOf(s.Authenticate(req("GET", "/api/v1/x", "Authorization", "Bearer "+unknownPAT), ep)); got.Challenge != `Bearer realm="quader", error="invalid_token"` {
		t.Errorf("a rejected token on a served /api/v1: %+v", got)
	}
}

func TestR_EP_010_EndpointRules(t *testing.T) {
	pat, sat := newToken(t, token.TypePAT), newToken(t, token.TypeSAT)
	ft := &fakeTokens{known: map[string]token.Info{
		pat: {ID: "t1", Type: token.TypePAT, Owner: alice, Scope: token.Scope{Inherit: true}},
		sat: {ID: "t2", Type: token.TypeSAT, Owner: alice, Scope: token.Scope{Inherit: true, Endpoints: []string{"customers"}}},
	}}
	s := newStage(ft, Options{})
	t.Run("R-EP-010 a type the endpoint does not accept is refused without a lookup", func(t *testing.T) {
		ep := defaultRules()
		ep.TokenTypes = []token.Type{token.TypeSAT}
		before := ft.calls.Load()
		_, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Bearer "+pat), ep)
		wantErr(t, err, 401, errs.CodeInvalidToken)
		if ft.calls.Load() != before {
			t.Fatal("lookup for a refused type")
		}
	})
	t.Run("R-EP-011 a token bound to other endpoints is rejected", func(t *testing.T) {
		_, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Bearer "+sat), defaultRules())
		wantErr(t, err, 401, errs.CodeInvalidToken)
		ep := defaultRules()
		ep.Name = "customers"
		if _, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Bearer "+sat), ep); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-EP-011 an unbound token on a bound-only endpoint is rejected", func(t *testing.T) {
		ep := defaultRules()
		ep.BoundTokensOnly = true
		_, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Bearer "+pat), ep)
		wantErr(t, err, 401, errs.CodeInvalidToken)
	})
}

// TestR_AUTH_031_OnlyASuccessfulAuthenticationIsAUse: a token that the stage refuses for
// its endpoint binding, or whose groups cannot be read, is not a use; a stolen bound
// token tried on the wrong endpoint must not move last_used_at or last_used_addr.
func TestR_AUTH_031_OnlyASuccessfulAuthenticationIsAUse(t *testing.T) {
	sat := newToken(t, token.TypeSAT)
	ft := &fakeTokens{known: map[string]token.Info{sat: {ID: "t1", Type: token.TypeSAT, Owner: alice, Scope: scope.Scope{Inherit: true, Endpoints: []string{"customers"}}}}}
	s := newStage(ft, Options{ClientAddr: clientAddr("203.0.113.9")})
	_, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Bearer "+sat), defaultRules())
	wantErr(t, err, 401, errs.CodeInvalidToken)
	if len(ft.noted) != 0 {
		t.Fatalf("a token refused for its binding was noted as used: %v", ft.noted)
	}
	ep := defaultRules()
	ep.Name = "customers"
	if _, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Bearer "+sat), ep); err != nil {
		t.Fatal(err)
	}
	if len(ft.noted) != 1 || ft.noted[0] != "t1@203.0.113.9" {
		t.Fatalf("a successful authentication is noted once with the client address: %v", ft.noted)
	}
}

func TestR_AUTH_033_BasicSwitch(t *testing.T) {
	pat := newToken(t, token.TypePAT)
	ft := &fakeTokens{known: map[string]token.Info{pat: {ID: "t1", Type: token.TypePAT, Owner: alice}}}
	s := New(Options{Tokens: ft, Principals: fakeStore{}, BasicEnabled: false})
	h := "Basic " + base64.StdEncoding.EncodeToString([]byte("any:"+pat))
	_, err := s.Authenticate(req("GET", "/files/x", "Authorization", h), defaultRules())
	wantErr(t, err, 401, errs.CodeInvalidToken)
	if _, err := s.Authenticate(req("GET", "/files/x", "Authorization", "Bearer "+pat), defaultRules()); err != nil {
		t.Fatalf("Bearer stays on: %v", err)
	}
}

func TestR_AUTH_002_FailureCodes(t *testing.T) {
	disabled, unavailable := newToken(t, token.TypePAT), newToken(t, token.TypePAT)
	ft := &fakeTokens{errFor: map[string]error{
		disabled:    token.ErrOwner,
		unavailable: errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "down"),
	}}
	s := newStage(ft, Options{})
	_, err := s.Authenticate(req("GET", "/api/v1/tokens", "Authorization", "Bearer "+disabled), defaultRules())
	wantErr(t, err, 401, errs.CodePrincipalDisabled)
	_, err = s.Authenticate(req("GET", "/api/v1/tokens", "Authorization", "Bearer "+unavailable), defaultRules())
	wantErr(t, err, 503, errs.CodeDatabaseUnavailable)
	// A storage outage is 503 for an error the stage does not know as well.
	ft.errFor[unavailable] = errors.New("connection reset")
	_, err = s.Authenticate(req("GET", "/api/v1/tokens", "Authorization", "Bearer "+unavailable), defaultRules())
	wantErr(t, err, 503, errs.CodeDatabaseUnavailable)
}

func clientAddr(a string) func(*http.Request) netip.Addr {
	return func(*http.Request) netip.Addr { return netip.MustParseAddr(a) }
}

// TestR_AUTH_038_RandomWellFormedTokensAreValidatedAtMost300Times is the Basic
// and Bearer part of E1.8: 400 well-formed random tokens from one address, round
// robin over three replicas, are validated at most 300 times and the rest get
// 429; a token validated successfully from that address stays usable.
func TestR_AUTH_038_RandomWellFormedTokensAreValidatedAtMost300Times(t *testing.T) {
	good := newToken(t, token.TypePAT)
	run := func(t *testing.T, limiterFor func(replica int) FailureLimiter) {
		validations := &atomic.Int64{}
		var stages [3]*Stage
		tokens := make([]*fakeTokens, 3)
		for i := range stages {
			tokens[i] = &fakeTokens{known: map[string]token.Info{good: {ID: "t1", Type: token.TypePAT, Owner: alice}}}
			stages[i] = newStage(tokens[i], Options{Limiter: limiterFor(i), ClientAddr: clientAddr("203.0.113.9")})
		}
		var throttled int
		for n := 0; n < 400; n++ {
			s := stages[n%3]
			_, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Bearer "+newToken(t, token.TypePAT)), defaultRules())
			if e, ok := errs.As(err); ok && e.Status() == 429 {
				throttled++
				if e.RetryAfter <= 0 {
					t.Fatal("429 without Retry-After")
				}
			}
		}
		for _, ft := range tokens {
			validations.Add(ft.calls.Load())
		}
		if validations.Load() > 300 {
			t.Fatalf("%d validations, want at most 300", validations.Load())
		}
		if throttled < 100 {
			t.Fatalf("%d requests throttled, want at least 100", throttled)
		}
	}
	t.Run("R-AUTH-038 a cluster-wide counter shared by the replicas", func(t *testing.T) {
		shared := NewLocalLimiter(300, time.Minute, nil, nil)
		run(t, func(int) FailureLimiter { return shared })
	})
	t.Run("R-AUTH-038 Valkey stopped: per-replica shares of the configured value keep the bound", func(t *testing.T) {
		run(t, func(int) FailureLimiter { return NewLocalLimiter(300, time.Minute, func() int { return 3 }, nil) })
	})
	t.Run("R-AUTH-038 exempt addresses are never throttled", func(t *testing.T) {
		ft := &fakeTokens{}
		s := newStage(ft, Options{
			Limiter: NewLocalLimiter(1, time.Minute, nil, nil), ClientAddr: clientAddr("10.1.2.3"),
			ExemptCIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
		})
		for n := 0; n < 20; n++ {
			_, err := s.Authenticate(req("GET", "/api/npm/x/y", "Authorization", "Bearer "+newToken(t, token.TypePAT)), defaultRules())
			wantErr(t, err, 401, errs.CodeInvalidToken)
		}
		if ft.calls.Load() != 20 {
			t.Fatalf("validated %d of 20", ft.calls.Load())
		}
	})
}

// addrFromRequest is the client address a test writes into RemoteAddr, without a port.
func addrFromRequest(r *http.Request) netip.Addr { return netip.MustParseAddr(r.RemoteAddr) }

// TestR_AUTH_038_AnIPv6NetworkSharesOneBudgetOfRejectedCredentials: whatever kind of credential three addresses of one /64 had
// rejected, a fourth address of it is refused without a lookup at each place that asks the throttle, and a neighbouring /64 is not.
// An exempt address is judged by its full address, before the fold.
func TestR_AUTH_038_AnIPv6NetworkSharesOneBudgetOfRejectedCredentials(t *testing.T) {
	const network, neighbour = "2001:db8:1:2::", "2001:db8:1:3::"
	c := newGrantCast(t)
	rules := grantRules(nil)
	rules.TokenTypes = append(rules.TokenTypes, token.TypeLNK)
	newCase := func(exemptCIDRs ...netip.Prefix) (*Stage, *fakeLinks) {
		links := &fakeLinks{}
		return New(Options{
			Tokens: c.tokens, Uses: c.ft, Grants: c.signer, Links: links, Principals: creators(alice), BasicEnabled: true,
			Limiter: NewLocalLimiter(3, time.Minute, nil, nil), ClientAddr: addrFromRequest, ExemptCIDRs: exemptCIDRs,
		}), links
	}
	bearer := func() *http.Request {
		return req("GET", "/api/npm/x/y", "Authorization", "Bearer "+newToken(t, token.TypePAT))
	}
	malformed := func() *http.Request { return req("GET", "/api/npm/x/y", "Authorization", "Bearer qdr_pat_short") }
	grant := func() *http.Request {
		return req("GET", c.grantURL(grantHostName, grantArchive, grantArchive, "t-revoked"))
	}
	link := func() *http.Request { return req("GET", LinkPrefix+newToken(t, token.TypeLNK)+"/x.msi") }
	// ask sends the request from the address and reports whether the throttle refused it, and whether it was looked up.
	ask := func(t *testing.T, s *Stage, links *fakeLinks, r *http.Request, addr string) (throttled, lookedUp bool) {
		t.Helper()
		r.RemoteAddr = addr
		before := c.ft.calls.Load() + int64(links.lookups)
		res, err := s.Authenticate(r, rules)
		lookedUp = c.ft.calls.Load()+int64(links.lookups) != before
		if l := res.Credential.Link; l != nil {
			return l.Refusal == LinkThrottled, lookedUp
		}
		e, ok := errs.As(err)
		if !ok {
			t.Fatalf("%s from %s: %v, want a refusal", r.URL.Path, addr, err)
		}
		return e.Status() == http.StatusTooManyRequests, lookedUp
	}
	asked := map[string]func() *http.Request{"a token": bearer, "a grant": grant, "a link": link}
	for counted, send := range map[string]func() *http.Request{"tokens": bearer, "grants": grant, "links": link} {
		t.Run("R-AUTH-038 rejected "+counted, func(t *testing.T) {
			s, links := newCase()
			for _, addr := range []string{network + "1", network + "2", "2001:db8:1:2:ffff:ffff:ffff:ffff"} {
				if throttled, _ := ask(t, s, links, send(), addr); throttled {
					t.Fatalf("%s: throttled within the budget", addr)
				}
			}
			for name, next := range asked {
				if throttled, lookedUp := ask(t, s, links, next(), network+"4"); !throttled || lookedUp {
					t.Errorf("%s from a fourth address of the /64: throttled %v, looked up %v", name, throttled, lookedUp)
				}
			}
			if throttled, lookedUp := ask(t, s, links, bearer(), neighbour+"1"); throttled || !lookedUp {
				t.Errorf("the neighbouring /64: throttled %v, looked up %v", throttled, lookedUp)
			}
		})
	}
	t.Run("R-AUTH-038 malformed tokens, which nothing is looked up for, leave the budget alone", func(t *testing.T) {
		s, links := newCase()
		for range 10 {
			if throttled, lookedUp := ask(t, s, links, malformed(), network+"1"); throttled || lookedUp {
				t.Fatalf("throttled %v, looked up %v", throttled, lookedUp)
			}
		}
		if throttled, lookedUp := ask(t, s, links, bearer(), network+"1"); throttled || !lookedUp {
			t.Fatalf("a well-formed token after them: throttled %v, looked up %v", throttled, lookedUp)
		}
	})
	t.Run("R-AUTH-038 an exempt address of a throttled network", func(t *testing.T) {
		s, links := newCase(netip.MustParsePrefix(network + "a/128"))
		for range 4 {
			if throttled, _ := ask(t, s, links, bearer(), network+"a"); throttled {
				t.Fatal("the exempt address was throttled")
			}
		}
		for _, host := range []string{"1", "2", "3"} {
			if throttled, _ := ask(t, s, links, bearer(), network+host); throttled {
				t.Fatalf("%s: the exempt address's rejections were counted against its network", host)
			}
		}
		if throttled, _ := ask(t, s, links, bearer(), network+"4"); !throttled {
			t.Fatal("the network is not throttled above its budget")
		}
		if throttled, _ := ask(t, s, links, bearer(), network+"a"); throttled {
			t.Fatal("the exempt address was throttled with its network")
		}
	})
}

func TestR_AUTH_038_LocalLimiterSlidingWindow(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := NewLocalLimiter(10, time.Minute, nil, func() time.Time { return now })
	ctx := context.Background()
	for i := 0; i < 9; i++ {
		l.Count(ctx, "a")
	}
	if l.Exceeded(ctx, "a") {
		t.Fatal("9 of 10 failures leave room")
	}
	l.Count(ctx, "a")
	if !l.Exceeded(ctx, "a") {
		t.Fatal("the 10th failure uses up the burst")
	}
	l.Count(ctx, "a")
	if l.Exceeded(ctx, "b") {
		t.Fatal("buckets are independent")
	}
	now = now.Add(30 * time.Second)
	now = now.Add(31 * time.Second) // second window: previous counts 11 x (1 - 1/60)
	if !l.Exceeded(ctx, "a") {
		t.Fatal("the previous window still weighs")
	}
	now = now.Add(2 * time.Minute)
	if l.Exceeded(ctx, "a") {
		t.Fatal("a quiet period resets the bucket")
	}
	share := NewLocalLimiter(300, time.Minute, func() int { return 3 }, func() time.Time { return now })
	for i := 0; i < 99; i++ {
		share.Count(ctx, "x")
	}
	if share.Exceeded(ctx, "x") {
		t.Fatal("99 of a share of 100")
	}
	share.Count(ctx, "x")
	if !share.Exceeded(ctx, "x") {
		t.Fatal("share used up at 100")
	}
}
