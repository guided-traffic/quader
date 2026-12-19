package ciworkflows

import (
	"slices"
	"strings"
	"testing"
)

// R-ARCH-028: the conformance kit's time bounds (a crafted input is rejected within 5 s) hold for the code as it ships. The unit job
// runs the kit under the race detector, which stretches them, so a job Semantic Release needs runs it once more through
// `make test-kit-bounds`: without the race detector and the coverage, with the build's flags, after the job's `make build`, whose
// packages it takes (Q-ARCH-1278). Its pattern selects every format's kit test; the architecture test
// TestR_ARCH_028_EveryFormatsKitTestRunsInTheKitsTimeBounds holds the names to it (Q-ARCH-1396).
func TestR_ARCH_028_TheKitsTimeBoundsRunWithoutTheRaceDetectorInAGatingJob(t *testing.T) {
	t.Parallel()
	line := goTestLine(makeDryRun(t, "test-kit-bounds"))
	for _, want := range []string{"CGO_ENABLED=0", "-trimpath", "-count=1", "-run 'TestR_ARCH_010|_Conformance$'", "./internal/formats/..."} {
		if !strings.Contains(line, want) {
			t.Errorf("make test-kit-bounds runs %q; it lacks %q", line, want)
		}
	}
	for _, not := range []string{"-race", "-cover"} {
		if strings.Contains(line, not) {
			t.Errorf("make test-kit-bounds runs %q; the bounds hold without %s", line, not)
		}
	}
	w := loadWorkflows(t)["release.yml"]
	gating := needsOf(w.Jobs["semantic-release"])
	var runners []string
	for _, id := range gating {
		j := w.Jobs[id]
		kit := stepIndex(j, func(s step) bool { return strings.Contains(s.Run, "make test-kit-bounds") })
		if kit < 0 {
			continue
		}
		runners = append(runners, id)
		if build := stepIndex(j, func(s step) bool { return strings.Contains(s.Run, "make build") }); build < 0 || build > kit {
			t.Errorf("job %s runs make test-kit-bounds at step %d without a make build before it (step %d): the kit compiles the module again", id, kit, build)
		}
	}
	if len(runners) != 1 {
		t.Errorf("the jobs Semantic Release needs that run make test-kit-bounds: %v, want one", runners)
	}
	if slices.Contains(gating, "unit") && strings.Contains(makeDryRun(t, "test", "PKGS=ciworkflows-pkgs"), "TestR_ARCH_010") {
		t.Errorf("make test runs the kit's bounds as well: the unit job pays for them a second time")
	}
}
