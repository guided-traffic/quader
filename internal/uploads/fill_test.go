package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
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

// TestR_STOR_118_AFillOfUnknownLengthAsksForRoomPartByPart: with parts of 16 bytes, a body within one part asks for no room and counts on
// its caller's share of the spool until it is closed; a longer one leaves that share and asks for two parts before anything is staged, then
// for one more before each part that has a byte. A refusal leaves neither an object nor a row.
func TestR_STOR_118_AFillOfUnknownLengthAsksForRoomPartByPart(t *testing.T) {
	full := errors.New("no room")
	for _, c := range []struct {
		name     string
		size     int
		refuseAt int // the ask that is refused, 0 for none
		asks     []int64
		rows     int // left when StageFill returns
	}{
		{"within a part", 10, 0, nil, 0},
		{"one part", testPart, 0, nil, 0},
		{"two and a half parts", 2*testPart + 8, 0, []int64{2 * testPart, 3 * testPart}, 1},
		{"three parts", 3 * testPart, 0, []int64{2 * testPart, 3 * testPart}, 1},
		{"refused at the first part", 2*testPart + 8, 1, []int64{2 * testPart}, 0},
		{"refused at the second part", 2*testPart + 8, 2, []int64{2 * testPart, 3 * testPart}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.cfg.Spool.MaxBytes, f.cfg.Spool.MaxPrincipalPercent = 4*testPart, 25 // a caller's share is one part
			f.cfg.Spool.MemoryThreshold, f.cfg.Spool.MinFreeBytes = 0, 0
			s := f.replica()
			var asks []int64
			o := FillOptions{Path: "a", Declared: -1, Caller: "alice"}
			o.Room = func(n int64) error {
				if len(asks) == 0 && (len(f.rows.sessions) != 0 || len(f.obj.Keys(blob.UploadsPrefix(f.prefix))) != 0) {
					t.Error("something was staged before the first ask")
				}
				if h, err := s.spool.HoldPart(testPart, "alice"); err != nil {
					t.Errorf("a part still counts on the caller where the fetch is asked to count it: %v", err)
				} else {
					h.Release()
				}
				if asks = append(asks, n); len(asks) == c.refuseAt {
					return full
				}
				return nil
			}
			data := random(c.size)
			fill, err := s.StageFill(context.Background(), 3, bytes.NewReader(data), o)
			if (c.refuseAt > 0) != errors.Is(err, full) || !slices.Equal(asks, c.asks) || len(f.rows.sessions) != c.rows {
				t.Fatalf("%v, asked for %v with %d rows; want %v, %d", err, asks, len(f.rows.sessions), c.asks, c.rows)
			}
			if err == nil {
				if fill.Staged() != (c.rows > 0) || fill.Spooled().SHA256 != sha256.Sum256(data) {
					t.Fatalf("staged %v, or another digest than the body's", fill.Staged())
				}
				if !fill.Staged() {
					heldBy(t, s, "alice")
				}
				_ = fill.Close()
			}
			f.nothingStaged()
			if n := s.spool.Reserved(); n != 0 {
				t.Fatalf("%d bytes of the spool are held after the end", n)
			}
		})
	}
}

// TestR_STOR_004_ThePartsOfAStagedFillAreHeldAsFetched reads what the spool holds by kind before every byte of a body of two and a half parts.
func TestR_STOR_004_ThePartsOfAStagedFillAreHeldAsFetched(t *testing.T) {
	f := newFixture(t)
	f.cfg.Spool.MemoryThreshold, f.cfg.Spool.MinFreeBytes = 0, 0
	s := f.replica()
	cfg := f.cfg.Spool
	cfg.Dir = t.TempDir()
	m := observability.NewMetrics("packages")
	var err error
	if s.spool, err = blob.NewSpool(cfg, blob.WithSpoolRoom(blob.NewSpoolMetrics(m))); err != nil {
		t.Fatal(err)
	}
	data := random(2*testPart + 8)
	seen := 0
	body := readerFunc(func(p []byte) (int, error) {
		if held := heldKinds(t, m); held["upload"] != 0 || held["fetch"] != float64(s.spool.Reserved()) {
			t.Errorf("the spool holds %v of a fill's %d bytes", held, s.spool.Reserved())
		} else if held["fetch"] > 0 {
			seen++
		}
		if len(data) == 0 {
			return 0, io.EOF
		}
		p[0], data = data[0], data[1:]
		return 1, nil
	})
	fill, err := s.StageFill(context.Background(), 3, body, FillOptions{Path: "a", Declared: -1, Caller: "alice"})
	if err != nil || !fill.Staged() {
		t.Fatalf("no staged fill: %v", err)
	}
	_ = fill.Close()
	if seen <= testPart {
		t.Fatalf("a part was held before %d bytes only, want both the first and a later one", seen)
	}
}

// readerFunc is a body whose reads are the function's.
type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// heldKinds is quader_spool_used_bytes by its label kind.
func heldKinds(t *testing.T, m *observability.Metrics) map[string]float64 {
	t.Helper()
	fs, err := m.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, f := range fs {
		if f.GetName() != "quader_spool_used_bytes" {
			continue
		}
		for _, s := range f.GetMetric() {
			out[s.GetLabel()[0].GetValue()] = s.GetGauge().GetValue()
		}
	}
	return out
}

// heldBy checks that the spool counts what it holds on caller: a second body of the caller's beyond its share is refused for it.
func heldBy(t *testing.T, s *Service, caller string) {
	t.Helper()
	_, err := s.spool.IngestSegment(context.Background(), nil, bytes.NewReader(random(testPart)), testPart, blob.SegmentOptions{Caller: caller})
	if !errors.Is(err, blob.ErrSpoolShare) {
		t.Fatalf("a second body of %s's: %v, want its share refused", caller, err)
	}
}
