package cache

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"

	"github.com/guided-traffic/quader/internal/config"
)

// rangeRig is a cache on a volume without a cache key that keeps one artifact of 700 KiB under /range: three segments, the last short.
// The store counts its reads.
func rangeRig(t *testing.T) (*rig, *readCount, []byte, Entry) {
	t.Helper()
	r := newRig(t, func(c *config.BastionCache) { c.MaxObjectBytes, c.MaxBytes, c.DocumentsMaxBytes = 2*mib, 4*mib, mib })
	data := payload(15, 700*kib)
	reads := &readCount{store: r.back.s, sha: digest(data)}
	r.back.s = reads
	r.fillObject(EntryArtifact, data)
	e := r.entry(EntryArtifact, data)
	if err := r.StoreEntry(context.Background(), "/range", e); err != nil {
		t.Fatal(err)
	}
	return r, reads, data, e
}

// readCount counts the whole reads of the object sha and the reads of a part of it. hold, when set, is waited for by a whole read.
type readCount struct {
	store
	sha          string
	whole, parts atomic.Int64
	hold         chan struct{}
}

func (s *readCount) get(ctx context.Context, key string, offset, length int64) (io.ReadCloser, int64, error) {
	if base(key) != s.sha {
		return s.store.get(ctx, key, offset, length)
	}
	if offset != 0 || length >= 0 {
		s.parts.Add(1)
		return s.store.get(ctx, key, offset, length)
	}
	s.whole.Add(1)
	if s.hold != nil {
		select {
		case <-s.hold:
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}
	return s.store.get(ctx, key, offset, length)
}

// replaceObject overwrites the stored bytes of e in place.
func (r *rig) replaceObject(e Entry, data []byte) {
	r.t.Helper()
	if err := os.WriteFile(r.objectPath(e.Kind, e.SHA256), data, 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// changed is data with its byte at off changed.
func changed(data []byte, off int) []byte {
	out := bytes.Clone(data)
	out[off] ^= 0xff
	return out
}

// TestR_BAS_032_ARangeOfAReplacedObjectIsRefused: no byte of an object replaced in the store leaves by a ranged read, whether it was
// replaced before the first ranged read or after one, and whether the change lies in the window's first segment or in a later one. The
// object and the entry are deleted and counted. Unit tier, milliseconds; one object of 700 KiB.
func TestR_BAS_032_ARangeOfAReplacedObjectIsRefused(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		readBefore bool
		at         int   // the changed byte
		off, n     int64 // the window
		released   int64 // the bytes of the window that leave
	}{
		"before the first ranged read":                    {at: 300 * kib, off: 300 * kib, n: 10},
		"before the first, outside the window":            {at: 699 * kib, off: 0, n: 10},
		"after one, in the window's first segment":        {readBefore: true, at: 300 * kib, off: 260 * kib, n: 10},
		"after one, in a later segment of the window":     {readBefore: true, at: 699 * kib, off: 100, n: 700*kib - 100, released: 512*kib - 100},
		"after one, in the window's segment, not in it":   {readBefore: true, at: 256 * kib, off: 500 * kib, n: 1},
		"after one, in the last segment, shorter than it": {readBefore: true, at: 700*kib - 1, off: 600 * kib, n: 5},
	} {
		t.Run(name, func(t *testing.T) {
			r, _, data, e := rangeRig(t)
			if c.readBefore {
				rc, err := r.OpenRange(ctx, "/range", e, 5, 5)
				if err != nil || !bytes.Equal(readAllT(t, rc), data[5:10]) {
					t.Fatalf("the read before: %v", err)
				}
			}
			r.replaceObject(e, changed(data, c.at))
			rc, err := r.OpenRange(ctx, "/range", e, c.off, c.n)
			var got []byte
			if err == nil {
				got, err = io.ReadAll(rc)
				_ = rc.Close()
			} else if c.released > 0 {
				t.Fatalf("refused before its good segments: %v", err)
			}
			if !errors.Is(err, ErrCorrupt) || !bytes.Equal(got, data[c.off:c.off+c.released]) {
				t.Fatalf("%d bytes left, want the %d good ones; %v", len(got), c.released, err)
			}
			if n := val(t, r.m.CacheCorrupt); n != 1 {
				t.Errorf("corrupt counter %v", n)
			}
			if _, err := r.Backend().HeadObject(ctx, e.SHA256); !errors.Is(err, ErrNotFound) {
				t.Errorf("the object was kept: %v", err)
			}
			if _, err := r.Backend().GetEntry(ctx, KeyHash("/range")); !errors.Is(err, ErrNotFound) {
				t.Errorf("the entry was kept: %v", err)
			}
		})
	}
}

// TestR_BAS_032_TheFirstRangeReadsTheObjectWholeAndLaterOnesTheirSegments: every window yields its bytes; the first ranged read of an
// object reads it whole once, the later ones their segments alone, and after a fill made for ranges none reads it whole. Unit tier,
// milliseconds; one object of 700 KiB.
func TestR_BAS_032_TheFirstRangeReadsTheObjectWholeAndLaterOnesTheirSegments(t *testing.T) {
	ctx := context.Background()
	r, reads, data, e := rangeRig(t)
	size := int64(len(data))
	windows := []struct{ off, n int64 }{
		{100, 50}, {0, 1}, {256*kib - 1, 2}, {256 * kib, 256 * kib}, {0, size}, {0, -1}, {600 * kib, -1}, {size - 1, 50}, {size, 5}, {size + 9, -1}, {7, 0},
	}
	check := func() {
		t.Helper()
		for _, w := range windows {
			rc, err := r.OpenRange(ctx, "/range", e, w.off, w.n)
			if err != nil {
				t.Fatalf("range %d,%d: %v", w.off, w.n, err)
			}
			from, to := min(w.off, size), size
			if w.n >= 0 {
				to = min(from+w.n, size)
			}
			if got := readAllT(t, rc); !bytes.Equal(got, data[from:to]) {
				t.Errorf("range %d,%d: %d bytes, want %d", w.off, w.n, len(got), to-from)
			}
		}
	}
	check()
	if n := reads.whole.Load(); n != 1 {
		t.Fatalf("%d whole reads, want one for the first range", n)
	}
	if n := reads.parts.Load(); n != 8 {
		t.Fatalf("%d reads of segments, want one for each of the 8 windows that hold a byte", n)
	}
	if _, err := r.OpenRange(ctx, "/range", e, -1, 5); !errors.Is(err, ErrInvalid) {
		t.Errorf("a range before the start: %v", err)
	}

	r.segments = newSegmentStore(segmentStoreBytes) // a replica that has read nothing yet
	f, err := r.NewFill(EntryArtifact, size)
	if err != nil {
		t.Fatal(err)
	}
	f.ForRanges()
	for rest := data; len(rest) > 0; { // pieces that meet no segment's end
		n := min(len(rest), 100_003)
		if _, err := f.Write(rest[:n]); err != nil {
			t.Fatal(err)
		}
		rest = rest[n:]
	}
	if err := f.Commit(ctx, e.SHA256); err != nil {
		t.Fatal(err)
	}
	check()
	if n := reads.whole.Load(); n != 1 {
		t.Fatalf("%d whole reads after a fill made for ranges", n-1)
	}
}

// TestR_BAS_032_ConcurrentFirstRangesShareOneWholeRead: ranged reads that find an object unread wait for the one whole read; when its
// caller leaves, a waiting one starts it again and is served. Unit tier, milliseconds; one object of 700 KiB.
func TestR_BAS_032_ConcurrentFirstRangesShareOneWholeRead(t *testing.T) {
	for name, leaves := range map[string]bool{"the reader stays": false, "the reader leaves": true} {
		t.Run(name, func(t *testing.T) {
			r, reads, data, e := rangeRig(t)
			synctest.Test(t, func(t *testing.T) {
				reads.hold = make(chan struct{})
				first, leave := context.WithCancel(t.Context())
				defer leave()
				read := func(ctx context.Context, out chan<- error) {
					rc, err := r.OpenRange(ctx, "/range", e, 10, 10)
					if err == nil && !bytes.Equal(readAllT(t, rc), data[10:20]) {
						err = errors.New("other bytes")
					}
					out <- err
				}
				led, waited := make(chan error, 1), make(chan error, 4)
				go read(first, led)
				synctest.Wait()
				for range cap(waited) {
					go read(t.Context(), waited)
				}
				synctest.Wait()
				if n := reads.whole.Load(); n != 1 {
					t.Fatalf("%d whole reads at once", n)
				}
				want := int64(1)
				if leaves {
					leave()
					if err := <-led; !errors.Is(err, context.Canceled) {
						t.Fatalf("the reader that left: %v", err)
					}
					want = 2
					synctest.Wait()
				}
				close(reads.hold)
				if !leaves {
					if err := <-led; err != nil {
						t.Fatal(err)
					}
				}
				for range cap(waited) {
					if err := <-waited; err != nil {
						t.Fatal(err)
					}
				}
				if n := reads.whole.Load(); n != want {
					t.Fatalf("%d whole reads, want %d", n, want)
				}
			})
		})
	}
}

// TestR_BAS_032_ASegmentReaderTellsAShortObjectFromAFailedTransfer: an object that ends before its segment is corrupt; a read that
// breaks off is the transfer's failure and judges nothing. Unit tier, microseconds; one segment of 1,000 bytes.
func TestR_BAS_032_ASegmentReaderTellsAShortObjectFromAFailedTransfer(t *testing.T) {
	data := payload(16, 1000)
	h := newSegmentHasher(1000)
	_, _ = h.Write(data)
	boom := errors.New("connection reset")
	for name, c := range map[string]struct {
		src    io.Reader
		want   error
		judged int
	}{
		"whole":           {bytes.NewReader(data), nil, 0},
		"byte by byte":    {iotest.OneByteReader(bytes.NewReader(data)), nil, 0},
		"short":           {bytes.NewReader(data[:999]), ErrCorrupt, 1},
		"a failed read":   {io.MultiReader(bytes.NewReader(data[:500]), iotest.ErrReader(boom)), boom, 0},
		"a cut transport": {io.MultiReader(bytes.NewReader(data[:500]), iotest.ErrReader(io.ErrUnexpectedEOF)), io.ErrUnexpectedEOF, 0},
	} {
		judged := 0
		r := newSegmentReader(io.NopCloser(c.src), h.digests(), 0, 1000, func(error) { judged++ })
		got, err := io.ReadAll(r)
		if !errors.Is(err, c.want) || judged != c.judged || (c.want == nil) != bytes.Equal(got, data) || (c.want != nil && len(got) != 0) {
			t.Errorf("%s: %d bytes, %v, judged %d times", name, len(got), err, judged)
		}
	}
}

// TestR_BAS_032_TheSegmentDigestsOfAReplicaAreBounded: an object's digests fit in 4 MiB whatever its size, and the least recently used
// object's go once the replica's bound is passed. Unit tier, microseconds; no object.
func TestR_BAS_032_TheSegmentDigestsOfAReplicaAreBounded(t *testing.T) {
	const gib = 1 << 30
	for size, want := range map[int64]int64{0: 256 * kib, 700 * kib: 256 * kib, 32 * gib: 256 * kib, 32*gib + 1: 512 * kib, 100 * gib: mib} {
		if got := segmentLength(size); got != want {
			t.Errorf("an object of %d bytes has segments of %d, want %d", size, got, want)
		}
	}
	s := newSegmentStore(3 * 32)
	one := func() *segmentDigests { return &segmentDigests{sums: make([][32]byte, 1)} }
	for _, k := range []string{"a", "b", "c"} {
		s.put(k, one())
	}
	if s.get("a") == nil {
		t.Fatal("a is gone within the bound")
	}
	s.put("a", one()) // again, as a refill does
	s.put("d", one())
	if s.get("b") != nil || s.get("a") == nil || s.get("c") == nil || s.get("d") == nil || s.held != 3*32 {
		t.Fatalf("the least recently used went not: %d bytes held", s.held)
	}
}
