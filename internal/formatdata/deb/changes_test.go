package deb

import (
	"maps"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_STOR_019_ARefusedUnitLeavesNoRaise: a copy's unit runs in a savepoint (Q-STOR-763); the raise of a unit the target refuses goes
// with it, also when an earlier unit's raise already holds the transaction's pending raises (Q-STOR-776), so the pre-commit step raises
// and builds only what the accepted unit changed.
func TestR_STOR_019_ARefusedUnitLeavesNoRaise(t *testing.T) {
	g := &group{}
	tx := &meta.TxState{}
	g.raise(tx, 7, []string{"stable"}, true, nil) // the accepted unit
	mark := tx.Mark()
	g.raise(tx, 7, []string{"testing"}, true, nil) // the refused unit: another suite of the same target
	g.raise(tx, 8, []string{"stable"}, true, nil)  // and another repository
	tx.Discard(mark)

	p, _ := tx.Value(raisesKey{}).(*pendingRaises)
	if p == nil {
		t.Fatal("the accepted unit's raise is gone")
	}
	if ids := slices.Sorted(maps.Keys(p.repos)); !slices.Equal(ids, []int64{7}) {
		t.Fatalf("pending raises of repositories %v, want [7]", ids)
	}
	if suites := slices.Sorted(maps.Keys(p.repos[7].suites)); !slices.Equal(suites, []string{"stable"}) || !p.repos[7].changed {
		t.Fatalf("pending raise of repository 7: suites %v, changed %t; want [stable], true", suites, p.repos[7].changed)
	}
}
