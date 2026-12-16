package docssearch

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// The public endpoint's limits (R-AGENT-022, Q-AGENT-19): their defaults, and the bound of a request's body, which is not a setting.
const (
	// DefaultRate is the requests a second one client address earns.
	DefaultRate = 0.5
	// DefaultBurst is the requests one client address may make at once before its rate holds it.
	DefaultBurst = 20
	// DefaultMaxBuckets bounds the client addresses held in memory; beyond it new addresses share one bucket.
	DefaultMaxBuckets = 100_000
	// DefaultMaxConcurrent bounds the requests one pod serves at once.
	DefaultMaxConcurrent = 16
	// MaxRequestBytes bounds a request's body.
	MaxRequestBytes = 16 << 10
)

// Limits are the public endpoint's bounds.
type Limits struct {
	// Rate is the requests a second one client address earns, Burst how many it may make at once.
	Rate  float64
	Burst int
	// MaxBuckets bounds the client addresses held in memory.
	MaxBuckets int
	// MaxConcurrent bounds the requests served at once.
	MaxConcurrent int
	// TrustedProxies are the edge's addresses: a request from one of them is keyed by X-Forwarded-For (ClientAddress).
	TrustedProxies []netip.Prefix
}

// DefaultLimits are the defaults of R-AGENT-022, with no trusted proxy.
func DefaultLimits() Limits {
	return Limits{Rate: DefaultRate, Burst: DefaultBurst, MaxBuckets: DefaultMaxBuckets, MaxConcurrent: DefaultMaxConcurrent}
}

func (l Limits) check() error {
	switch {
	case !(l.Rate > 0) || math.IsInf(l.Rate, 0):
		return fmt.Errorf("docssearch: the rate %v is not a positive number", l.Rate)
	case l.Burst < 1:
		return fmt.Errorf("docssearch: the burst %d is below 1", l.Burst)
	case l.MaxBuckets < 1:
		return fmt.Errorf("docssearch: the bound of buckets %d is below 1", l.MaxBuckets)
	case l.MaxConcurrent < 1:
		return fmt.Errorf("docssearch: the bound of requests at once %d is below 1", l.MaxConcurrent)
	}
	return nil
}

// ParseTrustedProxies reads a comma-separated list of addresses and CIDRs; a prefix of length 0 is refused, as R-ARCH-006 refuses
// it, since it would trust every client's header.
func ParseTrustedProxies(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var p netip.Prefix
		if strings.Contains(item, "/") {
			var err error
			if p, err = netip.ParsePrefix(item); err != nil {
				return nil, fmt.Errorf("docssearch: the trusted proxy %q is no address or CIDR", item)
			}
		} else {
			a, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("docssearch: the trusted proxy %q is no address or CIDR", item)
			}
			p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		}
		if p.Bits() == 0 {
			return nil, errors.New("docssearch: a trusted proxy of prefix length 0 would trust every client's header")
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// ClientAddress is the address a request is limited by (R-AGENT-022, the rule of R-ARCH-006): the TCP peer, or, when the peer lies
// in trusted, the right-most address of X-Forwarded-For that is not itself trusted. An entry that is no address stops the walk and
// the peer stays the client; a chain of trusted proxies only resolves to its left-most. No other header is read. The zero Addr is a
// peer that is no IP address.
func ClientAddress(r *http.Request, trusted []netip.Prefix) netip.Addr {
	peer := peerOf(r.RemoteAddr)
	if !peer.IsValid() || !contains(trusted, peer) {
		return peer
	}
	var chain []string
	for _, line := range r.Header.Values("X-Forwarded-For") {
		for part := range strings.SplitSeq(line, ",") {
			if p := strings.TrimSpace(part); p != "" {
				chain = append(chain, p)
			}
		}
	}
	for i := len(chain) - 1; i >= 0; i-- {
		a, ok := parseNode(chain[i])
		if !ok {
			return peer
		}
		if !contains(trusted, a) || i == 0 {
			return a
		}
	}
	return peer
}

func peerOf(remote string) netip.Addr {
	if ap, err := netip.ParseAddrPort(remote); err == nil {
		return ap.Addr().Unmap().WithZone("")
	}
	if a, err := netip.ParseAddr(remote); err == nil {
		return a.Unmap().WithZone("")
	}
	return netip.Addr{}
}

// parseNode reads an entry of X-Forwarded-For: an address, with a port or in brackets.
func parseNode(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(strings.Trim(strings.TrimSpace(s), `"`))
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Unmap().WithZone(""), true
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap().WithZone(""), true
	}
	if rest, ok := strings.CutPrefix(s, "["); ok {
		if i := strings.IndexByte(rest, ']'); i > 0 {
			if a, err := netip.ParseAddr(rest[:i]); err == nil {
				return a.Unmap().WithZone(""), true
			}
		}
	}
	return netip.Addr{}, false
}

