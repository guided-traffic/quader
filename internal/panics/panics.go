// Package panics runs code off a request's or a job's own goroutine without letting a panic end the process (architecture.md R-ARCH-028).
//
// net/http recovers a panic of a handler, and the request chain and the format route answer it with a 500; the worker recovers a job's
// handler. A goroutine either of them starts (a remote's fetch that every waiter shares, a member slot of a virtual repository, a
// shared lookup, the work on one item of a job) is outside that recovery: Go ends the process on a panic in any goroutine nothing
// recovers. Every goroutine of the trees that serve requests, run a format's code or hold a job of the worker is therefore started
// through [Go], and code that has to turn a panic into its own failure runs through [Contain]; the architecture test of R-ARCH-028
// fails a bare go statement there. A panic is logged as a handler's panic is, with its stack, and comes back as an [*Error]; a caller
// whose waiters answer a request makes it the error a handler's panic answers with errs.Wrap (internal, 500, no detail).
//
// The package imports the standard library only, so that every binary of the module may use it: the product, the Bastion and the
// documentation site.
//
// http.ErrAbortHandler is contained like any other panic: off the handler's goroutine there is no connection to abort, and
// re-raising it would end the process.
package panics

import (
	"fmt"
	"log/slog"
	"runtime/debug"
)

// Error is a contained panic. Its text names the work, never the panic's value: the value and the stack are in the log.
type Error struct{ What string }

func (e *Error) Error() string { return "panic in " + e.What }

// Go starts fn on a goroutine of its own and then calls then on that goroutine, with nil when fn returned and with an [*Error] when
// fn panicked; then may be nil. A panic of fn is recovered and logged with its stack under what (a few words that name the work, "a
// remote's fetch"). then runs after fn's own deferred calls, so whatever has to see the failure before a waiter is released (a slot's
// error before a WaitGroup's Done) is done in then, not in a defer of fn.
func Go(log *slog.Logger, what string, fn func(), then func(err error)) {
	go func() {
		err := Contain(log, what, fn)
		if then != nil {
			then(err)
		}
	}()
}

// Try runs fn on the calling goroutine and returns its error, or its panic as Contain does. It is for work that records another
// failure: a record that panics is the caller's error.
func Try(log *slog.Logger, what string, fn func() error) error {
	var err error
	if p := Contain(log, what, func() { err = fn() }); p != nil {
		return p
	}
	return err
}

// Contain runs fn on the calling goroutine and returns a panic of fn as an [*Error], logged as Go logs it; nil when fn returned.
func Contain(log *slog.Logger, what string, fn func()) (err error) {
	defer func() {
		rec := recover()
		if rec == nil {
			return
		}
		if log == nil {
			log = slog.New(slog.DiscardHandler)
		}
		log.Error("panic in "+what, "panic", fmt.Sprint(rec), "stack", string(debug.Stack()))
		err = &Error{What: what}
	}()
	fn()
	return nil
}
