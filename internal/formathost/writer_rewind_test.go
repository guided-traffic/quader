package formathost

import (
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
)

type countingSignals struct{ n int }

func (c *countingSignals) Notify(meta.Tx, string, string) { c.n++ }

// TestR_STOR_019_ASignalOfARefusedUnitDoesNotHideALaterOne: the signal of a copy's refused unit went with its savepoint (Q-STOR-763);
// the transaction's record of attached signals forgets it too (Q-STOR-776), so a later unit's same signal is attached again.
func TestR_STOR_019_ASignalOfARefusedUnitDoesNotHideALaterOne(t *testing.T) {
	tx := &meta.TxState{}
	sig := &countingSignals{}
	notifyOnce(sig, tx, "area", "kept")
	mark := tx.Mark()
	notifyOnce(sig, tx, "area", "refused")
	tx.Discard(mark)
	notifyOnce(sig, tx, "area", "refused")
	notifyOnce(sig, tx, "area", "kept")
	if sig.n != 3 {
		t.Fatalf("%d signals attached, want 3: kept once, the refused unit's, and the later unit's again", sig.n)
	}
}
