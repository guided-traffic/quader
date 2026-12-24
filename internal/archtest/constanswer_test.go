package archtest

import (
	"strings"
	"testing"
)

// TestR_ARCH_008_AConstantAnswerIsMadeOfConstantExpressions: the content type, the body and the page of a format's constant answer are
// constant expressions (Q-ARCH-1500, ADR-907), since the dispatcher gives the answer to every caller of every repository name before any
// decision. The fixture names a variable, the clock and the environment in a literal, keyed and unkeyed, a page from the environment and
// two assignments to a field; a named constant, literals, a constant expression, an unkeyed constant literal and a constant page pass.
// The current tree is clean. Seconds: the typed load of the module, shared with the other checks of the package; the fixture's is
// milliseconds.
func TestR_ARCH_008_AConstantAnswerIsMadeOfConstantExpressions(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "constanswer"))
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckConstantAnswers("example.test/fix", pkgs)
		got := map[string]int{}
		for _, v := range vs {
			got[v.From+" "+v.To]++
			if v.Rule != constantAnswerRule {
				t.Errorf("violation %s", v)
			}
		}
		for want, n := range map[string]int{
			"internal/bad/bad.go ConstantAnswer.ContentType": 2, // the variable, the assignment of d
			"internal/bad/bad.go ConstantAnswer.Body":        3, // the clock, the environment unkeyed, the assignment of c
			"internal/bad/bad.go ConstantAnswer.Page":        1, // the environment
		} {
			if got[want] != n {
				t.Errorf("%s named %d times, want %d:\n%s", want, got[want], n, strings.Join(Strings(vs), "\n"))
			}
		}
		if len(vs) != 6 {
			t.Errorf("%d violations, want the six of bad.go:\n%s", len(vs), strings.Join(Strings(vs), "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckConstantAnswers(module, pkgs))
	})
}
