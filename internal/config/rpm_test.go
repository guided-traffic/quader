package config

import (
	"testing"
	"time"
)

// TestR_RPM_012_Config: the rpm section's defaults and ranges. Milliseconds.
func TestR_RPM_012_Config(t *testing.T) {
	c := mustLoad(t, Options{Environ: servableEnv(), Command: CommandServe}).Config
	if r := c.RPM; r.IndexDelay != 2*time.Second || r.MetadataKeep != time.Hour || r.IndexWaitMax != 30*time.Second || r.VirtualIndexInterval != time.Minute {
		t.Errorf("rpm = %+v", r)
	}
	cases := []struct {
		name, yaml, key string
		bad             bool
	}{
		{"an index delay below 1s", "rpm:\n  index_delay: 999ms\n", "rpm.index_delay", true},
		{"an index delay above 60s", "rpm:\n  index_delay: 61s\n", "rpm.index_delay", true},
		{"a keep below 10m", "rpm:\n  metadata_keep: 9m\n", "rpm.metadata_keep", true},
		{"a keep of 7d", "rpm:\n  metadata_keep: 168h\n", "rpm.metadata_keep", false},
		{"a keep above 7d", "rpm:\n  metadata_keep: 169h\n", "rpm.metadata_keep", true},
		{"an index wait above 120s", "rpm:\n  index_wait_max: 121s\n", "rpm.index_wait_max", true},
		{"a virtual interval below 10s", "rpm:\n  virtual_index_interval: 9s\n", "rpm.virtual_index_interval", true},
		{"a virtual interval of 1h", "rpm:\n  virtual_index_interval: 1h\n", "rpm.virtual_index_interval", false},
		{"a virtual interval above 1h", "rpm:\n  virtual_index_interval: 61m\n", "rpm.virtual_index_interval", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := loadM2(t, c.yaml)
			if got := hasIssue(err, c.key); got != c.bad {
				t.Fatalf("issue on %s = %v, want %v (%v)", c.key, got, c.bad, err)
			}
		})
	}
}
