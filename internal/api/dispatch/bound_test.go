package dispatch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// disco is a format with a discovery document at the host root: it declares the bound path /.well-known/x.json and serves it
// through its GET route of that template (Q-EP-102). Its handler records the repository and the endpoint facts it was handed.
type disco struct {
	formats.Base
	seen *[]formats.Request
}

func (disco) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: "disco", Classes: []formats.Class{formats.Local}, Layout: "disco", ProtocolBasePath: "/api/disco/{project}/{key}/",
			PatternSubject: formats.SubjectPath, BoundPaths: []string{"/.well-known/x.json"},
		},
		ContractVersion: formats.ContractVersion,
	}
}

func (d disco) Routes() []formats.Route {
	return []formats.Route{{
		Name: "disco.discovery", Method: http.MethodGet, Template: "/.well-known/x.json", Examples: []string{".well-known/x.json"},
		Action: formats.ActionRead, Kind: formats.Volatile,
		Handler: func(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
			*d.seen = append(*d.seen, *rq)
			w.WriteHeader(http.StatusNoContent)
			return nil
		},
	}}
}

func (d disco) Match(m, path string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(d.Routes(), m, path)
}

func (disco) Classify(formats.Path) formats.PathInfo { return formats.PathInfo{Kind: formats.Content} }

func (disco) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

func (disco) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures("a format of this test", "a format of this test")
}

