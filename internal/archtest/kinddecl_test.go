package archtest

import (
	"strings"
	"testing"
)

// TestR_ARCH_016_AKindIsDeclaredOnlyInAPackageLevelVariable: a job kind written outside the replica's registry is declared as a package
// variable (Q-ARCH-1392), so the declaration stands before any registry is filled; one inside a function is recorded only when the
// function runs, and a registration made before escapes the check of its spec. The fixture names a declaration in a function, in init,
// in a method, in a function literal of a var, and the call of a wrapper inside a function, through an alias of the package; a package
// variable, a var block, a wrapper of the index job and a wrapper of that wrapper pass. Seconds: the typed load of the module, shared
// with the other checks of the package.
func TestR_ARCH_016_AKindIsDeclaredOnlyInAPackageLevelVariable(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "kinddecl"))
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckKindDeclarations("example.test/fix", pkgs)
		got := map[string]int{}
		for _, v := range vs {
			got[v.From+" "+v.To]++
			if v.Rule != kindDeclRule {
				t.Errorf("violation %s", v)
			}
		}
		for want, n := range map[string]int{
			"internal/bad/bad.go example.test/fix/internal/jobs.DeclareKind":     3, // register, the method, the literal
			"internal/bad/bad.go example.test/fix/internal/indexjob.DeclareKind": 1, // init
			"internal/bad/bad.go example.test/fix/internal/bad.factory":          1, // wire
		} {
			if got[want] != n {
				t.Errorf("%s named %d times, want %d:\n%s", want, got[want], n, strings.Join(Strings(vs), "\n"))
			}
		}
		if len(vs) != 5 {
			t.Errorf("%d violations, want the five of bad.go (good.go, the wrappers and their package-level calls are none):\n%s",
				len(vs), strings.Join(Strings(vs), "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckKindDeclarations(module, pkgs))
	})
}
