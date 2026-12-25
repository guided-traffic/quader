package outbound

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
)

// TestR_REPO_037_TheRouteTellsTheProxyFromATarget: the dial reads from the record of its round trip which address is the proxy's, by
// the address net/http dials, and a late dial of an https proxy the request no longer takes fails instead of going out without TLS.
// Unit tier, no data, microseconds.
func TestR_REPO_037_TheRouteTellsTheProxyFromATarget(t *testing.T) {
	for _, c := range []struct{ proxy, addr, given string }{
		{"http://Proxy.example", "Proxy.example:80", "http://Proxy.example"},
		{"https://u:p@proxy.example", "proxy.example:443", "http://u:p@proxy.example:443#tls"},
		{"https://[2001:db8::1]:3129", "[2001:db8::1]:3129", "http://[2001:db8::1]:3129#tls"},
		{"https://bücher.example:3129", "xn--bcher-kva.example:3129", "http://xn--bcher-kva.example:3129#tls"},
		{"socks5://proxy.example", "proxy.example:1080", "socks5://proxy.example"},
	} {
		u, err := url.Parse(c.proxy)
		if err != nil {
			t.Fatal(err)
		}
		r := &route{}
		if got := r.take(u); got.String() != c.given {
			t.Errorf("%s: the transport is given %s, want %s", c.proxy, got, c.given)
		}
		if leg, err := r.leg(c.addr); err != nil || leg == nil || leg.tls != (u.Scheme == "https") {
			t.Errorf("%s: the dial of %s is %+v (%v), want the proxy's", c.proxy, c.addr, leg, err)
		}
		if leg, err := r.leg("target.example:443"); err != nil || leg != nil {
			t.Errorf("%s: a target's dial is %+v (%v)", c.proxy, leg, err)
		}
		r.take(nil) // the next attempt goes direct
		leg, err := r.leg(c.addr)
		if late := err != nil; leg != nil || late != (u.Scheme == "https") {
			t.Errorf("%s: a late dial of the proxy is %+v (%v)", c.proxy, leg, err)
		}
	}

	t.Run("a request through a proxy without a record is refused", func(t *testing.T) {
		sel := func(*http.Request) (*url.URL, error) {
			return &url.URL{Scheme: "http", Host: "proxy.example:3128"}, nil
		}
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://93.184.216.34/", nil)
		if p, err := New(defaultCfg()).checkedProxy(sel, false, nil, nil)(req); p != nil || !errors.Is(err, errNoRoute) {
			t.Errorf("got %v, %v", p, err)
		}
	})
}
