package ciworkflows

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Every npm ci of the pipeline and of the development tooling has a bound and three attempts (Q-ARCH-639), through fetch.sh, and the
// web workspace's stand in one place, web-packages.sh, whose attempt counts only when no package is missing. The release image's stage
// web, whose build context holds no script of .github, does the same in a loop of its own, apart from the build, which is not
// repeated (Q-ARCH-5540). Milliseconds, a few files, the loop with stubs.
func TestEveryNpmInstallIsBoundedAndTriedAgain(t *testing.T) {
	t.Parallel()
	const releaseTools = `.github/scripts/fetch.sh "npm ci of the release tools" 90 3 npm ci `
	want := []string{
		".github/workflows/release.yml: run: " + releaseTools + "--ignore-scripts",
		"Makefile: " + releaseTools + "--no-fund --ignore-scripts",
		`deploy/ui-dev/web-packages.sh: if ! "$root/.github/scripts/fetch.sh" "npm ci of the web workspace" 300 3 bash -c 'npm ci && node scripts/installed-packages.mjs'; then`,
	}
	if got := npmInstalls(t); !slices.Equal(got, want) {
		t.Errorf("the installs of npm packages are\n%s\nwant\n%s\nThe web workspace's go through deploy/ui-dev/web-packages.sh --ci",
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	runs := dockerRuns(strings.Join(stageLines(t, readRepoFile(t, "Containerfile"), "web"), "\n"))
	at := slices.IndexFunc(runs, func(r string) bool { return strings.Contains(r, "npm ci") })
	if at < 0 || strings.Contains(runs[at], "npm run") {
		t.Fatalf("the stage web has no RUN for the install alone, apart from the build: %q", runs)
	}
	for _, c := range []struct {
		incomplete, npm string
		attempts        int
		ok              bool
	}{
		{"0", "0", 1, true},
		{"1", "0", 2, true},  // a package was left out once
		{"9", "0", 3, false}, // and every time
		{"0", "1", 3, false}, // npm ci itself fails
	} {
		calls, ok := runWebStageInstall(t, runs[at], "STUB_INCOMPLETE="+c.incomplete, "STUB_NPM="+c.npm)
		if n := strings.Count(calls, "timeout -k 10 300 npm ci --loglevel=http\n"); n != c.attempts || ok != c.ok {
			t.Errorf("%s incomplete installs, npm's exit %s: %d bounded attempts, success %v; want %d and %v\n%s",
				c.incomplete, c.npm, n, ok, c.attempts, c.ok, calls)
		}
	}
}

// npmInstalls are the commands that install npm packages in the workflows, actions and scripts of .github, the scripts of
// deploy/ui-dev and the Makefile, "<file>: <line>", sorted. A comment, a message, a step's name and a target's help run nothing.
func npmInstalls(t *testing.T) []string {
	t.Helper()
	install := regexp.MustCompile(`\bnpm\s+(ci|install|i)\b`)
	var got []string
	scan := func(path string) {
		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(readRepoFile(t, rel), "\n") {
			line = strings.TrimPrefix(strings.TrimSpace(line), "- ")
			if install.MatchString(line) && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "echo ") &&
				!strings.HasPrefix(line, "name: ") && !strings.Contains(line, ": ## ") {
				got = append(got, filepath.ToSlash(rel)+": "+line)
			}
		}
	}
	for _, dir := range []string{".github", "deploy/ui-dev"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, dir), func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && slices.Contains([]string{".yml", ".yaml", ".sh"}, filepath.Ext(path)) {
				scan(path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	scan(filepath.Join(repoRoot, "Makefile"))
	slices.Sort(got)
	return got
}

// runWebStageInstall runs the command of the stage's RUN as BuildKit does, by /bin/sh, with stubs of what it calls, and returns their
// calls and whether it succeeded.
func runWebStageInstall(t *testing.T, run string, env ...string) (calls string, ok bool) {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	for name, text := range map[string]string{
		"timeout": "echo \"timeout $*\" >> \"$STUB_LOG\"\nshift 3\nexec \"$@\"\n",
		"npm":     "exit \"$STUB_NPM\"\n",
		"node":    incompleteNode,
		"sleep":   "exit 0\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/usr/bin/env bash\n"+text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("/bin/sh", "-c", run)
	cmd.Dir = t.TempDir()
	cmd.Env = append([]string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "STUB_LOG=" + log}, env...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return readOr(log, "") + string(out), err == nil
}
