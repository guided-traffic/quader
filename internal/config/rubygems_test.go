package config

import (
	"testing"
	"time"
)

func TestR_GEMS_020_TheIntervalOfTheBuiltIndex(t *testing.T) {
	if got := mustLoad(t, Options{Environ: servableEnv(), Command: CommandServe}).Config.RubyGems.VirtualIndexInterval; got != time.Minute {
		t.Errorf("rubygems.virtual_index_interval = %s, want the default 60s", got)
	}
	cases := []struct {
		name, yaml string
		bad        bool
	}{
		{"below 10s", "rubygems:\n  virtual_index_interval: 9s\n", true},
		{"10s", "rubygems:\n  virtual_index_interval: 10s\n", false},
		{"above one hour", "rubygems:\n  virtual_index_interval: 61m\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := loadM2(t, c.yaml)
			if got := hasIssue(err, "rubygems.virtual_index_interval"); got != c.bad {
				t.Fatalf("issue = %v, want %v (%v)", got, c.bad, err)
			}
		})
	}
}
