package ciworkflows

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// The nightly fuzzes the formats' readers in one job whose time is fixed: no matrix, no lane, one run of make fuzz-formats with a
// budget, which make hands to the rotation (Q-ARCH-33440). A job or a leg per format would grow with the formats.
func TestR_ARCH_028_TheFormatsReadersAreFuzzedInOneJobOfAFixedTime(t *testing.T) {
	t.Parallel()
	jobs := loadWorkflows(t)["performance.yml"].Jobs
	budget := regexp.MustCompile(`^make fuzz-formats FORMATS_FUZZ_BUDGET=(\S+)$`)
	found := 0
	for id, j := range jobs {
		for _, s := range j.Steps {
			if !strings.Contains(s.Run, "fuzz-formats") {
				continue
			}
			found++
			if !j.Strategy.IsZero() || j.RunsOn != "self-hosted" {
				t.Errorf("job %s runs on %q, with a matrix: %v; want one leg on self-hosted, beside the lanes", id, j.RunsOn, !j.Strategy.IsZero())
			}
			m := budget.FindStringSubmatch(strings.TrimSpace(s.Run))
			if m == nil {
				t.Errorf("job %s runs %q without a budget of its own", id, s.Run)
				continue
			}
			d, err := time.ParseDuration(m[1])
			if err != nil || d > 12*time.Minute {
				t.Errorf("job %s fuzzes for %s, want at most the 12 minutes of Q-ARCH-33440 (%v)", id, m[1], err)
			}
			if limit, ok := minutes(s.TimeoutMinutes); !ok || time.Duration(limit)*time.Minute < d+3*time.Minute {
				t.Errorf("job %s: a step limit of %v minutes ends the run before it has reported", id, s.TimeoutMinutes.Value)
			}
			if out := makeDryRun(t, "fuzz-formats", "FORMATS_FUZZ_BUDGET="+m[1]); !strings.Contains(out, "./internal/tools/fuzzrotation -budget "+m[1]+" ") {
				t.Errorf("make fuzz-formats does not hand on its budget:\n%s", out)
			}
		}
	}
	if found != 1 {
		t.Errorf("%d steps of the nightly fuzz the formats' readers, want one", found)
	}
}
