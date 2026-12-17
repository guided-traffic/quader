package config

import (
	"testing"
	"time"
)

func TestR_CONDA_018_TheIntervalOfTheBuiltClassicIndex(t *testing.T) {
	if got := mustLoad(t, Options{Environ: servableEnv(), Command: CommandServe}).Config.Conda.VirtualIndexInterval; got != time.Minute {
		t.Errorf("conda.virtual_index_interval = %s, want the default 60s", got)
	}
	cases := []struct {
		name, yaml string
		bad        bool
	}{
		{"below 10s", "conda:\n  virtual_index_interval: 9s\n", true},
		{"10s", "conda:\n  virtual_index_interval: 10s\n", false},
		{"one hour", "conda:\n  virtual_index_interval: 1h\n", false},
		{"above one hour", "conda:\n  virtual_index_interval: 61m\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := loadM2(t, c.yaml)
			if got := hasIssue(err, "conda.virtual_index_interval"); got != c.bad {
				t.Fatalf("issue = %v, want %v (%v)", got, c.bad, err)
			}
		})
	}
}
