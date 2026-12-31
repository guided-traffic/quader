package formathost

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// flights joins what makes the value of one key in flight (Q-ARCH-1360): many clients that ask a document nobody rendered yet, after a
// build or a rule change, cost one render, and an install that asks many files of one index costs one reading of it.
type flights[K comparable, V any] struct {
	mu sync.Mutex
	in map[K]*flight[V]
}

// flight is one call in flight; done is closed once v, err and ended are set. waiters counts the Loads that wait for it.
type flight[V any] struct {
	done chan struct{}
	v    V
	err  error
	// ended says that the caller's context ended while it ran, so that an error of it says nothing about the value.
	ended   bool
	waiters int
}

// leadersOwn reports whether the call, which ended, failed for a reason of the request that made it alone.
func (fl *flight[V]) leadersOwn() bool {
	return fl.err != nil &&
		(fl.ended || errs.IsOwn(fl.err) || errors.Is(fl.err, context.Canceled) || errors.Is(fl.err, context.DeadlineExceeded))
}

// load is Load over get and put: a hit, else the result of the call in flight for k, else a call of its own that every load of k
// meanwhile waits for. A waiter calls again under its own context when the leader's says nothing about the value: the leader's context
// ended, or its error is its request's own ([errs.Own]). An error it shares
// names the waiter's own request ([errs.ForRequest]). Each caller calls at most once and one call of a key runs at a time. what names
// the value in the error of a call that panics.
func (f *flights[K, V]) load(ctx context.Context, what string, k K, get func(K) (V, bool), put func(K, V),
	call func(context.Context) (V, error),
) (V, error) {
	var none V
	for {
		f.mu.Lock()
		if fl, ok := f.in[k]; ok {
			fl.waiters++
			f.mu.Unlock()
			select {
			case <-fl.done:
			case <-ctx.Done():
				return none, ctx.Err()
			}
			if ctx.Err() == nil && fl.leadersOwn() {
				continue
			}
			return fl.v, errs.ForRequest(fl.err, observability.RequestID(ctx))
		}
		if v, ok := get(k); ok {
			f.mu.Unlock()
			return v, nil
		}
		fl := &flight[V]{done: make(chan struct{})}
		if f.in == nil {
			f.in = map[K]*flight[V]{}
		}
		f.in[k] = fl
		f.mu.Unlock()
		f.run(ctx, what, k, fl, put, call)
		return fl.v, fl.err
	}
}

// run calls for fl, stores a value, and ends the flight also when call panics.
func (f *flights[K, V]) run(ctx context.Context, what string, k K, fl *flight[V], put func(K, V), call func(context.Context) (V, error)) {
	defer func() {
		p := recover()
		if p != nil {
			var none V
			fl.v, fl.err = none, fmt.Errorf("formathost: the %s panicked: %v", what, p)
		}
		f.mu.Lock()
		delete(f.in, k)
		f.mu.Unlock()
		close(fl.done)
		if p != nil {
			panic(p) // the leader's request fails as any panic does; its waiters got the error
		}
	}()
	fl.v, fl.err = call(ctx)
	fl.ended = ctx.Err() != nil
	if fl.err == nil {
		put(k, fl.v)
	}
}
