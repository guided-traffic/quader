package statusbadge

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestR_MAL_043_TheClassByDatesIsTheWebsRule: AgeBySignatures answers every case of the table the web's ageBySignatures is held to
// (malware-age.spec.ts), so a badge of a Bastion and the page it links to class a check alike. Microseconds, the table's fifteen cases.
func TestR_MAL_043_TheClassByDatesIsTheWebsRule(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/app/shared/malware/malware-age.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []struct {
			Name   string
			Member struct{ State, Reason, Database, DatabaseBuiltAt string }
			Today  *struct {
				Version, BuiltAt            string
				CycleDays, OverdueAfterDays float64
			}
			Want *string
		}
	}
	if err := json.Unmarshal(raw, &table); err != nil || len(table.Cases) == 0 {
		t.Fatalf("the table: %v", err)
	}
	at := func(s string) time.Time {
		v, _ := time.Parse(time.RFC3339, s)
		return v
	}
	for _, c := range table.Cases {
		var today *Today
		if c.Today != nil {
			today = &Today{Version: c.Today.Version, BuiltAt: at(c.Today.BuiltAt), CycleDays: c.Today.CycleDays, OverdueAfterDays: c.Today.OverdueAfterDays}
		}
		m := CheckedWith{State: c.Member.State, Reason: c.Member.Reason, Database: c.Member.Database, DatabaseBuiltAt: at(c.Member.DatabaseBuiltAt)}
		want := ""
		if c.Want != nil {
			want = *c.Want
		}
		if got := AgeBySignatures(m, today); got != want {
			t.Errorf("%s: %q, want %q", c.Name, got, want)
		}
	}
}
