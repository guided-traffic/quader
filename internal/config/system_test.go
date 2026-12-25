package config

import (
	"strings"
	"testing"
)

// TestR_OPS_1080_TheConfiguredReleaseCheck: system.release_check is empty by default, so that the administrator's switch applies, takes
// daily and never, and the address of the index is an absolute one that carries no secret and no query.
func TestR_OPS_1080_TheConfiguredReleaseCheck(t *testing.T) {
	s := mustLoad(t, Options{Environ: servableEnv(), Command: CommandServe}).Config.System
	if s.ReleaseCheck != "" || FactoryReleaseCheck != ReleaseCheckDaily || s.ReleaseIndexURL != "https://guided-traffic.github.io/quader/index.yaml" {
		t.Errorf("defaults: %q, %q, %q", s.ReleaseCheck, FactoryReleaseCheck, s.ReleaseIndexURL)
	}
	for _, good := range []string{"release_check: daily", "release_check: never", `release_index_url: "http://mirror.example:8080/quader/index.yaml"`} {
		if _, err := loadM2(t, "system:\n  "+good+"\n"); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for bad, key := range map[string]string{
		"release_check: weekly":                                      "system.release_check",
		`release_check: "off"`:                                       "system.release_check",
		`release_index_url: ""`:                                      "system.release_index_url",
		`release_index_url: "index.yaml"`:                            "system.release_index_url",
		`release_index_url: "file:///etc/index.yaml"`:                "system.release_index_url",
		`release_index_url: "https://user@mirror.example/i.yaml"`:    "system.release_index_url",
		`release_index_url: "https://mirror.example/i.yaml?token=a"`: "system.release_index_url",
	} {
		if _, err := loadM2(t, "system:\n  "+bad+"\n"); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: %v, want an error naming %s", bad, err, key)
		}
	}
}
