package formats

import (
	"context"
	"errors"
)

// ReadingKey identifies what a format keeps parsed of a stored document by its content: the format, what is kept (Kind), what the reading
// depends on besides the document's bytes (Variant, "" for nothing), and the stored document's digest. The repository is left out where
// the reading does not depend on it, so the remotes of one upstream share one reading (architecture.md Q-ARCH-72510). Whoever loads a
// reading takes the digest from a document its own repository stores and it was let read, or is the shadowing check, which reads a remote
// member's stored index and answers its caller with a yes or a no alone; so a shared reading shows nobody anything.
type ReadingKey struct {
	Format  ID
	Kind    string
	Variant string
	Digest  [32]byte
}

// ReadingCache is the per-replica cache of what the formats keep parsed of stored documents (Host.Readings), weighed in bytes under
// cache.reading_bytes. A format keeps nothing parsed of its own across requests: the memory guard, the warning at start and the chart's
// check count this cache and could not count a field of a format. A format asks with [LoadReading], which types the value.
type ReadingCache interface {
	// Load is the reading under k, read by read where the cache does not hold it. read returns the value and the bytes it holds, which are
	// its weight; one above the budget is shared with those who wait and not kept. One read per key runs at a time: who asks meanwhile
	// waits and takes its answer, also its error, which is not kept. When the request that reads ends first, or its error is its own
	// (errs.Own: the remote engine marks what a read of a stored document answered that request alone), one of those who wait reads in
	// its place, each at most once. The value is shared: no caller changes it.
	Load(ctx context.Context, k ReadingKey, read func(context.Context) (v any, bytes int64, err error)) (any, error)
	// Put keeps v, which holds bytes, under k in place of what is there: for a reading that depends on something no key can name and that
	// its format made again (a virtual Conda repository's choice under changed claims).
	Put(k ReadingKey, v any, bytes int64)
}

// LoadReading is [ReadingCache.Load] of a value of type V.
func LoadReading[V any](ctx context.Context, c ReadingCache, k ReadingKey, read func(context.Context) (V, int64, error)) (V, error) {
	var none V
	v, err := c.Load(ctx, k, func(ctx context.Context) (any, int64, error) { return read(ctx) })
	if err != nil {
		return none, err
	}
	out, ok := v.(V)
	if !ok {
		return none, errors.New("formats: a reading of " + string(k.Format) + "/" + k.Kind + " has another type than its caller reads")
	}
	return out, nil
}

// ReadingsOf is the replica's reading cache for code that is lent less than a Host: the upstream of a mirror's plan or of the catalogue
// (discover.Upstream), the [DataPorts] of the package screens. The engine's upstreams and the replica's ports have it; anything else, a
// test's, keeps nothing.
func ReadingsOf(lent any) ReadingCache {
	if l, ok := lent.(interface{ Readings() ReadingCache }); ok {
		return l.Readings()
	}
	return NoReadings()
}

// NoReadings is a reading cache that keeps nothing: every Load reads.
func NoReadings() ReadingCache { return noReadings{} }

type noReadings struct{}

func (noReadings) Load(ctx context.Context, _ ReadingKey, read func(context.Context) (any, int64, error)) (any, error) {
	v, _, err := read(ctx)
	return v, err
}

func (noReadings) Put(ReadingKey, any, int64) {}
