package items

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/errs"
)

// failingBlobs is a blob store whose every read fails with err.
type failingBlobs struct {
	Blobs
	err error
}

func (b failingBlobs) Open(context.Context, blob.Digest, int64, blob.OpenOptions) (io.ReadCloser, error) {
	return nil, b.err
}

func (failingBlobs) RecheckMissing(context.Context, blob.Digest, int64) bool { return false }

func requestContext() context.Context {
	tid, _ := trace.TraceIDFromHex("4bf92f3577b34da6a3ce929d0e0e4736")
	sid, _ := trace.SpanIDFromHex("00f067aa0ba902b7")
	return trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid}))
}

// R-STOR-055, Q-STOR-846, Q-STOR-847: a file without a readable copy is answered in one sentence of what went wrong, whose it is and
// what helps, with the request ID, and nothing of the storage's connections; the log's cause names the copies.
func TestR_STOR_055_AFileWithoutAReadableCopySaysWhy(t *testing.T) {
	ctx := requestContext()
	const ref = "(request ID 4bf92f3577b34da6a3ce929d0e0e4736)"
	it := Item{
		Digest: blob.Digest{0xab}, ContentStatus: "corrupt", CopiesRead: true,
		Copies: []blob.Copy{{Connection: "primary", State: blob.CopyCorrupt}, {Connection: "backup", State: blob.CopyMissing}},
	}

	t.Run("R-STOR-012 every copy damaged is 500 blob_unreadable whose sentence the caller reads, without Retry-After", func(t *testing.T) {
		e, _ := errs.As(ContentError(ctx, it))
		if e == nil || e.Status() != 500 || e.Code != errs.CodeBlobUnreadable || e.RetryAfter != 0 || !ContentLost(e) {
			t.Fatalf("%v", e)
		}
		p, _ := errs.ProblemOf(e, "rid", "/x")
		want := "Every stored copy of this file is damaged in Quader's storage, through no fault of the client or of an upstream; " +
			"an administrator of the installation restores it, or it is uploaded again " + ref + "."
		if p.Detail != want {
			t.Fatalf("detail %q,\nwant   %q", p.Detail, want)
		}
		if strings.Contains(p.Detail, "primary") || strings.Contains(p.Detail, "backup") {
			t.Fatalf("the answer names a connection: %q", p.Detail)
		}
		if cause := e.Err.Error(); !strings.Contains(cause, it.Digest.Hex()) || !strings.Contains(cause, "primary=corrupt backup=missing") {
			t.Fatalf("the log's cause %q", cause)
		}
	})

	t.Run("R-STOR-012 every copy missing is 503 content_unavailable with the recheck's Retry-After and the request ID", func(t *testing.T) {
		it := it
		it.ContentStatus = "missing"
		e, _ := errs.As(ContentError(ctx, it))
		if e == nil || e.Status() != 503 || e.Code != errs.CodeContentUnavailable || e.RetryAfter != blob.MissingRecheckInterval ||
			!strings.HasPrefix(e.Detail, "No stored copy of this file is in Quader's storage") || !strings.HasSuffix(e.Detail, ref+".") {
			t.Fatalf("%v", e)
		}
		if ContentError(ctx, Item{ContentStatus: "ok"}) != nil || ContentError(ctx, Item{}) != nil {
			t.Fatal("a readable file is refused")
		}
	})

	t.Run("R-STOR-055 a read whose every copy is damaged before its first byte answers blob_unreadable; one with none there content_unavailable", func(t *testing.T) {
		damaged := fmt.Errorf("%w: the object on connection primary has 3 bytes", blob.ErrCorrupt)
		s := &Store{blobs: failingBlobs{err: damaged}}
		_, err := s.Open(ctx, Item{Size: 4}, nil)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeBlobUnreadable || strings.Contains(e.Detail, "primary") || !strings.Contains(e.Detail, ref) {
			t.Fatalf("%v", err)
		}
		s.blobs = failingBlobs{err: object.ErrNotFound}
		if _, err := s.Open(ctx, Item{Size: 4}, nil); !errs.ContentLost(err) || errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("%v", err)
		}
	})
}
