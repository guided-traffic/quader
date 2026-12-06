package clilogin

import (
	"net/netip"

	"github.com/guided-traffic/quader/internal/config"
)

// Binding is the address binding of npm's poll (R-AUTH-034, Q-AUTH-8): the token of an approved login goes only to a poll from the
// network that started it. The device grant has no binding: its device code travels in a POST body, and its user code binds the
// browser.
type Binding struct {
	mode   string
	v4, v6 int
	ranges []netip.Prefix
}

// NewBinding builds the binding of auth.cli_login.poll_binding; the configuration's validation has refused what does not parse.
func NewBinding(c config.CLIPollBinding) Binding {
	return Binding{mode: c.Mode, v4: c.IPv4Prefix, v6: c.IPv6Prefix, ranges: c.Ranges()}
}

// Mode is network, exact or off.
func (b Binding) Mode() string { return b.mode }

// Matches reports whether a poll from addr may receive the token of a login started from started. IPv4-mapped IPv6 addresses are
// unmapped before comparing. A login without a starting address (none was known) matches only in mode off, and so does a poll
// without one.
func (b Binding) Matches(started, poll netip.Addr) bool {
	if b.mode == "off" {
		return true
	}
	started, poll = started.Unmap(), poll.Unmap()
	if !started.IsValid() || !poll.IsValid() {
		return false
	}
	if started == poll {
		return true
	}
	for _, r := range b.ranges {
		if r.Contains(started) && r.Contains(poll) {
			return true
		}
	}
	if b.mode != "network" || started.Is4() != poll.Is4() {
		return false
	}
	bits := b.v6
	if started.Is4() {
		bits = b.v4
	}
	p, err := started.Prefix(bits)
	return err == nil && p.Contains(poll)
}
