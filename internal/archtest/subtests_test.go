package archtest

import (
	"path/filepath"
	"strings"
	"testing"
)

// Q-ARCH-1327: a subtest calls no helper bound to its parent's test. The fixture's area names the four forms of the call (a method of
// the env, of the stack, through a method's result, a method value) and the three of a parent's value handed to a function (one
// that calls the bound method, one that hands it on, one of another package), and passes a method that reads no test, one that is
// handed t, a function that reads no test of its argument or rebinds it to a view, a value made in the subtest and the views; the
// nested subtest names the outer subtest's view. The real tree loads every integration
// area and measurement with its test files, the bodies of the files outside them dropped: about 2 s.
func TestSubtestHelpersReportAgainstTheSubtest(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		dir := fixtureDir(t, "subtests")
		pkgs, err := LoadTests(dir, "integration", []string{dir}, "./...")
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckSubtestHelpers(pkgs)
		var got []string
		for _, v := range vs {
			if v.Rule != subtestRule || !strings.HasPrefix(v.From, "area/area_test.go:") {
				t.Errorf("%s: want the rule %s in area/area_test.go", v, subtestRule)
			}
			got = append(got, v.To)
		}
		want := []string{"e.do", "st.Do", "e.do", "e.do", "use(e)", "via(e)", "Use(st)", "e.do"}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("named %v, want %v:\n%s", got, want, strings.Join(Strings(vs), "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		root, _, _ := realTree(t)
		keep := make([]string, len(SubtestTrees))
		patterns := make([]string, len(SubtestTrees))
		for i, tree := range SubtestTrees {
			keep[i], patterns[i] = filepath.Join(root, tree), "./"+tree+"/..."
		}
		pkgs, err := LoadTests(root, "integration", keep, patterns...)
		if err != nil {
			t.Fatal(err)
		}
		wantClean(t, CheckSubtestHelpers(pkgs))
	})
}
