package create

import (
	"context"
	crand "crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/panics"
)

func actor() audit.Actor { return audit.Actor{Kind: "system", Name: "backup"} }

func marshal(v any) (json.RawMessage, error) { return json.Marshal(v) }

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// newRunID returns a UUIDv7 (RFC 9562): 48 bits of Unix milliseconds, then random bits.
func newRunID(at time.Time) (string, error) {
	var b [16]byte
	if _, err := crand.Read(b[:]); err != nil {
		return "", err
	}
	ms := uint64(at.UnixMilli()) //nolint:gosec // after 1970
	for i := range 6 {
		b[i] = byte(ms >> (8 * (5 - i))) //nolint:gosec // a byte of the timestamp
	}
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// classify gives an error from a dependency the exit code of R-BAK-013 (backup.Classify).
func classify(err error) error { return backup.Classify(err) }

// group runs functions and cancels the rest when one fails; Wait returns the first error. A function that panics fails with the
// contained panic (R-ARCH-028).
type group struct {
	log    *slog.Logger
	cancel context.CancelCauseFunc
	wg     sync.WaitGroup
	once   sync.Once
	err    error
	ctx    context.Context
}

func newGroup(ctx context.Context, log *slog.Logger) (*group, context.Context) {
	ctx, cancel := context.WithCancelCause(ctx)
	return &group{log: log, cancel: cancel, ctx: ctx}, ctx
}

func (g *group) Go(f func(context.Context) error) {
	g.wg.Add(1)
	panics.Go(g.log, "a worker of a backup", func() {
		if err := f(g.ctx); err != nil {
			g.fail(err)
		}
	}, func(err error) {
		if err != nil {
			g.fail(err)
		}
		g.wg.Done()
	})
}

// fail ends the group with err unless it has failed before.
func (g *group) fail(err error) { g.once.Do(func() { g.err = err; g.cancel(err) }) }

func (g *group) Wait() error {
	g.wg.Wait()
	g.once.Do(func() {}) // a fail from outside the group's functions is seen whole or comes too late
	g.cancel(nil)
	return g.err
}

// limiter caps the bytes per second of a run (backup.copy.bytes_per_second). The zero rate is unlimited.
type limiter struct {
	mu   sync.Mutex
	rate float64
	next time.Time
	// tick reports progress while a wait sleeps, in slices of at most slice: a throttled run is making progress as long as
	// the throttle lets it (R-BAK-013), and its lease must not lapse in the sleep.
	tick  func()
	slice time.Duration
}

func newLimiter(bytesPerSecond int64) *limiter {
	return &limiter{rate: float64(bytesPerSecond), slice: time.Second}
}

// wait reserves n bytes and sleeps until the reservation is due, with a burst of one second.
func (l *limiter) wait(ctx context.Context, n int64) error {
	if l == nil || l.rate <= 0 || n <= 0 {
		return nil
	}
	l.mu.Lock()
	now := time.Now()
	start := l.next
	if start.Before(now) {
		start = now
	}
	l.next = start.Add(time.Duration(float64(n) / l.rate * float64(time.Second)))
	delay := start.Sub(now) - time.Second
	l.mu.Unlock()
	if delay <= 0 {
		return nil
	}
	for delay > 0 {
		step := delay
		if l.tick != nil && l.slice > 0 {
			step = min(delay, l.slice)
		}
		t := time.NewTimer(step)
		select {
		case <-ctx.Done():
			t.Stop()
			return context.Cause(ctx)
		case <-t.C:
		}
		if l.tick != nil {
			l.tick()
		}
		delay -= step
	}
	return nil
}
