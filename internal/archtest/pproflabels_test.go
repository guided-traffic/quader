package archtest

import (
	"strings"
	"testing"
)

// R-OPS-027: a support bundle's heap and CPU profiles pass without redaction, so no code of the module sets a pprof label, whose value
// would reach them (H-3631). The check finds pprof.Labels, pprof.Do, pprof.SetGoroutineLabels and pprof.WithLabels, through an alias
// too; writing a profile is none. The fixture takes milliseconds; the current tree shares the typed load of the module with the other
// checks of the package.
func TestR_OPS_027_NoCodeSetsAPprofLabel(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "pproflabels"))
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckPprofLabels("example.test/fix", pkgs)
		var got []string
		for _, v := range vs {
			got = append(got, v.From+" "+v.To)
			if v.Rule != pprofLabelsRule {
				t.Errorf("violation %s", v)
			}
		}
		want := []string{
			"internal/bad/bad.go runtime/pprof.Do", "internal/bad/bad.go runtime/pprof.Labels",
			"internal/bad/bad.go runtime/pprof.SetGoroutineLabels", "internal/bad/bad.go runtime/pprof.WithLabels",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("violations:\n%s\nwant the four of bad.go and none of good.go:\n%s", strings.Join(Strings(vs), "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckPprofLabels(module, pkgs))
	})
}
