package dispatch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// pinged is disco with a route that declares a constant answer (formats.Route.Constant, Q-ARCH-1500, ADR-907).
type pinged struct {
	disco
	rs []formats.Route
}

func newPinged() pinged {
	p := pinged{}
	p.rs = append(p.disco.Routes(), formats.Route{
		Name: "disco.ping.get", Method: http.MethodGet, Template: "/-/ping", Examples: []string{"-/ping"},
		Action: formats.ActionRead, Kind: formats.Computed, Constant: &formats.ConstantAnswer{ContentType: "text/plain; charset=utf-8", Body: "pong\n"},
	})
	return p
}

func (p pinged) Routes() []formats.Route { return p.rs }

func (p pinged) Match(m, path string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(p.rs, m, path)
}

// TestR_ARCH_008_AConstantAnswerIsTheSameForEveryRepositoryName: the dispatcher answers a route that declares a constant answer after
// the match and before the decision and the repository lookup (Q-ARCH-1500, ADR-907): an existing private repository, a public one, a
// hidden one and a name that does not exist get the same status, headers and body, with or without a credential the dispatcher never
// reads; a HEAD the same headers without the body; If-None-Match with the ETag a 304. Nothing is decided, looked up or begun. Unit:
// in-memory requests, five bytes of body.
func TestR_ARCH_008_AConstantAnswerIsTheSameForEveryRepositoryName(t *testing.T) {
	private, public, hidden := qr("private"), qr("public"), qr("hidden")
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		private: {ID: "1", Name: private, Class: repository.Local, Format: "disco"},
		public:  {ID: "2", Name: public, Class: repository.Remote, Format: "disco"},
		hidden:  {ID: "3", Name: hidden, Class: repository.Virtual, Format: "disco"},
	}}
	decider := &fakeDecider{by: func(k qname.Repo) authz.Decision {
		switch k {
		case public:
			return authz.Decision{Outcome: authz.Allow}
		case hidden:
			return authz.Decision{Outcome: authz.DenyHidden}
		}
		return authz.Decision{Outcome: authz.DenyUnauthenticated, Reason: authz.ReasonUnauthenticated}
	}}
	var labels []string
	calls := &hostCalls{}
	f := newPinged()
	if err := formats.Validate(f); err != nil {
		t.Fatalf("the test format is no valid format: %v", err)
	}
	d, err := New(Options{
		Host: fakeHost{begun: calls}, Decider: decider, Repos: repos, Formats: func() []formats.Format { return []formats.Format{f} },
		Label: func(_ context.Context, name string) { labels = append(labels, name) },
	})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	serve := func(method, key string, header ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/disco/it/"+key+"/-/ping", nil)
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		rec := httptest.NewRecorder()
		httpserver.Chain{Router: router}.Handler().ServeHTTP(rec, req)
		return rec
	}
	want := serve(http.MethodGet, "private")
	if want.Code != http.StatusOK || want.Body.String() != "pong\n" || want.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
		want.Header().Get("ETag") == "" || want.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("the constant answer: %d %q %v", want.Code, want.Body, want.Header())
	}
	t.Run("R-ARCH-008 a private, a public, a hidden and a missing name, with and without a credential, get the same answer", func(t *testing.T) {
		for _, c := range []struct {
			key    string
			header []string
		}{
			{"public", nil},
			{"hidden", nil},
			{"missing", nil},
			{"private", []string{"Authorization", "qdr_pat_" + "notatoken"}},
			{"missing", []string{"Authorization", "Bearer qdr_pat_" + "notatoken"}},
		} {
			got := serve(http.MethodGet, c.key, c.header...)
			if got.Code != want.Code || got.Body.String() != want.Body.String() || !reflect.DeepEqual(headersOf(got), headersOf(want)) {
				t.Errorf("%s %v: %d %q %v, want %v", c.key, c.header, got.Code, got.Body, got.Header(), want.Header())
			}
		}
	})
	t.Run("R-ARCH-008 a HEAD gets the headers without the body, a matching If-None-Match a 304", func(t *testing.T) {
		head := serve(http.MethodHead, "hidden")
		if head.Code != http.StatusOK || head.Body.Len() != 0 || !reflect.DeepEqual(headersOf(head), headersOf(want)) {
			t.Errorf("HEAD: %d %q %v", head.Code, head.Body, head.Header())
		}
		if nm := serve(http.MethodGet, "missing", "If-None-Match", want.Header().Get("ETag")); nm.Code != http.StatusNotModified || nm.Body.Len() != 0 {
			t.Errorf("If-None-Match: %d %q", nm.Code, nm.Body)
		}
	})
	t.Run("R-ARCH-008 nothing is decided, looked up or begun, and the route is labelled", func(t *testing.T) {
		if len(decider.asked) != 0 || len(decider.begun) != 0 || len(repos.lookup) != 0 || calls.began.Load() != 0 {
			t.Errorf("decided %v, begun %v, looked up %v, host begun %d", decider.asked, decider.begun, repos.lookup, calls.began.Load())
		}
		if len(labels) == 0 || labels[0] != "disco.ping.get" {
			t.Errorf("labels %v", labels)
		}
	})
	t.Run("R-ARCH-008 the authentication stage's question names the route and no other", func(t *testing.T) {
		for path, yes := range map[string]bool{
			"/api/disco/it/missing/-/ping": true, "/api/disco/it/missing/-/ping/x": false, "/api/disco/it/private/left-pad": false,
			"/api/disco/it/missing/-%2Fping": false, "/api/disco/missing/-/ping": false,
		} {
			for _, m := range []string{http.MethodGet, http.MethodHead} {
				if got := d.ConstantRoute(httptest.NewRequest(m, path, nil)); got != yes {
					t.Errorf("%s %s: %t, want %t", m, path, got, yes)
				}
			}
		}
		if d.ConstantRoute(httptest.NewRequest(http.MethodPost, "/api/disco/it/missing/-/ping", nil)) {
			t.Error("a POST of the path is no constant route")
		}
	})
}

