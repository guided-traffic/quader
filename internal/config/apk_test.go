package config

import (
	"testing"
	"time"
)

func TestApkDefaults(t *testing.T) {
	c := mustLoad(t, Options{Environ: servableEnv(), Command: CommandServe}).Config
	if a := c.Apk; a.IndexDelay != 2*time.Second || a.IndexWaitMax != 30*time.Second {
		t.Errorf("apk = %+v", a)
	}
}

func TestApkRanges(t *testing.T) {
	cases := []struct {
		name, yaml, key string
		bad             bool
	}{
		{"an index delay below 1s", "apk:\n  index_delay: 999ms\n", "apk.index_delay", true},
		{"an index delay of 60s", "apk:\n  index_delay: 60s\n", "apk.index_delay", false},
		{"an index delay above 60s", "apk:\n  index_delay: 61s\n", "apk.index_delay", true},
		{"an index wait below 1s", "apk:\n  index_wait_max: 500ms\n", "apk.index_wait_max", true},
		{"an index wait above 120s", "apk:\n  index_wait_max: 121s\n", "apk.index_wait_max", true},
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
