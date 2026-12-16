package agent

import (
	"context"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// LimiterAnonymousTurns is the limiter of the anonymous callers' turns per client address (R-AGENT-002, Q-AGENT-55).
const LimiterAnonymousTurns = "agent.anonymous_turns"

// Bucket takes a turn of an anonymous caller's client address: a token bucket of perHour turns refilled over an hour. ok false is a
// refusal with the time after which the address may ask again; giveBack returns an admitted turn the admission refused after it.
type Bucket interface {
	Take(ctx context.Context, address string, perHour int) (ok bool, retry time.Duration, giveBack func())
}

// LimiterBucket is the Bucket on the replica's cluster limiters (R-ARCH-034): counted in Valkey on every replica together, a share per
// replica while Valkey cannot be used. The setting's figure can change while the replica runs: the limiter is replaced under its name
// when the figure a turn reads differs from the one it was built with.
type LimiterBucket struct {
	set *kv.LimiterSet

	mu      sync.Mutex
	l       *kv.Limiter
	perHour int
}

// NewLimiterBucket creates the bucket on the replica's limiter set.
func NewLimiterBucket(set *kv.LimiterSet) *LimiterBucket { return &LimiterBucket{set: set} }

func (b *LimiterBucket) limiter(perHour int) *kv.Limiter {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.l == nil || b.perHour != perHour {
		b.l = b.set.SetLimiter(LimiterAnonymousTurns, kv.ScopeCluster, float64(perHour)/3600, perHour)
		b.perHour = perHour
	}
	return b.l
}

// Take implements Bucket.
func (b *LimiterBucket) Take(ctx context.Context, address string, perHour int) (bool, time.Duration, func()) {
	l := b.limiter(max(MinAnonymousTurnsPerHour, min(perHour, MaxAnonymousTurnsPerHour)))
	v := l.Take(ctx, address)
	return v.Allowed, v.RetryAfter, func() { l.GiveBack(context.WithoutCancel(ctx), v) }
}
