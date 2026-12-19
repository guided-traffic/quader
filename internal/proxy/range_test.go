package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
)

// rangeBlobs is a BlobStore of one object that answers the range it is asked, and records it.
type rangeBlobs struct {
	data  []byte
	asked *object.ByteRange
}

func (b *rangeBlobs) Commit(context.Context, *blob.Spooled, blob.LinkFunc) (blob.CommitResult, error) {
	return blob.CommitResult{}, errors.New("not used")
}

func (b *rangeBlobs) Open(_ context.Context, _ blob.Digest, _ int64, o blob.OpenOptions) (io.ReadCloser, error) {
	b.asked = o.Range
	if o.Range == nil {
		return io.NopCloser(bytes.NewReader(b.data)), nil
	}
	return io.NopCloser(bytes.NewReader(b.data[o.Range.Offset : o.Range.Offset+o.Range.Length])), nil
}

func (b *rangeBlobs) RecheckMissing(context.Context, blob.Digest, int64) bool { return false }

// R-GEMS-016, ADR-763: a stored document is read by a range from the object store, so a client's tail of an append-only document costs
// its bytes and not the document's; a range outside the document is refused before the store is asked.
func TestR_GEMS_016_AStoredDocumentIsReadByARange(t *testing.T) {
	data := []byte("created_at: 2026-12-01T00:00:00Z\n---\nrack 3.2.9 0123\n")
	bs := &rangeBlobs{data: data}
	e := &Engine{o: Options{Blobs: bs, Now: time.Now}, log: slog.New(slog.DiscardHandler), throttled: map[string]time.Time{}}
	en := entry{Size: int64(len(data))}
	doc := e.storedDocument(Request{}, time.Time{}, en, CacheStatus{})
	off := int64(len(data) - 5)
	rc, err := doc.OpenRange(context.Background(), off, 5)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(got, data[off:]) {
		t.Fatalf("%q %v", got, err)
	}
	if bs.asked == nil || bs.asked.Offset != off || bs.asked.Length != 5 {
		t.Fatalf("the store was asked %+v", bs.asked)
	}
	if _, err := doc.OpenRange(context.Background(), off, 6); errs.KindOf(err) != errs.Internal {
		t.Fatalf("a range past the end: %v", err)
	}
}