// TestR_ARCH_008_AConstantPageIsTheSameForEveryRepositoryName: a constant that names a page of the web interface redirects a private
// repository's address, a missing one's, another format's and a disabled one's alike to that page on the web interface of the request's
// endpoint, before anything is decided or looked up; where the endpoint names no page (Q-EP-112) each of them is the same 404 of the
// format (Q-ARCH-1602). Unit: in-memory requests, no body.
func TestR_ARCH_008_AConstantPageIsTheSameForEveryRepositoryName(t *testing.T) {
	private, other, disabled := qr("r-private"), qr("r-npm"), qr("r-off")
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		private:  {ID: "1", Name: private, Class: repository.Local, Format: "disco"},
		other:    {ID: "2", Name: other, Class: repository.Local, Format: "npm"},
		disabled: {ID: "3", Name: disabled, Class: repository.Local, Format: "disco", Disabled: true},
	}}
	decider := &fakeDecider{decision: authz.Decision{Outcome: authz.DenyUnauthenticated, Reason: authz.ReasonUnauthenticated}}
	f := newPinged()
	f.rs[len(f.rs)-1].Constant = &formats.ConstantAnswer{Page: "user-settings/tokens"}
	if err := formats.Validate(f); err != nil {
		t.Fatalf("the test format is no valid format: %v", err)
	}
	d, err := New(Options{Host: fakeHost{}, Decider: decider, Repos: repos, Formats: func() []formats.Format { return []formats.Format{f} }})
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	d.Register(router)
	pages := httpserver.RequestInfo{BaseURL: "https://pkg.example.com", UIBaseURL: "https://quader.example.com"}
	none := httpserver.RequestInfo{BaseURL: "https://pkg.example.com", NoPageLinks: true}
	for _, c := range []struct {
		name     string
		info     httpserver.RequestInfo
		status   int
		location string
	}{
		{"the endpoint's web interface", pages, http.StatusSeeOther, "https://quader.example.com/ui/user-settings/tokens"},
		{"an endpoint that names no page", none, http.StatusNotFound, ""},
	} {
		t.Run("R-ARCH-008 "+c.name, func(t *testing.T) {
			var first string
			for _, key := range []string{"r-private", "r-npm", "r-off", "r-missing"} {
				req := httptest.NewRequest(http.MethodGet, "/api/disco/it/"+key+"/-/ping", nil)
				req = req.WithContext(httpserver.WithResolved(req.Context(), c.info))
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != c.status || rec.Header().Get("Location") != c.location {
					t.Errorf("%s: %d %v, want %d to %q", key, rec.Code, rec.Header(), c.status, c.location)
				}
				got := fmt.Sprintf("%d %v %s", rec.Code, headersOf(rec), strings.ReplaceAll(rec.Body.String(), key, "<key>"))
				if first == "" {
					first = got
				}
				if got != first {
					t.Errorf("%s: %s\nwant the answer of the private repository: %s", key, got, first)
				}
			}
		})
	}
	if len(decider.asked) != 0 || len(repos.lookup) != 0 {
		t.Errorf("decided %v, looked up %v: want neither", decider.asked, repos.lookup)
	}
}

