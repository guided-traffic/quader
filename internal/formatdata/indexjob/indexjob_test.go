package indexjob

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_STOR_019_ARefusedUnitLeavesNoRaise: a copy's unit runs in a savepoint (Q-STOR-763); the raise of a unit the target refuses goes
// with it, also when an earlier unit's raise already holds the transaction's pending raises (Q-STOR-776), so the pre-commit step raises
// and builds only what the accepted unit changed.
func TestR_STOR_019_ARefusedUnitLeavesNoRaise(t *testing.T) {
	r := Raiser[int64]{Slot: "test"}
	tx := &meta.TxState{}
	r.Add(tx, 7, []string{"stable"}, true, nil) // the accepted unit
	mark := tx.Mark()
	r.Add(tx, 7, []string{"testing"}, true, nil) // the refused unit: another unit of the same target
	r.Add(tx, 8, []string{"stable"}, true, nil)  // and another repository
	tx.Discard(mark)

	p, _ := tx.Value(slotKey{"test"}).(*pendingRaises[int64])
	if p == nil {
		t.Fatal("the accepted unit's raise is gone")
	}
	if ids := slices.Sorted(maps.Keys(p.repos)); !slices.Equal(ids, []int64{7}) {
		t.Fatalf("pending raises of repositories %v, want [7]", ids)
	}
	if units := slices.Sorted(maps.Keys(p.repos[7].units)); !slices.Equal(units, []string{"stable"}) || !p.repos[7].changed {
		t.Fatalf("pending raise of repository 7: units %v, changed %t; want [stable], true", units, p.repos[7].changed)
	}
}

// TestR_REPO_081_ThePreCommitStepRaisesThenBuildsThenReads: per repository in the order of its id, one raise of its units in their order,
// the build of a change, then the readers with the raised numbers; two formats' raisers keep slots of their own.
func TestR_REPO_081_ThePreCommitStepRaisesThenBuildsThenReads(t *testing.T) {
	var log []string
	r := Raiser[int64]{
		Slot: "a",
		Raise: func(_ context.Context, _ meta.Tx, repoID int64, units []string) (map[string]int64, error) {
			log = append(log, "raise", units[0])
			out := map[string]int64{}
			for i, u := range units {
				out[u] = repoID*10 + int64(i)
			}
			return out, nil
		},
		Enqueue: func(_ context.Context, _ meta.Tx, repoID int64) error {
			log = append(log, "build")
			return nil
		},
	}
	other := Raiser[int64]{Slot: "b"}
	tx := &meta.TxState{}
	var got map[string]int64
	r.Add(tx, 9, []string{"z", "a"}, true, func(_ context.Context, _ meta.Tx, raised map[string]int64) error {
		got = raised
		log = append(log, "read")
		return nil
	})
	r.Add(tx, 3, []string{"m"}, false, nil)
	other.Add(tx, 1, []string{"x"}, true, nil)
	if p, _ := tx.Value(slotKey{"b"}).(*pendingRaises[int64]); p == nil || len(p.repos) != 1 {
		t.Fatal("the second format's raise is not in a slot of its own")
	}
	p, _ := tx.Value(slotKey{"a"}).(*pendingRaises[int64])
	if err := r.atCommit(context.Background(), tx, p); err != nil {
		t.Fatal(err)
	}
	if want := []string{"raise", "m", "raise", "a", "build", "read"}; !slices.Equal(log, want) {
		t.Fatalf("the step ran %v, want %v", log, want)
	}
	if got["a"] != 90 || got["z"] != 91 {
		t.Fatalf("the reader got %v", got)
	}
}

// TestR_REPO_081_TheStateOfAUnit: a failed build stays failed; changes no build published are pending; else current.
func TestR_REPO_081_TheStateOfAUnit(t *testing.T) {
	for _, c := range []struct {
		stored        string
		change, built int64
		want          string
	}{
		{StateFailed, 3, 2, StateFailed},
		{StateCurrent, 3, 2, StatePending},
		{StatePending, 3, 3, StateCurrent},
	} {
		if got := StateOf(c.stored, c.change, c.built); got != c.want {
			t.Errorf("StateOf(%q, %d, %d) = %q, want %q", c.stored, c.change, c.built, got, c.want)
		}
	}
}
