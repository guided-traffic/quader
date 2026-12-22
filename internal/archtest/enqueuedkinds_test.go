package archtest

import (
	"strings"
	"testing"
)

// TestR_HA_054_AFormatEnqueuesOnlyDeclaredKinds: every job kind a format's code (internal/formats, internal/formatdata) enqueues is
// declared (Q-ARCH-1513), so the replay of a restore, whose data ports queue through jobs.DeclaredQueue, takes every kind a replayed entry
// reaches and never stops at one. The fixture enqueues declared kinds as a constant, through a wrapper's declaration and through
// indexjob's builder, and three undeclared ones: a constant, a constant passed through two builders of the package, and one through
// indexjob's builder from a format package; a kind read from a field is named as unreadable, and an undeclared kind outside a format's
// code is no violation. Seconds: the typed load of the module, shared with the other checks of the package.
func TestR_HA_054_AFormatEnqueuesOnlyDeclaredKinds(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "enqueuedkinds"))
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckEnqueuedKindsDeclared("example.test/fix", pkgs)
		got := map[string]bool{}
		for _, v := range vs {
			got[v.From+" "+v.To] = true
			if v.Rule != enqueuedKindRule {
				t.Errorf("violation %s", v)
			}
		}
		for _, want := range []string{
			"internal/formatdata/bad/bad.go bad-reindex",
			"internal/formatdata/bad/bad.go bad-describe",
			"internal/formatdata/bad/bad.go s.kind",
			"internal/formats/x/x.go format-undeclared",
		} {
			if !got[want] {
				t.Errorf("%s not named:\n%s", want, strings.Join(Strings(vs), "\n"))
			}
		}
		if len(vs) != 4 {
			t.Errorf("%d violations, want the four of bad.go and x.go (good.go, indexjob and app.go are none):\n%s", len(vs),
				strings.Join(Strings(vs), "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckEnqueuedKindsDeclared(module, pkgs))
	})
}
