package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// fillFixture is a fixture whose spool holds one part and no more, every byte of it on the volume: a fill that held two parts of its
// body at once would be refused.
func fillFixture(t *testing.T) (*fixture, *Service) {
	t.Helper()
	f := newFixture(t)
	f.cfg.Spool.MaxBytes = testPart
	f.cfg.Spool.MemoryThreshold = 0
	f.cfg.Spool.MinFreeBytes = 0
	return f, f.replica()
}

// TestR_STOR_118_AFillAboveOnePartIsStaged: a remote's fill above one part passes a spool of one part into the staging object, its
// digests are those of the whole body, and its commit stores the blob and leaves neither a staging object nor a row.
func TestR_STOR_118_AFillAboveOnePartIsStaged(t *testing.T) {
	f, s := fillFixture(t)
	ctx := context.Background()
	data := random(6*testPart + 5)

	fill, err := s.StageFill(ctx, 3, bytes.NewReader(data), FillOptions{Path: "library/model/blobs/sha256:x", Declared: int64(len(data))})
	if err != nil {
		t.Fatal(err)
	}
	defer fill.Close()
	if !fill.Staged() {
		t.Fatal("a fill above one part was not staged")
	}
	d := fill.Spooled()
	if d.Readable() || d.Size != int64(len(data)) || d.SHA256 != sha256.Sum256(data) {
		t.Fatalf("the staged fill's body: readable %v, %d bytes, sha256 %x", d.Readable(), d.Size, d.SHA256)
	}
	if n := s.spool.Reserved(); n != 0 {
		t.Fatalf("the staged fill holds %d bytes of the spool", n)
	}
	if _, err := s.Get(ctx, fill.id, Scope{Addressed: 3, Binding: "library/model/blobs/sha256:x"}); errKind(err) != errs.NotFound {
		t.Fatalf("a request found the fill's session: %v", err)
	}
	if err := fill.Commit(ctx, f.commit); err != nil {
		t.Fatal(err)
	}
	if !f.stored(data) {
		t.Fatal("the stored blob is not the body")
	}
	f.nothingStaged()
	if len(f.rows.sessions) != 0 {
		t.Fatal("the row of the committed fill is left")
	}
}

// TestR_STOR_118_AFillOfOnePartStaysInTheSpool: a body of at most one part is read into the spool with every digest, as before.
func TestR_STOR_118_AFillOfOnePartStaysInTheSpool(t *testing.T) {
	f, s := fillFixture(t)
	for _, n := range []int{0, 9, testPart} {
		data := random(n)
		fill, err := s.StageFill(context.Background(), 3, bytes.NewReader(data), FillOptions{Path: "a", Declared: -1})
		if err != nil {
			t.Fatal(err)
		}
		d := fill.Spooled()
		if fill.Staged() || !d.Readable() || d.Size != int64(n) || d.SHA256 != sha256.Sum256(data) {
			t.Fatalf("%d bytes: staged %v, readable %v, %d bytes", n, fill.Staged(), d.Readable(), d.Size)
		}
		_ = fill.Close()
		if r := s.spool.Reserved(); r != 0 {
			t.Fatalf("%d bytes: %d bytes of the spool held after Close", n, r)
		}
	}
	f.nothingStaged()
	if len(f.rows.sessions) != 0 {
		t.Fatal("a fill of one part wrote a row")
	}
}

// failAfter is a body that breaks off after its bytes.
type failAfter struct{ r io.Reader }

func (b failAfter) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if errors.Is(err, io.EOF) {
		return n, io.ErrUnexpectedEOF
	}
	return n, err
}

// TestR_STOR_118_AFillThatEndsWrongLeavesNothingStaged: a staged fill that is not committed, a body shorter or longer than its
// Content-Length and a body cut by the upstream leave no staging object and no open session.
func TestR_STOR_118_AFillThatEndsWrongLeavesNothingStaged(t *testing.T) {
	data := random(4*testPart + 3)
	cases := map[string]struct {
		body     io.Reader
		declared int64
		kind     errs.Kind
	}{
		"shorter than declared": {bytes.NewReader(data), int64(len(data)) + 1, errs.UpstreamFailed},
		"longer than declared":  {bytes.NewReader(data), int64(len(data)) - 1, errs.UpstreamFailed},
		"cut by the upstream":   {failAfter{bytes.NewReader(data)}, -1, errs.Internal},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f, s := fillFixture(t)
			if _, err := s.StageFill(context.Background(), 3, c.body, FillOptions{Path: "a", Declared: c.declared}); err == nil || errKind(err) != c.kind {
				t.Fatalf("got %v, want a %v", err, c.kind)
			}
			f.nothingStaged()
			for _, o := range f.rows.sessions {
				if o.State != StateAborted {
					t.Fatalf("a session in state %v is left", o.State)
				}
			}
		})
	}
	t.Run("closed before its commit", func(t *testing.T) {
		f, s := fillFixture(t)
		fill, err := s.StageFill(context.Background(), 3, bytes.NewReader(data), FillOptions{Path: "a", Declared: -1})
		if err != nil || !fill.Staged() {
			t.Fatalf("staged %v: %v", fill != nil && fill.Staged(), err)
		}
		_ = fill.Close()
		f.nothingStaged()
		if err := fill.Commit(context.Background(), f.commit); err == nil {
			t.Fatal("a closed fill was committed")
		}
	})
}
