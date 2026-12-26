package app

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// rulesStage records the rules it was asked with.
type rulesStage struct{ rules *auth.EndpointRules }

func (s rulesStage) Authenticate(_ *http.Request, ep auth.EndpointRules) (auth.Result, error) {
	*s.rules = ep
	return auth.Result{
		Principal:  principal.Principal{ID: "u-caller", Kind: principal.KindUser, Name: "checked-caller", Status: principal.StatusActive},
		Credential: auth.Credential{Method: auth.MethodBearer, TokenID: "t-caller"},
	}, nil
}

// TestR_BAS_052_TheCheckDecidesItsPathsAsAReplicaThatServesThePackageFamilies: the check presents a registry token below
// /v2/ and every other credential below /api/ (R-BAS-052); the stage it runs them through treats those paths as served,
// so a replica of the role api, which answers the interface but serves neither family, does not read them as unknown
// paths (Q-ARCH-302) and verifies a registry token there. The chain's own rule for every other request is untouched.
func TestR_BAS_052_TheCheckDecidesItsPathsAsAReplicaThatServesThePackageFamilies(t *testing.T) {
	var asked auth.EndpointRules
	a := &App{cfg: &config.Config{}, parts: &wiring{}}
	a.parts.put(reflect.ValueOf(authArea{stage: rulesStage{rules: &asked}}))
	ep, err := httpserver.NewEndpoint(config.ResolvedEndpoint{Name: "default", Default: true, Surface: []string{config.SurfaceAPI}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rt := &endpointRuntime{cfg: config.ResolvedEndpoint{Name: "default", Default: true}, ep: ep}
	if _, err := a.bastionCheckStage(rt)(httptest.NewRequest(http.MethodGet, "/v2/bastion-check", nil)); err != nil {
		t.Fatal(err)
	}
	if asked.Served != nil {
		t.Fatal("the check's stage reads its paths through the process's surface")
	}
	if _, err := a.credentialStage(rt)(httptest.NewRequest(http.MethodGet, "/v2/bastion-check", nil)); err != nil {
		t.Fatal(err)
	}
	if asked.Served == nil || asked.Served(httptest.NewRequest(http.MethodGet, "/v2/bastion-check", nil)) {
		t.Fatal("the chain's stage of a replica that serves no package family serves /v2/")
	}
}

// TestR_AUTH_036_ABastionsForwardIsOfferedNoCodeLogin: the default endpoint offers terraform login to its own callers and not to a
// request a Bastion forwards, whose discovery document names no login: a refused token stays a 401 there (R-BAS-003).
func TestR_AUTH_036_ABastionsForwardIsOfferedNoCodeLogin(t *testing.T) {
	var asked auth.EndpointRules
	a := &App{cfg: &config.Config{}, parts: &wiring{}}
	a.parts.put(reflect.ValueOf(authArea{stage: rulesStage{rules: &asked}}))
	cfg := config.ResolvedEndpoint{Name: "default", Default: true, Surface: []string{config.SurfaceUI, config.SurfaceAPI, config.SurfacePackages}, TokenTypes: []string{"pat"}}
	ep, err := httpserver.NewEndpoint(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	stage := a.credentialStage(&endpointRuntime{cfg: cfg, ep: ep})
	own := httptest.NewRequest(http.MethodGet, "/.well-known/terraform.json", nil)
	forward := own.WithContext(bastionmain.WithRecognition(own.Context(), bastionmain.Recognition{Bastion: "partners", BastionID: "b-1"}))
	for _, c := range []struct {
		what string
		r    *http.Request
		want bool
	}{{"the endpoint's own caller", own, true}, {"a Bastion's forward", forward, false}, {"the next caller", own, true}} {
		if _, err := stage(c.r); err != nil {
			t.Fatal(err)
		}
		if asked.CodeLogin != c.want {
			t.Errorf("%s: CodeLogin %v, want %v", c.what, asked.CodeLogin, c.want)
		}
	}
}
