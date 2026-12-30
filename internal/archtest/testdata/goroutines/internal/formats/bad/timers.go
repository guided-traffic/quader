package bad

import (
	"context"
	"sync"
	clock "time"

	"github.com/guided-traffic/quader/internal/panics"
)

// Named gives a WaitGroup a function by its name: it recovers no more than a literal.
func Named(wg *sync.WaitGroup, w func()) { wg.Go(w) }

// Later runs its work on a timer's goroutine.
func Later(w func()) { clock.AfterFunc(clock.Second, w) }

// Ended runs its work on the goroutine of a context's end.
func Ended(ctx context.Context, w func()) { context.AfterFunc(ctx, func() { w() }) }

// Passed hands the timer on, whose callbacks nobody sees.
func Passed() func(clock.Duration, func()) *clock.Timer { return clock.AfterFunc }

// Contained runs its work through the helper.
func Contained(ctx context.Context, w func()) {
	clock.AfterFunc(clock.Second, func() { _ = panics.Contain(nil, "the work", w) })
	context.AfterFunc(ctx, func() { panics.Go(nil, "the work", w, nil) })
}

// Joined gives its group a function that returns an error: a group of Quader's own, which contains a panic.
func Joined(g interface{ Go(f func() error) }, w func() error) { g.Go(func() error { return w() }) }
