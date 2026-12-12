package v1

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
)

// The question whether a bound host is private (formats/ollama.md R-OLL-019, H-3110): Ollama refuses to read a model's files from a
// host that resolves to an address that is not public, unless a proxy applies, so the setup and the guide of such a host say how the
// Ollama server gets one. The server answers it by resolving the host as its own resolver does; a client may resolve it otherwise (a
// split horizon), which the page cannot know.

// privacyField is the name a template or a guide section reads the answer by; only a format whose text names it has the host resolved.
const privacyField = ".BoundHostPrivate"

// resolveTimeout bounds the lookup of a setup page: a resolver that does not answer leaves the answer false.
const resolveTimeout = 2 * time.Second

// sharedAddressSpace is RFC 6598's 100.64.0.0/10, a carrier's NAT range, which no host outside it reaches.
var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

// readsPrivacy reports whether a template or a guide section of the format names [privacyField].
func readsPrivacy(templates []formats.SetupTemplate, guide []formats.GuideSection) bool {
	for _, t := range templates {
		if strings.Contains(t.Template, privacyField) {
			return true
		}
	}
	for _, g := range guide {
		if strings.Contains(g.Markdown, privacyField) {
			return true
		}
	}
	return false
}

// hostResolver resolves a host name to its addresses; net.DefaultResolver in production.
type hostResolver func(ctx context.Context, host string) ([]netip.Addr, error)

func defaultResolve(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// resolveBoundHost is the resolver of the setup and the guide; a test replaces it.
var resolveBoundHost hostResolver = defaultResolve

// boundHostPrivate resolves a bound host ("ollama.example.com", "ollama.example.com:8443") and reports whether one of its addresses is
// not public. A host that does not resolve answers false: nothing is known of it.
func boundHostPrivate(ctx context.Context, resolve hostResolver, bound string) bool {
	if bound == "" {
		return false
	}
	host := bound
	if h, _, err := net.SplitHostPort(bound); err == nil {
		host = h
	}
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return !publicAddress(a)
	}
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	addrs, err := resolve(ctx, host)
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if !publicAddress(a) {
			return true
		}
	}
	return false
}

// publicAddress is an address another network routes to: none of loopback, unspecified, private, link-local, multicast or shared
// address space.
func publicAddress(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !sharedAddressSpace.Contains(a)
}
