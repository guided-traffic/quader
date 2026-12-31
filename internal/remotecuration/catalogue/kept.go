package catalogue

import (
	"container/list"
	"context"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// keptDocuments is the catalogue's per-replica store of the documents formats keep parsed (R-CUR-008, Q-CUR-296) and of the lists they
// gather page by page (Q-CUR-299), the [discover.Keeper] the engine lends with the upstream of a call the guard does not withhold. A form is answered while it was checked within the settings'
// period (CacheTTL, 0 checks at every call) and read again after it with its validators; the forms of all repositories together are at
// most the settings' CacheBytes, a bound of their own beside the pages', the least recently used first out, and a form larger than a
// quarter of it is answered and not kept. One read at a time per key: a call that finds one running waits for it.
type keptDocuments struct {
	now      func() time.Time
	settings func() Settings
	mu       sync.Mutex
	lru      *list.List
	items    map[string]*list.Element
	bytes    int64
	flights  map[string]chan struct{}
}

var _ discover.Keeper = (*keptDocuments)(nil)

// keptDocument is one kept form: a document's, or a gathered list's whole form beside the part of a read of it that stopped.
type keptDocument struct {
	key        string
	v          any
	size       int64
	validators discover.Validators
	checked    time.Time
	// part is what a stopped read of a list gathered (Q-CUR-299), which the next call reads on from; v is then the list's last whole
	// form, nil for none.
	part     any
	partSize int64
}

func newKeptDocuments(now func() time.Time, settings func() Settings) *keptDocuments {
	return &keptDocuments{now: now, settings: settings, lru: list.New(), items: map[string]*list.Element{}, flights: map[string]chan struct{}{}}
}

// Keep implements [discover.Keeper].
func (k *keptDocuments) Keep(ctx context.Context, key string, read discover.KeepRead, parse discover.KeepParse) (any, bool, error) {
	for {
		st := k.settings()
		k.mu.Lock()
		prev, held := k.get(key)
		if held && k.now().Sub(prev.checked) < st.CacheTTL {
			k.mu.Unlock()
			return prev.v, true, nil
		}
		if wait, running := k.flights[key]; running {
			k.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
		}
		done := make(chan struct{})
		k.flights[key] = done
		k.mu.Unlock()
		defer k.end(key, done)
		return k.read(ctx, key, prev, held, read, parse, st)
	}
}

// end ends the read of key that done stands for, also when a format's code panicked in it: the calls that wait look again.
func (k *keptDocuments) end(key string, done chan struct{}) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.flights, key)
	close(done)
}

// Gather implements [discover.Keeper] (Q-CUR-299): the whole form within the period; else step from the part a stopped read kept. A step
// that ends whole replaces the form; one that stops keeps its part, and while the list has a whole form of an earlier read, that form is
// answered beside the step's error, so a refresh the budget stops shows the list as it was rather than a part of it.
func (k *keptDocuments) Gather(ctx context.Context, key string, step discover.GatherStep) (discover.Gathered, error) {
	for {
		st := k.settings()
		k.mu.Lock()
		prev, held := k.get(key)
		if held && prev.v != nil && k.now().Sub(prev.checked) < st.CacheTTL {
			k.mu.Unlock()
			return discover.Gathered{V: prev.v, Size: prev.size, Whole: true, Found: true}, nil
		}
		if wait, running := k.flights[key]; running {
			k.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return discover.Gathered{}, ctx.Err()
			}
		}
		done := make(chan struct{})
		k.flights[key] = done
		k.mu.Unlock()
		defer k.end(key, done)
		return k.gather(ctx, key, prev, step, st)
	}
}

// gather runs step from the part prev holds and keeps what it learned.
func (k *keptDocuments) gather(ctx context.Context, key string, prev keptDocument, step discover.GatherStep, st Settings) (discover.Gathered, error) {
	prev.key = key
	g, err := step(ctx, prev.part)
	switch {
	case err == nil && !g.Found:
		k.drop(key)
		return g, nil
	case g.Found && g.Whole:
		k.put(keptDocument{key: key, v: g.V, size: g.Size, checked: k.now()}, st)
		return g, err
	case g.Found && g.V != nil:
		prev.part, prev.partSize = g.V, g.Size
		k.put(prev, st)
	}
	if prev.v != nil {
		return discover.Gathered{V: prev.v, Size: prev.size, Whole: true, Found: true}, err
	}
	return g, err
}

// read reads the document of key with the validators of the form held of it, and keeps what it learned.
func (k *keptDocuments) read(
	ctx context.Context, key string, prev keptDocument, held bool, read discover.KeepRead, parse discover.KeepParse, st Settings,
) (any, bool, error) {
	var v discover.Validators
	if held {
		v = prev.validators
	}
	a, err := read(ctx, v)
	if err != nil {
		return nil, false, err
	}
	switch {
	case !a.Found:
		k.drop(key)
		return nil, false, nil
	case a.Unchanged && !held:
		return nil, false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 304 Not Modified to a request without validators.")
	case a.Unchanged:
		prev.checked = k.now()
		k.put(prev, st)
		return prev.v, true, nil
	}
	parsed, size, err := parse(ctx, a.Doc)
	if err != nil {
		k.drop(key)
		return nil, false, err
	}
	k.put(keptDocument{key: key, v: parsed, size: size, validators: a.Validators, checked: k.now()}, st)
	return parsed, true, nil
}

// get is the form of key, most recently used now; the caller holds mu.
func (k *keptDocuments) get(key string) (keptDocument, bool) {
	el, ok := k.items[key]
	if !ok {
		return keptDocument{}, false
	}
	k.lru.MoveToFront(el)
	return *el.Value.(*keptDocument), true //nolint:forcetypeassert // the list holds *keptDocument only
}

// put keeps d in place of the form of its key, within the settings' bytes.
func (k *keptDocuments) put(d keptDocument, st Settings) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if el, ok := k.items[d.key]; ok {
		k.remove(el)
	}
	if d.part != nil && d.cost() > st.CacheBytes/4 {
		d.part, d.partSize = nil, 0 // the whole form may still fit without the part
	}
	if st.CacheBytes <= 0 || d.cost() > st.CacheBytes/4 || (d.v == nil && d.part == nil) {
		return
	}
	k.items[d.key] = k.lru.PushFront(&d)
	k.bytes += d.cost()
	for k.bytes > st.CacheBytes {
		back := k.lru.Back()
		if back == nil {
			break
		}
		k.remove(back)
	}
}

// drop forgets the form of key.
func (k *keptDocuments) drop(key string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if el, ok := k.items[key]; ok {
		k.remove(el)
	}
}

func (k *keptDocuments) remove(el *list.Element) {
	d := el.Value.(*keptDocument) //nolint:forcetypeassert // the list holds *keptDocument only
	k.lru.Remove(el)
	delete(k.items, d.key)
	k.bytes -= d.cost()
}

// cost is what a form counts against the bytes: its size, its part's and its key's.
func (d *keptDocument) cost() int64 { return d.size + d.partSize + int64(len(d.key)) }
