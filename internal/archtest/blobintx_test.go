package archtest

import (
	"slices"
	"testing"
)

// TestR_ARCH_019_NoDataPortReadsABlobInATransaction: no function of a format's data port that takes a transaction reads a stored blob: no
// object-store call runs inside a transaction. The fixture has the read made directly, through another function, in the function literal
// of a transaction, and the two forms that hold no transaction. The typed load of the module is shared with the other checks of the package.
func TestR_ARCH_019_NoDataPortReadsABlobInATransaction(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "blobintx"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range CheckNoBlobReadInTx("example.test/fix", pkgs) {
			got = append(got, v.From+" "+v.To)
		}
		slices.Sort(got)
		bad := "internal/formatdata/bad/bad.go "
		want := []string{
			bad + "Direct bad.BlobReader.Open", bad + "Literal (function literal) bad.BlobReader.OpenRange", bad + "Through bad.BlobReader.Open",
		}
		if !slices.Equal(got, want) {
			t.Errorf("violations %q, want %q", got, want)
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckNoBlobReadInTx(module, pkgs))
	})
}
