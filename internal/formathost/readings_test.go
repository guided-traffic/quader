package formathost

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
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

// TestR_ARCH_033_AReadingInFlightIsReadOnce: loads of one key share one read, in a cache with a budget and in one without
// ([formattest.ReadingsInFlight]). Microseconds, readings of a word.
func TestR_ARCH_033_AReadingInFlightIsReadOnce(t *testing.T) {
	for name, budget := range map[string]int64{"kept": 1_000, "without a budget": 0} {
		t.Run("R-ARCH-033 "+name, func(t *testing.T) {
			formattest.ReadingsInFlight(t, budget > 0, func(t *testing.T) (formats.ReadingCache, func(formats.ReadingKey) int) {
				rc, _ := newReadings(t, budget)
				f := &rc.(*readings).flights
				return rc, func(k formats.ReadingKey) int {
					f.mu.Lock()
					defer f.mu.Unlock()
					if fl := f.in[k]; fl != nil {
						return fl.waiters
					}
					return 0
				}
			})
		})
	}
}
