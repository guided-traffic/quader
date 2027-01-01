// Package guard is the Bastion's abuse protection (R-BAS-035 to R-BAS-037, Q-BAS-16): the block list, the
// per-address request and miss limits, the failed-authentication timeout and the blocking of addresses that
// keep being refused. It is the Bastion's own stage; the coarse one is the ingress's (R-BAS-038).
//
// [New] implements [Guard] over internal/bastion/shared (local, or Valkey when configured); the engine asks it
// at the steps of R-BAS-018 and reports what it observes. The guard counts and decides; it never answers a
// request itself: the engine renders the refusal ([Verdict]) as the problem details of R-BAS-029 with
// Retry-After and the RateLimit fields, and counts it in quader_bastion_refused_total under Verdict.Reason.
// The guard counts the blocks it sets (quader_bastion_blocks_total, quader_bastion_blocked_addresses).
package guard

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/clientnet"
)

// Credentialed says whether a request carries a credential: it selects the stricter anonymous limits
// (R-BAS-035).
type Credentialed bool

// Verdict is the guard's answer for a request.
type Verdict struct {
	// Allowed is true when the request may proceed.
	Allowed bool
	// Status and Code are the refusal: 429 with rate_limited, auth_timeout or address_blocked, using the codes
	// of internal/bastion/iface.
	Status int
	Code   string
	// RetryAfter is the Retry-After of the refusal.
	RetryAfter time.Duration
	// Reason is the label of quader_bastion_refused_total (metrics.Refused*); the engine counts the refusal.
	Reason string
	// Quiet says the request is not logged one by one: a blocked address answers many requests, and the guard
	// logs one line per block instead (R-BAS-037). The engine keeps it out of the request log.
	Quiet bool
}

// Allow is the verdict that admits.
func Allow() Verdict { return Verdict{Allowed: true} }

// Guard decides on the client address of a request (R-BAS-019). Every method takes the address as
// [AddressKey] returns it, so an IPv6 host and its /64 count as one.
type Guard interface {
	// Blocked is step 2 of R-BAS-018: a blocked address answers 429 address_blocked before any further work.
	Blocked(ctx context.Context, addr string) Verdict
	// Request is step 4: the per-address request limit of the class (R-BAS-035). A refusal counts toward the
	// block threshold. Addresses in the configuration's exempt networks are never limited.
	Request(ctx context.Context, addr string, c Credentialed) Verdict
	// Challenge is step 4 for a request without a credential that the engine answers with its own challenge (R-BAS-035): its own
	// bucket per address with the authenticated figures, since a client that is challenged sends the request again with its
	// credential. A refusal counts toward the block threshold.
	Challenge(ctx context.Context, addr string) Verdict
	// Page is step 4 for a page of the web interface: the per-address request limit of the class gui (Q-LIM-307), which
	// is never a miss and takes nothing from the anonymous class's budget. A refusal counts toward the block threshold.
	Page(ctx context.Context, addr string) Verdict
	// Miss is asked before a request to the main installation (a forward, a check, a conditional request, a
	// probe): the per-address miss limit of the class (R-BAS-035). Hits of the same address keep being served.
	Miss(ctx context.Context, addr string, c Credentialed) Verdict
	// AuthTimeout reports whether the address is in the failed-authentication timeout (R-BAS-036); the engine
	// consults it only for a credential it holds no usable answer for, before it sends anything to the main
	// installation. A refusal counts toward the block threshold.
	AuthTimeout(ctx context.Context, addr string) Verdict
	// FailedAuth records a failed authentication: a credential the main installation rejected, never one the Bastion
	// refuses by its form (R-BAS-036). More than flood.failedAuth.maxFailures within the window start the timeout.
	FailedAuth(ctx context.Context, addr string)
}

// AddressKey is the key under which the limits, the timeout and the blocks count an address: the client's network
// (clientnet.Of), an IPv4 address as itself and an IPv6 address as its /64 (R-BAS-019, Q-BAS-37).
func AddressKey(a netip.Addr) string {
	if n := clientnet.Of(a); n.IsValid() {
		return clientnet.Text(n)
	}
	return a.String()
}

// ParseAddressKey parses a client address in text form and returns its key; an unparsable address is an
// error, which the caller treats as an anonymous address of its own ("invalid").
func ParseAddressKey(s string) (string, error) {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return "", fmt.Errorf("guard: %q is not an address: %w", s, err)
	}
	return AddressKey(a), nil
}

// Codes the guard's refusals carry, from the interface package so the engine renders one set.
const (
	CodeRateLimited    = iface.CodeRateLimited
	CodeAuthTimeout    = iface.CodeAuthTimeout
	CodeAddressBlocked = iface.CodeAddressBlocked
)
