package dispatch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// anonDisco is disco whose discovery document answers anonymous callers (formats.Route.AnswersAnonymous, ADR-550).
type anonDisco struct{ disco }

func (d anonDisco) Routes() []formats.Route {
	rs := d.disco.Routes()
	rs[0].Kind, rs[0].AnswersAnonymous = formats.Computed, true
	return rs
}

func (d anonDisco) Match(m, path string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(d.Routes(), m, path)
}

// TestR_TF_002_TheDiscoveryRouteAnswersAnAnonymousCaller: a route that answers anonymous callers reaches its handler for an anonymous
// caller the coarse check refuses, and only for one: a caller with a credential and without the right keeps the refusal (formats/
// terraform.md R-TF-002, Q-TF-92, ADR-550). Unit: one in-memory request each.
func TestR_TF_002_TheDiscoveryRouteAnswersAnAnonymousCaller(t *testing.T) {
	var reached []formats.Request
	repo := qname.Repo{Project: "infra", Key: "tf-local"}
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{repo: {ID: "1", Name: repo, Class: repository.Local, Format: "disco"}}}
	decider := &fakeDecider{}
	f := anonDisco{disco{seen: &reached}}
	if err := formats.Validate(f); err != nil {
		t.Fatalf("the test format is no valid format: %v", err)
	}
	d, err := New(Options{Host: fakeHost{}, Decider: decider, Repos: repos, Formats: func() []formats.Format { return []formats.Format{f} }})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	serve := func() *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/.well-known/x.json", nil)
		req = req.WithContext(httpserver.WithResolved(req.Context(), httpserver.RequestInfo{RootRepository: repo}))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	t.Run("R-TF-002 an anonymous caller the coarse check refuses reaches the handler", func(t *testing.T) {
		reached = nil
		decider.decision = authz.Decision{Outcome: authz.DenyUnauthenticated, Reason: authz.ReasonUnauthenticated}
		if rec := serve(); rec.Code != http.StatusNoContent || len(reached) != 1 {
			t.Fatalf("%d %s, handler calls %d", rec.Code, rec.Body, len(reached))
		}
	})
	t.Run("R-TF-002 a caller with a credential and without the right keeps the refusal", func(t *testing.T) {
		reached = nil
		decider.decision = authz.Decision{Outcome: authz.DenyHidden}
		if rec := serve(); rec.Code != http.StatusNotFound || len(reached) != 0 {
			t.Fatalf("%d, handler calls %d", rec.Code, len(reached))
		}
	})
	t.Run("R-TF-002 Register refuses the mark on a route that is no computed read", func(t *testing.T) {
		bad := anonDisco{disco{seen: &reached}}
		rs := bad.Routes()
		rs[0].Kind = formats.Volatile
		if err := formats.Validate(routesOf{bad, rs}); err == nil || !strings.Contains(err.Error(), "ADR-550") {
			t.Fatalf("a volatile route that answers anonymous callers: %v", err)
		}
	})
}

// routesOf is a format with the given routes.
type routesOf struct {
	anonDisco
	rs []formats.Route
}

func (r routesOf) Routes() []formats.Route { return r.rs }

func (r routesOf) Match(m, path string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(r.rs, m, path)
}
