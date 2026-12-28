package formathost

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats"
)

// ReadingCacheName is the registered name of the reading cache (R-ARCH-032).
const ReadingCacheName = "format_readings"

// readingSafetyTTL bounds the age of a reading. Its key is the content it was read from, so it is never stale; the bound lets go of the
// reading of a document that changed since, which nobody asks for any more.
const readingSafetyTTL = time.Hour

// readingOverhead is what an entry of the cache holds beside its reading: the key, the list element and the map's place.
const readingOverhead = 256

// readings is the per-replica cache of what the formats keep parsed of stored documents ([formats.ReadingCache], Q-ARCH-72510): one for
// every host of the process, registered, so that the memory guard counts what it holds and the installation-wide flush empties it.
type readings struct {
	// c is nil for a budget of zero: nothing is kept, and the reads of a key in flight are still joined.
	c *cache.Cache[formats.ReadingKey, reading]
	flights[formats.ReadingKey, reading]
}

// reading is a kept value with the bytes its format says it holds.
type reading struct {
	v     any
	bytes int64
}

var _ formats.ReadingCache = (*readings)(nil)

// What a format is lent beside a Host has the cache too: [formats.ReadingsOf] would miss it in silence.
var (
	_ lendsReadings = (*Bindings)(nil)
	_ lendsReadings = bindingHost{}
	_ lendsReadings = (*passUpstream)(nil)
	_ lendsReadings = (*backgroundUpstream)(nil)
	_ lendsReadings = (*catalogueUpstream)(nil)
)

type lendsReadings interface{ Readings() formats.ReadingCache }

// NewReadingCache registers the reading cache on reg with the given budget in bytes (cache.reading_bytes). A budget of zero keeps
// nothing.
func NewReadingCache(reg *cache.Registry, budget int64) (formats.ReadingCache, error) {
	if reg == nil {
		return nil, errors.New("formathost: no cache registry for the reading cache")
	}
	if budget <= 0 {
		return &readings{}, nil
	}
	return &readings{c: cache.Register(reg, ReadingCacheName, cache.Options[formats.ReadingKey, reading]{
		MaxBytes: budget, SafetyTTL: readingSafetyTTL,
		Weigh: func(k formats.ReadingKey, r reading) int64 {
			return max(r.bytes, 0) + int64(len(k.Variant)) + readingOverhead
		},
	})}, nil
}

func (r *readings) get(k formats.ReadingKey) (reading, bool) {
	if r.c == nil {
		return reading{}, false
	}
	return r.c.Get(k)
}

func (r *readings) put(k formats.ReadingKey, v reading) {
	if r.c != nil {
		r.c.Set(k, v)
	}
}

func (r *readings) Put(k formats.ReadingKey, v any, bytes int64) {
	r.put(k, reading{v: v, bytes: bytes})
}

func (r *readings) Load(ctx context.Context, k formats.ReadingKey, read func(context.Context) (any, int64, error)) (any, error) {
	got, err := r.load(ctx, "reading "+string(k.Format)+"/"+k.Kind, k, r.get, r.put, func(ctx context.Context) (reading, error) {
		v, bytes, err := read(ctx)
		return reading{v: v, bytes: bytes}, err
	})
	return got.v, err
}