func contains(list []netip.Prefix, a netip.Addr) bool {
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// clientKey is a client's bucket: an IPv4 address, or the /64 of an IPv6 address, which one client usually holds whole.
func clientKey(a netip.Addr) netip.Prefix {
	if !a.IsValid() {
		return netip.Prefix{}
	}
	bits := 32
	if a.Is6() {
		bits = 64
	}
	p, _ := a.Prefix(bits)
	return p
}

// bucket is a token bucket: tokens at the time at.
type bucket struct {
	tokens float64
	at     time.Time
}

// sweepEvery is how often Run drops the buckets that have refilled (R-AGENT-022), whether or not anyone calls.
const sweepEvery = time.Minute

// Limiter holds a token bucket per client address in memory (R-AGENT-022): at most max buckets; a bucket that has refilled is dropped
// every minute by Run and, at most once a second, when the bound is reached; while the bound holds, a new address takes the one shared
// bucket. It is safe for concurrent use.
type Limiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	max     int
	now     func() time.Time
	buckets map[netip.Prefix]*bucket
	shared  bucket
	swept   time.Time
}

// NewLimiter is a limiter of rate tokens a second, burst at once, and max buckets; now is the clock, time.Now when nil.
func NewLimiter(rate float64, burst, max int, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	t := now()
	return &Limiter{
		rate: rate, burst: float64(burst), max: max, now: now, buckets: map[netip.Prefix]*bucket{},
		shared: bucket{tokens: float64(burst), at: t}, swept: t,
	}
}

// Allow takes a token of the client's bucket. Without one it answers false and how long the client waits for the next.
func (l *Limiter) Allow(client netip.Addr) (bool, time.Duration) {
	key := clientKey(client)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[key]
	if b == nil {
		if len(l.buckets) >= l.max && now.Sub(l.swept) >= time.Second || now.Sub(l.swept) >= sweepEvery {
			l.sweep(now)
		}
		if len(l.buckets) < l.max {
			b = &bucket{tokens: l.burst, at: now}
			l.buckets[key] = b
		} else {
			b = &l.shared
		}
	}
	b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.at).Seconds()*l.rate)
	b.at = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
}

// Run drops the buckets that have refilled every minute until ctx ends, so a quiet pod forgets an address too
// (Q-AGENT-63): a bucket is dropped at the first sweep after it is full again, at most burst/rate plus a minute after its last request.
func (l *Limiter) Run(ctx context.Context) {
	t := time.NewTicker(sweepEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			l.mu.Lock()
			l.sweep(l.now())
			l.mu.Unlock()
		}
	}
}

// sweep drops every bucket that has refilled: its client has waited long enough that a new bucket is the same.
func (l *Limiter) sweep(now time.Time) {
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.at).Seconds()*l.rate >= l.burst {
			delete(l.buckets, k)
		}
	}
	l.swept = now
}

// Len is the number of buckets held, the shared one left out.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}
