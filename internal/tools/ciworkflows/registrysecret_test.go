package ciworkflows

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestOnlyThePublishingWorkflowHoldsTheWritingRegistryToken keeps the Docker Hub token that may publish the image out of every
// workflow that runs the code of a pull request. Those workflows pull public images and log in with the read-only token; the
// token that can write is named in build.yml alone, which a release starts, and there only in the jobs that push an image.
func TestOnlyThePublishingWorkflowHoldsTheWritingRegistryToken(t *testing.T) {
	dir := filepath.Join(repoRoot, ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	const writing, reading = "secrets.DOCKERHUB_PAT", "secrets.DOCKERHUB_READ_TOKEN"
	seenReading := false
	for _, e := range entries {
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if e.Name() == "build.yml" {
			if !strings.Contains(text, writing) {
				t.Errorf("build.yml no longer names %s: where does the release log in to publish?", writing)
			}
			var release struct {
				Jobs map[string]yaml.Node `yaml:"jobs"`
			}
			if err := yaml.Unmarshal(raw, &release); err != nil {
				t.Fatal(err)
			}
			for name, node := range release.Jobs {
				job, err := yaml.Marshal(&node)
				if err != nil {
					t.Fatal(err)
				}
				pushes := slices.ContainsFunc(loadWorkflows(t)["build.yml"].Jobs[name].Steps, func(s step) bool {
					return strings.Contains(s.With["outputs"], "push=true")
				})
				if strings.Contains(string(job), writing) && !pushes {
					t.Errorf("the job %s of build.yml pushes no image and names %s: it logs in with %s", name, writing, reading)
				}
			}
			continue
		}
		if strings.Contains(text, writing) {
			t.Errorf("%s names %s: a job that runs a pull request's code logs in with %s", e.Name(), writing, reading)
		}
		seenReading = seenReading || strings.Contains(text, reading)
	}
	if !seenReading {
		t.Errorf("no workflow names %s", reading)
	}
}
