package job

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/internal/signatures/trust"
)

// changedStore is a store whose anchor epoch moves while a run works: after every second batch that committed, as often as changes says.
// With always it moves before every hold of a transaction that does not hold it yet. judged are the signatures in the order their rows were
// written by the batches that committed; on runs after each of these, tick before each transaction.
type changedStore struct {
	*fakeStore
	changes   int
	always    bool
	holds     bool
	tick      func()
	committed int
	wrote     []int64
	judged    []int64
	on        func()
}

func (c *changedStore) WriteTrust(ctx context.Context, tx meta.Tx, epoch int64, ids []int64, rows []store.TrustRow) error {
	c.wrote = append(c.wrote, ids...)
	return c.fakeStore.WriteTrust(ctx, tx, epoch, ids, rows)
}

func (c *changedStore) InTx(ctx context.Context, fn func(tx meta.Tx) error) error {
	c.wrote, c.holds = nil, false
	if c.tick != nil {
		c.tick()
	}
	if err := (rollback{c.fakeStore}).InTx(ctx, fn); err != nil || len(c.wrote) == 0 {
		return err
	}
	c.judged = append(c.judged, c.wrote...)
	if c.committed++; c.committed%2 == 0 && c.changes > 0 {
		c.changes--
		c.epoch++
	}
	if c.on != nil {
		c.on()
	}
	return nil
}

// HoldEpoch answers the epoch of now, which the rest of the transaction keeps.
func (c *changedStore) HoldEpoch(ctx context.Context, tx meta.Tx) (int64, error) {
	if c.always && !c.holds {
		c.epoch++
	}
	c.holds = true
	return c.fakeStore.HoldEpoch(ctx, tx)
}

func (c *changedStore) HoldTrustMaterial(ctx context.Context, tx meta.Tx) (store.TrustMaterial, bool, error) {
	if _, err := c.HoldEpoch(ctx, tx); err != nil {
		return store.TrustMaterial{}, false, err
	}
	return c.fakeStore.HoldTrustMaterial(ctx, tx)
}

// stale gives the store the signatures from the first to the last ID with a row of the epoch.
func (c *changedStore) stale(first, last, epoch int64) {
	for id := first; id <= last; id++ {
		c.sigs[id], c.rows[id] = trust.Signature{ID: id, State: signatures.StateValid}, epoch
	}
}

// orderRun is a run of the trust job on the store, whose epoch is 5 at its start; it answers how many runs it queued to go on.
func orderRun(t *testing.T, c *changedStore, now func() time.Time) (continued int) {
	t.Helper()
	c.live, c.epoch = true, 5
	j := newJob(t, c.fakeStore, Options{Now: now, RunSlice: 10 * time.Minute, EnqueueTrust: func(context.Context, meta.Tx) error { continued++; return nil }})
	j.o.Store, j.o.DB = c, c
	if err := j.RunTrust(context.Background(), &nopRun{}); err != nil {
		t.Fatal(err)
	}
	return continued
}

// TestR_SIG_012_AChangeOfAnchorsDoesNotStartTheRunOver: a run during which the anchors change after every second batch judges every row of
// an older epoch before it judges one a second time, leaves each under the epoch of the last change and queues no run to go on. A batch a
// change rolled back is followed by one of a quarter of its size, which doubles with each that commits. Unit, milliseconds, rows without
// evidence.
func TestR_SIG_012_AChangeOfAnchorsDoesNotStartTheRunOver(t *testing.T) {
	const rows = 4000
	c := &changedStore{fakeStore: newFake(), changes: 3}
	c.stale(1, rows, 3)
	continued := orderRun(t, c, nil)
	if first := slices.Compact(slices.Sorted(slices.Values(c.judged[:min(rows, len(c.judged))]))); len(first) != rows {
		t.Errorf("the first %d judgements are of %d signatures, want each once", rows, len(first))
	}
	for id, at := range c.rows {
		if at != 8 {
			t.Fatalf("the row of %d is of the epoch %d, want 8", id, at)
		}
	}
	if continued != 0 {
		t.Errorf("%d runs queued to go on, want none", continued)
	}
	// Nothing is missing; two batches, one rolled back, a quarter, its double, one rolled back, and so on.
	if want := []int{1000, 1000, 1000, 1000, 250, 500, 1000, 250, 500, 1000, 250}; len(c.batches) < len(want) || !slices.Equal(c.batches[:len(want)], want) {
		t.Errorf("batches of %v, want them to begin with %v", c.batches, want)
	}
}

// TestR_SIG_012_AMissingRowIsJudgedBeforeTheOlderOnes: signatures without a row are judged before those with one of an older epoch, and one
// whose row goes while the run works is judged before the next batch once the run last looked 30 s ago. Unit, milliseconds, a clock of the
// test.
func TestR_SIG_012_AMissingRowIsJudgedBeforeTheOlderOnes(t *testing.T) {
	now := t0
	c := &changedStore{fakeStore: newFake()}
	c.stale(1, 3000, 3)
	c.stale(3001, 3002, 5)
	delete(c.rows, 3001)
	c.on = func() {
		now = now.Add(20 * time.Second)
		if c.committed == 2 { // the row missing at the start and the first 1,000 older ones
			delete(c.rows, 3002)
		}
	}
	orderRun(t, c, func() time.Time { return now })
	at := func(id int64) int { return slices.Index(c.judged, id) }
	if at(3001) != 0 || at(1) != 1 || at(1000) != 1000 || at(3002) != 2001 || at(2001) != 2002 || len(c.judged) != 3002 {
		t.Errorf("of %d judgements the missing row is at %d, 1 at %d, the row that went at %d and 2001 at %d; want 3002, 0, 1, 2001 and 2002",
			len(c.judged), at(3001), at(1), at(3002), at(2001))
	}
}

// TestR_SIG_012_ABatchJudgesForASecond: a batch stops judging after a second, writes what it judged, and the next goes on behind it. Unit,
// milliseconds, a clock that moves with every reading.
func TestR_SIG_012_ABatchJudgesForASecond(t *testing.T) {
	now := t0
	c := &changedStore{fakeStore: newFake()}
	c.stale(1, 9, 3)
	orderRun(t, c, func() time.Time { now = now.Add(300 * time.Millisecond); return now })
	if want := []int64{1, 2, 3, 4, 5, 6, 7, 8, 9}; !slices.Equal(c.judged, want) || c.committed != 3 {
		t.Errorf("judged %v in %d batches, want each once in 3", c.judged, c.committed)
	}
}

// TestR_SIG_012_ARunJudgesWhileTheAnchorsChange: while the anchors change before every hold of the epoch, a run judges every row that waits at
// its start before its slice ends, one batch after each that a change rolled back. Unit, milliseconds, a clock of the test, rows without
// evidence.
func TestR_SIG_012_ARunJudgesWhileTheAnchorsChange(t *testing.T) {
	const rows = 2000
	now := t0
	c := &changedStore{fakeStore: newFake(), always: true, tick: func() { now = now.Add(time.Second) }}
	c.stale(1, rows, 3)
	orderRun(t, c, func() time.Time { return now })
	first := slices.Compact(slices.Sorted(slices.Values(c.judged[:min(rows, len(c.judged))])))
	if len(first) != rows {
		t.Errorf("%d of %d waiting rows written in %d batches of the run, %d committed, want every one", len(first), rows, len(c.batches), c.committed)
	}
}
