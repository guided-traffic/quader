package outbound

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"syscall"

	"github.com/guided-traffic/quader/internal/config"
)

// ErrEgressDenied is matched by errors.Is for a connection refused by the
// egress address policy. The proxy engine maps it to 502 egress_denied.
var ErrEgressDenied = errors.New("egress denied by address policy")

// EgressDeniedError names the refused address and the rule that refused it.
type EgressDeniedError struct {
	Addr netip.Addr
	Rule string
}

func (e *EgressDeniedError) Error() string {
	return fmt.Sprintf("egress denied: address %s is in %s", e.Addr, e.Rule)
}

// Is reports ErrEgressDenied.
func (e *EgressDeniedError) Is(target error) bool { return target == ErrEgressDenied }

// Rules of the policy that are not a configured CIDR.
const (
	// ruleZoned refuses IPv6 addresses with a zone (fe80::1%eth0, ::1%1),
	// whatever allow_cidrs says. A zone scopes an address to one interface of
	// this host, which a remote repository never needs, and
	// netip.Prefix.Contains is false for every zoned address, so a zoned form
	// would otherwise pass every CIDR rule unchecked.
	ruleZoned = "zoned IPv6 addresses"
	// ruleLocalNAT64 refuses an address of the local-use NAT64 range (RFC 8215) that no listed prefix holds: where in it the gateway
	// keeps the IPv4 address is known only for a prefix the operator lists. It is no entry of deny_cidrs, which is matched before the
	// listed prefixes and would refuse them too.
	ruleLocalNAT64 = "64:ff9b:1::/48, the local-use NAT64 range, and in no prefix of proxy.outbound.address_policy.nat64_prefixes"
)

// localNAT64 is the range [ruleLocalNAT64] refuses.
var localNAT64 = netip.MustParsePrefix("64:ff9b:1::/48")

// addressPolicy is the egress policy of R-REPO-038: addresses in allow are
// permitted even inside a denied range; addresses in deny are refused;
// everything else is permitted. Before the CIDR rules run, a zoned IPv6
// address is refused, an IPv4-mapped IPv6 address is unmapped (so
// ::ffff:127.0.0.1 is checked as 127.0.0.1), and an address of a NAT64
// prefix is checked as the IPv4 address it embeds as well (so
// 64:ff9b::a9fe:a9fe is refused like 169.254.169.254), read where RFC 6052
// puts it for the prefix's length ([embeddedIPv4]). An address of the
// local-use NAT64 range in none of the prefixes is refused.
type addressPolicy struct {
	deny, allow, nat64 []netip.Prefix
	// private are the ranges a client built with [WithoutPrivateAddresses] refuses beside the rules above (privatePrefixes).
	private []netip.Prefix
}

// embeddedIPv4 is the IPv4 address the IPv6 address a of a NAT64 prefix of the length bits embeds (RFC 6052 section 2.2): the 32 bits
// after the prefix, the eighth byte (bits 64 to 71) skipped, which no IPv4 address reaches into. ok is false for a length the RFC does
// not define.
func embeddedIPv4(a netip.Addr, bits int) (v4 netip.Addr, ok bool) {
	b := a.As16()
	var at [4]int
	switch bits {
	case 32:
		at = [4]int{4, 5, 6, 7}
	case 40:
		at = [4]int{5, 6, 7, 9}
	case 48:
		at = [4]int{6, 7, 9, 10}
	case 56:
		at = [4]int{7, 9, 10, 11}
	case 64:
		at = [4]int{9, 10, 11, 12}
	case 96:
		at = [4]int{12, 13, 14, 15}
	default:
		return netip.Addr{}, false
	}
	return netip.AddrFrom4([4]byte{b[at[0]], b[at[1]], b[at[2]], b[at[3]]}), true
}

// throughNAT64 calls refuses with the IPv4 address a embeds under each NAT64 prefix that holds it, and returns the first refusal, which
// names the prefix; listed reports whether a prefix holds a.
func (p *addressPolicy) throughNAT64(a netip.Addr, refuses func(v4 netip.Addr) (rule string, refused bool)) (listed bool, err error) {
	for _, pre := range p.nat64 {
		if !pre.Contains(a) {
			continue
		}
		listed = true
		v4, ok := embeddedIPv4(a, pre.Bits())
		if !ok {
			continue // [parseNAT64Prefixes] admits no such length
		}
		if rule, refused := refuses(v4); refused {
			return true, &EgressDeniedError{Addr: a, Rule: rule + " through the NAT64 prefix " + pre.String()}
		}
	}
	return listed, nil
}

