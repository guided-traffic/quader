package formattest

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// Readings is a [formats.ReadingCache] for a format's tests: it keeps every reading, whatever its bytes, until Forget, and reads a key
// once for all who ask at once, as the replica's cache does ([ReadingsInFlight]). That the replica's keeps to its budget is formathost's
// to show.
type Readings struct {
	mu   sync.Mutex
	kept map[formats.ReadingKey]heldReading
	in   map[formats.ReadingKey]*readingInFlight
}

type heldReading struct {
	v     any
	bytes int64
}

// readingInFlight is one read; done is closed once v, err and own are set. own says that it failed for a reason of its request alone.
type readingInFlight struct {
	done    chan struct{}
	v       any
	err     error
	own     bool
	waiters int
}

// Load implements [formats.ReadingCache].
func (r *Readings) Load(ctx context.Context, k formats.ReadingKey, read func(context.Context) (any, int64, error)) (any, error) {
	for {
		r.mu.Lock()
		if h, ok := r.kept[k]; ok {
			r.mu.Unlock()
			return h.v, nil
		}
		fl, waits := r.in[k]
		if !waits {
			fl = &readingInFlight{done: make(chan struct{})}
			if r.in == nil {
				r.in = map[formats.ReadingKey]*readingInFlight{}
			}
			r.in[k] = fl
			r.mu.Unlock()
			r.read(ctx, k, fl, read)
			return fl.v, fl.err
		}
		fl.waiters++
		r.mu.Unlock()
		select {
		case <-fl.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if !fl.own || ctx.Err() != nil {
			return fl.v, fl.err
		}
	}
}

// read reads for fl and ends it, also when the read panics.
func (r *Readings) read(ctx context.Context, k formats.ReadingKey, fl *readingInFlight, read func(context.Context) (any, int64, error)) {
	defer func() {
		p := recover()
		if p != nil {
			fl.v, fl.err = nil, fmt.Errorf("formattest: the reading %s/%s panicked: %v", k.Format, k.Kind, p)
		}
		r.mu.Lock()
		delete(r.in, k)
		r.mu.Unlock()
		close(fl.done)
		if p != nil {
			panic(p)
		}
	}()
	v, bytes, err := read(ctx)
	fl.v, fl.err = v, err
	fl.own = err != nil &&
		(ctx.Err() != nil || errs.IsOwn(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded))
	if err == nil {
		r.Put(k, v, bytes)
	}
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

// Waiting is how many Loads of k wait for the read in flight.
func (r *Readings) Waiting(k formats.ReadingKey) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if fl := r.in[k]; fl != nil {
		return fl.waiters
	}
	return 0
}

// ReadingsInFlight checks what a [formats.ReadingCache] does for those who ask for a reading while it is read (R-ARCH-033): they get what
// the one read gives, its error and its panic included; when the client whose request reads has gone, they get the reading all the same,
// from that read where it ends well and from one of their own where it breaks off. open opens an empty cache, waiting counts the Loads of a
// key that wait for a read of it, and keeps says that the cache keeps a reading. The first read ends once every other Load is seen waiting.
func ReadingsInFlight(t *testing.T, keeps bool, open func(*testing.T) (c formats.ReadingCache, waiting func(formats.ReadingKey) int)) {
	const waiters = 4
	refused := errs.E(errs.Unavailable, errs.CodeUnavailable, "refused")
	for _, tc := range []struct {
		name string
		gone bool // the client whose request reads has gone when the read ends
		end  func() (any, error)
		want any
		err  bool
		own  int32 // the reads of those who waited, at least
	}{
		{name: "a reading", end: func() (any, error) { return "the first's", nil }, want: "the first's"},
		{name: "an error", end: func() (any, error) { return nil, refused }, err: true},
		{name: "a panic", end: func() (any, error) { panic("broken") }, err: true},
		{name: "a reading whose client has gone", gone: true, end: func() (any, error) { return "the first's", nil }, want: "the first's"},
		{
			name: "a read that breaks off since its client has gone", gone: true,
			end: func() (any, error) { return nil, errors.New("the read broke off") }, want: "a waiter's", own: 1,
		},
	} {
		t.Run("R-ARCH-033 "+tc.name, func(t *testing.T) {
			c, waiting := open(t)
			k := formats.ReadingKey{Format: "conda", Kind: tc.name, Digest: [32]byte{1}}
			ctx, leave := context.WithCancel(t.Context())
			defer leave()
			reads, release, first := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() {
				defer close(first)
				defer func() { _ = recover() }() //nolint:errcheck // the panic is the case's own
				_, _ = c.Load(ctx, k, func(context.Context) (any, int64, error) {
					close(reads)
					<-release
					v, err := tc.end()
					return v, 1, err
				})
			}()
			<-reads
			var own atomic.Int32
			var wg sync.WaitGroup
			got, errored := make([]any, waiters), make([]error, waiters)
			for i := range waiters {
				wg.Go(func() {
					got[i], errored[i] = c.Load(t.Context(), k, func(context.Context) (any, int64, error) {
						own.Add(1)
						return "a waiter's", 1, nil
					})
				})
			}
			for waiting(k) != waiters {
				runtime.Gosched()
			}
			if tc.gone {
				leave()
			}
			close(release)
			<-first
			wg.Wait()
			for i := range waiters {
				if got[i] != tc.want || (errored[i] != nil) != tc.err {
					t.Errorf("one who waited got %v, %v", got[i], errored[i])
				}
			}
			// Where nothing is kept, each who waited for a read that broke off may read for itself.
			if n := own.Load(); n < tc.own || n > tc.own && (keeps || tc.own == 0) {
				t.Errorf("those who waited read %d times, want %d", n, tc.own)
			}
		})
	}
}
