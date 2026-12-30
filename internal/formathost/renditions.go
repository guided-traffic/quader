package formathost

import (
	"context"
	"fmt"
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
// variant, the base URL, the endpoint and its exposure fingerprint, the read set
// of a filtered document (Q-ARCH-80570), the settings and the render version - so
// a change of any of them is a different key and no invalidation exists to miss.
// It is size-weighted by cache.rendition_bytes: an entry weighs the memory its
// document takes and its key's text (R-ARCH-018), and a document with much unused
// memory is copied to its length before it is kept. The cache is one for all formats
// and repositories, the least recently used leaving first, and a document above an
// eighth of the budget is not stored. Load renders a key once while it is in flight
// (Q-ARCH-1360).
type renditions struct {
	c      *cache.Cache[formats.RenditionKey, []byte]
	budget int64
	flights[formats.RenditionKey, []byte]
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
		MaxBytes: budget, Weigh: renditionWeight, SafetyTTL: renditionSafetyTTL,
	})
	return &renditions{c: c, budget: budget}, nil
}

// renditionEntryBytes is what an entry of the cache takes beside its document and its key's text.
var renditionEntryBytes = cache.EntryBytes[formats.RenditionKey, []byte]()

// renditionWeight is the memory of a kept document: its slice's capacity, the text of its key and what the entry itself takes
// (Q-ARCH-122780).
func renditionWeight(k formats.RenditionKey, doc []byte) int64 {
	text := len(k.Repo.Name.Project) + len(k.Repo.Name.Key) + len(k.Repo.Class) + len(k.Repo.Format) + len(k.Package) + len(k.Variant) +
		len(k.Encoding) + len(k.BaseURL) + len(k.Endpoint) + len(k.Exposure) + len(k.ReadSet) + len(k.Settings)
	return int64(cap(doc)) + int64(text) + renditionEntryBytes
}

func (r *renditions) Get(k formats.RenditionKey) ([]byte, bool) { return r.c.Get(k) }

// LargestRendition is the length of the largest document a rendition cache of the budget keeps: an eighth of it (Q-ARCH-1360).
func LargestRendition(budget int64) int64 { return budget / 8 }

func (r *renditions) Put(k formats.RenditionKey, doc []byte) {
	if int64(len(doc)) > LargestRendition(r.budget) {
		return
	}
	if cap(doc)-len(doc) > cap(doc)/4 {
		// make and copy: slices.Clone may round the capacity up.
		trimmed := make([]byte, len(doc))
		copy(trimmed, doc)
		doc = trimmed
	}
	r.c.Set(k, doc)
}

func (r *renditions) Load(ctx context.Context, k formats.RenditionKey, render func(context.Context) ([]byte, error)) ([]byte, error) {
	return r.load(ctx, "rendition "+k.Variant, k, r.Get, r.Put, render)
}