// parseNAT64Prefixes reads nat64_prefixes: IPv6 prefixes of a length RFC 6052 defines (config.NAT64Prefix).
func parseNAT64Prefixes(cidrs []string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		p, err := config.NAT64Prefix(c)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func parsePrefixes(cidrs []string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, fmt.Errorf("%q is not a CIDR: %w", c, err)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func (p *addressPolicy) check(a netip.Addr) error {
	if a.Zone() != "" {
		return &EgressDeniedError{Addr: a, Rule: ruleZoned}
	}
	a = a.Unmap()
	allowed, denied := p.match(a)
	if denied != nil {
		return denied
	}
	if allowed {
		return nil
	}
	if !a.Is6() {
		return nil
	}
	listed, err := p.throughNAT64(a, func(v4 netip.Addr) (string, bool) {
		if _, denied := p.match(v4); denied != nil {
			return denied.Rule, true
		}
		return "", false
	})
	if err != nil {
		return err
	}
	if !listed && localNAT64.Contains(a) {
		return &EgressDeniedError{Addr: a, Rule: ruleLocalNAT64}
	}
	return nil
}

// match applies the CIDR rules to one address: allowed is true when an allow
// rule contains it; denied is non-nil when a deny rule does and no allow rule.
func (p *addressPolicy) match(a netip.Addr) (allowed bool, denied *EgressDeniedError) {
	for _, pre := range p.allow {
		if pre.Contains(a) {
			return true, nil
		}
	}
	for _, pre := range p.deny {
		if pre.Contains(a) {
			return false, &EgressDeniedError{Addr: a, Rule: pre.String()}
		}
	}
	return false, nil
}

// privatePrefixes are the ranges a client built with [WithoutPrivateAddresses] does not reach (formats/generic.md R-GENERIC-033):
// RFC 1918, the shared address space and unique-local IPv6.
func privatePrefixes() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("fc00::/7"),
	}
}

// rulePrivate is the rule a refused private address names.
const rulePrivate = "%s, a private range this remote reaches only with remote.privateAddresses"

// checkPrivate refuses an address in the private ranges: the IPv4-mapped form as the IPv4 address it maps to, an address of a
// NAT64 prefix as the IPv4 address it embeds. allow_cidrs does not lift it: the flag is the repository's.
func (p *addressPolicy) checkPrivate(a netip.Addr) error {
	a = a.WithZone("").Unmap()
	if pre, ok := p.inPrivate(a); ok {
		return &EgressDeniedError{Addr: a, Rule: fmt.Sprintf(rulePrivate, pre)}
	}
	if !a.Is6() {
		return nil
	}
	_, err := p.throughNAT64(a, func(v4 netip.Addr) (string, bool) {
		pre, ok := p.inPrivate(v4)
		return fmt.Sprintf(rulePrivate, pre), ok
	})
	return err
}

func (p *addressPolicy) inPrivate(a netip.Addr) (netip.Prefix, bool) {
	for _, pre := range p.private {
		if pre.Contains(a) {
			return pre, true
		}
	}
	return netip.Prefix{}, false
}

// checker is the address check of one client: the policy, and with private the private ranges as well.
func (p *addressPolicy) checker(private bool) func(netip.Addr) error {
	if !private {
		return p.check
	}
	return func(a netip.Addr) error {
		if err := p.check(a); err != nil {
			return err
		}
		return p.checkPrivate(a)
	}
}

// control returns the net.Dialer Control hook: it runs after DNS resolution and
// before connect, with the literal IP that is about to be dialed (including a
// zone, which check refuses).
func control(check func(netip.Addr) error, onDeny func()) func(network, address string, c syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			host = address
		}
		a, err := netip.ParseAddr(host)
		if err != nil {
			return fmt.Errorf("egress check: %q is not an IP address", host)
		}
		if err := check(a); err != nil {
			if onDeny != nil {
				onDeny()
			}
			return err
		}
		return nil
	}
}
