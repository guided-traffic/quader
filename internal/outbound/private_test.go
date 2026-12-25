package outbound

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

// A remote of a format without package names reaches the private ranges only with remote.privateAddresses (formats/generic.md
// R-GENERIC-033): a client built WithoutPrivateAddresses refuses them where the policy checks, and allow_cidrs does not lift it.
func TestR_GENERIC_033_AClientWithoutPrivateAddressesRefusesThePrivateRanges(t *testing.T) {
	private := []string{"10.1.2.3", "172.16.0.1", "192.168.1.1", "100.64.0.1", "::ffff:192.168.1.1", "64:ff9b::a64:1", "fd12::1", "fc00::1"}
	cfg := defaultCfg()
	cfg.AddressPolicy.AllowCIDRs = []string{"10.0.0.0/8"}
	for name, f := range map[string]*Factory{"default policy": New(defaultCfg()), "allow_cidrs holding 10.0.0.0/8": New(cfg)} {
		flagOff, flagOn := f.policy.checker(true), f.policy.checker(false)
		t.Run("R-GENERIC-033 with the flag off, under the "+name, func(t *testing.T) {
			for _, a := range private {
				var ed *EgressDeniedError
				if err := flagOff(netip.MustParseAddr(a)); !errors.As(err, &ed) || !strings.Contains(ed.Rule, "privateAddresses") {
					t.Errorf("%s: %v", a, err)
				}
			}
			if err := flagOff(netip.MustParseAddr("93.184.216.34")); err != nil {
				t.Errorf("a public address: %v", err)
			}
		})
		t.Run("R-GENERIC-033 with the flag on, under the "+name, func(t *testing.T) {
			for _, a := range private {
				if err := flagOn(netip.MustParseAddr(a)); err != nil {
					t.Errorf("%s: %v", a, err)
				}
			}
		})
		t.Run("R-GENERIC-033 the denied ranges stay refused either way, under the "+name, func(t *testing.T) {
			for _, check := range []func(netip.Addr) error{flagOff, flagOn} {
				if err := check(netip.MustParseAddr("127.0.0.1")); !errors.Is(err, ErrEgressDenied) {
					t.Errorf("127.0.0.1: %v", err)
				}
			}
		})
	}

	t.Run("R-GENERIC-033 the client refuses before connecting, directly and behind an outbound proxy", func(t *testing.T) {
		var seen atomic.Int32
		proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { seen.Add(1) }))
		defer proxy.Close()
		pu, _ := url.Parse(proxy.URL)
		f := New(allowLoopback())
		for name, c := range map[string]*http.Client{
			"direct":        f.Client(PurposeRemote, WithoutPrivateAddresses()),
			"through proxy": f.Client(PurposeRemote, WithoutPrivateAddresses(), WithProxyURL(pu)),
		} {
			if err := getErr(t, c, "http://10.1.2.3:1/x.bin"); !errors.Is(err, ErrEgressDenied) {
				t.Errorf("%s: %v", name, err)
			}
		}
		if seen.Load() != 0 {
			t.Errorf("the proxy saw %d requests", seen.Load())
		}
	})
}

// TestR_REPO_037_OnlyTheProxysOwnDialIsExemptFromThePrivateRefusal: a client that refuses private addresses reaches the outbound proxy
// a request takes on a private address, wherever the proxy comes from, and refuses the proxy's own address as a target. The loopback
// address of the listener stands for a private one. Unit tier, bytes, milliseconds.
func TestR_REPO_037_OnlyTheProxysOwnDialIsExemptFromThePrivateRefusal(t *testing.T) {
	corp := newProxyStub(t, "corp")
	f := New(allowLoopback())
	f.policy.private = append(f.policy.private, netip.MustParsePrefix("127.0.0.0/8"))
	c := f.Client(PurposeRemote, WithoutPrivateAddresses(), WithProxy(corp.proxy(t, "127.0.0.*")))

	const target = "http://93.184.216.34/x.bin"
	if got, err := body(t, c, target); err != nil || got != "corp" {
		t.Fatalf("a request through the proxy answered %q (%v)", got, err)
	}
	c.CloseIdleConnections()
	if err := getErr(t, c, corp.srv.URL+"/status"); !errors.Is(err, ErrEgressDenied) {
		t.Errorf("the proxy's own address as a target, reached directly by a bypass pattern: %v", err)
	}
	if n := corp.plain.Load(); n != 1 {
		t.Errorf("the proxy's port saw %d requests, want the proxied one only", n)
	}

	// WithProxyURL stands for proxy_from_environment, whose proxy net/http reads once per process.
	pu, _ := url.Parse(corp.srv.URL)
	if got, err := body(t, f.Client(PurposeRemote, WithoutPrivateAddresses(), WithProxyURL(pu)), target); err != nil || got != "corp" {
		t.Errorf("a proxy that no named definition holds answered %q (%v)", got, err)
	}
}
