package readme

import (
	"crypto/sha256"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/panics"
)

// Store keeps finished renderings by a key that names everything their output depends on: what the call does, the policy and the
// digest of the input. It is the replica's registered cache (the composition root wraps one, R-ARCH-032); the package keeps no cache of its
// own, so the Bastion's renderer imports nothing of the main installation.
type Store interface {
	Get(key string) (Result, bool)
	Set(key string, r Result)
}

// Work is what the renderers of one replica share (R-UI-008): the slots of the Markdown renderings that run at once, the renderings in
// flight, and the Store of finished ones. goldmark cannot be stopped, so a rendering over its time runs to its end; it holds its slot
// until then, and the slots bound what such renderings take of the replica's processors. Every renderer of one process is given the same
// Work; a renderer built without one has a Work of its own without a Store.
type Work struct {
	slots   chan struct{}
	store   Store
	log     *slog.Logger
	mu      sync.Mutex
	flights map[string]*flight
}

type flight struct {
	done chan struct{}
	res  Result
	// finished is set when the rendering ended; over when the first caller stopped waiting, whose fallback is then in the Store until
	// the rendering ends.
	finished, over bool
}

// WorkOptions configure [NewWork].
type WorkOptions struct {
	// Slots is the number of Markdown renderings that run at once; zero is half the processors the runtime uses, at least one.
	Slots int
	// Store keeps finished renderings; nil keeps none.
	Store Store
	// Log receives the panic of a rendering (R-ARCH-028); nil discards it.
	Log *slog.Logger
}

// NewWork returns the shared state of a replica's renderers.
func NewWork(o WorkOptions) *Work {
	n := o.Slots
	if n <= 0 {
		n = max(1, runtime.GOMAXPROCS(0)/2)
	}
	return &Work{slots: make(chan struct{}, n), store: o.Store, log: o.Log, flights: map[string]*flight{}}
}

// The kinds of call a key names.
const (
	kindMarkdown = "md"
	kindHTML     = "html"
	kindSanitize = "sanitize"
)

// key is the Store's key of one input: the kind of call, the renderer's policy and the input's digest.
func key(kind, policy, input string) string {
	sum := sha256.Sum256([]byte(input))
	return kind + "\x00" + policy + "\x00" + string(sum[:])
}

// kept returns what the Store holds for k; false without a Store.
func (w *Work) kept(k string) (Result, bool) {
	if w.store == nil {
		return Result{}, false
	}
	return w.store.Get(k)
}

func (w *Work) keep(k string, r Result) {
	if w.store != nil {
		w.store.Set(k, r)
	}
}

// bounded runs job, a Markdown rendering, under the replica's slots and the time limit: the Store's result if there is one; the result
// of the rendering of k already in flight; or job's own, run in a slot. A caller that waits longer than timeout for a slot or for the
// result gets fallback. The fallback of a rendering over its time is kept under k until the rendering ends and its result replaces it,
// so the same input never runs twice at once; the fallback of a caller that found no slot is not kept, because it says nothing of the
// input. An empty k keeps nothing and joins no flight.
func (w *Work) bounded(k string, timeout time.Duration, fallback func() Result, job func() Result) Result {
	if r, ok := w.kept(k); ok {
		return r
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	w.mu.Lock()
	if f, ok := w.flights[k]; ok && k != "" {
		w.mu.Unlock()
		select {
		case <-f.done:
			return f.res
		case <-t.C:
			return fallback()
		}
	}
	f := &flight{done: make(chan struct{})}
	if k != "" {
		w.flights[k] = f
	}
	w.mu.Unlock()
	select {
	case w.slots <- struct{}{}:
	case <-t.C:
		res := fallback()
		w.mu.Lock()
		delete(w.flights, k)
		f.res = res
		w.mu.Unlock()
		close(f.done)
		return res
	}
	// The rendering runs on a goroutine of its own over a package's own text: a panic of the renderer on a crafted input is logged and
	// answered and kept as the fallback, never the end of the replica (R-ARCH-028).
	var out Result
	panics.Go(w.log, "a rendering of package text", func() { out = job() }, func(err error) {
		if err != nil {
			out = fallback()
		}
		<-w.slots
		w.mu.Lock()
		f.res, f.finished = out, true
		if k != "" {
			delete(w.flights, k)
			w.keep(k, out)
		}
		w.mu.Unlock()
		close(f.done)
	})
	select {
	case <-f.done:
		return f.res
	case <-t.C:
	}
	res := fallback()
	w.mu.Lock()
	if !f.finished && k != "" && !f.over {
		f.over = true
		w.keep(k, res)
	}
	w.mu.Unlock()
	return res
}

// cached runs job, a sanitizing pass whose work grows with its input and no more, at once: the Store's result if there is one, else job's,
// which is kept.
func (w *Work) cached(k string, job func() Result) Result {
	if r, ok := w.kept(k); ok {
		return r
	}
	r := job()
	w.keep(k, r)
	return r
}
