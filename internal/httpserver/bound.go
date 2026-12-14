package httpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
)

// ErrHandlerTimeout is the cause of the context of a handler [Bound] cut off.
var ErrHandlerTimeout = errors.New("httpserver: the handler did not answer within its bound")

// Bound cuts off a synchronous handler that has not started its answer within d (api-and-ui.md R-API-017, Q-API-561): the client
// gets 503 handler_timeout at d, the handler's context is cancelled with [ErrHandlerTimeout], and whatever the handler writes after
// that is dropped. An answer whose status line is out before d is not cut: it is on its way. exempt names the requests whose time
// their data decides (an event stream, a transfer of a length the data decides, Q-API-562); they run unbounded. d of 0 bounds
// nothing.
//
// The handler runs on a goroutine of its own, so that the answer leaves at d whatever the handler does; a handler that ignores its
// context runs on after the cut until it returns (H-3623 in docs/security/api-edge.md).
func Bound(next http.Handler, d time.Duration, exempt func(*http.Request) bool) http.Handler {
	if d <= 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if exempt != nil && exempt(r) {
			next.ServeHTTP(w, r)
			return
		}
		ctx, cancel := context.WithCancelCause(context.WithValue(r.Context(), boundKey{}, time.Now().Add(d)))
		defer cancel(nil)
		bw := &boundWriter{w: w, h: w.Header().Clone()}
		rr := r.WithContext(ctx)
		if r.Body != nil && r.Body != http.NoBody {
			rr.Body = &boundBody{rc: r.Body, w: bw}
		}
		done := make(chan any, 1) // the handler's panic, or nil when it returned
		panics.Go(Logger(r.Context()), "a management API handler", func() {
			defer func() {
				if p := recover(); p != nil {
					done <- handlerPanic{value: p, stack: debug.Stack()}
					return
				}
				done <- nil
			}()
			next.ServeHTTP(bw, rr)
		}, nil)
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case p := <-done:
			rethrow(p)
			return
		case <-t.C:
		}
		if !bw.cut(cancel) {
			rethrow(<-done) // the answer is on its way: the handler finishes it
			return
		}
		Problem(w, r, errs.E(errs.Unavailable, errs.CodeHandlerTimeout,
			fmt.Sprintf("The request did not finish within %s; work that takes longer runs as a job.", d)))
	})
}

// boundKey is the context key of the time [Bound] cuts a request off.
type boundKey struct{}

// BoundDeadline returns the time [Bound] cuts the request of ctx off; ok is false for a request it does not bound (an exempt one, or
// none). A handler with a wait of its own ends that wait before this time, so that it answers what it has instead of 503
// handler_timeout (the index state read of R-DEB-014, Q-DEB-167). The context carries no deadline: an answer whose status line left
// before the cut is not cut.
func BoundDeadline(ctx context.Context) (time.Time, bool) {
	t, ok := ctx.Value(boundKey{}).(time.Time)
	return t, ok
}

// handlerPanic carries a bounded handler's panic, with the stack of the handler's goroutine, to the request's own goroutine, whose
// recovery answers it (R-ARCH-005).
type handlerPanic struct {
	value any
	stack []byte
}

func (p handlerPanic) String() string { return fmt.Sprint(p.value) + "\n\n" + string(p.stack) }

// rethrow raises a handler's panic again on the request's goroutine: http.ErrAbortHandler as it is, so the chain aborts the
// connection, any other value with the handler's stack.
func rethrow(p any) {
	hp, ok := p.(handlerPanic)
	if !ok {
		return
	}
	if err, ok := hp.value.(error); ok && errors.Is(err, http.ErrAbortHandler) {
		panic(hp.value)
	}
	panic(hp)
}

// boundWriter is the writer of a bounded handler. It keeps a header map of its own, so that a handler that runs on after the cut
// never touches the map the cut's answer is written with, and it drops everything after the cut.
type boundWriter struct {
	w http.ResponseWriter
	h http.Header

	mu     sync.Mutex
	wrote  bool // the status line is out
	timed  bool // the cut answered
	bodyMu sync.Mutex
}

// cut answers for the handler unless its status line is out; it reports whether it did. The request body is closed to the handler
// first: a read in progress ends before the cut takes the writer.
func (w *boundWriter) cut(cancel context.CancelCauseFunc) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.wrote {
		return false
	}
	w.bodyMu.Lock()
	w.timed = true
	w.bodyMu.Unlock()
	cancel(ErrHandlerTimeout)
	return true
}

func (w *boundWriter) Header() http.Header { return w.h }

// sync makes the response's header map the handler's, at its status line.
func (w *boundWriter) sync() {
	dst := w.w.Header()
	for k := range dst {
		if _, ok := w.h[k]; !ok {
			delete(dst, k)
		}
	}
	for k, v := range w.h {
		dst[k] = v
	}
}

func (w *boundWriter) WriteHeader(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timed || w.wrote {
		return
	}
	w.sync()
	if code < 200 && code != http.StatusSwitchingProtocols {
		w.w.WriteHeader(code) // 1xx starts no answer
		return
	}
	w.wrote = true
	w.w.WriteHeader(code)
}

func (w *boundWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timed {
		return 0, ErrHandlerTimeout
	}
	if !w.wrote {
		w.sync()
		w.wrote = true
	}
	return w.w.Write(p)
}

// Flush implements http.Flusher.
func (w *boundWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timed {
		return
	}
	if !w.wrote {
		w.sync()
		w.wrote = true
	}
	_ = http.NewResponseController(w.w).Flush()
}

// boundBody is the request body of a bounded handler: after the cut it reads nothing, so that the chain, which takes the body back
// once the request's own goroutine returned, never reads it at the same time as the handler.
type boundBody struct {
	rc io.ReadCloser
	w  *boundWriter
}

func (b *boundBody) Read(p []byte) (int, error) {
	b.w.bodyMu.Lock()
	defer b.w.bodyMu.Unlock()
	if b.w.timed {
		return 0, ErrHandlerTimeout
	}
	return b.rc.Read(p)
}

func (b *boundBody) Close() error {
	b.w.bodyMu.Lock()
	defer b.w.bodyMu.Unlock()
	if b.w.timed {
		return nil
	}
	return b.rc.Close()
}
