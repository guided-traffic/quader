package app

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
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
// and the authentication stage's page are "", so the refusal keeps its sentence without an address, and npm's web login answers 404
// as a switched-off one does, so npm falls back to its legacy login. Unit, microseconds.
func TestR_EP_005_AnEndpointWithoutPageLinksNamesNoPage(t *testing.T) {
	sealed := httpserver.RequestInfo{BaseURL: "https://registry.example.com", UIBaseURL: "https://registry.example.com", NoPageLinks: true}
	ctx := httpserver.WithResolved(context.Background(), sealed)
	if got := pageOn("https://server.example.com")(ctx, "user-settings/usage"); got != "" {
		t.Errorf("limits: %q", got)
	}
	if got := pageOf(httptest.NewRequestWithContext(ctx, "GET", "/api/npm/web/npm/x", nil), ""); got != "" {
		t.Errorf("authentication stage: %q", got)
	}
	_, _, err := hostLogins{}.StartWeb(ctx, nil)
	if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || !strings.Contains(e.Detail, "access token as password") {
		t.Errorf("npm's web login: %v", err)
	}
}
