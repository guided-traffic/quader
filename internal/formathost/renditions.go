package formathost

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats"
)

// RenditionCacheName is the registered name of the rendition cache (R-ARCH-032).
const RenditionCacheName = "format_renditions"

// renditionSafetyTTL bounds the age of an entry. The key holds the package's
// revision, so an entry is never stale; the bound only keeps a document nobody asks
// for any more from living until the cache is full.
const renditionSafetyTTL = time.Hour

// renditions is the per-replica cache of rendered documents (R-ARCH-012, C-12).
// The key carries everything a rendition depends on - the package's revision, the
// variant, the base URL, the endpoint and its exposure fingerprint, the settings
// and the render version - so a change of any of them is a different key and no
// invalidation exists to miss. It is size-weighted by cache.rendition_bytes, and a
// document above an eighth of the budget is not stored. Load renders a key once
// while it is in flight (Q-ARCH-1360).
type renditions struct {
	c      *cache.Cache[formats.RenditionKey, []byte]
	budget int64
	flights
}

var _ formats.RenditionCache = (*renditions)(nil)

// NewRenditionCache registers the rendition cache on reg with the given budget in
// bytes (cache.rendition_bytes). A budget of zero stores nothing.
func NewRenditionCache(reg *cache.Registry, budget int64) (formats.RenditionCache, error) {
	if reg == nil {
		return nil, fmt.Errorf("formathost: no cache registry for the rendition cache")
	}
	if budget <= 0 {
		return &missCache{}, nil
	}
	c := cache.Register(reg, RenditionCacheName, cache.Options[formats.RenditionKey, []byte]{
		MaxBytes: budget, Weigh: func(_ formats.RenditionKey, v []byte) int64 { return int64(len(v)) + 256 },
		SafetyTTL: renditionSafetyTTL,
	})
	return &renditions{c: c, budget: budget}, nil
}

func (r *renditions) Get(k formats.RenditionKey) ([]byte, bool) { return r.c.Get(k) }

func (r *renditions) Put(k formats.RenditionKey, doc []byte) {
	if int64(len(doc)) > r.budget/8 {
		return
	}
	r.c.Set(k, doc)
}

func (r *renditions) Load(ctx context.Context, k formats.RenditionKey, render func(context.Context) ([]byte, error)) ([]byte, error) {
	return r.load(ctx, k, r.Get, r.Put, render)
}

// flights joins the renders of one key in flight (Q-ARCH-1360): many clients that ask
// a document nobody rendered yet, after a build or a rule change, cost one render.
type flights struct {
	mu sync.Mutex
	in map[formats.RenditionKey]*flight
}

// flight is one render in flight; done is closed once doc and err are set. waiters counts the Loads that wait for it.
type flight struct {
	done    chan struct{}
	doc     []byte
	err     error
	waiters int
}

// load is Load over get and put: a hit, else the result of the render in flight for
// k, else a render of its own that every Load of k meanwhile waits for. A waiter whose
// leader's context ended renders again under its own, since the leader's cancellation
// says nothing about the document.
func (f *flights) load(ctx context.Context, k formats.RenditionKey, get func(formats.RenditionKey) ([]byte, bool),
	put func(formats.RenditionKey, []byte), render func(context.Context) ([]byte, error),
) ([]byte, error) {
	for {
		f.mu.Lock()
		if fl, ok := f.in[k]; ok {
			fl.waiters++
			f.mu.Unlock()
			select {
			case <-fl.done:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if fl.err != nil && ctx.Err() == nil && (errors.Is(fl.err, context.Canceled) || errors.Is(fl.err, context.DeadlineExceeded)) {
				continue
			}
			return fl.doc, fl.err
		}
		if doc, ok := get(k); ok {
			f.mu.Unlock()
			return doc, nil
		}
		fl := &flight{done: make(chan struct{})}
		if f.in == nil {
			f.in = map[formats.RenditionKey]*flight{}
		}
		f.in[k] = fl
		f.mu.Unlock()
		f.run(ctx, k, fl, put, render)
		return fl.doc, fl.err
	}
}

// run renders k for fl, stores a document, and ends the flight also when render panics.
func (f *flights) run(ctx context.Context, k formats.RenditionKey, fl *flight, put func(formats.RenditionKey, []byte),
	render func(context.Context) ([]byte, error),
) {
	defer func() {
		p := recover()
		if p != nil {
			fl.doc, fl.err = nil, fmt.Errorf("formathost: the rendition of %q panicked: %v", k.Variant, p)
		}
		f.mu.Lock()
		delete(f.in, k)
		f.mu.Unlock()
		close(fl.done)
		if p != nil {
			panic(p) // the leader's request fails as any panic does; its waiters got the error
		}
	}()
	fl.doc, fl.err = render(ctx)
	if fl.err == nil {
		put(k, fl.doc)
	}
}
