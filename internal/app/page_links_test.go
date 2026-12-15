package app

import (
	"context"
	"net/http/httptest"
	"testing"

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
