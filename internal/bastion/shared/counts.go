package shared

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/panics"
)

// countEvery is how often a replica reads the two counts of the shared state.
const countEvery = 5 * time.Second

// maxMissed bounds the blocks a replica remembers to note later.
const maxMissed = 10_000

// countStore is what the counts ask of the store.
type countStore interface {
	CountAdd(ctx context.Context, set kv.CountSet, member string, at time.Time) error
	Count(ctx context.Context, set kv.CountSet, since time.Time) (int64, error)
}

// valkeyCounts are the [Counts] in Valkey. A count is never low without saying so: a block whose entry could not be written is
// remembered and entered before the next count, and as long as one is owed, or a count fails, this replica reports none.
type valkeyCounts struct {
	store countStore
	now   func() time.Time

	mu               sync.Mutex
	blocked, limited *int64
	// owed are the addresses under a block that are not in the set, with the end of it; lost says that there were more than maxMissed.
	owed map[string]time.Time
	lost time.Time
}

func newValkeyCounts(store countStore, now func() time.Time) *valkeyCounts {
	return &valkeyCounts{store: store, now: now, owed: map[string]time.Time{}}
}

// missed remembers a block whose entry could not be written, and says at once that the count is not known.
func (c *valkeyCounts) missed(addr string, until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.blocked = nil
	if _, ok := c.owed[addr]; !ok && len(c.owed) >= maxMissed {
		if until.After(c.lost) {
			c.lost = until
		}
		return
	}
	if until.After(c.owed[addr]) {
		c.owed[addr] = until
	}
}

// Blocked implements [Counts].
func (c *valkeyCounts) Blocked(ctx context.Context, addr string, until time.Time) {
	if c.store.CountAdd(ctx, kv.CountBlocked, addr, until) != nil {
		c.missed(addr, until)
	}
}

// Limited implements [Counts]. A note that fails is not owed: the caller is noted again a minute later while it is still refused.
func (c *valkeyCounts) Limited(ctx context.Context, subject string) {
	_ = c.store.CountAdd(ctx, kv.CountLimited, subject, c.now())
}

// Now implements [Counts].
func (c *valkeyCounts) Now() (blocked, limited *int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.blocked, c.limited
}

// Refresh implements [Counts]; a count that fails is not known, never the number before.
func (c *valkeyCounts) Refresh(ctx context.Context) {
	now := c.now()
	c.settle(ctx, now)
	blocked := c.count(ctx, kv.CountBlocked, now)
	limited := c.count(ctx, kv.CountLimited, now.Add(-kv.LimitedWindow))
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.owed) > 0 || c.lost.After(now) {
		blocked = nil
	}
	c.blocked, c.limited = blocked, limited
}

func (c *valkeyCounts) count(ctx context.Context, set kv.CountSet, since time.Time) *int64 {
	n, err := c.store.Count(ctx, set, since)
	if err != nil {
		return nil
	}
	return &n
}

// settle enters the owed blocks that have not ended, until one fails.
func (c *valkeyCounts) settle(ctx context.Context, now time.Time) {
	c.mu.Lock()
	owed := make(map[string]time.Time, len(c.owed))
	for addr, until := range c.owed {
		if !until.After(now) {
			delete(c.owed, addr)
			continue
		}
		owed[addr] = until
	}
	c.mu.Unlock()
	for addr, until := range owed {
		if c.store.CountAdd(ctx, kv.CountBlocked, addr, until) != nil {
			return
		}
		c.mu.Lock()
		if c.owed[addr].Equal(until) {
			delete(c.owed, addr)
		}
		c.mu.Unlock()
	}
}

// watch reads the counts now and every countEvery until the returned function is called. A reading that panics is no count.
func (c *valkeyCounts) watch(log *slog.Logger) (stop func()) {
	const what = "the counts of the shared state"
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	panics.Go(log, what, func() {
		t := time.NewTicker(countEvery)
		defer t.Stop()
		for {
			if panics.Contain(log, what, func() { c.Refresh(ctx) }) != nil {
				c.forget()
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}, func(error) { close(done) })
	return func() { cancel(); <-done }
}

// forget drops the last reading.
func (c *valkeyCounts) forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.blocked, c.limited = nil, nil
}
