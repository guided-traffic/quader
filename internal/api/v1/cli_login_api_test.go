package v1

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/clilogin"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// TestR_AUTH_034_TheApprovalPageWarnsOfAnotherNetworkNotOfAnotherFamily: addressDiffers of the approval page's record compares the
// browser's address with the starting one by the poll binding's network (Q-AUTH-692): another address of the same /24 and an IPv6
// browser beside IPv4 npm warn of nothing, another /24 does. No database; microseconds.
func TestR_AUTH_034_TheApprovalPageWarnsOfAnotherNetworkNotOfAnotherFamily(t *testing.T) {
	b := clilogin.NewBinding(config.CLIPollBinding{Mode: "network", IPv4Prefix: 24, IPv6Prefix: 56})
	rec := clilogin.Record{Kind: "npm", Status: clilogin.StatusPending, RequestedAddr: "198.51.100.10", CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Minute)}
	for _, c := range []struct {
		viewer string
		want   bool
	}{
		{"198.51.100.10", false},
		{"198.51.100.77", false},
		{"2001:db8::1", false},
		{"203.0.113.7", true},
	} {
		r := httptest.NewRequest("GET", "/api/v1/auth/cli-logins/pub", nil)
		r = r.WithContext(httpserver.WithResolved(r.Context(), httpserver.RequestInfo{Client: netip.MustParseAddr(c.viewer), BaseURL: "https://quader.example.com"}))
		got := cliLoginBody(r, b, "pub", rec)
		if got.AddressDiffers != c.want || got.ViewerAddress == nil || *got.ViewerAddress != c.viewer {
			t.Errorf("the browser at %s: addressDiffers %v (viewer %v), want %v", c.viewer, got.AddressDiffers, got.ViewerAddress, c.want)
		}
	}
}

// TestR_AUTH_036_AnEndpointWithoutPageLinksOffersNoBrowserLogin: on a further endpoint whose ui_base_url is empty (endpoints.md
// Q-EP-112) the device grant and the authorization code login answer 400 unauthorized_client before they start a login: the approval
// is a page of the web interface the endpoint does not name. No database; microseconds.
func TestR_AUTH_036_AnEndpointWithoutPageLinksOffersNoBrowserLogin(t *testing.T) {
	s := &Server{}
	s.o.Auth.CLILogin = new(clilogin.Service)
	sealed := httpserver.RequestInfo{BaseURL: "https://registry.example.com", UIBaseURL: "https://registry.example.com", NoPageLinks: true}
	for _, c := range []struct {
		name string
		r    *http.Request
		call func(http.ResponseWriter, *http.Request)
	}{
		{
			"device", httptest.NewRequest("POST", "/api/v1/auth/device/authorize", strings.NewReader("client_id=quader-cli")),
			s.AuthorizeDevice,
		},
		{
			"authorization code", httptest.NewRequest("GET", "/api/v1/auth/code/authorize?response_type=code&client_id=terraform-cli", nil),
			func(w http.ResponseWriter, r *http.Request) { s.AuthorizeCode(w, r, gen.AuthorizeCodeParams{}) },
		},
	} {
		c.r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		c.call(w, c.r.WithContext(httpserver.WithResolved(c.r.Context(), sealed)))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"unauthorized_client"`) ||
			!strings.Contains(w.Body.String(), "names no page of the web interface") {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body)
		}
	}
}
