package blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

// What one caller holds of the spool by uploading, by leading a fetch and by reading a file that arrives is one figure (R-STOR-004,
// H-14). Bodies of 2 KiB in a spool of 10 KiB whose share is 5 KiB; every body goes to a spool file.

const shareBody = 2 << 10

func shareSpool(t *testing.T) *Spool {
	return newSpool(t, func(c *config.StorageSpool) { c.MaxBytes = 10 << 10; c.MaxPrincipalPercent = 50; c.MemoryThreshold = 0 })
}

// spooled ingests a body of n bytes for caller and returns it with its arrival.
func spooled(t *testing.T, s *Spool, caller string, n int64) (*Spooled, *Arrival) {
	t.Helper()
	var a *Arrival
	sp, err := s.Ingest(context.Background(), bytes.NewReader(data(int(n))), IngestOptions{ContentLength: n, Caller: caller, Fill: true, Arriving: func(got *Arrival) { a = got }})
	if err != nil {
		t.Fatal(err)
	}
	return sp, a
}

func wantHeld(t *testing.T, s *Spool, when string, budget int64, callers map[string]int64) {
	t.Helper()
	if s.Reserved() != budget {
		t.Errorf("%s: %d bytes of the budget are reserved, want %d", when, s.Reserved(), budget)
	}
	if len(s.byCaller) != len(callers) {
		t.Errorf("%s: the callers hold %v, want %v", when, s.byCaller, callers)
	}
	for c, n := range callers {
		if s.byCaller[c] != n {
			t.Errorf("%s: %s holds %d bytes of its share, want %d", when, c, s.byCaller[c], n)
		}
	}
}

func TestR_STOR_004_AReaderOfAnArrivingBodyPaysForItFromItsOwnShare(t *testing.T) {
	const n = shareBody
	s := shareSpool(t)
	file, a := spooled(t, s, "alice", n)
	for _, reader := range []string{"bob", "bob", "alice", ""} {
		if !a.Retain(reader) {
			t.Fatalf("the reader %q, within its share, did not get the body", reader)
		}
	}
	wantHeld(t, s, "with the leader's own reader, two of bob's and one of nobody", n, map[string]int64{"alice": n, "bob": n})

	upload, _ := spooled(t, s, "bob", n)
	other, b := spooled(t, s, "carol", n)
	if b.Retain("bob") {
		t.Fatal("a reader beyond its share holds the body")
	}
	wantHeld(t, s, "after a refused reader", 3*n, map[string]int64{"alice": n, "bob": 2 * n, "carol": n})
	_ = upload.Close()
	if !b.Retain("bob") {
		t.Fatal("a reader whose upload has ended did not get the body")
	}
	_ = b.Release("bob")
	_ = other.Close()

	_ = a.Release("alice")
	_ = file.Close()
	wantHeld(t, s, "after the leader's fetch, while bob reads on", n, map[string]int64{"bob": n})
	_ = a.Release("bob")
	wantHeld(t, s, "after one of bob's readers", n, map[string]int64{"bob": n})
	_ = a.Release("bob")
	wantHeld(t, s, "after the last reader that pays", n, nil)
	_ = a.Release("")
	wantHeld(t, s, "after the last reader", 0, nil)

	file, a = spooled(t, s, "alice", n)
	if !a.Retain("alice") {
		t.Fatal("the leader did not get its own body")
	}
	_ = file.Close()
	wantHeld(t, s, "after the fetch, while its leader reads on", n, map[string]int64{"alice": n})
	_ = a.Release("alice")
	wantHeld(t, s, "after the leader's reader", 0, nil)
}

