package v1

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_OLL_019_WhetherABoundHostIsPrivate: the setup's question whether a bound host resolves to an address that is not public (R-OLL-019),
// answered from the resolver's addresses, a literal address without one, and false for a host that does not resolve; and only a format
// whose text names the field has its host resolved.
func TestR_OLL_019_WhetherABoundHostIsPrivate(t *testing.T) {
	answers := map[string][]string{
		"public.example.com":  {"203.0.113.9", "2001:db8::1"},
		"lan.example.com":     {"203.0.113.9", "192.168.1.20"},
		"cgnat.example.com":   {"100.64.3.1"},
		"loopback.example":    {"127.0.0.1"},
		"ula.example.com":     {"fd12:3456::1"},
		"linklocal.example":   {"169.254.10.1"},
		"public6.example.com": {"2a00:1450:4001::64"},
	}
	resolve := func(_ context.Context, host string) ([]netip.Addr, error) {
		a, ok := answers[host]
		if !ok {
			return nil, errors.New("no such host")
		}
		out := make([]netip.Addr, len(a))
		for i, s := range a {
			out[i] = netip.MustParseAddr(s)
		}
		return out, nil
	}
	for host, want := range map[string]bool{
		"public.example.com": false, "public6.example.com": false, "lan.example.com": true, "cgnat.example.com": true,
		"loopback.example:8443": true, "ula.example.com": true, "linklocal.example": true, "unknown.example": false, "": false,
		"10.0.0.5": true, "[::1]:443": true, "8.8.8.8": false,
	} {
		if got := boundHostPrivate(t.Context(), resolve, host); got != want {
			t.Errorf("boundHostPrivate(%q) = %v, want %v", host, got, want)
		}
	}
	named := []formats.SetupTemplate{{Template: "{{if .BoundHostPrivate}}x{{end}}"}}
	if !readsPrivacy(named, nil) || readsPrivacy([]formats.SetupTemplate{{Template: "{{.BoundHost}}"}}, []formats.GuideSection{{Markdown: "a"}}) ||
		!readsPrivacy(nil, []formats.GuideSection{{Markdown: "{{if .BoundHostPrivate}}y{{end}}"}}) {
		t.Error("readsPrivacy does not tell a format that names the field from one that does not")
	}
}
