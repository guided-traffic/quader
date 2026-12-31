// Package clientnet names the network a client address counts as where something is counted per client: a limit, a block, an audit
// aggregation. One host commonly holds a whole IPv6 /64, so an IPv6 address counts as its /64.
package clientnet

import "net/netip"

// Of is the network of a client address: an IPv4 address alone (/32), also when it is written as an IPv4-mapped IPv6 address, an IPv6
// address as its /64 without a zone. An invalid address is the zero prefix; what it counts as is the caller's to say.
func Of(a netip.Addr) netip.Prefix {
	a = a.Unmap().WithZone("")
	bits := 64
	if a.Is4() {
		bits = 32
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return netip.Prefix{}
	}
	return p
}

// Text is the network as the counters, the subjects and the audit events write it: an IPv4 address without its length
// (203.0.113.7), an IPv6 network in canonical form (2001:db8:1:2::/64), the zero prefix as "".
func Text(p netip.Prefix) string {
	switch {
	case !p.IsValid():
		return ""
	case p.Addr().Is4() && p.IsSingleIP():
		return p.Addr().String()
	}
	return p.String()
}
