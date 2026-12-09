package ciworkflows

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

// legTemplate is the reusable workflow every format's e2e leg calls (docs/developer/releasing.md#a-formats-e2e-leg); legName is the
// name of every e2e job, the set it runs (CLAUDE.md, "Stage: CI and releases").
const (
	legTemplate = "./.github/workflows/e2e-leg.yml"
	legName     = "e2e (${{ matrix.set }})"
)

// Every format's leg of Test and Release (e2e-<format>) and of the nightly (format-<format>) is one call of the leg template with
// the format's name, under the name of every e2e job, so a new format's leg is that call and nothing else, and the rules the other
// tests hold for the expanded jobs hold for every format's leg alike. Milliseconds, the workflow files only.
func TestEveryFormatsLegCallsTheLegTemplate(t *testing.T) {
	t.Parallel()
	all := loadWorkflows(t)
	for _, f := range e2eFormats {
		for _, at := range []struct{ file, job string }{{"release.yml", "e2e-" + f}, {"performance.yml", "format-" + f}} {
			j, ok := all[at.file].Jobs[at.job]
			if !ok {
				t.Errorf("%s has no job %s", at.file, at.job)
				continue
			}
			if j.Uses != legTemplate || j.With["format"] != f {
				t.Errorf("%s job %s calls %q with format %q; want %s with format %s", at.file, at.job, j.Uses, j.With["format"], legTemplate, f)
			}
			if j.Name != legName {
				t.Errorf("%s job %s is named %q; an e2e job is named %s", at.file, at.job, j.Name, legName)
			}
		}
	}
}

// The leg template runs with the environment of the workflows that call it: GitHub does not pass a caller's env on to the called
// workflow, so the template repeats it, and this holds the two equal (the tools' thread limits, LOCAL_CORES). Milliseconds.
func TestTheLegTemplateRunsWithItsCallersEnvironment(t *testing.T) {
	t.Parallel()
	env := func(file string) map[string]string {
		raw, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", file))
		if err != nil {
			t.Fatal(err)
		}
		var w struct {
			Env map[string]string `yaml:"env"`
		}
		if err := yaml.Unmarshal(raw, &w); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		return w.Env
	}
	template := env(filepath.Base(legTemplate))
	if len(template) == 0 {
		t.Fatalf("%s sets no env; the test reads it wrongly", legTemplate)
	}
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			if j.Uses == legTemplate && !maps.Equal(env(file), template) {
				t.Errorf("%s (job %s calls the leg template) has the env %v; the template has %v", file, name, env(file), template)
				break
			}
		}
	}
}
