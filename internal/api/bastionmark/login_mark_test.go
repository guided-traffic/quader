package bastionmark_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/bastionmark"
	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/clilogin"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// loginTokens holds the tokens of the test by their raw value, for the authentication stage and for the login service.
type loginTokens struct {
	clilogin.Tokens
	info map[string]token.Info
}

func (l loginTokens) Validate(_ context.Context, raw string) (token.Info, error) {
	if i, ok := l.info[raw]; ok {
		return i, nil
	}
	return token.Info{}, token.ErrUnknown
}

func (l loginTokens) Check(ctx context.Context, raw string, _ token.Request) (token.Info, error) {
	return l.Validate(ctx, raw)
}

type conanRepo struct{ repository.Reader }

func (conanRepo) ByName(_ context.Context, name qname.Repo) (repository.Repository, error) {
	return repository.Repository{ID: "9", Name: name, Class: repository.Local, Format: "conan", Lifecycle: repository.Active}, nil
}

type noDB struct{ principal.DB }

// loginHost is the production host with the real command-line login service, as internal/app hands it to the formats.
type loginHost struct {
	servingHost
	formats.CommandLineLogins
	svc *clilogin.Service
}

func (h loginHost) Logins() formats.CommandLineLogins { return h }

func (h loginHost) Legacy(ctx context.Context, _ *formats.Request, password string) (string, error) {
	return h.svc.Legacy(ctx, password, netip.Addr{}, audit.Source{})
}

// TestR_BAS_013_ALoginRoutesRefusalIsNoStatementAboutTheToken: Conan's login route takes a personal or a service account's token as a
// password and answers every other form 401. Behind the real authentication stage, dispatcher, login service and marking that 401 names
// the token the stage accepted, so a Bastion does not keep a valid token as rejected (Q-BAS-604); an unknown token's and an anonymous
// caller's are invalid.
func TestR_BAS_013_ALoginRoutesRefusalIsNoStatementAboutTheToken(t *testing.T) {
	toks := loginTokens{info: map[string]token.Info{}}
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
		toks.info[raw[typ]] = token.Info{ID: "id-" + string(typ), Type: typ, Scope: token.Scope{Inherit: true}, Owner: alice}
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
		logins  bool
		present func(*http.Request)
		status  int
		subject string
	}{
		{"a personal token as a password", true, basic(raw[token.TypePAT]), http.StatusOK, names(token.TypePAT)},
		{"a personal token as Bearer", true, bearer(raw[token.TypePAT]), http.StatusUnauthorized, names(token.TypePAT)},
		{"a CI identity's token as a password", true, basic(raw[token.TypeCIT]), http.StatusUnauthorized, names(token.TypeCIT)},
		{"a personal token with the login switched off", false, basic(raw[token.TypePAT]), http.StatusUnauthorized, names(token.TypePAT)},
		{"an unknown token as a password", true, basic(generate(token.TypePAT)), http.StatusUnauthorized, "invalid"},
		{"an unknown token as Bearer", true, bearer(generate(token.TypePAT)), http.StatusUnauthorized, "invalid"},
		{"no credential", true, func(*http.Request) {}, http.StatusUnauthorized, "invalid"},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/conan/web/conan-local/v2/users/authenticate", nil)
			c.present(req)
			rec := httptest.NewRecorder()
			conanLogin(t, toks, c.logins).ServeHTTP(rec, req)
			if got := rec.Header().Get(iface.HeaderSubject); rec.Code != c.status || !strings.HasPrefix(got, c.subject) {
				t.Fatalf("%d, subject %q; want %d and %q", rec.Code, got, c.status, c.subject)
			}
		})
	}
}

// conanLogin is the default endpoint with Conan's routes and every request recognized as a forward of a Bastion; logins is the
// installation's switch auth.clients.npm_legacy_login.
func conanLogin(t *testing.T, toks loginTokens, logins bool) http.Handler {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
	}
	svc, err := clilogin.New(clilogin.Options{DB: noDB{}, Tokens: toks, Clients: config.AuthClients{NpmLegacyLogin: logins}})
	must(err)
	pk, err := packages.NewStore(nopRunner{})
	must(err)
	core, err := formathost.New(formathost.Options{Runner: nopRunner{}, Decider: allow{}, Items: (*items.Store)(nil), Packages: pk})
	must(err)
	d, err := dispatch.New(dispatch.Options{Host: loginHost{servingHost: servingHost{core}, svc: svc}, Decider: allow{}, Repos: conanRepo{}})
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
