package uploads

import (
	"bytes"
	"context"
	"crypto/md5"  //nolint:gosec // a digest of the protocols
	"crypto/sha1" //nolint:gosec // a digest of the protocols
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

const stagePath = "library/model/blobs/sha256:x"

func stageOptions(data []byte) FillOptions {
	return FillOptions{Path: stagePath, Declared: int64(len(data)), Facts: &StageFacts{Source: "s", ETag: `"v1"`, Length: int64(len(data))}}
}

// cutAfter stages data on s until the upstream breaks off after n bytes, and returns what the cut kept.
func cutAfter(t *testing.T, s *Service, data []byte, n int, o FillOptions) int64 {
	t.Helper()
	_, err := s.StageFill(context.Background(), 3, failAfter{bytes.NewReader(data[:n])}, o)
	var cut *CutError
	if !errors.As(err, &cut) || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("a cut fill answered %v, want the upstream's error in a CutError", err)
	}
	return cut.Kept
}

// theStage is the one stage of the item, which must hold want bytes.
func theStage(t *testing.T, s *Service, want int64) Stage {
	t.Helper()
	found, err := s.FindStages(context.Background(), 3, stagePath)
	if err != nil || len(found) != 1 || found[0].Received != want {
		t.Fatalf("stages %+v (%v), want one of %d bytes", found, err, want)
	}
	return found[0]
}

func claimed(t *testing.T, s *Service, st Stage) Stage {
	t.Helper()
	st, ok, err := s.ClaimStage(context.Background(), st)
	if err != nil || !ok {
		t.Fatalf("the stage was not claimed: %v", err)
	}
	return st
}

// TestR_STOR_118_ACutFillContinuesAtItsPartBoundary: a fill cut in its third part keeps two; a fill on another replica reads the rest
// behind them, and all four digests are the whole file's, so every state round-trips at the boundary. The commit leaves nothing staged.
func TestR_STOR_118_ACutFillContinuesAtItsPartBoundary(t *testing.T) {
	f, s := fillFixture(t)
	ctx := context.Background()
	data := random(4*testPart + 5)
	if kept := cutAfter(t, s, data, 2*testPart+9, stageOptions(data)); kept != 2*testPart {
		t.Fatalf("the cut kept %d bytes, want two parts", kept)
	}
	other := f.replica()
	st := claimed(t, other, theStage(t, other, 2*testPart))
	var recorded int64
	o := stageOptions(data)
	o.Recorded = func(n int64) { recorded += n }
	fill, err := other.ContinueStage(ctx, st, bytes.NewReader(data[st.Received:]), o)
	if err != nil {
		t.Fatal(err)
	}
	defer fill.Close()
	want := blob.Digests{
		Size: int64(len(data)), SHA256: sha256.Sum256(data), SHA512: sha512.Sum512(data),
		SHA1: sha1.Sum(data), MD5: md5.Sum(data), //nolint:gosec // digests of the protocols
	}
	if got := fill.Spooled().Digests; got != want {
		t.Fatalf("the digests of the continued fill are %+v, want the whole file's %+v", got, want)
	}
	if recorded != 2*testPart {
		t.Fatalf("%d bytes were reported as recorded, want the two parts of this fill", recorded)
	}
	if err := fill.Commit(ctx, f.commit); err != nil {
		t.Fatal(err)
	}
	if !f.stored(data) {
		t.Fatal("the stored blob is not the file")
	}
	f.nothingStaged()
}

