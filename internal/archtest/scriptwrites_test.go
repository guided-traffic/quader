package archtest

import (
	"slices"
	"strings"
	"testing"
)

// TestR_UI_221_OnlyTheFacilityWritesAFilesScripts: a job that wrote a file's scripts past scripts.Beside would write its own row before it
// holds the file's item. The fixture's job calls Put, takes it as a value through an alias of the package and runs a statement behind it;
// a job that calls Beside, the writer of a commit, a function of the same name elsewhere and the package itself pass. The typed load of the
// module is shared with the other checks of the package.
func TestR_UI_221_OnlyTheFacilityWritesAFilesScripts(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "scriptwrites"))
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckScriptWrites("example.test/fix", pkgs)
		var got []string
		for _, v := range vs {
			got = append(got, v.Rule+" "+v.From+" "+v.To)
		}
		want := []string{
			"R-UI-221 internal/formatdata/bad/job.go internal/meta/postgres/q.ItemScriptsMark",
			"R-UI-221 internal/formatdata/bad/job.go internal/packages/scripts.Put",
			"R-UI-221 internal/formatdata/bad/value.go internal/packages/scripts.Put",
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("violations:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckScriptWrites(module, pkgs))
	})
}
