package packages

import (
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_STOR_019_ARefusedUnitsRaiseIsForgotten: a package a copy's refused unit raised was rolled back with its savepoint
// (Q-STOR-763); the transaction's record forgets that raise (Q-STOR-776), so the next unit of the package raises its revision again,
// while a raise from before the unit stays recorded.
func TestR_STOR_019_ARefusedUnitsRaiseIsForgotten(t *testing.T) {
	tx := &meta.TxState{}
	bumpsOf(tx).rev[1] = 5 // an accepted unit raised package 1
	mark := tx.Mark()
	b := bumpsOf(tx)
	b.rev[2], b.refs[2] = 9, Ref{ID: 2, Name: "lib"} // the refused unit raised package 2
	tx.Discard(mark)
	if _, ok := bumpsOf(tx).rev[2]; ok {
		t.Fatal("the refused unit's raise of package 2 is still recorded: a later unit would not raise it")
	}
	if _, ok := bumpsOf(tx).refs[2]; ok {
		t.Fatal("the refused unit's ref of package 2 is still recorded")
	}
	if bumpsOf(tx).rev[1] != 5 {
		t.Fatalf("the accepted unit's raise: %v", bumpsOf(tx).rev)
	}
}
