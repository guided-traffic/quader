package outbound

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"syscall"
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
// prefix is checked as the IPv4 address in its last 32 bits as well (so
// 64:ff9b::a9fe:a9fe is refused like 169.254.169.254). The NAT64 prefixes
// are /96: the gateway reaches the IPv4 address in the last 32 bits. An
// address of the local-use NAT64 range in none of them is refused.
type addressPolicy struct {
	deny, allow, nat64 []netip.Prefix
	// private are the ranges a client built with [WithoutPrivateAddresses] refuses beside the rules above (privatePrefixes).
	private []netip.Prefix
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
	listed := false
	for _, pre := range p.nat64 {
		if pre.Contains(a) {
			listed = true
			b := a.As16()
			v4 := netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
			if _, denied := p.match(v4); denied != nil {
				return &EgressDeniedError{Addr: a, Rule: denied.Rule + " through the NAT64 prefix " + pre.String()}
			}
		}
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
// NAT64 prefix as the IPv4 address in its last 32 bits. allow_cidrs does not lift it: the flag is the repository's.
func (p *addressPolicy) checkPrivate(a netip.Addr) error {
	a = a.WithZone("").Unmap()
	if pre, ok := p.inPrivate(a); ok {
		return &EgressDeniedError{Addr: a, Rule: fmt.Sprintf(rulePrivate, pre)}
	}
	if !a.Is6() {
		return nil
	}
	for _, nat := range p.nat64 {
		if nat.Contains(a) {
			b := a.As16()
			if pre, ok := p.inPrivate(netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})); ok {
				return &EgressDeniedError{Addr: a, Rule: fmt.Sprintf(rulePrivate, pre) + " through the NAT64 prefix " + nat.String()}
			}
		}
	}
	return nil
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
