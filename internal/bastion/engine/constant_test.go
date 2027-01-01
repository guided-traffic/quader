package engine

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/gui/page"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/formats"
)

// The constant routes of a format at a Bastion (R-BAS-019, Q-BAS-151980): every registered format's, with no payload but the constants
// themselves, and no request to the double of the main installation.

// constantRoutes are the registered formats' routes that declare a constant answer, by their path below web/<repo>.
func constantRoutes(t *testing.T, repo string) map[string]*formats.Route {
	t.Helper()
	out := map[string]*formats.Route{}
	for _, f := range formats.List() {
		for _, rt := range f.Routes() {
			if rt.Constant != nil {
				out["/api/"+string(f.Descriptor().ID)+"/web/"+repo+rt.Template] = &rt
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("no format declares a constant answer")
	}
	return out
}

// TestR_BAS_019_AConstantRouteIsAnsweredAsTheMainInstallationAnswersIt: where nothing is public, an anonymous caller, a caller with a
// token that is no token and one with a token get the main installation's bytes and headers for a constant route of any repository name,
// without a request to it and counted by the request limit; every other path of the repository is a read, which the anonymous caller is
// refused, and so is another method.
func TestR_BAS_019_AConstantRouteIsAnsweredAsTheMainInstallationAnswersIt(t *testing.T) {
	s := newSiteHarness(t, options{})
	s.setAnonymous(false)
	bodies := 0
	for _, repo := range []string{"npm-all", "missing"} {
		for path, rt := range constantRoutes(t, repo) {
			if rt.Constant.Page != "" {
				if w := s.get(path); w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
					t.Errorf("%s, which leads to a page: %d %v", path, w.Code, w.Header())
				}
				continue
			}
			bodies++
			for _, c := range []struct {
				method string
				hdr    []string
			}{
				{http.MethodGet, nil},
				{http.MethodHead, nil},
				{http.MethodGet, []string{"If-None-Match", "*"}},
				{http.MethodGet, []string{"Authorization", "Bearer no-token"}},
				{http.MethodGet, []string{"Authorization", bearer(s.full)}},
			} {
				r := httptest.NewRequest(c.method, path, nil)
				for i := 0; i < len(c.hdr); i += 2 {
					r.Header.Set(c.hdr[i], c.hdr[i+1])
				}
				want := httptest.NewRecorder()
				if err := formats.ServeConstant(want, r, rt, func(string) string { return "" }); err != nil {
					t.Fatal(err)
				}
				limited := s.guard.reqs
				got := s.do(c.method, path, nil, c.hdr...)
				if got.Code != want.Code || got.Body.String() != want.Body.String() || !maps.EqualFunc(got.Header(), want.Header(), slices.Equal) {
					t.Errorf("%s %s %q: %d %v %q, want %d %v %q", c.method, path, c.hdr, got.Code, got.Header(), got.Body, want.Code, want.Header(), want.Body)
				}
				if s.guard.reqs != limited+1 {
					t.Errorf("%s %s: %d requests counted by the request limit, want 1", c.method, path, s.guard.reqs-limited)
				}
			}
			if w := s.get(path + "x"); w.Code != http.StatusUnauthorized {
				t.Errorf("%sx, another path: %d %s", path, w.Code, w.Body)
			}
			if w := s.do(http.MethodPut, path, strings.NewReader("x")); w.Code != http.StatusForbidden {
				t.Errorf("PUT %s: %d %s", path, w.Code, w.Body)
			}
		}
	}
	if bodies == 0 || s.main.count() != 0 {
		t.Errorf("%d constants with a body, %d requests to the main installation", bodies, s.main.count())
	}
}

// TestR_BAS_019_AConstantRouteWaitsForTheLimitsAndTheHandshake: a caller past the request limit is refused on a constant route as on any
// other; a replica without a handshake, and one whose handshake names no constant route, as on an endpoint that admits no request without
// a credential, decides the path as a read.
func TestR_BAS_019_AConstantRouteWaitsForTheLimitsAndTheHandshake(t *testing.T) {
	const path = "/api/vsx/web/private/api/version"
	h := newHarness(t, options{down: true})
	h.link.UseStartFormats(formatTable())
	if w := h.get(path); w.Code != http.StatusServiceUnavailable {
		t.Errorf("before the first handshake: %d %s", w.Code, w.Body)
	}
	s := newSiteHarness(t, options{})
	s.setAnonymous(false)
	s.guard.mu.Lock()
	s.guard.request.Allowed, s.guard.request.Code = false, iface.CodeRateLimited
	s.guard.mu.Unlock()
	if w := s.get(path); w.Code != http.StatusTooManyRequests {
		t.Errorf("past the request limit: %d %s", w.Code, w.Body)
	}
	s = newSiteHarness(t, options{})
	s.main.mu.Lock()
	table := formatTable()
	for i := range table {
		table[i].ConstantRoutes = []iface.ConstantRoute{}
	}
	s.main.hs.Formats = table
	s.main.mu.Unlock()
	s.setAnonymous(false)
	if w := s.get(path); w.Code != http.StatusUnauthorized || w.Header().Get("Www-Authenticate") == "" {
		t.Errorf("without constant routes in the handshake: %d %v", w.Code, w.Header())
	}
}

// TestR_BAS_019_NoConstantNamesAPageOfTheBastion: a constant route that leads to a page is 404 at a Bastion, because its web interface
// has no such page. A format whose constant names one it has fails here.
func TestR_BAS_019_NoConstantNamesAPageOfTheBastion(t *testing.T) {
	for path, rt := range constantRoutes(t, "any") {
		if c := rt.Constant; c.Page != "" && page.Parse("en", c.Page, nil).Kind != page.Unknown {
			t.Errorf("%s leads to %q, a page of the Bastion's web interface too: the engine must lead to it", path, c.Page)
		}
	}
}
