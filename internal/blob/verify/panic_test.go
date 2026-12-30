package verify

import (
	"testing"

	"github.com/guided-traffic/quader/internal/blob/blobtest"
)

// R-ARCH-028, R-STOR-058: a panic in the check of one copy counts that copy as not checked, never as there and never as missing, and the
// others are checked, also one at a time. Unit tier, under 0.01 s, three objects of 3 bytes.
func TestR_ARCH_028_APanicInTheCheckOfACopyLeavesItUnchecked(t *testing.T) {
	store := blobtest.New()
	db := fixture(t, 3, store)
	bad := db.rows[1]
	store.SetFault(func(op, key string) error {
		if op == "head" && key == bad.Copies[0].Key {
			panic("a defect of the check")
		}
		return nil
	})
	rep, err := Run(t.Context(), Options{DB: db, Connections: conns(store), Concurrency: 1, Sleep: noSleep})
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK() || rep.Checked != 3 || rep.NotChecked != 1 || rep.Lost != 0 || len(rep.Unchecked) != 1 || rep.Unchecked[0].SHA256 != bad.Digest.Hex() {
		t.Fatalf("report = %+v, want one copy not checked and nothing lost", rep)
	}
}
