package bastionmark_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/bastionmark"
	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// loginTokens holds the tokens of the test by their raw value, for the authentication stage.
type loginTokens map[string]token.Info

func (l loginTokens) Validate(_ context.Context, raw string) (token.Info, error) {
	if i, ok := l[raw]; ok {
		return i, nil
	}
	return token.Info{}, token.ErrUnknown
}

type conanRepo struct{ repository.Reader }

func (conanRepo) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	return repository.Repository{ID: "9", Name: name, Class: repository.Local, Format: "conan", Lifecycle: repository.Active}, nil
}

// TestR_BAS_013_ALoginRoutesRefusalIsNoStatementAboutTheToken: Conan's login route hands back every token the authentication stage accepts
// as a password, on a host that offers no command-line login, and answers one sent as Bearer 401. Behind the real authentication stage,
// dispatcher and marking that 401 names the token the stage accepted, so a Bastion does not keep a valid token as rejected (Q-BAS-604); an
// unknown token's and an anonymous caller's are invalid.
func TestR_BAS_013_ALoginRoutesRefusalIsNoStatementAboutTheToken(t *testing.T) {
	toks := loginTokens{}
	raw := map[token.Type]string{}
	generate := func(typ token.Type) string {
		r, err := token.Generate(typ)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, typ := range []token.Type{token.TypePAT, token.TypeCIT} {
		raw[typ] = generate(typ)
		toks[raw[typ]] = token.Info{ID: "id-" + string(typ), Type: typ, Scope: token.Scope{Inherit: true}, Owner: alice}
	}
	basic := func(password string) func(*http.Request) {
		return func(r *http.Request) { r.SetBasicAuth("alice", password) }
	}
	bearer := func(tok string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
	}
	names := func(typ token.Type) string { return "token=id-" + string(typ) + "; principal=" + alice.ID }
	for _, c := range []struct {
		name    string
		present func(*http.Request)
		status  int
		subject string
	}{
		{"a personal token as a password", basic(raw[token.TypePAT]), http.StatusOK, names(token.TypePAT)},
		{"a CI identity's token as a password", basic(raw[token.TypeCIT]), http.StatusOK, names(token.TypeCIT)},
		{"a personal token as Bearer", bearer(raw[token.TypePAT]), http.StatusUnauthorized, names(token.TypePAT)},
		{"a CI identity's token as Bearer", bearer(raw[token.TypeCIT]), http.StatusUnauthorized, names(token.TypeCIT)},
		{"an unknown token as a password", basic(generate(token.TypePAT)), http.StatusUnauthorized, "invalid"},
		{"an unknown token as Bearer", bearer(generate(token.TypePAT)), http.StatusUnauthorized, "invalid"},
		{"no credential", func(*http.Request) {}, http.StatusUnauthorized, "invalid"},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/conan/web/conan-local/v2/users/authenticate", nil)
			c.present(req)
			rec := httptest.NewRecorder()
			conanLogin(t, toks).ServeHTTP(rec, req)
			if got := rec.Header().Get(iface.HeaderSubject); rec.Code != c.status || !strings.HasPrefix(got, c.subject) {
				t.Fatalf("%d, subject %q; want %d and %q", rec.Code, got, c.status, c.subject)
			}
		})
	}
}

// conanLogin is the default endpoint with Conan's routes and every request recognized as a forward of a Bastion.
func conanLogin(t *testing.T, toks loginTokens) http.Handler {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
	}
	pk, err := packages.NewStore(nopRunner{})
	must(err)
	core, err := formathost.New(formathost.Options{Runner: nopRunner{}, Decider: allow{}, Items: (*items.Store)(nil), Packages: pk})
	must(err)
	d, err := dispatch.New(dispatch.Options{Host: servingHost{core}, Decider: allow{}, Repos: conanRepo{}})
	must(err)
	router := httpserver.NewClientRouter()
	d.Register(router)
	stage := auth.New(auth.Options{Tokens: toks, Principals: principals{}, BasicEnabled: true})
	rules := auth.EndpointRules{Name: "default", Anonymous: true, TokenTypes: []token.Type{token.TypePAT, token.TypeCIT}}
	marker := bastionmark.New(bastionmark.Options{Shapes: fullShapes{}})
	return httpserver.Chain{
		Router: router,
		Authenticate: caller.Stage(func(r *http.Request) (caller.Principal, error) {
			res, err := stage.Authenticate(r, rules)
			if err != nil {
				return caller.Principal{}, err
			}
			if res.Anonymous {
				return caller.AnonymousPrincipal(), nil
			}
			return caller.Principal{Kind: caller.KindUser, ID: res.Principal.ID, Name: res.Principal.Name, Credential: caller.Credential{
				Method: caller.AuthMethod(res.Credential.Method), TokenID: res.Credential.TokenID, ExpiresAt: res.Credential.ExpiresAt,
			}}, nil
		}),
		Bastion: func(next http.Handler) http.Handler {
			next = marker.Stage()(next)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rec := bastionmain.Recognition{Bastion: "edge-1", Interface: iface.InterfaceVersion}
				next.ServeHTTP(w, r.WithContext(bastionmain.WithRecognition(r.Context(), rec)))
			})
		},
	}.Handler()
}
