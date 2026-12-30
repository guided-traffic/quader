package proxy

import "context"

// Start is a loop of the replica's life, allowed bare.
func Start(loop func()) { go loop() }

// Fetch starts its goroutine through the helper: no go statement here.
func Fetch(start func(func()), f func()) { start(f) }

// Bound has its callback allowed, which says nothing about the goroutine beside it.
func Bound(ctx context.Context, cancel, f func()) {
	context.AfterFunc(ctx, cancel)
	go f()
}
