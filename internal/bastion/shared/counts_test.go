package shared

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
)

// countingStore is a store in memory whose parts fail as a test says; it writes down what is asked of it.
type countingStore struct {
	failMark, failCounted, failAdd, failCount error

	marks []string
	set   map[string]time.Time
}

func (s *countingStore) Mark(_ context.Context, _ kv.MarkKind, addr, _ string, _ time.Duration) error {
	if s.failMark == nil {
		s.marks = append(s.marks, addr)
	}
	return s.failMark
}

func (s *countingStore) MarkCounted(_ context.Context, _ kv.MarkKind, addr, _ string, _ time.Duration, until time.Time) error {
	if s.failCounted == nil {
		s.marks = append(s.marks, addr)
		s.set[addr] = until
	}
	return s.failCounted
}

func (s *countingStore) Marked(context.Context, kv.MarkKind, string) (string, bool, error) {
	return "", false, nil
}

func (s *countingStore) CountAdd(_ context.Context, set kv.CountSet, member string, at time.Time) error {
	if s.failAdd == nil && set == kv.CountBlocked {
		s.set[member] = at
	}
	return s.failAdd
}

func (s *countingStore) Count(_ context.Context, set kv.CountSet, since time.Time) (int64, error) {
	if s.failCount != nil || set == kv.CountLimited {
		return 0, s.failCount
	}
	var n int64
	for _, until := range s.set {
		if until.After(since) {
			n++
		}
	}
	return n, nil
}

// TestR_BAS_037_ACountThatIsNotKnownIsNotSaid: a count that fails after a good one is not known, not the last number. A block whose
// entry fails holds all the same, in the replica's memory and, where the user may not count, in Valkey without its entry; until the
// entry is made the count is not known, and then the address is in it. A block that ended meanwhile is owed no longer. Three addresses.
func TestR_BAS_037_ACountThatIsNotKnownIsNotSaid(t *testing.T) {
	ctx, clk := context.Background(), newClock()
	st := &countingStore{set: map[string]time.Time{}}
	c := newValkeyCounts(st, clk.now)
	blocks := newValkeyBlocks(st, kv.MarkBlock, clk.now, c)
	read := func() (n int64) {
		c.Refresh(ctx)
		b, _ := c.Now()
		if b == nil {
			return -1
		}
		return *b
	}
	if b, l := c.Now(); b != nil || l != nil {
		t.Fatal("a count is said before the first reading")
	}
	if err := blocks.Set(ctx, "203.0.113.1", time.Hour, 1); err != nil || read() != 1 {
		t.Fatalf("one block: counted %d (%v)", read(), err)
	}
	st.failCount = errors.New("valkey is gone")
	if n := read(); n != -1 {
		t.Fatalf("a failed count says %d, want not known", n)
	}
	st.failCount = nil

	st.failCounted, st.failAdd = kv.ErrCountRefused, kv.ErrCountRefused
	if err := blocks.Set(ctx, "203.0.113.2", time.Hour, 1); err != nil || !slices.Contains(st.marks, "203.0.113.2") {
		t.Fatalf("a user who may not count: the block is not stored (%v)", err)
	}
	if b, _ := c.Now(); b != nil {
		t.Fatalf("a block without its entry leaves the count at %d", *b)
	}
	if n := read(); n != -1 {
		t.Fatalf("a block without its entry is not counted, and the count says %d", n)
	}
	lost := errors.New("valkey is gone")
	st.failCounted, st.failMark, st.failAdd = lost, lost, lost
	_ = blocks.Set(ctx, "203.0.113.3", time.Minute, 1)
	if _, in, _ := blocks.Blocked(ctx, "203.0.113.3"); !in {
		t.Fatal("a block does not hold where Valkey failed")
	}
	clk.advance(2 * time.Minute)
	st.failCounted, st.failMark, st.failAdd = nil, nil, nil
	if n := read(); n != 2 {
		t.Fatalf("after Valkey came back %d are counted, want the two that still hold", n)
	}
}
