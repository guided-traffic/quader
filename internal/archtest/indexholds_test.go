package archtest

import (
	"slices"
	"testing"
)

// TestR_REPO_081_AFormatThatBuildsAnIndexWithholdsIt: a format whose data port raises index units with indexjob.Raiser sets its Replay,
// names the units a file left and refuses a withheld one in its serve check (Q-ARCH-1534), so a format added later cannot serve an index
// that a restore's replay made name files that are gone. The fixture has a format with all three parts and one with none. The typed load
// of the module is shared with the other checks of the package.
func TestR_REPO_081_AFormatThatBuildsAnIndexWithholdsIt(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "indexholds"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range CheckIndexesWithheld("example.test/fix", pkgs) {
			got = append(got, v.From+" "+v.To)
		}
		slices.Sort(got)
		bad := "internal/formatdata/bad/bad.go "
		if want := []string{bad + "Raiser.Left", bad + "Raiser.Replay", bad + "indexhold.Check", bad + "indexjob.HoldPending"}; !slices.Equal(got, want) {
			t.Errorf("violations %q, want %q", got, want)
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckIndexesWithheld(module, pkgs))
	})
}
