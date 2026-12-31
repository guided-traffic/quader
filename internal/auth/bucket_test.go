package auth

import (
	"net/netip"
	"testing"
	"time"
)

func TestR_AUTH_038_AddressBucket(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"2001:db8:1:2::1", "2001:db8:1:2::/64"},
		{"", ""},
		{"not-an-address", "not-an-address"},
	} {
		t.Run("R-AUTH-038 "+c.in, func(t *testing.T) {
			if got := AddressBucket(c.in); got != c.want {
				t.Fatalf("AddressBucket(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// TestR_AUTH_038_TheAddressThrottleCountsAnIPv6Network: the constructor every failed-credential throttle comes from (the stage, npm's
// legacy login, the recognition of a Bastion token) folds an IPv6 address to its /64, and a scope keeps a budget of its own.
func TestR_AUTH_038_TheAddressThrottleCountsAnIPv6Network(t *testing.T) {
	l := NewLocalLimiter(1, time.Minute, nil, nil)
	of := func(addr, scope string) bool {
		return NewAddressThrottle(l, netip.MustParseAddr(addr), nil, scope).Exceeded(t.Context())
	}
	NewAddressThrottle(l, netip.MustParseAddr("2001:db8:1:2::1"), nil, "bastion:").Count(t.Context())
	NewAddressThrottle(l, netip.MustParseAddr("::ffff:203.0.113.7"), nil, "").Count(t.Context())
	for _, c := range []struct {
		addr, scope string
		want        bool
	}{
		{"2001:db8:1:2::2", "bastion:", true},
		{"2001:db8:1:2::1", "", false},
		{"2001:db8:1:3::1", "bastion:", false},
		{"203.0.113.7", "", true},
		{"203.0.113.8", "", false},
	} {
		if got := of(c.addr, c.scope); got != c.want {
			t.Errorf("%s with scope %q: exceeded %v, want %v", c.addr, c.scope, got, c.want)
		}
	}
}
