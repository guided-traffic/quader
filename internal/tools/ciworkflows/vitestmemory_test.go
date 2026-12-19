package ciworkflows

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"go.yaml.in/yaml/v3"
)

// runsVitest: a step that starts a Vitest run of the web workspace, the unit tests or the dialog states.
var runsVitest = regexp.MustCompile(`(^|[\s;&|(])(make (web-test|ui-states)|npm test|ng test|ng run web:states)\b`)

// webTestMemory: the size WEB_TEST_MEMORY takes, as a pod's spec writes it (web/scripts/test-workers.mjs reads the same forms).
var webTestMemory = regexp.MustCompile(`^\d+(\.\d+)?(Ki|Mi|Gi|Ti)?B?$`)

// Vitest's workers follow the memory a run may use (web/scripts/test-workers.mjs, docs/developer/build-and-test.md, "The web tests'
// memory"). A self-hosted runner pod sets its memory limit on the pod's cgroup, above the runner's container, where the run cannot see
// it, so a job that starts Vitest there states it as WEB_TEST_MEMORY; and no workflow sets a count of its own with VITEST_MAX_WORKERS,
// which would override the one the run derives. Milliseconds.
func TestEveryJobThatRunsVitestStatesItsMemory(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join(repoRoot, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatal(err)
	}
	type envs = map[string]*string
	value := func(name string, levels ...envs) (string, bool) {
		for i := len(levels) - 1; i >= 0; i-- { // the innermost env wins
			if v, ok := levels[i][name]; ok && v != nil {
				return *v, true
			}
		}
		return "", false
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var w struct {
			Env  envs `yaml:"env"`
			Jobs map[string]struct {
				RunsOn yaml.Node `yaml:"runs-on"`
				Env    envs      `yaml:"env"`
				Steps  []struct {
					Name string `yaml:"name"`
					Run  string `yaml:"run"`
					Env  envs   `yaml:"env"`
				} `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(raw, &w); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if _, ok := w.Env["VITEST_MAX_WORKERS"]; ok {
			t.Errorf("%s sets VITEST_MAX_WORKERS, which overrides the workers a run derives from its memory", filepath.Base(f))
		}
		for id, j := range w.Jobs {
			if _, ok := j.Env["VITEST_MAX_WORKERS"]; ok {
				t.Errorf("%s, job %s sets VITEST_MAX_WORKERS, which overrides the workers a run derives from its memory", filepath.Base(f), id)
			}
			selfHosted := j.RunsOn.Value == "self-hosted" || j.RunsOn.Value == "large"
			for _, s := range j.Steps {
				if _, ok := s.Env["VITEST_MAX_WORKERS"]; ok {
					t.Errorf("%s, job %s, step %q sets VITEST_MAX_WORKERS", filepath.Base(f), id, s.Name)
				}
				if !selfHosted || !runsVitest.MatchString(s.Run) {
					continue
				}
				if v, ok := value("WEB_TEST_MEMORY", w.Env, j.Env, s.Env); !ok || !webTestMemory.MatchString(v) {
					t.Errorf("%s, job %s, step %q starts Vitest on a self-hosted pod without its memory as WEB_TEST_MEMORY (got %q)", filepath.Base(f), id, s.Name, v)
				}
			}
		}
	}
}
