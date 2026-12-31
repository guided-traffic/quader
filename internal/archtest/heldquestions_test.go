package archtest

import (
	"slices"
	"testing"
)

// TestR_AUTHZ_029_ADecisionIsNeverAskedAsAQuestion: no handler of the management API and no service of the files asks the decision point
// for a decision only to read its yes or no, which would record a refusal where nothing was refused. The fixture does it in both
// packages, through an interface and behind parentheses; a decision that is returned or kept, another type's Decide and a package outside
// the two pass. The typed load of the module is shared with the other checks of the package; the fixture's is milliseconds.
func TestR_AUTHZ_029_ADecisionIsNeverAskedAsAQuestion(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "heldquestions"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range CheckDecisionsAreNoQuestions("example.test/fix", pkgs) {
			got = append(got, v.Rule+" "+v.From+" "+v.To)
		}
		if want := []string{
			"R-AUTHZ-029 internal/api/v1/v1.go Decide.Allowed", "R-AUTHZ-029 internal/api/v1/v1.go Decide.Outcome",
			"R-AUTHZ-029 internal/files/files.go Decide.Allowed",
		}; !slices.Equal(got, want) {
			t.Errorf("violations %q, want %q", got, want)
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckDecisionsAreNoQuestions(module, pkgs))
	})
}
