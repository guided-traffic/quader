package registry_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/dispatch"
	"github.com/guided-traffic/quader/internal/api/registry"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// hiddenDecider hides every repository: a request the enforcement point lets through is refused by the coarse check after it, with
// the 404 of a repository the caller cannot see, before any handler runs.
type hiddenDecider struct{ authz.Decider }

func (hiddenDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	return nil, nil
}

func (hiddenDecider) DecideOn(context.Context, *authz.Index, authz.Subject, authz.Coordinate) authz.Decision {
	return authz.Decision{Outcome: authz.DenyHidden}
}

// boundRepos knows the one repository of the fixture format the host is bound to.
type boundRepos struct {
	repository.Reader
	repo repository.Repository
}

func (b boundRepos) ByName(_ context.Context, n qname.Repo) (repository.Repository, error) {
	if n == b.repo.Name {
		return b.repo, nil
	}
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "no")
}

// TestR_OCI_043_TheEnforcementPointServesTheBoundFormat: the registry root mounts the routes below v2/ of a format that declares
// BoundRegistry through the enforcement point, which learns a request's route from the dispatcher's match on the bound host: the
// fixture's push route with a pull-only registry token answers 401 insufficient_scope whose challenge names the bound format's name
// as the client addressed it, and with push it passes to the coarse check (R-OCI-043, Q-OCI-284).
func TestR_OCI_043_TheEnforcementPointServesTheBoundFormat(t *testing.T) {
	models := qname.Repo{Project: "ai", Key: "models"}
	reg := testformat.Registry{}
	var oci formats.Format
	for _, f := range formats.List() {
		if f.Descriptor().RegistryRoot {
			oci = f
		}
	}
	disp, err := dispatch.New(dispatch.Options{
		Host: stubHost{}, Decider: hiddenDecider{},
		Repos:   boundRepos{repo: repository.Repository{ID: "7", Name: models, Class: repository.Local, Format: string(testformat.RegistryID)}},
		Formats: func() []formats.Format { return []formats.Format{oci, reg} },
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := disp.BoundRegistries(); len(got) != 1 || got[0].Descriptor().ID != testformat.RegistryID {
		t.Fatalf("BoundRegistries = %v", got)
	}
	// The source of a mount under the name of a route that is not mounted fails the start: the route it was meant for would go unchecked.
	var e *registry.Enforcer
	var router *httpserver.Router
	register := func(mountRoute string) error {
		var err error
		if e, err = registry.NewEnforcer(registry.EnforcerOptions{
			Matcher: disp, WriteError: writeError, MountSources: map[string]registry.MountSource{mountRoute: nil},
		}); err != nil {
			t.Fatal(err)
		}
		router = httpserver.NewClientRouter()
		return registry.Register(registry.RegisterOptions{
			Router: router, Enforcer: e, Dispatcher: disp, Format: oci, Version: ok200, Catalog: ok200, Token: ok200,
		})
	}
	if err := register("testreg.upload.begin"); err == nil || !strings.Contains(err.Error(), "testreg.upload.begin") {
		t.Fatalf("a mount's source for a route that is not mounted: %v", err)
	}
	if err := register("oci.upload.start"); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, rt := range e.Routes() {
		names[rt.Name] = true
	}
	if !names["testreg.manifest.get"] || !names["testreg.manifest.put"] || !names["testreg.blob.get"] {
		t.Fatalf("the enforcement point does not know the fixture's routes: %v", names)
	}

	signer := newSigner(t)
	pat, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	stage := auth.New(auth.Options{
		Tokens:     tokens{pat: pat, info: token.Info{ID: "t1", Type: token.TypePAT, Scope: token.Scope{Inherit: true}, Owner: alice}},
		Principals: principals{}, Registry: signer,
	})
	send := func(method, path string, a registrytoken.Actions) *httptest.ResponseRecorder {
		now := time.Now().Truncate(time.Second)
		tok, err := signer.Issue(registrytoken.Claims{
			PrincipalKind: string(alice.Kind), PrincipalID: alice.ID, Endpoint: "default", IssuedAt: now, ExpiresAt: now.Add(time.Minute),
			Binding: registrytoken.Binding{TokenID: "t1", TokenType: "pat", SecretSHA256: token.Hash(pat)},
			Grant:   registrytoken.Grant{Entries: []registrytoken.Entry{{Repo: models, Name: "ns/m", Actions: a}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequestWithContext(context.Background(), method, path, nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		r = r.WithContext(httpserver.WithResolved(r.Context(), httpserver.RequestInfo{BaseURL: "https://models.test", RootRepository: models}))
		res, err := stage.Authenticate(r, auth.EndpointRules{Name: "default", TokenTypes: []token.Type{token.TypePAT}})
		if err != nil {
			t.Fatal(err)
		}
		p := caller.Principal{Kind: caller.KindUser, ID: res.Principal.ID, Name: res.Principal.Name}
		p.Credential.Registry = &caller.RegistryGrant{}
		for _, en := range res.Credential.Registry.Entries {
			p.Credential.Registry.Entries = append(p.Credential.Registry.Entries, caller.RegistryEntry{
				Repo: en.Repo, Name: en.Name,
				Pull: en.Actions.Has(registrytoken.Pull), Push: en.Actions.Has(registrytoken.Push), Delete: en.Actions.Has(registrytoken.Delete),
			})
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r.WithContext(caller.WithPrincipal(r.Context(), p)))
		return w
	}

	w := send(http.MethodPut, "/v2/ns/m/manifests/1", registrytoken.Pull)
	if c := w.Header().Get("WWW-Authenticate"); w.Code != http.StatusUnauthorized || !strings.Contains(c, `error="insufficient_scope"`) ||
		!strings.Contains(c, `scope="repository:ns/m:push"`) || !strings.Contains(c, `realm="https://models.test/v2/_token"`) {
		t.Fatalf("the push route with a pull-only token: %d %q", w.Code, c)
	}
	if w := send(http.MethodPut, "/v2/ns/m/manifests/1", registrytoken.Push); w.Code != http.StatusNotFound {
		t.Fatalf("the push route with push: %d %q, want the coarse check's 404", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	if w := send(http.MethodGet, "/v2/ns/m/blobs/sha256:00", registrytoken.Pull); w.Code != http.StatusNotFound {
		t.Fatalf("the blob route with pull: %d %q, want the coarse check's 404", w.Code, w.Header().Get("WWW-Authenticate"))
	}
}
