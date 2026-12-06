package report

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/catalogue"
)

// TestR_UI_094_TheBastionRanksAGradeAsTheMainInstallation: the Bastion's sort grade reads the rank of a summary's grade with its own copy
// of the rule (it imports nothing of the scanning, R-BAS-001); for every grade, at the boundaries of R-VULN-038 and with the end of life,
// the copy answers what Rank answers, so both installations order a list alike (Q-UI-373).
func TestR_UI_094_TheBastionRanksAGradeAsTheMainInstallation(t *testing.T) {
	for _, tc := range []struct {
		c         Counts
		endOfLife string
		evaluated bool
	}{
		{Counts{}, "", false},
		{Counts{}, "", true},
		{Counts{Low: 3}, "", true},
		{Counts{Low: 10, None: 1}, "", true},
		{Counts{Unknown: 4}, "", true},
		{Counts{Medium: 2, Low: 40}, "", true},
		{Counts{High: 7, Medium: 1}, "", true},
		{Counts{}, "os", true},
		{Counts{Low: 2}, "os", true},
		{Counts{High: 3}, "os", true},
		{Counts{Critical: 1, High: 9}, "", true},
		{Counts{Critical: 5}, "os", true},
		{Counts{Critical: 6}, "", true},
		{Counts{Critical: 20_000_000}, "", true},
		// The runtime a package declares caps as the OS does (Q-VULN-304); the Bastion reads that the member is there.
		{Counts{}, "runtime", true},
		{Counts{Low: 2}, "runtime", true},
		{Counts{High: 3}, "runtime", true},
		{Counts{}, "runtime", false},
	} {
		endOfLife := tc.endOfLife != ""
		g := GradeOf(tc.c, endOfLife, tc.evaluated)
		member := map[string]any{
			"grade": string(g),
			"open":  map[string]int64{"critical": tc.c.Critical, "high": tc.c.High, "medium": tc.c.Medium, "low": tc.c.Low, "none": tc.c.None, "unknown": tc.c.Unknown},
		}
		if endOfLife {
			member["endOfLife"] = map[string]any{"kind": tc.endOfLife, "name": "x", "since": nil}
		}
		raw, err := json.Marshal(member)
		if err != nil {
			t.Fatal(err)
		}
		if want, got := Rank(g, tc.c, endOfLife), catalogue.GradeRank(raw); got != want {
			t.Errorf("%s %+v end of life %q: the Bastion ranks %d, the main installation %d", g, tc.c, tc.endOfLife, got, want)
		}
	}
	if catalogue.GradeRank(nil) != 0 || catalogue.GradeRank(json.RawMessage("null")) != 0 {
		t.Error("a summary without a grade has a rank")
	}
}
