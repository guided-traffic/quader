package formats_test

import (
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_REPO_065_AContentAboveTheBoundIsListedOneFileLonger: a version of more files than a background download stores is listed with one
// file more than the bound, by a probe's files and by a plan's, so that the run that meets it ends bounded; one at the bound is listed
// as it is. Milliseconds; 10,002 paths of a few bytes in memory.
func TestR_REPO_065_AContentAboveTheBoundIsListedOneFileLonger(t *testing.T) {
	for _, tc := range []struct{ files, want int }{
		{formats.MaxProbeFiles, formats.MaxProbeFiles},
		{formats.MaxProbeFiles + 2, formats.MaxProbeFiles + 1},
	} {
		var p formats.Probe
		plan := discover.Plan{Name: "big"}
		for i := range tc.files {
			path := strconv.Itoa(i)
			p.Files = append(p.Files, formats.Path{Path: path})
			plan.Items = append(plan.Items, discover.Item{Version: "1", Path: path})
		}
		if got := len(formats.ProbeFiles(p)); got != tc.want {
			t.Errorf("a probe of %d files lists %d, want %d", tc.files, got, tc.want)
		}
		if got, _ := formats.ProbeFromPlan(plan, "1"); len(got.Files) != tc.want {
			t.Errorf("a plan of %d files lists %d, want %d", tc.files, len(got.Files), tc.want)
		}
	}
}
