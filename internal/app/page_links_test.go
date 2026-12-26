package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// TestR_EP_005_ARefusalLinksAPageOnTheWebInterfacesOrigin: the pages the limits' refusal (R-LIM-020) and the authentication stage's
// refusals (R-AUTH-021, R-AUTH-049) name are built on the web interface's origin the request resolved, server.base_url on a further
// endpoint, never the further endpoint's own base URL (Q-EP-111); outside a request on server.base_url. Unit, microseconds.
func TestR_EP_005_ARefusalLinksAPageOnTheWebInterfacesOrigin(t *testing.T) {
	further := httpserver.RequestInfo{BaseURL: "https://registry.example.com", UIBaseURL: "https://quader.example.com"}
	ctx := httpserver.WithResolved(context.Background(), further)
	limits := pageOn("https://server.example.com")
	for got, want := range map[string]string{
		limits(ctx, "user-settings/usage"):                                                "https://quader.example.com/ui/user-settings/usage",
		limits(context.Background(), "user-settings/usage"):                               "https://server.example.com/ui/user-settings/usage",
		pageOf(httptest.NewRequestWithContext(ctx, "GET", "/api/npm/web/npm/x", nil), ""): "https://quader.example.com/ui/",
	} {
		if got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

// TestR_EP_005_AnEndpointWithoutPageLinksNamesNoPage: on a further endpoint whose ui_base_url is empty (Q-EP-112) the limits' link
// and the authentication stage's page are "", so the refusal keeps its sentence without an address. Unit, microseconds.
func TestR_EP_005_AnEndpointWithoutPageLinksNamesNoPage(t *testing.T) {
	sealed := httpserver.RequestInfo{BaseURL: "https://registry.example.com", UIBaseURL: "https://registry.example.com", NoPageLinks: true}
	ctx := httpserver.WithResolved(context.Background(), sealed)
	if got := pageOn("https://server.example.com")(ctx, "user-settings/usage"); got != "" {
		t.Errorf("limits: %q", got)
	}
	if got := pageOf(httptest.NewRequestWithContext(ctx, "GET", "/api/npm/web/npm/x", nil), ""); got != "" {
		t.Errorf("authentication stage: %q", got)
	}
}

// endpointContext is the context of a request on the named endpoint of srv, as the endpoint's chain hands it to the stages.
func endpointContext(t *testing.T, srv config.Server, name string) context.Context {
	t.Helper()
	var ctx context.Context
	for _, r := range srv.ResolveEndpoints() {
		if r.Name != name {
			continue
		}
		ep, err := httpserver.NewEndpoint(r, nil)
		if err != nil {
			t.Fatal(err)
		}
		httpserver.Chain{
			Router: httpserver.NewEndpointRouter(ep), Endpoint: ep,
			Authenticate: caller.Stage(func(r *http.Request) (caller.Principal, error) {
				ctx = r.Context()
				return caller.AnonymousPrincipal(), nil
			}),
		}.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}
	if ctx == nil {
		t.Fatalf("no request reached the stages of endpoint %s", name)
	}
	return ctx
}

// TestR_AUTH_034_ALoginWhoseTokenTheEndpointRefusesIsNotOffered: npm's web login answers 404 with the reason, as a switched-off one
// does, so npm falls back to its legacy login, and Terraform's login is announced by no discovery document, where the endpoint names no
// page of the web interface or would refuse the token the login mints (endpoints.md Q-EP-113). Unit, microseconds.
func TestR_AUTH_034_ALoginWhoseTokenTheEndpointRefusesIsNotOffered(t *testing.T) {
	none := ""
	srv := config.Server{BaseURL: "https://quader.example.com", Endpoints: map[string]config.Endpoint{
		"customers": {Listen: ":8443", BaseURL: "https://packages.example.com", Surface: []string{"packages", "api"}},
		"sealed": {
			Listen: ":8444", BaseURL: "https://sealed.example.com", Surface: []string{"packages", "api"}, UIBaseURL: &none,
			Auth: config.EndpointAuth{TokenTypes: []string{"pat"}, BoundTokensOnly: ptrTo(false)},
		},
	}}
	for name, why := range map[string]string{"customers": "takes no personal access token", "sealed": "names no page of the web interface"} {
		ctx := endpointContext(t, srv, name)
		_, _, err := hostLogins{}.StartWeb(ctx, nil)
		if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || !strings.Contains(e.Detail, why) || !strings.Contains(e.Detail, "access token as password") {
			t.Errorf("%s: npm's web login: %v", name, err)
		}
		if _, ok := (hostLogins{}).CodeLogin(ctx, nil); ok {
			t.Errorf("%s: Terraform's login is offered", name)
		}
	}
}
