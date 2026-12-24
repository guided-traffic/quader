package dispatch

import (
	"context"
	"fmt"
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
// caller the coarse check refuses on a host bound to the repository, and only for one: a caller with a credential and without the right keeps the refusal (formats/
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
	t.Run("R-ARCH-008 Register refuses the mark on a route that is no bound path of the format", func(t *testing.T) {
		bad := anonDisco{disco{seen: &reached}}
		more := bad.Routes()[0]
		more.Name, more.Template, more.Examples = "disco.other", "/other.json", []string{"other.json"}
		if err := formats.Validate(routesOf{bad, append(bad.Routes(), more)}); err == nil || !strings.Contains(err.Error(), "Q-ARCH-1602") {
			t.Fatalf("a route below the repository alone that answers anonymous callers: %v", err)
		}
	})
}

// TestR_ARCH_008_AnAnonymousAnswerIsGivenOnABoundHostOnly: below /api/<format>/ an anonymous caller hears the challenge on a route that
// answers anonymous callers, before the repository is looked up: a private repository, a disabled one, one of another format and a name
// that does not exist get the same status, headers and body, so the route tells nobody which names exist. A caller the decision allows
// reaches the handler there as before; on a bound host the anonymous one does (the test above). Unit: in-memory requests.
func TestR_ARCH_008_AnAnonymousAnswerIsGivenOnABoundHostOnly(t *testing.T) {
	private, disabled, other, public := qr("r-private"), qr("r-off"), qr("r-npm"), qr("r-public")
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		private:  {ID: "1", Name: private, Class: repository.Local, Format: "disco"},
		disabled: {ID: "2", Name: disabled, Class: repository.Local, Format: "disco", Disabled: true},
		other:    {ID: "3", Name: other, Class: repository.Local, Format: "npm"},
		public:   {ID: "4", Name: public, Class: repository.Local, Format: "disco"},
	}}
	decider := &fakeDecider{by: func(k qname.Repo) authz.Decision {
		if k == public {
			return authz.Decision{Outcome: authz.Allow}
		}
		return authz.Decision{Outcome: authz.DenyUnauthenticated, Reason: authz.ReasonUnauthenticated}
	}}
	var reached []formats.Request
	f := anonDisco{disco{seen: &reached}}
	d, err := New(Options{Host: fakeHost{}, Decider: decider, Repos: repos, Formats: func() []formats.Format { return []formats.Format{f} }})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	serve := func(key string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		httpserver.Chain{Router: router}.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/disco/it/"+key+"/.well-known/x.json", nil))
		return rec
	}
	// answer is what a caller can compare: the status, the headers and the body, without what names the request or repeats its path.
	answer := func(rec *httptest.ResponseRecorder, key string) string {
		id := rec.Header().Get("X-Request-Id")
		body := rec.Body.String()
		if id != "" {
			body = strings.ReplaceAll(body, id, "<id>")
		}
		return fmt.Sprintf("%d %v %s", rec.Code, headersOf(rec), strings.ReplaceAll(body, key, "<key>"))
	}
	missing := serve("r-missing")
	want := answer(missing, "r-missing")
	if missing.Code != http.StatusUnauthorized {
		t.Errorf("a name that does not exist: %s, want the challenge", want)
	}
	for _, key := range []string{"r-private", "r-off", "r-npm"} {
		if got := answer(serve(key), key); got != want {
			t.Errorf("%s: %s\nwant the answer of a missing name: %s", key, got, want)
		}
	}
	if len(repos.lookup) != 0 || len(reached) != 0 {
		t.Errorf("looked up %v, handler calls %d: want neither", repos.lookup, len(reached))
	}
	if rec := serve("r-public"); rec.Code != http.StatusNoContent || len(reached) != 1 {
		t.Errorf("a repository the caller may read: %d, handler calls %d", rec.Code, len(reached))
	}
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
