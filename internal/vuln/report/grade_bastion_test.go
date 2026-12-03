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
		c               Counts
		eosl, evaluated bool
	}{
		{Counts{}, false, false},
		{Counts{}, false, true},
		{Counts{Low: 3}, false, true},
		{Counts{Low: 10, None: 1}, false, true},
		{Counts{Unknown: 4}, false, true},
		{Counts{Medium: 2, Low: 40}, false, true},
		{Counts{High: 7, Medium: 1}, false, true},
		{Counts{}, true, true},
		{Counts{Low: 2}, true, true},
		{Counts{High: 3}, true, true},
		{Counts{Critical: 1, High: 9}, false, true},
		{Counts{Critical: 5}, true, true},
		{Counts{Critical: 6}, false, true},
		{Counts{Critical: 20_000_000}, false, true},
	} {
		g := GradeOf(tc.c, tc.eosl, tc.evaluated)
		raw, err := json.Marshal(map[string]any{
			"grade": string(g), "eosl": tc.eosl,
			"open": map[string]int64{"critical": tc.c.Critical, "high": tc.c.High, "medium": tc.c.Medium, "low": tc.c.Low, "none": tc.c.None, "unknown": tc.c.Unknown},
		})
		if err != nil {
			t.Fatal(err)
		}
		if want, got := Rank(g, tc.c, tc.eosl), catalogue.GradeRank(raw); got != want {
			t.Errorf("%s %+v eosl=%v: the Bastion ranks %d, the main installation %d", g, tc.c, tc.eosl, got, want)
		}
	}
	if catalogue.GradeRank(nil) != 0 || catalogue.GradeRank(json.RawMessage("null")) != 0 {
		t.Error("a summary without a grade has a rank")
	}
}
