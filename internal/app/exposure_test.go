package app

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
)

func TestR_EP_010_EndpointRulesFromConfiguration(t *testing.T) {
	srv := config.Server{
		BaseURL: "https://quader.example.com",
		Endpoints: map[string]config.Endpoint{
			"customers": {Listen: ":8443", BaseURL: "https://packages.example.com"},
			"internal": {
				Listen: ":8444", BaseURL: "https://ci.example.com", Surface: []string{"packages", "api"},
				Auth: config.EndpointAuth{TokenTypes: []string{"pat", "cit"}, BoundTokensOnly: ptrTo(false), Anonymous: ptrTo(true)},
			},
		},
	}
	eps := srv.ResolveEndpoints()
	rules := map[string]func() bool{}
	for _, e := range eps {
		ep, err := httpserver.NewEndpoint(e, nil)
		if err != nil {
			t.Fatal(err)
		}
		r := endpointRules(&endpointRuntime{cfg: e, ep: ep})
		switch e.Name {
		case "default":
			rules[e.Name] = func() bool {
				return r.AcceptsSession && slices.Equal(r.TokenTypes, []token.Type{token.TypePAT, token.TypeSAT, token.TypeCIT, token.TypeLNK, token.TypeOLK}) && !r.BoundTokensOnly && r.Anonymous && r.SignIn && r.BrowserLogin && r.CodeLogin
			}
		case "customers":
			rules[e.Name] = func() bool {
				return !r.AcceptsSession && slices.Equal(r.TokenTypes, []token.Type{token.TypeSAT}) && r.BoundTokensOnly && !r.Anonymous && !r.SignIn && !r.BrowserLogin && !r.CodeLogin
			}
		case "internal":
			rules[e.Name] = func() bool {
				return !r.AcceptsSession && slices.Equal(r.TokenTypes, []token.Type{token.TypePAT, token.TypeCIT}) && !r.BoundTokensOnly && r.Anonymous && !r.SignIn && r.BrowserLogin && r.CodeLogin
			}
		}
		if r.Name != e.Name {
			t.Errorf("%s: name %q", e.Name, r.Name)
		}
	}
	for name, ok := range rules {
		t.Run("R-EP-010 the rules of "+name+" follow its configuration", func(t *testing.T) {
			if !ok() {
				t.Fatal("rules differ from the configuration")
			}
		})
	}
}

// TestR_EP_010_TheSignInFollowsTheConfiguredSurface: a closed default endpoint keeps its sign-in on every role that serves a part of it,
// npm's login start on packages included, and one whose surface leaves ui out has none, no command-line login either (R-AUTH-037).
func TestR_EP_010_TheSignInFollowsTheConfiguredSurface(t *testing.T) {
	for _, c := range []struct {
		name, role             string
		surface                []string
		signIn, acceptsSession bool
	}{
		{"every family", "web", nil, true, true},
		{"on packages", "packages", nil, true, false},
		{"without ui", "web", []string{"api", "packages"}, false, false},
	} {
		srv := config.Server{BaseURL: "https://quader.example.com", Endpoints: map[string]config.Endpoint{
			"default": {Surface: c.surface, Auth: config.EndpointAuth{Anonymous: ptrTo(false)}},
		}}
		e := srv.ResolveEndpoints()[0]
		ep, err := httpserver.NewEndpoint(e, nil, httpserver.ForRoleFamilies(config.RoleFamilies(c.role)))
		if err != nil {
			t.Fatal(err)
		}
		r := endpointRules(&endpointRuntime{cfg: e, ep: ep})
		if r.Anonymous || r.SignIn != c.signIn || r.BrowserLogin != c.signIn || r.CodeLogin != c.signIn || r.AcceptsSession != c.acceptsSession {
			t.Errorf("%s: anonymous %v, sign-in %v, browser logins %v %v, session %v; want false, %v, the same, %v", c.name, r.Anonymous, r.SignIn, r.BrowserLogin, r.CodeLogin, r.AcceptsSession, c.signIn, c.acceptsSession)
		}
	}
}

func ptrTo[T any](v T) *T { return &v }

// TestR_EP_013_EndpointStageLeavesTheEndpointToTheSubject: stage 7 does not hand
// the endpoint to the decision point through the context (Q-EP-20 (b)); the
// subject takes it from the listener's chain (edge.SubjectFrom, tested in
// internal/api/edge).
func TestR_EP_013_EndpointStageLeavesTheEndpointToTheSubject(t *testing.T) {
	a := &App{}
	var endpoint string
	h := a.endpointStage(&endpointRuntime{cfg: config.ResolvedEndpoint{Name: "customers"}})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		endpoint = edge.SubjectFrom(r).Endpoint
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/files/it/generic-local/x", nil))
	if endpoint != "" {
		t.Fatalf("stage 7 handed endpoint %q to the subject; only the listener's chain sets it", endpoint)
	}
}

func TestR_EP_013_ExposureCeilingFromConfiguration(t *testing.T) {
	cfg := &config.Config{}
	cfg.Server.Endpoints = map[string]config.Endpoint{
		"customers": {Listen: ":8443", BaseURL: "https://packages.example.com"},
		"mirror":    {Listen: ":8444", BaseURL: "https://mirror.example.com", Exposure: "all"},
	}
	a := &App{cfg: cfg}
	ex, err := a.wireExposure(t.Context(), infra{}, formatPortsArea{})
	if err != nil {
		t.Fatal(err)
	}
	cl := ex.ceiling
	for name, want := range map[string]string{"default": authz.ExposureModeAll, "customers": authz.ExposureModeRules, "mirror": authz.ExposureModeAll, "unknown": authz.ExposureModeRules} {
		if got := cl.Mode(name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}
