package archtest

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/observability"
)

// R-OPS-012: every log call belongs to a registered component, so an override can name it and a typo is refused whichever replica
// answers. The check finds a constant name after a literal "component" that the registry of internal/observability does not hold.
// Seconds: it shares the typed load of the module with the other checks of the package.
func TestR_OPS_012_EveryLogComponentIsRegistered(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "logcomponents"))
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckLogComponents("example.test/fix", pkgs, func(n string) bool { return n == "known" })
		got := Strings(vs)
		want := []string{"internal/app/app.go typo", "internal/app/app.go consted"}
		if len(vs) != len(want) {
			t.Fatalf("violations:\n%s\nwant the constant names typo and consted of app.go (a computed name, another key and the tool "+
				"outside the binary are none)", strings.Join(got, "\n"))
		}
		for _, w := range want {
			found := false
			for _, v := range vs {
				found = found || v.From+" "+v.To == w && v.Rule == logComponentRule
			}
			if !found {
				t.Errorf("%s not named:\n%s", w, strings.Join(got, "\n"))
			}
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckLogComponents(module, pkgs, observability.RegisteredComponent))
	})
}
