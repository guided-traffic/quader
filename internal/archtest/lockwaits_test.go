package archtest

import (
	"slices"
	"testing"
)

// TestR_ARCH_019_EveryWaitForARowSaysWhatIsBusy: a statement that only locks rows or a table runs through LockWait.Take or postgres.TakeRows, or its
// function stands in unwordedWaits with the reason. The fixture has both ways, a bare call, a method value, a listed use, a stale entry and
// the statements the rule leaves alone. The typed load of the module is shared with the other checks of the package; the fixture's is
// milliseconds.
func TestR_ARCH_019_EveryWaitForARowSaysWhatIsBusy(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		dir := fixtureDir(t, "lockwaits")
		pkgs, err := LoadTyped(dir)
		if err != nil {
			t.Fatal(err)
		}
		vs, err := CheckLockWaits(dir, "example.test/fix", pkgs, map[string][]unwordedWait{
			"LockRow": {{waitNoRequest, "store.listed, store.gone"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range vs {
			got = append(got, v.Rule+" "+v.From+" "+v.To)
		}
		slices.Sort(got)
		if want := []string{
			"R-ARCH-019 internal/store/store.go LockRow", "R-ARCH-019 internal/store/store.go LockWriters", "R-ARCH-019 internal/store/store.go ShareRow",
			"R-ARCH-019 store.gone LockRow",
		}; !slices.Equal(got, want) {
			t.Errorf("violations %q, want %q", got, want)
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		root, module, _ := realTree(t)
		_, pkgs := realTyped(t)
		vs, err := CheckLockWaits(root, module, pkgs, unwordedWaits())
		if err != nil {
			t.Fatal(err)
		}
		wantClean(t, vs)
	})
}
