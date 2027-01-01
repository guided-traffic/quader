package archtest

import (
	"strings"
	"testing"
)

// R-OPS-014: no code of the product sets the check of an event's details; the integration tier's environment does. The fixture takes
// milliseconds; the current tree shares the typed load of the module with the other checks of the package.
func TestR_OPS_014_OnlyTestsSetTheCheckOfAnEventsDetails(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "auditdetails"))
		if err != nil {
			t.Fatal(err)
		}
		vs := CheckAuditDetailsCheck("example.test/fix", pkgs)
		if len(vs) != 1 || vs[0].From != "internal/bad/bad.go" || vs[0].Rule != auditDetailsRule {
			t.Errorf("violations:\n%s\nwant the one of bad.go", strings.Join(Strings(vs), "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckAuditDetailsCheck(module, pkgs))
	})
}
