package reconcile

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// panickingDB is a database whose first n transactions panic and whose others do nothing, so that every blob reads as gone.
type panickingDB struct{ n, calls int }

func (d *panickingDB) InTx(context.Context, func(meta.Tx) error) error {
	d.calls++
	if d.calls <= d.n {
		panic("a defect of the copy")
	}
	return nil
}

func testRun(t *testing.T, db blob.DB, conns ...*blob.Connection) *run {
	t.Helper()
	cs, err := blob.NewConnections(conns...)
	if err != nil {
		t.Fatal(err)
	}
	return &run{Reconciler: &Reconciler{db: db, log: quiet}, conns: cs, cp: newTestCopier(4096)}
}

// R-ARCH-028, R-STOR-056: a panic in the copy of one queue row counts as that row's failed attempt with its back-off, and its slot is
// given back: the next row is worked off. A record that panics as well is the run's error. Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInACopyIsThatRowsFailure(t *testing.T) {
	rows := []q.ReconcileDueCopiesRow{{ConnectionID: "secondary", Sha256: make([]byte, 32)}, {ConnectionID: "secondary", Sha256: make([]byte, 32)}}
	conns := []*blob.Connection{conn("primary", blobtest.New()), conn("secondary", blobtest.New())}
	t.Run("the row fails, the next one is worked off", func(t *testing.T) {
		db := &panickingDB{n: 1}
		rn := testRun(t, db, conns...)
		if err := rn.copyRows(t.Context(), rows, 1); err != nil {
			t.Fatal(err)
		}
		// the panic, the record of the failure, and the read and the drop of the second row
		if rn.res.Failed != 1 || rn.res.Dropped != 1 || db.calls != 4 {
			t.Fatalf("%+v after %d transactions; want one row failed and one dropped", rn.res, db.calls)
		}
	})
	t.Run("a record that panics as well is the run's error", func(t *testing.T) {
		rn := testRun(t, &panickingDB{n: 2}, conns...)
		if err := rn.copyRows(t.Context(), rows, 1); err == nil || !strings.Contains(err.Error(), "panic in ") {
			t.Fatalf("err = %v, want the contained panic of the record", err)
		}
	})
}

// R-ARCH-028, R-STOR-056: a panic in one delete of a drain is a delete that failed: its claim stays for a later run, the others are
// deleted. Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInADeleteOfADrainLeavesItsClaim(t *testing.T) {
	s := blobtest.New()
	s.SetFault(func(op, key string) error {
		if op == "delete" && key == "k1" {
			panic("a defect of the delete")
		}
		return nil
	})
	one := false
	c := blob.NewConnection(config.StorageConnection{ID: "primary", Bucket: "b", BatchDelete: &one}, s)
	rn := testRun(t, nil, c)
	if got := rn.deleteObjects(t.Context(), c, []candidate{{key: "k1"}, {key: "k2"}}); len(got) != 1 || got[0].key != "k2" {
		t.Fatalf("deleted %+v, want k2 alone", got)
	}
}
