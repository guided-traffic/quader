package proxy

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"runtime"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// generated is a stored object of size bytes that is made while it is read, so that nothing holds it whole.
type generated struct {
	size, off int64
	fail      error // returned once the first half was read
	closed    bool
}

func (g *generated) Read(p []byte) (int, error) {
	if g.off >= g.size {
		return 0, io.EOF
	}
	if g.fail != nil && g.off >= g.size/2 {
		return 0, g.fail
	}
	n := min(int64(len(p)), g.size-g.off)
	for i := range n {
		p[i] = byte((g.off + i) * 31 % 251)
	}
	g.off += n
	return int(n), nil
}

func (g *generated) Close() error { g.closed = true; return nil }

// generatedBlobs is a BlobStore whose one object is a [generated] one.
type generatedBlobs struct {
	size  int64
	fail  error
	open  *generated
	asked blob.Digest
}

func (b *generatedBlobs) Commit(context.Context, *blob.Spooled, blob.LinkFunc) (blob.CommitResult, error) {
	return blob.CommitResult{}, errors.New("not used")
}

func (b *generatedBlobs) Open(_ context.Context, d blob.Digest, size int64, _ blob.OpenOptions) (io.ReadCloser, error) {
	b.asked = d
	b.open = &generated{size: size, fail: b.fail}
	return b.open, nil
}

func (b *generatedBlobs) RecheckMissing(context.Context, blob.Digest, int64) bool { return false }

// digestOf is the SHA-256 of what a [generated] object of size bytes holds.
func digestOf(size int64) [32]byte {
	h := sha256.New()
	_, _ = io.Copy(h, &generated{size: size})
	return [32]byte(h.Sum(nil))
}

// R-CONDA-013, R-ARCH-008: a stored document is read as a stream by Open, beside Bytes. A document of 3 MB streams to its digest
// without being held whole; a read that breaks after the first byte fails with the stored object's error; a lost object is 503
// content_unavailable before the first byte and, outside the request path, is not filled again.
func TestR_CONDA_013_AStoredDocumentIsReadAsAStream(t *testing.T) {
	const size = 3 << 20
	en := entry{Digest: digestOf(size), Size: size}
	newEngine := func(bs BlobStore) *Engine {
		e := &Engine{o: Options{Blobs: bs}, log: slog.New(slog.DiscardHandler), throttled: map[string]time.Time{}}
		e.o.Now = time.Now
		return e
	}

	t.Run("a document of 3 MB streams to its digest and is never held whole", func(t *testing.T) {
		bs := &generatedBlobs{size: size}
		e := newEngine(bs)
		h := sha256.New()
		buf := make([]byte, 32<<10)
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		rc, err := e.storedDocument(Request{}, time.Time{}, en, CacheStatus{}).Open(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.CopyBuffer(h, rc, buf)
		if err != nil || n != size {
			t.Fatalf("read %d bytes: %v", n, err)
		}
		runtime.ReadMemStats(&after)
		if err := rc.Close(); err != nil || !bs.open.closed {
			t.Fatalf("the object was not closed: %v", err)
		}
		if [32]byte(h.Sum(nil)) != en.Digest || bs.asked != blob.Digest(en.Digest) {
			t.Fatal("the stream is not the stored document")
		}
		if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
			t.Fatalf("streaming a document of %d bytes allocated %d bytes", size, grew)
		}
	})

	t.Run("the document has the upstream's validators of the stored copy", func(t *testing.T) {
		dated := en
		dated.ETag, dated.LastModified = `"1"`, time.Unix(1, 0)
		if d := newEngine(&generatedBlobs{size: size}).document(dated, CacheStatus{}); d.ETag != dated.ETag || !d.LastModified.Equal(dated.LastModified) {
			t.Errorf("ETag %q, Last-Modified %v", d.ETag, d.LastModified)
		}
	})

	t.Run("a read that breaks after the first byte fails with the stored object's error", func(t *testing.T) {
		e := newEngine(&generatedBlobs{size: size, fail: blob.ErrCorrupt})
		rc, err := e.document(en, CacheStatus{}).Open(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rc.Close() }()
		n, err := io.Copy(io.Discard, rc)
		if ee, ok := errs.As(err); !ok || ee.Code != errs.CodeContentUnavailable || n != size/2 {
			t.Fatalf("after %d bytes: %v", n, err)
		}
	})

	t.Run("a lost object is 503 content_unavailable before the first byte", func(t *testing.T) {
		bs := &lostBlobs{err: object.ErrNotFound}
		e := newEngine(bs)
		for _, rq := range []Request{{Mode: CacheView}, {Mode: OnlyIfCached}} {
			rc, err := e.storedDocument(rq, time.Time{}, en, CacheStatus{}).Open(context.Background())
			if ee, ok := errs.As(err); !ok || rc != nil || ee.Status() != 503 || ee.Code != errs.CodeContentUnavailable {
				t.Fatalf("mode %d: %v", rq.Mode, err)
			}
		}
		// Under the refill of its own digest the object is not filled again (the request path's refill needs a database).
		ctx := context.WithValue(context.Background(), refillKey{}, en.Digest)
		if _, err := e.storedDocument(Request{}, time.Time{}, en, CacheStatus{}).Open(ctx); !items.ContentLost(err) {
			t.Fatalf("under its own refill: %v", err)
		}
		if bs.opens != 3 {
			t.Fatalf("the object store was asked %d times", bs.opens)
		}
	})
}
