package ciworkflows

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestR_ARCH_003_TheImagesWebStageBuildsAsTheGatingJob holds the bundle a release ships to the way the job web builds and checks it
// before the release (Q-ARCH-5540): the official glibc build of the pinned Node.js, no build cache (CI=true, which the hosting service
// sets in every job), and the workflow's bound of the workers, which a build container does not inherit. Milliseconds, two files.
func TestR_ARCH_003_TheImagesWebStageBuildsAsTheGatingJob(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var release struct {
		Env map[string]string `yaml:"env"`
	}
	if err := yaml.Unmarshal(raw, &release); err != nil {
		t.Fatal(err)
	}
	workers := release.Env["NG_BUILD_MAX_WORKERS"]
	if workers == "" {
		t.Fatal("release.yml sets no NG_BUILD_MAX_WORKERS: this test compares nothing")
	}

	// What the stage's build sees: the ENV lines above it.
	lines := stageLines(t, readRepoFile(t, "Containerfile"), "web")
	build := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "RUN ") && strings.Contains(l, "npm run build:embed") })
	if build < 0 {
		t.Fatal("the stage web runs no build:embed")
	}
	env := map[string]string{}
	pair := regexp.MustCompile(`([A-Z_][A-Z0-9_]*)=(\S+)`)
	for _, l := range lines[:build] {
		if strings.HasPrefix(l, "ENV ") {
			for _, m := range pair.FindAllStringSubmatch(l, -1) {
				env[m[1]] = m[2]
			}
		}
	}
	for name, want := range map[string]string{"CI": "true", "NG_BUILD_MAX_WORKERS": workers} {
		if env[name] != want {
			t.Errorf("the stage web builds with %s=%q, the job that gates the release with %q", name, env[name], want)
		}
	}

	if tag, _, _ := strings.Cut(pinValue(t, "NODE_BUILD_IMAGE"), "@"); !strings.HasSuffix(tag, "-trixie-slim") {
		t.Errorf("NODE_BUILD_IMAGE is %s, want the slim Debian variant (glibc), as every other build of the web runs on", tag)
	}
}