// TestR_ARCH_008_RegisterRefusesAConstantAnswerThatCouldVary: formats.Validate, which Register and kit check 1 run, refuses a constant
// answer whose path a caller could widen or that names a parameter, a class, a handler, a credential or a decision of its own, and one
// that is no small computed read (Q-ARCH-1500). That its fields are constant expressions is archtest's check
// (TestR_ARCH_008_AConstantAnswerIsMadeOfConstantExpressions). Unit: milliseconds.
func TestR_ARCH_008_RegisterRefusesAConstantAnswerThatCouldVary(t *testing.T) {
	for name, change := range map[string]func(r *formats.Route){
		"a placeholder":       func(r *formats.Route) { r.Template, r.Examples = "/-/{what}", []string{"-/ping"} },
		"an escape":           func(r *formats.Route) { r.Template, r.Examples = "/-/p%69ng", []string{"-/p%69ng"} },
		"a second example":    func(r *formats.Route) { r.Examples = []string{"-/ping", "-/ping"} },
		"a matcher":           func(r *formats.Route) { r.Match = formats.Template("/-/ping") },
		"a package parameter": func(r *formats.Route) { r.PackageParam = "package" },
		"a class":             func(r *formats.Route) { r.Classes = []formats.Class{formats.Local} },
		"a handler": func(r *formats.Route) {
			r.Handler = func(context.Context, *formats.Request, http.ResponseWriter) error { return nil }
		},
		"an auth scheme":      func(r *formats.Route) { r.AuthScheme = formats.AuthSchemeBare },
		"a download grant":    func(r *formats.Route) { r.DownloadGrant = true },
		"an anonymous answer": func(r *formats.Route) { r.AnswersAnonymous = true },
		"the kind volatile":   func(r *formats.Route) { r.Kind = formats.Volatile },
		"no content type":     func(r *formats.Route) { r.Constant = &formats.ConstantAnswer{} },
		"no media type":       func(r *formats.Route) { r.Constant = &formats.ConstantAnswer{ContentType: "text/"} },
		"a body past its bound": func(r *formats.Route) {
			r.Constant = &formats.ConstantAnswer{ContentType: "text/plain", Body: strings.Repeat("x", formats.MaxConstantBody+1)}
		},
		"a page and a body": func(r *formats.Route) { r.Constant = &formats.ConstantAnswer{Page: "user-settings", Body: "x"} },
		"a page and a content type": func(r *formats.Route) {
			r.Constant = &formats.ConstantAnswer{Page: "user-settings", ContentType: "text/plain"}
		},
		"a page of another host":  func(r *formats.Route) { r.Constant = &formats.ConstantAnswer{Page: "//evil.example/x"} },
		"a page out of the mount": func(r *formats.Route) { r.Constant = &formats.ConstantAnswer{Page: "../api"} },
		"a page with a query":     func(r *formats.Route) { r.Constant = &formats.ConstantAnswer{Page: "user-settings?x=y"} },
	} {
		f := newPinged()
		f.rs = append([]formats.Route(nil), f.rs...)
		last := f.rs[len(f.rs)-1]
		change(&last)
		f.rs[len(f.rs)-1] = last
		if err := formats.Validate(f); err == nil || !strings.Contains(err.Error(), "Q-ARCH-1500") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// headersOf is the answer's headers without the request ID, which names the request and not the answer.
func headersOf(rec *httptest.ResponseRecorder) http.Header {
	h := rec.Header().Clone()
	h.Del("X-Request-Id")
	return h
}
