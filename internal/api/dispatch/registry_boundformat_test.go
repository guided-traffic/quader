package dispatch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_EP_022_TheV2OfABoundHostIsItsRepositorysFormats: on a host bound to a repository of a format that declares BoundRegistry,
// a request below /v2/ other than the core routes reaches that format's route of v2/<rest> with the repository fixed, through the
// coarse check (an anonymous caller of a repository that is not public gets 401); /v2/ and /v2/_token there stay the core's; on an
// unbound host and on a host bound to a repository of the registry root's format the path keeps its meaning (R-EP-022, Q-EP-108).
func TestR_EP_022_TheV2OfABoundHostIsItsRepositorysFormats(t *testing.T) {
	var reached []formats.Request
	var rootSeen []formats.EndpointFacts
	reg, oci := qname.Repo{Project: "ai", Key: "models"}, qname.Repo{Project: "web", Key: "oci"}
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		reg: {ID: "1", Name: reg, Class: repository.Local, Format: string(testformat.RegistryID)},
		oci: {ID: "2", Name: oci, Class: repository.Local, Format: "rootprobe"},
	}}
	decider := &fakeDecider{}
	f := testformat.Registry{Seen: &reached}
	if err := formats.Validate(f); err != nil {
		t.Fatalf("the fixture format is no valid format: %v", err)
	}
	d, err := New(Options{
		Host: fakeHost{}, Decider: decider, Repos: repos,
		Formats: func() []formats.Format { return []formats.Format{f, rootProbe{seen: &rootSeen}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	var core []string
	mark := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { core = append(core, name); w.WriteHeader(http.StatusOK) })
	}
	h, err := d.RegistryHandler(CoreRoutes{Version: mark("version"), Catalog: mark("catalog"), Token: mark("token")})
	if err != nil {
		t.Fatal(err)
	}
	serve := func(method, path string, bound qname.Repo) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), method, path, nil)
		req = req.WithContext(httpserver.WithResolved(req.Context(), httpserver.RequestInfo{RootRepository: bound}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	t.Run("the bound format's route with the repository fixed", func(t *testing.T) {
		reached = nil
		rec := serve(http.MethodGet, "/v2/ns/m/manifests/1", reg)
		if rec.Code != http.StatusNoContent || len(reached) != 1 {
			t.Fatalf("%d %s, handler calls %d", rec.Code, rec.Body, len(reached))
		}
		rq := reached[0]
		if rq.Repo.Name != reg || rq.Route.Name != "testreg.manifest.get" || rq.Path.Path != "v2/ns/m/manifests/1" ||
			rq.Params["name"] != "ns/m" || !rq.Endpoint.Bound || rq.Endpoint.BoundRepo != reg {
			t.Fatalf("handed repository %v, route %q, path %q, params %v, bound %v %v",
				rq.Repo.Name, rq.Route.Name, rq.Path.Path, rq.Params, rq.Endpoint.Bound, rq.Endpoint.BoundRepo)
		}
		if got := decider.asked[len(decider.asked)-1]; got.Repository != reg || got.Actions[0] != authz.Read {
			t.Fatalf("the coarse check asked %+v", got)
		}
		target, ok := d.RegistryTarget(httptest.NewRequestWithContext(httpserver.WithResolved(context.Background(),
			httpserver.RequestInfo{RootRepository: reg}), http.MethodPut, "/v2/ns/m/manifests/1", nil))
		if !ok || target.Route != "testreg.manifest.put" || target.Repo != reg || target.Image != "ns/m" || !target.Bound {
			t.Fatalf("the enforcement point's target %+v %v", target, ok)
		}
	})
	t.Run("an anonymous caller of a repository that is not public gets 401", func(t *testing.T) {
		reached = nil
		decider.decision = authz.Decision{Outcome: authz.DenyUnauthenticated, Reason: authz.ReasonUnauthenticated}
		defer func() { decider.decision = authz.Decision{} }()
		if rec := serve(http.MethodGet, "/v2/ns/m/manifests/1", reg); rec.Code != http.StatusUnauthorized || len(reached) != 0 {
			t.Fatalf("%d, handler calls %d", rec.Code, len(reached))
		}
	})
	t.Run("a path no route of the format matches is the format's 404", func(t *testing.T) {
		reached = nil
		if rec := serve(http.MethodGet, "/v2/ns/m/nothing/1", reg); rec.Code != http.StatusNotFound || len(reached) != 0 {
			t.Fatalf("%d, handler calls %d", rec.Code, len(reached))
		}
	})
	t.Run("/v2/ and /v2/_token stay the core's", func(t *testing.T) {
		core, reached = nil, nil
		serve(http.MethodGet, "/v2/", reg)
		serve(http.MethodGet, "/v2/_token", reg)
		if len(core) != 2 || core[0] != "version" || core[1] != "token" || len(reached) != 0 {
			t.Fatalf("core handlers %v, format handler calls %d", core, len(reached))
		}
	})
	t.Run("an unbound host keeps the registry root's path mode", func(t *testing.T) {
		reached, rootSeen = nil, nil
		if rec := serve(http.MethodGet, "/v2/web/oci/app/get", qname.Repo{}); rec.Code != http.StatusNoContent || len(rootSeen) != 1 || rootSeen[0].Bound {
			t.Fatalf("%d, root handler calls %d", rec.Code, len(rootSeen))
		}
		if rec := serve(http.MethodGet, "/v2/ns/m/manifests/1", qname.Repo{}); rec.Code == http.StatusNoContent || len(reached) != 0 {
			t.Fatalf("an unbound host served the fixture's route: %d", rec.Code)
		}
	})
	t.Run("a host bound to a repository of the registry root's format keeps its meaning", func(t *testing.T) {
		reached, rootSeen = nil, nil
		if rec := serve(http.MethodGet, "/v2/app/get", oci); rec.Code != http.StatusNoContent || len(rootSeen) != 1 || !rootSeen[0].Bound || len(reached) != 0 {
			t.Fatalf("%d, root handler calls %d, fixture calls %d", rec.Code, len(rootSeen), len(reached))
		}
	})
}

// TestR_EP_023_TheStagesGrantMatchCoversTheBoundV2: the authentication stage's question whether a request reaches a route that declares
// the download grant has the answer the dispatcher serves by below /v2/: yes for the bound format's blob on its host, no for its
// manifest, for the path on an unbound host and on a host bound to a repository of the registry root's format, and no for the core
// routes.
func TestR_EP_023_TheStagesGrantMatchCoversTheBoundV2(t *testing.T) {
	reg, oci := qname.Repo{Project: "ai", Key: "models"}, qname.Repo{Project: "web", Key: "oci"}
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		reg: {ID: "1", Name: reg, Class: repository.Local, Format: string(testformat.RegistryID)},
		oci: {ID: "2", Name: oci, Class: repository.Local, Format: "rootprobe"},
	}}
	d, err := New(Options{
		Host: fakeHost{}, Decider: &fakeDecider{}, Repos: repos,
		Formats: func() []formats.Format { return []formats.Format{testformat.Registry{}, rootProbe{}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	asks := func(path string, bound qname.Repo) bool {
		r := httptest.NewRequestWithContext(httpserver.WithResolved(context.Background(), httpserver.RequestInfo{RootRepository: bound}),
			http.MethodGet, path, nil)
		return d.DownloadGrantRoute(r)
	}
	if !asks("/v2/ns/m/blobs/sha256:00", reg) {
		t.Fatal("the bound format's blob is no grant route")
	}
	for name, c := range map[string]struct {
		path  string
		bound qname.Repo
	}{
		"its manifest":                  {"/v2/ns/m/manifests/1", reg},
		"an unbound host":               {"/v2/ns/m/blobs/sha256:00", qname.Repo{}},
		"a host of the registry root's": {"/v2/ns/m/blobs/sha256:00", oci},
		"the token service":             {"/v2/_token", reg},
	} {
		if asks(c.path, c.bound) {
			t.Errorf("%s: a grant route", name)
		}
	}
}