// TestR_EP_006_ABoundPathReachesTheBoundRepositoryOfItsFormatOnly: a request for a declared bound path on a host bound to a
// repository of the declaring format reaches that format's route with the repository fixed, through the request path of every
// route (the coarse check included); on a host bound to a repository of another format, on a host bound to a repository that does
// not exist and on an unbound host it answers the 404 problem; and /v2/ on a host bound to the declaring format's repository keeps
// path mode (R-EP-006, Q-EP-101, Q-EP-102; formats/terraform.md R-TF-002's dispatch part, Q-TF-3).
func TestR_EP_006_ABoundPathReachesTheBoundRepositoryOfItsFormatOnly(t *testing.T) {
	var reached []formats.Request
	var rootSeen []formats.EndpointFacts
	discoRepo, ociRepo := qname.Repo{Project: "infra", Key: "tf-local"}, qname.Repo{Project: "web", Key: "oci"}
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		discoRepo: {ID: "1", Name: discoRepo, Class: repository.Local, Format: "disco"},
		ociRepo:   {ID: "2", Name: ociRepo, Class: repository.Local, Format: "rootprobe"},
	}}
	decider := &fakeDecider{}
	f := disco{seen: &reached}
	if err := formats.Validate(f); err != nil {
		t.Fatalf("the test format is no valid format: %v", err)
	}
	d, err := New(Options{
		Host: fakeHost{}, Decider: decider, Repos: repos,
		Formats: func() []formats.Format { return []formats.Format{f, rootProbe{seen: &rootSeen}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	registry, err := d.RegistryHandler(CoreRoutes{Version: http.NotFoundHandler(), Catalog: http.NotFoundHandler(), Token: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	serve := func(h http.Handler, method, path string, bound qname.Repo) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), method, path, nil)
		req = req.WithContext(httpserver.WithResolved(req.Context(), httpserver.RequestInfo{RootRepository: bound}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	t.Run("on a host bound to a repository of the format, the format's route with the repository fixed", func(t *testing.T) {
		reached = nil
		rec := serve(router, http.MethodGet, "/.well-known/x.json", discoRepo)
		if rec.Code != http.StatusNoContent || len(reached) != 1 {
			t.Fatalf("%d %s, handler calls %d", rec.Code, rec.Body, len(reached))
		}
		rq := reached[0]
		if rq.Repo.Name != discoRepo || rq.Route.Name != "disco.discovery" || rq.Path.Path != ".well-known/x.json" ||
			!rq.Endpoint.Bound || rq.Endpoint.BoundRepo != discoRepo {
			t.Fatalf("the handler was handed repository %v, route %q, path %q, bound %v %v", rq.Repo.Name, rq.Route.Name, rq.Path.Path, rq.Endpoint.Bound, rq.Endpoint.BoundRepo)
		}
		if got := decider.asked[len(decider.asked)-1]; got.Repository != discoRepo || got.Actions[0] != authz.Read {
			t.Fatalf("the coarse check asked %+v", got)
		}
	})
	t.Run("another method is the format's 405", func(t *testing.T) {
		reached = nil
		if rec := serve(router, http.MethodPost, "/.well-known/x.json", discoRepo); rec.Code != http.StatusMethodNotAllowed || len(reached) != 0 {
			t.Fatalf("%d, handler calls %d", rec.Code, len(reached))
		}
	})
	t.Run("an anonymous caller where the repository is not public gets the challenge", func(t *testing.T) {
		reached = nil
		decider.decision = authz.Decision{Outcome: authz.DenyUnauthenticated, Reason: authz.ReasonUnauthenticated}
		defer func() { decider.decision = authz.Decision{} }()
		if rec := serve(router, http.MethodGet, "/.well-known/x.json", discoRepo); rec.Code != http.StatusUnauthorized || len(reached) != 0 {
			t.Fatalf("%d, handler calls %d", rec.Code, len(reached))
		}
	})
	for name, bound := range map[string]qname.Repo{
		"a host bound to a repository of another format":   ociRepo,
		"a host bound to a repository that does not exist": {Project: "infra", Key: "ghost"},
		"an unbound host": {},
	} {
		t.Run(name+" answers the 404 problem", func(t *testing.T) {
			reached = nil
			rec := serve(router, http.MethodGet, "/.well-known/x.json", bound)
			var p struct{ Code string }
			_ = json.Unmarshal(rec.Body.Bytes(), &p)
			if rec.Code != http.StatusNotFound || p.Code != "not_found" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") || len(reached) != 0 {
				t.Fatalf("%d %q %s, handler calls %d", rec.Code, rec.Header().Get("Content-Type"), rec.Body, len(reached))
			}
		})
	}
	t.Run("a path below /.well-known/ no format declares answers 404 on the bound host", func(t *testing.T) {
		if rec := serve(router, http.MethodGet, "/.well-known/y.json", discoRepo); rec.Code != http.StatusNotFound {
			t.Fatalf("%d", rec.Code)
		}
	})
	t.Run("/v2/ on a host bound to the format's repository keeps path mode", func(t *testing.T) {
		rootSeen = nil
		if rec := serve(registry, http.MethodGet, "/v2/web/oci/app/get", discoRepo); rec.Code != http.StatusNoContent || len(rootSeen) != 1 || rootSeen[0].Bound {
			t.Fatalf("a path-mode address: %d, handler calls %d %+v", rec.Code, len(rootSeen), rootSeen)
		}
		rootSeen = nil
		if rec := serve(registry, http.MethodGet, "/v2/app/get", discoRepo); rec.Code == http.StatusNoContent || len(rootSeen) != 0 {
			t.Fatalf("an image name without the repository was read as the bound repository's: %d", rec.Code)
		}
	})
}

// TestR_EP_006_TheRouteTableAdmitsTheDeclaredBoundPathsAndNoOther: the dispatcher mounts the declared bound paths, the route-table
// check passes them as the host-root patterns the application hands it, and it still fails a pattern below /.well-known/ that no
// format declares, and the declared one when it is not handed (R-EP-006, Q-EP-102).
func TestR_EP_006_TheRouteTableAdmitsTheDeclaredBoundPathsAndNoOther(t *testing.T) {
	if catalog.WellKnownPrefix != httpserver.ReservedWellKnownPrefix+"/" {
		t.Fatalf("the catalog's prefix %q is not the reserved %q", catalog.WellKnownPrefix, httpserver.ReservedWellKnownPrefix+"/")
	}
	var seen []formats.Request
	d, err := New(Options{
		Host: fakeHost{}, Decider: &fakeDecider{}, Repos: &fakeRepos{},
		Formats: func() []formats.Format { return []formats.Format{disco{seen: &seen}, bare{}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := d.BoundPaths(); len(got) != 1 || got[0] != "/.well-known/x.json" {
		t.Fatalf("BoundPaths = %q", got)
	}
	if d.BoundPathFormat("/.well-known/x.json") == nil || d.BoundPathFormat("/.well-known/y.json") != nil {
		t.Fatal("BoundPathFormat does not name the declaring format alone")
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	if v := httpserver.CheckRouter(router, nil, nil, d.BoundPaths()); len(v) != 0 {
		t.Fatalf("the declared path is refused: %v", v)
	}
	if v := httpserver.CheckRouter(router, nil, nil, nil); len(v) != 1 || !strings.Contains(v[0], "/.well-known/x.json") {
		t.Fatalf("the declared path passes without being handed as declared: %v", v)
	}
	router.HandleFunc("GET /.well-known/y.json", func(http.ResponseWriter, *http.Request) {})
	if v := httpserver.CheckRouter(router, nil, nil, d.BoundPaths()); len(v) != 1 || !strings.Contains(v[0], "/.well-known/y.json") {
		t.Fatalf("an undeclared path below /.well-known/: %v", v)
	}
}
