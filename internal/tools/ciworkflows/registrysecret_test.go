package ciworkflows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOnlyThePublishingWorkflowHoldsTheWritingRegistryToken keeps the Docker Hub token that may publish the image out of every
// workflow that runs the code of a pull request. Those workflows pull public images and log in with the read-only token; the
// token that can write is named in build.yml alone, which a release starts.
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
