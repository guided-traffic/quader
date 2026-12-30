package ci

import (
	"errors"
	"sync"
)

// flight collapses concurrent calls with one key into one execution inside the process (the
// single-flight of R-CI-003: the re-read of a key row and the on-demand fetch of one issuer are each
// run once for all the requests that ask at the same time). Callers that join receive the result of the
// call that runs. A call that finishes leaves nothing behind, so the next one runs again.
type flight[T any] struct {
	mu    sync.Mutex
	calls map[string]*flightCall[T]
}

type flightCall[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// errPanicked is what the callers that joined a call get when it panics; the panic goes on to the caller that runs it (R-ARCH-028).
var errPanicked = errors.New("ci: the shared call panicked")

// do runs fn once for the callers of key that overlap; shared reports whether this caller joined a call
// another caller ran.
func (f *flight[T]) do(key string, fn func() (T, error)) (val T, shared bool, err error) {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]*flightCall[T]{}
	}
	if c, ok := f.calls[key]; ok {
		f.mu.Unlock()
		<-c.done
		return c.val, true, c.err
	}
	c := &flightCall[T]{done: make(chan struct{})}
	f.calls[key] = c
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		delete(f.calls, key)
		f.mu.Unlock()
		close(c.done)
	}()
	c.err = errPanicked
	c.val, c.err = fn()
	return c.val, false, c.err
}
