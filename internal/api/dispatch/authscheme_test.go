package dispatch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// galaxy is a format whose read and publish routes declare the scheme Token the way the Ansible Galaxy format's routes do (R-ANS-006),
// beside a route that declares the bare token as Cargo's do (R-CARGO-009) and one that declares none.
type galaxy struct{ formats.Base }

func (galaxy) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: "galaxy", Classes: []formats.Class{formats.Local}, Layout: "galaxy",
			ProtocolBasePath: "/api/galaxy/{project}/{key}/", PatternSubject: formats.SubjectPath,
		},
		ContractVersion: formats.ContractVersion,
	}
}

func (galaxy) Routes() []formats.Route {
	h := func(_ context.Context, _ *formats.Request, w http.ResponseWriter) error {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	return []formats.Route{
		{
			Name: "galaxy.collection.get", Method: http.MethodGet, Template: "/v3/{name}", Examples: []string{"v3/a"},
			Action: formats.ActionRead, Kind: formats.Metadata, Handler: h, AuthScheme: formats.AuthSchemeToken,
		},
		{
			Name: "galaxy.collection.publish", Method: http.MethodPost, Template: "/v3/{name}", Examples: []string{"v3/a"},
			Action: formats.ActionDeploy, Kind: formats.Upload, Handler: h, AuthScheme: formats.AuthSchemeToken,
		},
		{
			Name: "galaxy.bare.get", Method: http.MethodGet, Template: "/bare/{name}", Examples: []string{"bare/a"},
			Action: formats.ActionRead, Kind: formats.Metadata, Handler: h, AuthScheme: formats.AuthSchemeBare,
		},
		{
			Name: "galaxy.plain.get", Method: http.MethodGet, Template: "/plain/{name}", Examples: []string{"plain/a"},
			Action: formats.ActionRead, Kind: formats.Metadata, Handler: h,
		},
	}
}

func (g galaxy) Match(m, p string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(g.Routes(), m, p)
}

func (galaxy) Classify(formats.Path) formats.PathInfo { return formats.PathInfo{Kind: formats.Content} }

func (galaxy) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

// TestR_AUTH_001_TheDispatcherNamesTheSchemeOfTheRouteARequestReaches is the seam of ADR-693: the authentication stage, which runs before
// the dispatcher, learns from the dispatcher which authorization scheme the route a request reaches declares (the Galaxy clients' Token,
// Cargo's bare token), and the answer is the route the dispatcher then serves. A route without the declaration, a format without such a
// route (the API-key format is one), a path the dispatcher refuses before the match and a path outside the format prefixes declare none.
func TestR_AUTH_001_TheDispatcherNamesTheSchemeOfTheRouteARequestReaches(t *testing.T) {
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		qr("local"): {ID: "1", Name: qr("local"), Class: repository.Local, Format: "galaxy"},
		qr("keyed"): {ID: "2", Name: qr("keyed"), Class: repository.Local, Format: "keyed"},
	}}
	d, err := New(Options{
		Host: fakeHost{}, Decider: &fakeDecider{}, Repos: repos,
		Formats: func() []formats.Format { return []formats.Format{galaxy{}, keyed{}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	var asked []formats.AuthScheme
	var askedKey []bool
	chain := httpserver.Chain{Router: router, Authenticate: caller.Stage(func(r *http.Request) (caller.Principal, error) {
		asked = append(asked, d.AuthSchemeRoute(r))
		askedKey = append(askedKey, d.APIKeyRoute(r))
		return caller.AnonymousPrincipal(), nil
	})}.Handler()
	for _, c := range []struct {
		method, path string
		want         formats.AuthScheme
	}{
		{"GET", "/api/galaxy/it/local/v3/a", formats.AuthSchemeToken},
		{"HEAD", "/api/galaxy/it/local/v3/a", formats.AuthSchemeToken},
		{"POST", "/api/galaxy/it/local/v3/a", formats.AuthSchemeToken},
		{"GET", "/api/galaxy/it/local/bare/a", formats.AuthSchemeBare},
		{"POST", "/api/galaxy/it/local/bare/a", formats.AuthSchemeNone},
		{"GET", "/api/galaxy/it/local/plain/a", formats.AuthSchemeNone},
		{"DELETE", "/api/galaxy/it/local/v3/a", formats.AuthSchemeNone},
		{"GET", "/api/galaxy/it/NOPE/v3/a", formats.AuthSchemeNone},
		{"GET", "/api/galaxy/it/local//v3/a", formats.AuthSchemeNone},
		{"GET", "/api/galaxy/it/local/x/%2e%2e/v3/a", formats.AuthSchemeNone},
		{"GET", "/api/keyed/it/keyed/index.json", formats.AuthSchemeNone},
		{"PUT", "/api/keyed/it/keyed/package", formats.AuthSchemeNone},
		{"GET", "/api/nosuch/local/v3/a", formats.AuthSchemeNone},
		{"GET", "/files/local/v3/a", formats.AuthSchemeNone},
		{"GET", "/api/v1/tokens", formats.AuthSchemeNone},
	} {
		asked, askedKey = nil, nil
		chain.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(c.method, c.path, nil))
		if len(asked) != 1 || asked[0] != c.want {
			t.Errorf("%s %s: AuthSchemeRoute %q, want %q", c.method, c.path, asked, c.want)
		}
		if askedKey[0] && strings.HasPrefix(c.path, "/api/galaxy/") {
			t.Errorf("%s %s: APIKeyRoute is true for a route that declares only an authorization scheme", c.method, c.path)
		}
	}
}

// Signatures declares none: a format of this test (signatures.md R-SIG-022).
func (galaxy) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures("a format of this test", "a format of this test")
}
