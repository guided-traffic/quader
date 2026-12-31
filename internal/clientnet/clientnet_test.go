package clientnet

import (
	"net/netip"
	"testing"
)

// TestR_AUTH_038_TheNetworkOfAClientAddress: the one fold of every counter per client address (R-AUTH-038, R-CI-021, R-LIM-002,
// R-BAS-019, R-AGENT-022).
func TestR_AUTH_038_TheNetworkOfAClientAddress(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"203.0.113.7", "203.0.113.7"},
		{"::ffff:203.0.113.7", "203.0.113.7"},
		{"2001:db8:1:2::1", "2001:db8:1:2::/64"},
		{"2001:db8:1:2:ffff:ffff:ffff:ffff", "2001:db8:1:2::/64"},
		{"2001:db8:1:3::1", "2001:db8:1:3::/64"},
		{"fe80::1%eth0", "fe80::/64"},
		{"::1", "::/64"},
		{"0.0.0.0", "0.0.0.0"},
	} {
		t.Run("R-AUTH-038 "+c.in, func(t *testing.T) {
			a := netip.MustParseAddr(c.in)
			p := Of(a)
			if got := Text(p); got != c.want {
				t.Errorf("%s, want %s", got, c.want)
			}
			if !p.Contains(a.Unmap().WithZone("")) {
				t.Errorf("%s does not hold the address", p)
			}
		})
	}
	t.Run("R-AUTH-038 no address is no network", func(t *testing.T) {
		if p := Of(netip.Addr{}); p.IsValid() || Text(p) != "" {
			t.Errorf("%v %q", p, Text(p))
		}
	})
}
