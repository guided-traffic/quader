//go:build chart

package chart_test

import (
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestR_STOR_071_TheTestClustersRunNoScrubOnItsSchedule: the value files of the test clusters (values-dev.yaml, and the vuln profile
// on top of it as lib.sh layers it) turn the scheduled scrub off. A links case alters a stored object behind Quader's back and needs
// the client to refuse it (R-STOR-071); the scrub fires at minute 7 of every hour (R-STOR-027), reads every copy not yet verified and
// marked the altered one corrupt in the second between the overwrite and the pull, so that the client met Quader's refusal instead
// (2026-12-21, run 50702623198).
func TestR_STOR_071_TheTestClustersRunNoScrubOnItsSchedule(t *testing.T) {
	t.Parallel()
	dev := filepath.Join("deploy", "dev")
	for name, files := range map[string][]string{
		"values-dev.yaml":                    {filepath.Join(repoRoot, dev, "values-dev.yaml")},
		"values-dev.yaml + values-vuln.yaml": {filepath.Join(repoRoot, dev, "values-dev.yaml"), filepath.Join(repoRoot, dev, "values-vuln.yaml")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, docs := render(t, files)
			var cfg doc
			if err := yaml.Unmarshal([]byte(str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")), &cfg); err != nil {
				t.Fatal(err)
			}
			scrub, ok := at(cfg, "maintenance", "tasks", "scrub").(map[string]any)
			if !ok {
				t.Fatalf("maintenance.tasks names no scrub, so the binary's default runs it at minute 7 of every hour: %v", at(cfg, "maintenance", "tasks"))
			}
			if scrub["enabled"] != false {
				t.Fatalf("maintenance.tasks.scrub = %v, want it disabled", scrub)
			}
		})
	}
}