// TestR_STOR_118_OneFillLeadsAStage: a stage whose filler was killed is another fill's when the lease has ended and not before; the one
// that comes back writes nothing more; a stage past its age takes no fill.
func TestR_STOR_118_OneFillLeadsAStage(t *testing.T) {
	f, s := fillFixture(t)
	ctx := context.Background()
	data := random(4 * testPart)
	cutAfter(t, s, data, 2*testPart, stageOptions(data))
	first := claimed(t, s, theStage(t, s, 2*testPart)) // this filler is killed: nothing gives its claim back
	if st := theStage(t, s, 2*testPart); st.Claimed != f.cfg.Uploads.WriterLease {
		t.Fatalf("the claim runs %v, want the lease", st.Claimed)
	}
	f.rows.advance(f.cfg.Uploads.WriterLease - time.Second)
	if _, ok, err := s.ClaimStage(ctx, theStage(t, s, 2*testPart)); ok || err != nil {
		t.Fatalf("a second fill claimed the stage before the lease ended: %v", err)
	}
	f.rows.advance(2 * time.Second)
	second := claimed(t, s, theStage(t, s, 2*testPart))
	if _, err := s.ContinueStage(ctx, first, bytes.NewReader(data[2*testPart:]), stageOptions(data)); errKind(err) != errs.Unavailable {
		t.Fatalf("the replaced filler went on: %v", err)
	}
	s.ReleaseStage(ctx, second)
	theStage(t, s, 2*testPart)

	f.rows.advance(s.StageMaxAge())
	st := theStage(t, s, 2*testPart)
	if _, ok, _ := s.ClaimStage(ctx, st); ok || st.Age < s.StageMaxAge() {
		t.Fatalf("a stage of age %v was claimed", st.Age)
	}
	s.DropStage(ctx, st)
	f.nothingStaged()
}

// TestR_STOR_118_WhatACutKeeps: a fill told to stop ends at the next part boundary; a body that ends short keeps its parts and not its
// tail; a body longer than announced, one refused for its size and a cut before the first part leave nothing.
func TestR_STOR_118_WhatACutKeeps(t *testing.T) {
	data := random(3*testPart + 5)
	refused := errors.New("too large")
	cases := map[string]struct {
		body io.Reader
		edit func(*FillOptions)
		kept int64
	}{
		"stopped":            {bytes.NewReader(data), func(o *FillOptions) { o.Stop = func() bool { return true } }, testPart},
		"shorter":            {bytes.NewReader(data[:2*testPart+3]), nil, 2 * testPart},
		"longer":             {bytes.NewReader(append(bytes.Clone(data), 1)), nil, 0},
		"refused":            {io.MultiReader(bytes.NewReader(data[:2*testPart]), failWith{refused}), nil, 0},
		"without a part yet": {failAfter{bytes.NewReader(data[:testPart-1])}, nil, 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f, s := fillFixture(t)
			o := stageOptions(data)
			o.Refused = func(err error) bool { return errors.Is(err, refused) }
			if c.edit != nil {
				c.edit(&o)
			}
			_, err := s.StageFill(context.Background(), 3, c.body, o)
			var cut *CutError
			if err == nil || errors.As(err, &cut) != (c.kept > 0) {
				t.Fatalf("got %v, want a CutError: %v", err, c.kept > 0)
			}
			if c.kept == 0 {
				f.nothingStaged()
				return
			}
			st := theStage(t, s, c.kept)
			if name == "stopped" && !errors.Is(err, ErrStopped) {
				t.Fatalf("a stopped fill answered %v", err)
			}
			s.DropStage(context.Background(), st)
			f.nothingStaged()
		})
	}
}

type failWith struct{ err error }

func (r failWith) Read([]byte) (int, error) { return 0, r.err }

// TestR_STOR_118_ACutCommitIsFinishedWithoutTheUpstream: a fetch that ends while its fill is committed keeps a stage of every byte, which
// the next fill commits with no body to read.
func TestR_STOR_118_ACutCommitIsFinishedWithoutTheUpstream(t *testing.T) {
	f, s := fillFixture(t)
	data := random(2*testPart + 5)
	fill, err := s.StageFill(context.Background(), 3, bytes.NewReader(data), stageOptions(data))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	err = fill.Commit(ctx, func(ctx context.Context, _ *blob.Spooled, _ func(context.Context, meta.Tx, int64) error) error {
		cancel()
		return ctx.Err()
	})
	if err == nil {
		t.Fatal("the cut commit succeeded")
	}
	_ = fill.Close()
	st := claimed(t, s, theStage(t, s, int64(len(data))))
	if !st.Whole {
		t.Fatalf("the stage is not whole: %+v", st)
	}
	fill, err = s.ContinueStage(context.Background(), st, failWith{errors.New("read")}, stageOptions(data))
	if err != nil {
		t.Fatal(err)
	}
	if fill.Spooled().SHA256 != sha256.Sum256(data) {
		t.Fatal("the digest of the stage is not the file's")
	}
	if err := fill.Commit(context.Background(), f.commit); err != nil {
		t.Fatal(err)
	}
	if !f.stored(data) {
		t.Fatal("the stored blob is not the file")
	}
	f.nothingStaged()
}