func TestR_STOR_004_ACallerThatHoldsNothingIsAdmittedForOneBodyAboveItsShare(t *testing.T) {
	const above = 6 << 10
	s := shareSpool(t)
	file, a := spooled(t, s, "alice", above)
	if _, err := s.Ingest(context.Background(), strings.NewReader("x"), IngestOptions{ContentLength: 1, Caller: "alice"}); !errors.Is(err, ErrSpoolShare) {
		t.Fatalf("a further body beside one above the share: %v, want the refusal of the share", err)
	}
	if !a.Retain("bob") {
		t.Fatal("a reader that holds nothing did not get a body above its share")
	}
	_ = a.Release("bob")
	_ = file.Close()
	wantHeld(t, s, "at the end", 0, nil)

	// A body of no announced length grows past the share while it is the caller's only one, and not beside another.
	grow := func() error {
		sp, err := s.Ingest(context.Background(), io.MultiReader(bytes.NewReader(data(4<<10)), bytes.NewReader(data(2<<10))), IngestOptions{ContentLength: -1, Caller: "alice"})
		_ = sp.Close()
		return err
	}
	if err := grow(); err != nil {
		t.Fatalf("a growing body above the share: %v", err)
	}
	beside, _ := spooled(t, s, "alice", shareBody)
	if err := grow(); !errors.Is(err, ErrSpoolShare) {
		t.Fatalf("a growing body beside another: %v, want the refusal of the share", err)
	}
	_ = beside.Close()
	wantHeld(t, s, "after the growing bodies", 0, nil)
}

// A body kept in memory takes no room of the spool and counts on nobody.
func TestR_STOR_004_ABodyInMemoryCountsOnNoShare(t *testing.T) {
	s := newSpool(t, func(c *config.StorageSpool) {
		c.MaxBytes = 10 << 10
		c.MaxPrincipalPercent = 50
		c.MemoryThreshold = 4 << 10
	})
	file, a := spooled(t, s, "alice", shareBody)
	if !a.Retain("bob") {
		t.Fatal("the reader did not get the body")
	}
	wantHeld(t, s, "a body in memory", 0, nil)
	_ = a.Release("bob")
	_ = file.Close()
	wantHeld(t, s, "at the end", 0, nil)
}

// The part of a staged fill counts on its caller for as long as it is held, whatever lies in the budget meanwhile.
func TestR_STOR_004_ThePartOfAStagedFillIsHeldOnItsCallersShare(t *testing.T) {
	const n = shareBody
	s := shareSpool(t)
	hold := func(size int64, caller string) *PartHold {
		t.Helper()
		h, err := s.HoldPart(size, caller)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	first := hold(n, "alice")
	w := window(t, s, 100*n, 0, n, "alice")
	retain(t, w, "bob")
	if !s.PartFits(n, "alice") {
		t.Fatal("a look at the room does not count the window that gives way to a part")
	}
	wantHeld(t, s, "after the look", n, map[string]int64{"alice": 2 * n, "bob": n})
	second := hold(n, "alice") // takes the window back from her alone
	wantHeld(t, s, "with two parts", n, map[string]int64{"alice": 2 * n, "bob": n})
	if _, err := s.HoldPart(n, "alice"); !errors.Is(err, ErrSpoolShare) {
		t.Fatalf("a part beyond the share: %v", err)
	}
	if s.PartFits(n, "alice") || !s.PartFits(n, "bob") || !s.PartFits(n, "") {
		t.Fatal("a look at the room says otherwise than the part finds it")
	}
	third := s.KeepPart(n, "alice")
	wantHeld(t, s, "with a part no share refuses", n, map[string]int64{"alice": 3 * n, "bob": n})
	for _, h := range []*PartHold{first, first, second, third, hold(n, ""), s.KeepPart(n, "")} {
		h.Release()
	}
	_ = w.Release("bob")
	_ = w.Close()

	// The window of the same file is one body with its part, however small the share.
	part := hold(n, "alice")
	own, err := s.Window(100*n, 0, 2*n, "alice", part.Bytes())
	if err != nil {
		t.Fatalf("the window beside the file's own part: %v", err)
	}
	_ = own.Close()
	part.Release()

	left, _ := spooled(t, s, "alice", n)
	left.LeaveShare()
	wantHeld(t, s, "with a body that left its caller's share", n, map[string]int64{})
	_ = left.Close()
	left.LeaveShare()
	wantEmpty(t, s)

	inMemory := newSpool(t, func(c *config.StorageSpool) { c.MemoryThreshold = n })
	if h, err := inMemory.HoldPart(n, "alice"); h != nil || err != nil || inMemory.KeepPart(n, "alice") != nil {
		t.Fatalf("a part that stays in memory is held: %v, %v", h, err)
	}
	if h, err := (*Spool)(nil).HoldPart(n, "alice"); h != nil || err != nil {
		t.Fatalf("a replica without a spool holds a part: %v, %v", h, err)
	}
}
