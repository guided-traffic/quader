package bastionmark

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/api/rawfiles"
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/repository"
)

// noTokens is a token store that knows no token: the requests carry none, and nothing here may look one up.
type noTokens struct{ t *testing.T }

func (n noTokens) Validate(context.Context, string) (token.Info, error) {
	n.t.Error("a request without a credential made the authentication stage look up a token")
	return token.Info{}, token.ErrUnknown
}

// refusingTokens is a token store that answers every lookup with err.
type refusingTokens struct{ err error }

func (r refusingTokens) Validate(context.Context, string) (token.Info, error) {
	return token.Info{}, r.err
}

// realStageChain is the chain of the default endpoint with anonymous access off (the default), the real
// authentication stage of internal/auth behind the Bastion's wrapper of the composition root
// (v1.BastionRouteAuth), the real recognition, the Mark stage, and the real format dispatcher and raw file handler.
// Every request is a forward of the Bastion edge-1. tokens is the token store.
func realStageChain(t *testing.T, tokens token.Validator) (http.Handler, *rig) {
	t.Helper()
	r := &rig{t: t, shapes: &shapes{read: iface.ReadFull}, decider: &fakeDecider{}}
	fs := []formats.Format{npm.New(), nuget.New()}
	d, err := dispatch.New(dispatch.Options{
		Host: fakeHost{}, Decider: r.decider, Formats: func() []formats.Format { return fs },
		Repos: &fakeRepos{byKey: map[string]repository.Repository{
			"web/npm-all":  {ID: "2", Name: qr("npm-all"), Class: repository.Virtual, Format: "npm"},
			"web/nuget-v3": {ID: "3", Name: qr("nuget-v3"), Class: repository.Local, Format: "nuget"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	rawfiles.New(rawfiles.Options{}).Register(router)
	stage := auth.New(auth.Options{Tokens: tokens})
	rules := auth.EndpointRules{Name: "default", Anonymous: false, TokenTypes: []token.Type{token.TypePAT, token.TypeSAT}}
	credential := func(req *http.Request) (caller.Principal, error) {
		res, err := stage.Authenticate(req, rules)
		if err != nil {
			return caller.Principal{}, err
		}
		if res.Anonymous {
			return caller.AnonymousPrincipal(), nil
		}
		return caller.Principal{Kind: caller.PrincipalKind(res.Principal.Kind), ID: res.Principal.ID, Name: res.Principal.Name}, nil
	}
	marker := New(Options{Shapes: r.shapes})
	chain := httpserver.Chain{
		Router: router, Authenticate: caller.Stage(v1.BastionRouteAuth(credential, nil)),
		Bastion: bastionmain.Stages{
			Recognize: bastionmain.Recognize(bastionmain.RecognizeOptions{Tokens: edge1{}, Formats: func() iface.HandshakeFormats { return v1.BastionFormatTable(fs) }}),
			Mark:      marker.Stage(),
		}.Chain(),
	}.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		req.Header.Set(iface.HeaderAuthorization, "Bearer "+iface.TokenPrefix+"edge")
		req.Header.Set(iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
		chain.ServeHTTP(w, req)
	}), r
}

// edge1 is an authenticator that knows every Bastion token as the registration edge-1's.
type edge1 struct{}

func (edge1) Authenticate(context.Context, string, bastionmain.AuthRequest) (bastionmain.BastionToken, error) {
	return bastionmain.BastionToken{Name: "edge-1", BastionID: "0192f1c4-0000-7000-8000-0000000000b1"}, nil
}

// TestR_BAS_095_AForwardedWriteIsRefusedBeforeTheAuthentication: a Bastion refuses every write itself, so a forward of one is refused
// 403 read_only by the recognition, with a credential that nothing looks up and without one, whatever its body (R-BAS-014). A read
// without a credential is the authentication stage's 401 where anonymous access is off. No handler runs and no decision is asked.
func TestR_BAS_095_AForwardedWriteIsRefusedBeforeTheAuthentication(t *testing.T) {
	h, r := realStageChain(t, noTokens{t})
	pat, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path, body, credential string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if credential != "" {
			req.Header.Set("Authorization", "Bearer "+credential)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for _, c := range []struct{ method, path, body, credential string }{
		{http.MethodPut, "/api/npm/web/npm-all/lodash", "", ""},
		{http.MethodPut, "/api/npm/web/npm-all/lodash", "{}", ""},
		{http.MethodPut, "/api/npm/web/npm-all/lodash", "{}", pat},
		{http.MethodPut, "/api/nuget/web/nuget-v3/v3/package", "", ""},
		{http.MethodPut, "/files/web/files-local/a/b.zip", "", pat},
	} {
		rec := do(c.method, c.path, c.body, c.credential)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"code":"`+errs.CodeReadOnly+`"`) {
			t.Errorf("%s %s, body %q: %d %s", c.method, c.path, c.body, rec.Code, rec.Body.String())
		}
	}
	if rec := do(http.MethodGet, "/api/npm/web/npm-all/lodash", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a read without a credential: %d %s", rec.Code, rec.Body.String())
	}
	if len(r.reached) != 0 {
		t.Fatalf("a handler ran: %v", r.reached)
	}
	if len(r.shapes.asked) != 0 {
		t.Fatalf("a decision was observed for a refused forward: %v", r.shapes.asked)
	}
}

// TestR_BAS_013_TheAuthenticationStagesRefusalStatesInvalidAndTheStatusSaysWhy: the marking names the caller the main installation
// accepted, so every refusal of the authentication stage states invalid; only the 401 rejects the credential, a throttled address's 429
// and a failing token store's 503 say nothing about it.
func TestR_BAS_013_TheAuthenticationStagesRefusalStatesInvalidAndTheStatusSaysWhy(t *testing.T) {
	pat, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		err    error
		status int
	}{
		{"an unknown token", token.ErrUnknown, http.StatusUnauthorized},
		{"a throttled address", &token.ThrottledError{RetryAfter: time.Minute}, http.StatusTooManyRequests},
		{"a failing token store", errors.New("connection refused"), http.StatusServiceUnavailable},
	} {
		h, _ := realStageChain(t, refusingTokens{c.err})
		req := httptest.NewRequest(http.MethodGet, "/api/npm/web/npm-all/lodash", nil)
		req.Header.Set("Authorization", "Bearer "+pat)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.status || rec.Header().Get(iface.HeaderSubject) != "invalid" {
			t.Errorf("%s: %d, subject %q, want %d and invalid", c.name, rec.Code, rec.Header().Get(iface.HeaderSubject), c.status)
		}
	}
}
