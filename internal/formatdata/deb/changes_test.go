package deb

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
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

// TestR_DEB_010_TheNumbersOfARaisedSuiteAreTheRaisesOwn: the pre-commit step holds a raised suite's row to the commit, so the numbers a
// client waits on are the ones the raise returned, and only a suite it did not raise is read (Q-DEB-171). With every suite raised
// nothing is read: the queries are nil here, and a read would panic.
func TestR_DEB_010_TheNumbersOfARaisedSuiteAreTheRaisesOwn(t *testing.T) {
	raised := map[string]rows.SuiteSeq{
		"bookworm": {Suite: "bookworm", ChangeSeq: 7, PublishedSeq: 5},
		"stable":   {Suite: "stable", ChangeSeq: 3, PublishedSeq: 3},
	}
	got, err := seqsOf(context.Background(), nil, 1, []string{"bookworm", "stable"}, raised)
	if err != nil {
		t.Fatal(err)
	}
	want := []rows.SuiteSeq{raised["bookworm"], raised["stable"]}
	if !slices.Equal(got, want) {
		t.Fatalf("numbers %v, want %v in the order of the suites", got, want)
	}
}
