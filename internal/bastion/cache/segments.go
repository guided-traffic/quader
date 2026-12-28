package cache

import (
	"container/list"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"sync"
)

// The segments of an object without a cache key (R-BAS-032, Q-BAS-60700). The SHA-256 of a whole object says nothing about a part of
// it, so a ranged read is checked against the digests of the object's segments, which one verified read of the whole object, or the
// fill that brought it, leaves in the replica's memory. They are digests of the content address: a refill has the same ones and they
// never go stale. With a cache key the stored format authenticates its segments itself (sealed.go) and none of this is used.
const (
	// segmentBytes is the length of a segment, the buffer of a ranged read.
	segmentBytes = 256 << 10
	// segmentObjectBytes bounds the digests of one object: a larger object has longer segments.
	segmentObjectBytes = 4 << 20
	// segmentStoreBytes bounds the digests a replica holds.
	segmentStoreBytes = 16 << 20
)

// segmentLength is the length of the segments of an object of size bytes.
func segmentLength(size int64) int64 {
	n := int64(segmentBytes)
	for size > n*(segmentObjectBytes/sha256.Size) {
		n *= 2
	}
	return n
}

// segmentDigests are the SHA-256 of an object's segments, each of length bytes but the last.
type segmentDigests struct {
	size, length int64
	sums         [][sha256.Size]byte
}

func (d *segmentDigests) bytes() int64 { return int64(len(d.sums)) * sha256.Size }

// segmentHasher takes an object's bytes in order and gives its segments' digests. What it was written is verified by the caller.
type segmentHasher struct {
	d      segmentDigests
	filled int64 // the bytes of the running segment
	h      interface {
		io.Writer
		Sum(b []byte) []byte
		Reset()
	}
}

func newSegmentHasher(size int64) *segmentHasher {
	n := segmentLength(size)
	return &segmentHasher{d: segmentDigests{size: size, length: n, sums: make([][sha256.Size]byte, 0, (size+n-1)/n)}, h: sha256.New()}
}

// Write implements io.Writer; it never fails.
func (s *segmentHasher) Write(p []byte) (int, error) {
	written := len(p)
	for len(p) > 0 {
		n := min(int64(len(p)), s.d.length-s.filled)
		_, _ = s.h.Write(p[:n])
		s.filled += n
		p = p[n:]
		if s.filled == s.d.length {
			s.end()
		}
	}
	return written, nil
}

func (s *segmentHasher) end() {
	var sum [sha256.Size]byte
	s.h.Sum(sum[:0])
	s.d.sums = append(s.d.sums, sum)
	s.h.Reset()
	s.filled = 0
}

// digests ends the last segment and returns the digests; nothing is written after it.
func (s *segmentHasher) digests() *segmentDigests {
	if s.filled > 0 {
		s.end()
	}
	return &s.d
}

// segmentStore holds the segment digests of the objects ranges were read of, the least recently used dropped past max bytes, and the
// whole reads that are making some.
type segmentStore struct {
	mu        sync.Mutex
	max, held int64
	order     *list.List // of *heldSegments, the most recently used in front
	items     map[string]*list.Element
	reads     map[string]*segmentRead
}

type heldSegments struct {
	key string
	d   *segmentDigests
}

// segmentRead is a whole read in progress; d and err are set before done is closed.
type segmentRead struct {
	done chan struct{}
	d    *segmentDigests
	err  error
}

// errReadLeft ends a whole read whose caller left, or that ended without a result: a caller that waited for it reads the object itself.
var errReadLeft = errors.New("cache: the caller of a verifying read left")

func newSegmentStore(limit int64) *segmentStore {
	return &segmentStore{max: limit, order: list.New(), items: map[string]*list.Element{}, reads: map[string]*segmentRead{}}
}

// segmentKey names an object: its area and its content address.
func segmentKey(kind EntryKind, sha string) string { return string(kind) + "/" + sha }

func (s *segmentStore) get(key string) *segmentDigests {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getLocked(key)
}

func (s *segmentStore) getLocked(key string) *segmentDigests {
	el, ok := s.items[key]
	if !ok {
		return nil
	}
	s.order.MoveToFront(el)
	return el.Value.(*heldSegments).d
}

func (s *segmentStore) put(key string, d *segmentDigests) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getLocked(key) != nil {
		return // the digests of a content address are always the same
	}
	s.items[key] = s.order.PushFront(&heldSegments{key: key, d: d})
	s.held += d.bytes()
	for s.held > s.max {
		el := s.order.Back()
		h := s.order.Remove(el).(*heldSegments)
		delete(s.items, h.key)
		s.held -= h.d.bytes()
	}
}

