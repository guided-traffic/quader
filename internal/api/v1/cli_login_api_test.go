package v1

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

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
