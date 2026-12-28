package formathost

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// readingKey is a key of a reading of its own.
func readingKey(kind string) formats.ReadingKey {
	return formats.ReadingKey{Format: "conda", Kind: kind, Digest: [32]byte{1}}
}

// newReadings is a reading cache of budget bytes with its registry.
func newReadings(t *testing.T, budget int64) (formats.ReadingCache, *cache.Registry) {
	t.Helper()
	reg := reg2(t)
	rc, err := NewReadingCache(reg, budget)
	if err != nil {
		t.Fatal(err)
	}
	return rc, reg
}

// loadReading loads k as a reading of v that holds bytes, and reports whether it was read for this call.
func loadReading(t *testing.T, rc formats.ReadingCache, k formats.ReadingKey, v string, bytes int64) (got string, read bool) {
	t.Helper()
	got, err := formats.LoadReading(t.Context(), rc, k, func(context.Context) (string, int64, error) {
		read = true
		return v, bytes, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got, read
}

// TestR_ARCH_032_AReadingIsKeptWithinItsBudget: what a format keeps parsed is read once, weighs its bytes in the registry's statistics,
// pushes out the reading used least recently, is not kept above the budget or without one, and goes with the installation-wide flush.
// Microseconds, readings of a word that state their bytes.
func TestR_ARCH_032_AReadingIsKeptWithinItsBudget(t *testing.T) {
	rc, reg := newReadings(t, 10_000)
	bytes := func() int64 {
		t.Helper()
		st := reg.Stats()
		if len(st) != 1 || st[0].Name != ReadingCacheName {
			t.Fatalf("the registry holds %+v, want the reading cache", st)
		}
		return st[0].Bytes
	}
	if v, read := loadReading(t, rc, readingKey("a"), "first", 4_000); v != "first" || !read {
		t.Fatalf("the first load: %q, read %t", v, read)
	}
	if v, read := loadReading(t, rc, readingKey("a"), "again", 4_000); v != "first" || read {
		t.Fatalf("the second load: %q, read %t; want the kept reading", v, read)
	}
	if got := bytes(); got != 4_000+readingOverhead {
		t.Fatalf("a reading of 4,000 bytes weighs %d", got)
	}
	loadReading(t, rc, readingKey("b"), "b", 4_000)
	loadReading(t, rc, readingKey("a"), "a", 4_000) // used after b
	loadReading(t, rc, readingKey("c"), "c", 4_000) // past the budget: b goes
	if _, read := loadReading(t, rc, readingKey("a"), "a", 4_000); read {
		t.Error("the reading used last was pushed out")
	}
	if _, read := loadReading(t, rc, readingKey("b"), "b", 4_000); !read {
		t.Error("the reading used least recently stayed past the budget")
	}
	for range 2 {
		if v, read := loadReading(t, rc, readingKey("large"), "large", 10_001); v != "large" || !read {
			t.Errorf("a reading above the budget: %q, read %t; want it read every time", v, read)
		}
	}
	rc.Put(readingKey("a"), "made again", 10)
	if v, _ := loadReading(t, rc, readingKey("a"), "a", 10); v != "made again" {
		t.Errorf("after Put: %q", v)
	}
	reg.FlushAll(cache.ReasonAdmin)
	if _, read := loadReading(t, rc, readingKey("a"), "a", 10); !read {
		t.Error("the installation-wide flush left a reading")
	}
	if _, err := formats.LoadReading(t.Context(), rc, readingKey("a"), func(context.Context) (int, int64, error) { return 1, 1, nil }); err == nil {
		t.Error("a reading of another type is no error")
	}

	off, reg := newReadings(t, 0)
	for range 2 {
		if _, read := loadReading(t, off, readingKey("a"), "a", 1); !read {
			t.Error("a budget of zero kept a reading")
		}
	}
	if n := len(reg.Stats()); n != 0 {
		t.Errorf("a budget of zero registered %d caches", n)
	}
	if _, err := NewReadingCache(nil, 1); err == nil {
		t.Error("no registry")
	}
}

// TestR_ARCH_033_AReadingInFlightIsReadOnce: loads of one key share one read, its error included, which is not kept; when the request that
// reads ends first, one that waits reads in its place, whatever error the ended read gave; a read that panics fails those who wait. The
// order is held by the waiters counted before the read goes on. Microseconds, readings of a word.
func TestR_ARCH_033_AReadingInFlightIsReadOnce(t *testing.T) {
	type answer struct {
		v   any
		err error
	}
	// started runs a Load of k whose read answers with end once release is closed, and returns when it reads.
	started := func(ctx context.Context, rc formats.ReadingCache, k formats.ReadingKey, release <-chan struct{}, end func() (any, error)) <-chan answer {
		in, out := make(chan struct{}), make(chan answer, 1)
		go func() {
			defer func() {
				if p := recover(); p != nil {
					out <- answer{v: p}
				}
			}()
			v, err := rc.Load(ctx, k, func(context.Context) (any, int64, error) {
				close(in)
				<-release
				v, err := end()
				return v, 1, err
			})
			out <- answer{v, err}
		}()
		<-in
		return out
	}
	// waiting starts n Loads of k that wait for the read in flight; own counts the reads they made.
	waiting := func(t *testing.T, rc formats.ReadingCache, k formats.ReadingKey, n int, own *atomic.Int32) func() []answer {
		t.Helper()
		out := make([]answer, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				out[i].v, out[i].err = rc.Load(t.Context(), k, func(context.Context) (any, int64, error) {
					own.Add(1)
					return "a waiter's", 1, nil
				})
			})
		}
		f := &rc.(*readings).flights
		for {
			f.mu.Lock()
			w := f.in[k].waiters
			f.mu.Unlock()
			if w == n {
				break
			}
			runtime.Gosched()
		}
		return func() []answer { wg.Wait(); return out }
	}
	refused := errs.E(errs.Unavailable, errs.CodeUnavailable, "refused")
	for _, budget := range []int64{0, 1_000} {
		for _, tc := range []struct {
			name   string
			cancel bool
			end    func() (any, error)
			want   any
			err    bool
			own    int32
		}{
			{name: "a reading", end: func() (any, error) { return "the first's", nil }, want: "the first's"},
			{name: "an error", end: func() (any, error) { return nil, refused }, err: true},
			{name: "a request that ended", cancel: true, end: func() (any, error) { return nil, errors.New("the read broke off") }, want: "a waiter's", own: 1},
			{name: "a panic", end: func() (any, error) { panic("broken") }, err: true},
		} {
			rc, _ := newReadings(t, budget)
			k, release := readingKey(tc.name), make(chan struct{})
			ctx, cancel := context.WithCancel(t.Context())
			first := started(ctx, rc, k, release, tc.end)
			var own atomic.Int32
			answers := waiting(t, rc, k, 4, &own)
			if tc.cancel {
				cancel()
			}
			close(release)
			<-first
			for _, a := range answers() {
				if a.v != tc.want || (a.err != nil) != tc.err {
					t.Errorf("budget %d, %s: one who waited got %v, %v", budget, tc.name, a.v, a.err)
				}
			}
			// Without a cache each who waited may find the read before its own ended, and reads itself.
			if n := own.Load(); n < tc.own || n > tc.own && budget > 0 {
				t.Errorf("budget %d, %s: those who waited read %d times, want %d", budget, tc.name, n, tc.own)
			}
			cancel()
		}
	}
}
