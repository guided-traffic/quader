package archtest

import (
	"strings"
	"testing"
)

// TestR_HA_013_APackageRowIsWrittenWithItsFolds: the statement that writes a package row is named only by internal/packages, whose
// Insert stores the folds of the names, so no writer can leave a row the search does not find (Q-HA-511, Q-HA-571).
func TestR_HA_013_APackageRowIsWrittenWithItsFolds(t *testing.T) {
	t.Run("R-HA-013 a call from another package fails; a test file, a statement of another name and a comment are fine", func(t *testing.T) {
		vs, err := CheckPackageInserts(fixtureDir(t, "packageinsert"))
		if err != nil {
			t.Fatal(err)
		}
		if len(vs) != 1 || vs[0].From != "internal/formatdata/oci/replay.go" || !strings.Contains(vs[0].To, "InsertPackage selector") {
			t.Fatalf("violations:\n%s", strings.Join(Strings(vs), "\n"))
		}
	})
	t.Run("R-HA-013 the rule holds on the current tree", func(t *testing.T) {
		root, _, _ := realTree(t)
		vs, err := CheckPackageInserts(root)
		if err != nil {
			t.Fatal(err)
		}
		wantClean(t, vs)
	})
}
