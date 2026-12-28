package formattest

import (
	"context"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
)

// Readings is a [formats.ReadingCache] for a format's tests: it keeps every reading, whatever its bytes, until Forget, and reads a key
// for each of those who ask at once. That the replica's cache reads it once and keeps to its budget is formathost's to show.
type Readings struct {
	mu   sync.Mutex
	kept map[formats.ReadingKey]heldReading
}

type heldReading struct {
	v     any
	bytes int64
}

// Load implements [formats.ReadingCache].
func (r *Readings) Load(ctx context.Context, k formats.ReadingKey, read func(context.Context) (any, int64, error)) (any, error) {
	r.mu.Lock()
	h, ok := r.kept[k]
	r.mu.Unlock()
	if ok {
		return h.v, nil
	}
	v, bytes, err := read(ctx)
	if err == nil {
		r.Put(k, v, bytes)
	}
	return v, err
}

// Put implements [formats.ReadingCache].
func (r *Readings) Put(k formats.ReadingKey, v any, bytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.kept == nil {
		r.kept = map[formats.ReadingKey]heldReading{}
	}
	r.kept[k] = heldReading{v: v, bytes: bytes}
}

// Forget lets go of every reading.
func (r *Readings) Forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.kept)
}

// Held is how many readings of a kind are kept and the bytes their format says they hold.
func (r *Readings) Held(kind string) (n int, bytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, h := range r.kept {
		if k.Kind == kind {
			n++
			bytes += h.bytes
		}
	}
	return n, bytes
}