// of returns the digests of an object: the ones held, the ones of a whole read in progress, or those read makes. Of concurrent callers
// one reads and the others wait; when that one leaves, one of the others reads.
func (s *segmentStore) of(ctx context.Context, key string, read func() (*segmentDigests, error)) (*segmentDigests, error) {
	for {
		s.mu.Lock()
		if d := s.getLocked(key); d != nil {
			s.mu.Unlock()
			return d, nil
		}
		r, running := s.reads[key]
		if !running {
			r = &segmentRead{done: make(chan struct{}), err: errReadLeft}
			s.reads[key] = r
		}
		s.mu.Unlock()
		if !running {
			return s.lead(ctx, key, r, read)
		}
		select {
		case <-r.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if !errors.Is(r.err, errReadLeft) {
			return r.d, r.err
		}
	}
}

// lead runs the whole read r for its caller and hands the result to those that wait.
func (s *segmentStore) lead(ctx context.Context, key string, r *segmentRead, read func() (*segmentDigests, error)) (*segmentDigests, error) {
	defer func() { // also after a panic of read: r then says errReadLeft
		s.mu.Lock()
		delete(s.reads, key)
		s.mu.Unlock()
		close(r.done)
	}()
	d, err := read()
	if err == nil {
		s.put(key, d)
	}
	if err == nil || ctx.Err() == nil {
		r.d, r.err = d, err
	}
	return d, err
}

// segmentsOf returns the digests of an entry's segments. Without them it reads the object whole through the verifying reader, which
// deletes the object and the entry when the bytes are not the content address's.
func (c *Cache) segmentsOf(ctx context.Context, cacheKey string, e Entry) (*segmentDigests, error) {
	return c.segments.of(ctx, segmentKey(e.Kind, e.SHA256), func() (*segmentDigests, error) {
		rc, err := c.Open(ctx, cacheKey, e)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rc.Close() }()
		h := newSegmentHasher(e.Size)
		if _, err := io.Copy(h, contextReader{ctx: ctx, Reader: rc}); err != nil {
			return nil, err
		}
		return h.digests(), nil
	})
}

// contextReader ends a read of the store when its caller left: a file on a volume does not know the context.
type contextReader struct {
	io.Reader
	ctx context.Context
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

// segmentReader reads a window of an object from the start of its first segment on and releases a segment's bytes only once its
// SHA-256 matched. A segment that does not match, or an object that ends before it, is [ErrCorrupt] and handed to onCorrupt.
type segmentReader struct {
	src       io.ReadCloser
	d         *segmentDigests
	next      int64 // the segment to read next
	skip      int64 // the bytes of the first segment before the window
	left      int64 // the bytes of the window not read yet
	onCorrupt func(error)

	buf      []byte
	off, end int
	err      error // sticky
}

// newSegmentReader reads the window [offset, end) of an object of the digests d; src starts at the segment offset lies in.
func newSegmentReader(src io.ReadCloser, d *segmentDigests, offset, end int64, onCorrupt func(error)) *segmentReader {
	return &segmentReader{
		src: src, d: d, next: offset / d.length, skip: offset % d.length, left: end - offset, onCorrupt: onCorrupt,
		buf: make([]byte, min(d.length, d.size)),
	}
}

// Read implements io.Reader.
func (r *segmentReader) Read(p []byte) (int, error) {
	if r.off == r.end {
		r.fill()
	}
	if r.off < r.end {
		n := copy(p, r.buf[r.off:r.end])
		r.off += n
		return n, nil
	}
	return 0, r.err
}

// fill reads the next segment and checks it; after it there are bytes to hand out, or err says why there are none.
func (r *segmentReader) fill() {
	if r.err != nil {
		return
	}
	if r.left == 0 {
		r.err = io.EOF
		return
	}
	seg := r.buf[:min(r.d.length, r.d.size-r.next*r.d.length)]
	for n := 0; n < len(seg); {
		m, err := r.src.Read(seg[n:])
		n += m
		switch {
		case err == nil || n == len(seg):
		case errors.Is(err, io.EOF):
			r.corrupt(fmt.Errorf("%w: the object ends at byte %d of its segment %d of %d bytes", ErrCorrupt, n, r.next, len(seg)))
			return
		default:
			r.err = err // the transfer failed: the object is not judged
			return
		}
	}
	if sha256.Sum256(seg) != r.d.sums[r.next] {
		r.corrupt(fmt.Errorf("%w: segment %d of the object is not the content address's", ErrCorrupt, r.next))
		return
	}
	n := min(int64(len(seg))-r.skip, r.left)
	r.off, r.end = int(r.skip), int(r.skip+n)
	r.left -= n
	r.skip = 0
	r.next++
}

func (r *segmentReader) corrupt(err error) {
	r.err = err
	r.onCorrupt(err)
}

// Close closes the source.
func (r *segmentReader) Close() error { return r.src.Close() }
