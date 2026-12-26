package dispatch

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// loginFormat is disco whose one route is a client's own login (formats.Route.Identity).
type loginFormat struct{ disco }

func (l loginFormat) Routes() []formats.Route {
	rs := l.disco.Routes()
	rs[0].Name, rs[0].Template, rs[0].Examples, rs[0].Identity = "disco.login", "/login", []string{"login"}, true
	return rs
}

func (l loginFormat) Match(m, path string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(l.Routes(), m, path)
}

// TestR_ARCH_011_ALoginRouteDecidesTheRepositoryForItsCaller: an identity route answers a caller without a credential from the address
// alone, so nothing is looked up and the four kinds of name answer alike; a credential that sees nothing hears a missing name's answer
// for each; one that sees the repository logs in, without a right to read too, and is told what else a name is. Unit: in-memory requests.
func TestR_ARCH_011_ALoginRouteDecidesTheRepositoryForItsCaller(t *testing.T) {
	const missing = "r-missing"
	names := []string{"r-login", missing, "r-npm", "r-off"}
	type rigged struct {
		repos   *fakeRepos
		decider *fakeDecider
		reached []formats.Request
		serve   func(key string) *httptest.ResponseRecorder
	}
	rigFor := func(t *testing.T, p caller.Principal, outcome authz.Outcome) *rigged {
		t.Helper()
		g := &rigged{decider: &fakeDecider{decision: authz.Decision{Outcome: outcome}}}
		g.repos = &fakeRepos{byKey: map[qname.Repo]repository.Repository{
			qr("r-login"): {ID: "1", Name: qr("r-login"), Class: repository.Local, Format: "disco"},
			qr("r-npm"):   {ID: "2", Name: qr("r-npm"), Class: repository.Local, Format: "npm"},
			qr("r-off"):   {ID: "3", Name: qr("r-off"), Class: repository.Local, Format: "disco", Disabled: true},
		}}
		f := loginFormat{disco{seen: &g.reached}}
		d, err := New(Options{Host: fakeHost{}, Decider: g.decider, Repos: g.repos, Formats: func() []formats.Format { return []formats.Format{unbound{f}} }})
		if err != nil {
			t.Fatal(err)
		}
		router := httpserver.NewClientRouter()
		d.Register(router)
		g.serve = func(key string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodGet, "/api/disco/it/"+key+"/login", nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req.WithContext(caller.WithPrincipal(req.Context(), p)))
			return rec
		}
		return g
	}
	answer := func(rec *httptest.ResponseRecorder, key string) string {
		return fmt.Sprintf("%d %v %s", rec.Code, headersOf(rec), strings.ReplaceAll(rec.Body.String(), key, "<key>"))
	}
	alice := caller.Principal{ID: "u-1", Name: "alice", Kind: caller.KindUser}

	t.Run("without a credential nothing is looked up and the handler gets the address alone", func(t *testing.T) {
		g := rigFor(t, caller.AnonymousPrincipal(), authz.DenyUnauthenticated)
		for i, key := range names {
			if rec := g.serve(key); rec.Code != http.StatusNoContent || len(g.reached) != i+1 {
				t.Fatalf("%s: %d %s, handler calls %d", key, rec.Code, rec.Body, len(g.reached))
			}
			rq := g.reached[i]
			if rq.Addressed() != qr(key) || rq.Repo.ID != "" || rq.Repo.Class != "" || rq.Repo.Disabled || rq.Repo.Format != "disco" || rq.Endpoint.Exposure != nil {
				t.Errorf("%s: the handler got %+v, want the address and nothing of a record", key, rq.Repo)
			}
		}
		if len(g.repos.lookup) != 0 || len(g.decider.begun) != 0 || len(g.decider.asked) != 0 {
			t.Errorf("looked up %v, made known %v, decided %v: want none", g.repos.lookup, g.decider.begun, g.decider.asked)
		}
	})
	t.Run("a credential that sees nothing hears the answer of a missing name for every name", func(t *testing.T) {
		g := rigFor(t, alice, authz.DenyHidden)
		want := answer(g.serve(missing), missing)
		if !strings.HasPrefix(want, "404 ") {
			t.Fatalf("a missing name: %s, want 404", want)
		}
		for _, key := range names {
			if got := answer(g.serve(key), key); got != want {
				t.Errorf("%s: %s\nwant the answer of a missing name: %s", key, got, want)
			}
		}
		if len(g.repos.lookup) != 0 || len(g.reached) != 0 {
			t.Errorf("looked up %v, handler calls %d: want neither", g.repos.lookup, len(g.reached))
		}
	})
	for _, c := range []struct {
		name    string
		outcome authz.Outcome
	}{{"that may read", authz.Allow}, {"that sees and may not read", authz.DenyVisible}} {
		t.Run("a credential "+c.name+" logs in and hears what else a name is", func(t *testing.T) {
			g := rigFor(t, alice, c.outcome)
			if rec := g.serve("r-login"); rec.Code != http.StatusNoContent || len(g.reached) != 1 || g.reached[0].Repo.ID != "1" {
				t.Fatalf("%d %s, handler calls %d", rec.Code, rec.Body, len(g.reached))
			}
			for key, want := range map[string]string{missing: "repository_not_found", "r-npm": "is not a disco repository", "r-off": "repository_disabled"} {
				if rec := g.serve(key); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), want) {
					t.Errorf("%s: %d %s, want 404 with %q", key, rec.Code, rec.Body, want)
				}
			}
		})
	}
}

// unbound is a format without disco's bound path, which its login route does not serve.
type unbound struct{ loginFormat }

func (u unbound) Descriptor() formats.Descriptor {
	d := u.loginFormat.Descriptor()
	d.BoundPaths = nil
	return d
}
