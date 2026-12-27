package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

func roleEndpoint(t *testing.T, surface []string, role string) *Endpoint {
	t.Helper()
	e, err := NewEndpoint(config.ResolvedEndpoint{Name: "default", Default: true, Surface: surface}, nil, ForRoleFamilies(config.RoleFamilies(role)))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// TestR_EP_005_TheEffectiveSurfaceIsTheSurfaceIntersectedWithTheRole covers the intersection of an endpoint's configured
// surface with the families of the process's role, the listener rule's input (R-EP-002, R-EP-005).
func TestR_EP_005_TheEffectiveSurfaceIsTheSurfaceIntersectedWithTheRole(t *testing.T) {
	all := config.Surfaces()
	for name, tc := range map[string]struct {
		surface []string
		role    string
		want    []string
	}{
		"default on api":            {all, "api", []string{"ui", "api", "ci_exchange", "scim"}},
		"default on packages":       {all, "packages", []string{"packages", "files"}},
		"default on web":            {all, "web", all},
		"customers on api":          {[]string{"packages", "files", "api"}, "api", []string{"api"}},
		"customers on packages":     {[]string{"packages", "files", "api"}, "packages", []string{"packages", "files"}},
		"a packages endpoint, api":  {[]string{"packages"}, "api", nil},
		"an api endpoint, packages": {[]string{"api", "ci_exchange"}, "packages", nil},
		"any endpoint, worker":      {all, "worker", nil},
	} {
		t.Run("R-EP-005 "+name, func(t *testing.T) {
			e := roleEndpoint(t, tc.surface, tc.role)
			if got := e.Surface(); !slices.Equal(got, tc.want) {
				t.Errorf("surface = %v, want %v", got, tc.want)
			}
			if got := e.ConfiguredSurface(); !slices.Equal(got, tc.surface) {
				t.Errorf("configured surface = %v, want %v", got, tc.surface)
			}
		})
	}
}

// TestR_ARCH_001_ServesRequestFollowsTheEffectiveSurface: the question the authentication stage asks for a request of a family
// the process does not serve.
func TestR_ARCH_001_ServesRequestFollowsTheEffectiveSurface(t *testing.T) {
	api := roleEndpoint(t, config.Surfaces(), "api")
	packages := roleEndpoint(t, config.Surfaces(), "packages")
	for path, want := range map[string]struct{ api, packages bool }{
		"/":                               {true, false},
		"/ui/":                            {true, false},
		"/auth/oidc/corp/start":           {true, false},
		"/api/v1/system/ping":             {true, false},
		"/api/v1/auth/oidc/token":         {true, false},
		"/api/v1/scim/v2/Users":           {true, false},
		"/-/npm/v1/oidc/token/exchange/x": {true, false},
		// npm's exchange below a registry URL: packages answers it where the surface holds ci_exchange (Q-HA-72 (b)).
		"/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/x": {false, true},
		"/files/it/generic-local/x":                                    {false, true},
		// ovsx's exchange below a VS Code extension repository, the same rule (formats/vsx.md Q-VSX-105).
		"/api/vsx/it/vsx-own/api/-/trusted-publishing/token": {false, true},
		"/api/npm/it/npm-local/lodash":                       {false, true},
		"/api/nuget/it/nuget-local/v3/index.json":            {false, true},
		"/v2/":            {false, true},
		"/.well-known/x":  {false, true},
		"/-/v1/login":     {false, true},
		"/does-not-exist": {true, true}, // no family: the router decides
		"/metrics":        {true, true},
	} {
		if got := api.ServesRequest(path); got != want.api {
			t.Errorf("api ServesRequest(%s) = %v, want %v", path, got, want.api)
		}
		if got := packages.ServesRequest(path); got != want.packages {
			t.Errorf("packages ServesRequest(%s) = %v, want %v", path, got, want.packages)
		}
	}
	var nilEndpoint *Endpoint
	if nilEndpoint.ServesRequest("/ui/") {
		t.Error("a nil endpoint serves a family")
	}
}

// TestR_EP_005_ARoleNarrowedRouterAnswersTheOtherFamiliesLikeAnUnknownPath: through the router, the families outside the
// effective surface fall through to the catch-all, byte-identical apart from the request ID (R-ARCH-005).
func TestR_EP_005_ARoleNarrowedRouterAnswersTheOtherFamiliesLikeAnUnknownPath(t *testing.T) {
	for _, role := range []string{"api", "packages"} {
		e := roleEndpoint(t, config.Surfaces(), role)
		router := NewEndpointRouter(e)
		for _, p := range []string{
			"GET /ui/", "GET /api/v1/system/ping", "POST /api/v1/auth/oidc/token", "GET /files/{repo}/{path...}", "GET /api/npm/{key}/{rest...}",
		} {
			router.Handle(p, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
		}
		serve := func(method, path string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
			return rec
		}
		unknown := serve("GET", "/does-not-exist")
		if unknown.Code != http.StatusNotFound {
			t.Fatalf("%s: unknown path %d", role, unknown.Code)
		}
		other := map[string][][2]string{
			"api":      {{"GET", "/files/it/rr/x"}, {"PUT", "/files/it/rr/x"}, {"GET", "/api/npm/it/k/lodash"}},
			"packages": {{"GET", "/ui/"}, {"GET", "/"}, {"GET", "/api/v1/system/ping"}, {"POST", "/api/v1/auth/oidc/token"}},
		}[role]
		for _, p := range other {
			got := serve(p[0], p[1])
			if got.Code != unknown.Code || got.Header().Get("Content-Type") != unknown.Header().Get("Content-Type") {
				t.Errorf("%s %s %s: %d %v; the unknown path %d %v", role, p[0], p[1], got.Code, got.Header(), unknown.Code, unknown.Header())
			}
		}
		own := map[string][][2]string{
			"api":      {{"GET", "/ui/"}, {"GET", "/api/v1/system/ping"}},
			"packages": {{"GET", "/files/it/rr/x"}, {"GET", "/api/npm/it/k/lodash"}},
		}[role]
		for _, p := range own {
			if got := serve(p[0], p[1]); got.Code != http.StatusTeapot {
				t.Errorf("%s %s %s: %d, want the handler's", role, p[0], p[1], got.Code)
			}
		}
	}
}

// TestR_NPM_022_TheRolePackagesRegistersTheExchangeBelowARegistryURL: npm's exchange below a registry URL is registered where the
// configured surface holds ci_exchange and the role serves packages (ha-and-helm.md Q-HA-72 (b)): on packages, web and all, never on
// api, and on no role of an endpoint whose surface leaves ci_exchange out; the host-root exchange stays api's.
func TestR_NPM_022_TheRolePackagesRegistersTheExchangeBelowARegistryURL(t *testing.T) {
	const below = "POST /api/npm/{projectKey}/{repoKey}/-/npm/v1/oidc/token/exchange/package/{name...}"
	const root = "POST /-/npm/v1/oidc/token/exchange/package/{name...}"
	noExchange := []string{"packages", "files", "api"}
	for name, tc := range map[string]struct {
		surface     []string
		role        string
		below, root bool
	}{
		"default on packages":               {config.Surfaces(), "packages", true, false},
		"default on api":                    {config.Surfaces(), "api", false, true},
		"default on web":                    {config.Surfaces(), "web", true, true},
		"without ci_exchange on packages":   {noExchange, "packages", false, false},
		"without ci_exchange on web":        {noExchange, "web", false, false},
		"ci_exchange without packages, web": {[]string{"api", "ci_exchange"}, "web", false, true},
	} {
		t.Run("R-NPM-022 "+name, func(t *testing.T) {
			e := roleEndpoint(t, tc.surface, tc.role)
			if got := e.servesPattern(below); got != tc.below {
				t.Errorf("below a registry URL: %v, want %v", got, tc.below)
			}
			if got := e.servesPattern(root); got != tc.root {
				t.Errorf("host root: %v, want %v", got, tc.root)
			}
			if got := len(CheckSurface([]string{below}, e)) == 0; got != tc.below {
				t.Errorf("CheckSurface admits it: %v, want %v", got, tc.below)
			}
		})
	}
}

// TestR_VSX_027_TheExchangeOfOvsxIsAnExchangeBelowARegistryURL: ovsx's exchange below a VS Code extension repository is family
// ci_exchange and registered by the rule of npm's below a registry URL (formats/vsx.md Q-VSX-105); a path that only ends like it is
// the repository's.
func TestR_VSX_027_TheExchangeOfOvsxIsAnExchangeBelowARegistryURL(t *testing.T) {
	const pattern = "POST /api/vsx/{projectKey}/{repoKey}/api/-/trusted-publishing/token"
	if got := FamilyOf(pattern); got != config.SurfaceCIExchange {
		t.Fatalf("family %q", got)
	}
	for path, want := range map[string]bool{
		"/api/vsx/it/vsx-own/api/-/trusted-publishing/token":       true,
		"/api/vsx/it/api/-/trusted-publishing/token":               false,
		"/api/vsx/it/vsx-own/x/api/-/trusted-publishing/token":     false,
		"/api/npm/it/npm-local/api/-/trusted-publishing/token":     false,
		"/api/vsx/it/vsx-own/api/-/trusted-publishing/token/extra": false,
	} {
		if got := exchangeBelowRegistry(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
	noExchange := []string{"packages", "files", "api"}
	for name, tc := range map[string]struct {
		surface []string
		role    string
		want    bool
	}{
		"default on packages":             {config.Surfaces(), "packages", true},
		"default on api":                  {config.Surfaces(), "api", false},
		"default on web":                  {config.Surfaces(), "web", true},
		"without ci_exchange on packages": {noExchange, "packages", false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := roleEndpoint(t, tc.surface, tc.role).servesPattern(pattern); got != tc.want {
				t.Errorf("%v, want %v", got, tc.want)
			}
		})
	}
}

// TestR_EP_005_AnExchangeIsRecognisedAtItsRealPlacesOnly: a path is npm's exchange at the host root and right below an npm
// repository, nowhere else; a path that only holds its text keeps the family of its route, so an endpoint without ci_exchange
// serves it and the stages limit and sign it in as any other. The paths are escaped, as received; the stages read them unescaped.
func TestR_EP_005_AnExchangeIsRecognisedAtItsRealPlacesOnly(t *testing.T) {
	const op = "/-/npm/v1/oidc/token/exchange/package/x"
	noExchange := roleEndpoint(t, []string{"ui", "api", "packages", "files"}, "web")
	for escaped, want := range map[string]string{
		op:                             config.SurfaceCIExchange,
		"/api/npm/it/npm-local" + op:   config.SurfaceCIExchange,
		"/api/npm/it/npm-r~cache" + op: config.SurfaceCIExchange,

		"/files/it/generic-local" + op:                                  config.SurfaceFiles,
		"/files/it/generic-local/a/b" + op:                              config.SurfaceFiles,
		"/api/v1/projects/it/repositories/generic-local/content/a" + op: config.SurfaceAPI,
		"/api/v1" + op:                   config.SurfaceAPI,
		"/v2/it/oci-local" + op:          config.SurfacePackages,
		"/api/nuget/it/nuget-local" + op: config.SurfacePackages,
		"/api/npm/it/npm-local/a" + op:   config.SurfacePackages,
		"/api/npm/it" + op:               config.SurfacePackages,
		"/api/npm" + op:                  config.SurfacePackages,
		"/api/npm//npm-local" + op:       config.SurfacePackages,
		"/api/npm/it/" + op:              config.SurfacePackages,
		"/x" + op:                        FamilyOther,
		"/files/it/generic-local/a%2F-%2Fnpm%2Fv1%2Foidc%2Fx":                config.SurfaceFiles,
		"/api/v1/projects/it%2F-%2Fnpm%2Fv1%2Foidc%2Fx/repositories/generic": config.SurfaceAPI,
		// Unescaped, this repository segment reads as the exchange. The mux takes it for one segment, but no repository has such
		// a key: without ci_exchange the router answers it, with it the dispatcher finds no address.
		"/api/npm/it/npm-local%2F-%2Fnpm%2Fv1%2Foidc%2Fx": config.SurfaceCIExchange,
	} {
		u, err := url.Parse(escaped)
		if err != nil {
			t.Fatal(err)
		}
		if got := familyOfPath(u.Path); got != want {
			t.Errorf("%s: family %s, want %s", escaped, got, want)
		}
		if got := noExchange.ServesRequest(u.Path); got != (want != config.SurfaceCIExchange) {
			t.Errorf("%s: an endpoint without ci_exchange serves it: %v", escaped, got)
		}
	}
}

// TestR_EP_005_TheRouterRunsNoHandlerForAFamilyItsEndpointLacks: a registered pattern can match a path of another family (npm's
// exchange lies below the pattern of npm's packages). The router answers it like an unknown path before any handler, a mux
// route's and an uncleaned prefix's, and labels it so.
func TestR_EP_005_TheRouterRunsNoHandlerForAFamilyItsEndpointLacks(t *testing.T) {
	for _, tc := range []struct {
		surface []string
		served  bool
	}{
		{[]string{"packages", "files"}, false},
		{[]string{"packages", "files", "ci_exchange"}, true},
	} {
		router := NewEndpointRouter(roleEndpoint(t, tc.surface, "packages"))
		calls := 0
		h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(http.StatusTeapot) })
		router.Handle("/api/npm/{projectKey}/{repoKey}/{rest...}", h)
		router.HandleUncleaned("/api/npm/", h)
		serve := func(path string) (*httptest.ResponseRecorder, string) {
			req := httptest.NewRequest(http.MethodPost, "http://quader.test/", nil)
			req.URL.Path = path
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			return rec, router.Pattern(req)
		}
		unknown, _ := serve("/does-not-exist")
		for path, pattern := range map[string]string{
			"/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package/x":  "/api/npm/{projectKey}/{repoKey}/{rest...}",
			"/api/npm/it/npm-local/-/npm/v1/oidc/token/exchange/package//x": "/api/npm/",
		} {
			calls = 0
			rec, label := serve(path)
			if tc.served {
				if calls != 1 || label != pattern {
					t.Errorf("%v %s: %d calls, label %q, want the handler of %q", tc.surface, path, calls, label, pattern)
				}
				continue
			}
			if calls != 0 || rec.Code != http.StatusNotFound || label != CatchAllPattern {
				t.Errorf("%v %s: %d calls, status %d, label %q, want none, 404, %q", tc.surface, path, calls, rec.Code, label, CatchAllPattern)
			}
			got, want := problemOf(t, rec), problemOf(t, unknown)
			if got.Code != want.Code || got.Title != want.Title || got.Detail != want.Detail {
				t.Errorf("%s: %+v differs from the unknown path's %+v", path, got, want)
			}
		}
	}
}

// TestR_EP_005_AnEndpointServesSCIMAlone: SCIM's routes are a family of their own. An endpoint whose surface is scim registers them and
// answers every other path of the management API, the setting of the connector's token among them, as an unknown path; one that serves
// api without scim answers SCIM's paths so. Unit tier, microseconds.
func TestR_EP_005_AnEndpointServesSCIMAlone(t *testing.T) {
	routes := map[string]string{
		"GET /api/v1/scim/v2/Users": "scim", "PATCH /api/v1/scim/v2/Groups/{id}": "scim", "POST /api/v1/settings/auth/scim/token": "api",
		"GET /api/v1/users": "api", "POST /api/v1/auth/oidc/token": "ci_exchange", "GET /api/npm/{projectKey}/{repoKey}/{rest...}": "packages",
	}
	for pattern, family := range routes {
		if got := FamilyOf(pattern); got != family {
			t.Errorf("FamilyOf(%q) = %q, want %q", pattern, got, family)
		}
	}
	paths := map[string][2]string{
		"/api/v1/scim/v2/Users": {"GET", "scim"}, "/api/v1/scim/v2/Groups/1": {"PATCH", "scim"}, "/api/v1/settings/auth/scim/token": {"POST", "api"},
		"/api/v1/users": {"GET", "api"}, "/api/v1/auth/oidc/token": {"POST", "ci_exchange"}, "/api/npm/it/npm-local/lodash": {"GET", "packages"},
	}
	for _, surface := range [][]string{{"scim"}, {"api"}, {"packages", "scim"}} {
		e, err := NewEndpoint(config.ResolvedEndpoint{Name: "identity", Surface: surface}, nil)
		if err != nil {
			t.Fatal(err)
		}
		r := NewEndpointRouter(e)
		for pattern := range routes {
			r.Handle(pattern, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
		}
		if v := append(CheckSurface(r.Patterns(), e), CheckRouteTable(r.Patterns(), nil, nil)...); len(v) != 0 {
			t.Errorf("%v: %v", surface, v)
		}
		for path, req := range paths {
			want := http.StatusNotFound
			if slices.Contains(surface, req[1]) {
				want = http.StatusTeapot
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(req[0], path, nil))
			if rec.Code != want || e.ServesRequest(path) != (want == http.StatusTeapot) {
				t.Errorf("%v: %s %s answers %d, served %v; want %d", surface, req[0], path, rec.Code, e.ServesRequest(path), want)
			}
		}
	}
	// A pattern of another family that would answer SCIM's paths too is a violation of the route table.
	if v := CheckRouteTable([]string{"/api/{family}/{version}/{rest...}"}, nil, nil); len(v) == 0 {
		t.Error("a package pattern that also matches the management API passes")
	}
}
