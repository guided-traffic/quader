package config

import (
	"testing"
	"time"
)

// TestR_OPS_027_TheSupportSectionKeepsTheCPUProfileInsideTheDeadline: the defaults of the section support are the ones R-OPS-027
// names (7 days, 2 minutes, 60 s), and a CPU profile as long as the collection's deadline is refused naming the key, since the replica
// could not upload its part. Unit, milliseconds.
func TestR_OPS_027_TheSupportSectionKeepsTheCPUProfileInsideTheDeadline(t *testing.T) {
	l, err := loadWith(t)
	if err != nil {
		t.Fatal(err)
	}
	if s := l.Config.Support; s.BundleRetentionDays != 7 || s.CollectTimeout != 2*time.Minute || s.MaxCPUProfileSeconds != 60 {
		t.Errorf("defaults: %+v", s)
	}
	if _, err := loadWith(t, "QUADER_SUPPORT_MAX_CPU_PROFILE_SECONDS=120"); !hasIssue(err, "support.max_cpu_profile_seconds") {
		t.Errorf("a CPU profile of 120 s with a deadline of 2 min: %v", err)
	}
	if _, err := loadWith(t, "QUADER_SUPPORT_COLLECT_TIMEOUT=10s", "QUADER_SUPPORT_MAX_CPU_PROFILE_SECONDS=0"); err != nil {
		t.Errorf("the shortest deadline without CPU profiles: %v", err)
	}
}
