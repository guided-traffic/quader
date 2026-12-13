package maven

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

// TestR_MVN_009_TheSweepIsOffAndItsWindowHoldsSevenDays: the schema's sweep of superseded snapshot builds is off by default, its window
// holds rows.DefaultSnapshotBuildRetentionDays (7, Q-MVN-27) from 1 to rows.MaxSnapshotBuildRetentionDays, the numbers the task
// maven-sweep reads a document by, and both are settings of a local repository. Unit, microseconds.
func TestR_MVN_009_TheSweepIsOffAndItsWindowHoldsSevenDays(t *testing.T) {
	var doc struct {
		Properties map[string]struct {
			Type    string   `json:"type"`
			Default any      `json:"default"`
			Minimum *int     `json:"minimum"`
			Maximum *int     `json:"maximum"`
			Classes []string `json:"x-quader-classes"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(settingsSchema, &doc); err != nil {
		t.Fatal(err)
	}
	sweep, window := doc.Properties["snapshotBuildSweep"], doc.Properties["snapshotBuildRetentionDays"]
	if sweep.Type != "boolean" || sweep.Default != false || len(sweep.Classes) != 1 || sweep.Classes[0] != "local" {
		t.Errorf("snapshotBuildSweep %+v, want a boolean of a local repository, false by default", sweep)
	}
	if window.Type != "integer" || window.Default != float64(rows.DefaultSnapshotBuildRetentionDays) || window.Minimum == nil || *window.Minimum != 1 ||
		window.Maximum == nil || *window.Maximum != rows.MaxSnapshotBuildRetentionDays || len(window.Classes) != 1 || window.Classes[0] != "local" {
		t.Errorf("snapshotBuildRetentionDays %+v, want an integer of a local repository holding %d, 1 to %d", window,
			rows.DefaultSnapshotBuildRetentionDays, rows.MaxSnapshotBuildRetentionDays)
	}
	if rows.DefaultSnapshotBuildRetentionDays != 7 {
		t.Errorf("the window's default is %d days, the owner's 7 (Q-MVN-27)", rows.DefaultSnapshotBuildRetentionDays)
	}
}
