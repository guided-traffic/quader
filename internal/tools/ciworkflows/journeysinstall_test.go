package ciworkflows

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// journeysInstallTree is a repository root with the script, those it calls and web/, where npm, node and npx are stubs: npm sleeps
// STUB_SLEEP seconds, logs its call and exits STUB_NPM; node finds every package there; npx logs its call and exits 0.
func journeysInstallTree(t *testing.T) (root, bin string) {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not on PATH")
	}
	root, bin = t.TempDir(), t.TempDir()
	for _, name := range []string{
		".github/scripts/journeys-install.sh", ".github/scripts/playwright-install.sh", ".github/scripts/fetch.sh",
		"deploy/ui-dev/web-packages.sh", "deploy/ui-dev/instance.sh",
	} {
		write(t, filepath.Join(root, name), readRepoFile(t, name))
		if err := os.Chmod(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	stubs := map[string]string{
		"npm":  "#!/usr/bin/env bash\nsleep \"${STUB_SLEEP:-0}\"\necho \"npm $* in $(basename \"$PWD\")\" >> \"$STUB_LOG\"\nexit \"${STUB_NPM:-0}\"\n",
		"node": "#!/usr/bin/env bash\n",
		"npx":  "#!/usr/bin/env bash\necho \"npx $*\" >> \"$STUB_LOG\"\n",
	}
	for name, text := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root, bin
}

func journeysInstall(t *testing.T, root, bin string, env []string, arg string) (int, string) {
	t.Helper()
	cmd := exec.Command("bash", filepath.Join(root, ".github", "scripts", "journeys-install.sh"), arg)
	cmd.Dir = root
	cmd.Env = append([]string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "STUB_LOG=" + filepath.Join(root, "calls.log"), "QUADER_FETCH_PAUSE=0"}, env...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return exit.ExitCode(), string(out)
	case err != nil:
		t.Fatal(err)
	}
	return 0, string(out)
}

// start returns while the install still runs; wait returns when it ended, with its output and its status: the packages through
// web-packages.sh, then the browser through playwright-install.sh. About a second (the stub's npm sleeps one).
func TestJourneysInstallRunsInTheBackgroundAndWaitTakesItsEnd(t *testing.T) {
	t.Parallel()
	root, bin := journeysInstallTree(t)
	began := time.Now()
	if status, out := journeysInstall(t, root, bin, []string{"STUB_SLEEP=1"}, "start"); status != 0 {
		t.Fatalf("start exited %d:\n%s", status, out)
	}
	if took := time.Since(began); took > 900*time.Millisecond {
		t.Errorf("start took %v; it returns at once and leaves the install running", took)
	}
	status, out := journeysInstall(t, root, bin, nil, "wait")
	if status != 0 {
		t.Fatalf("wait exited %d:\n%s", status, out)
	}
	raw, err := os.ReadFile(filepath.Join(root, "calls.log"))
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSpace(string(raw)), "\n")
	want := []string{"npm ci in web", "npx playwright install-deps --dry-run chromium", "npx playwright install chromium"}
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Errorf("calls %q, want %q", calls, want)
	}
	if !strings.Contains(out, "ended with status 0") || !strings.Contains(out, "fetching the browser only") {
		t.Errorf("wait does not print the install's output and its end:\n%s", out)
	}
}

// Three failed attempts of npm ci fail wait, and the browser is not fetched.
func TestJourneysInstallAFailedInstallFailsTheWait(t *testing.T) {
	t.Parallel()
	root, bin := journeysInstallTree(t)
	if status, out := journeysInstall(t, root, bin, []string{"STUB_NPM=3"}, "start"); status != 0 {
		t.Fatalf("start exited %d:\n%s", status, out)
	}
	if status, out := journeysInstall(t, root, bin, nil, "wait"); status != 1 || !strings.Contains(out, "failed in 3 attempts") {
		t.Fatalf("wait exited %d, want 1 after three attempts:\n%s", status, out)
	}
	raw, _ := os.ReadFile(filepath.Join(root, "calls.log"))
	if strings.Contains(string(raw), "npx") {
		t.Errorf("the browser was fetched after a failed npm ci:\n%s", raw)
	}
}

// wait without start, and a wait past its limit, fail with a sentence instead of waiting for the step's timeout.
func TestJourneysInstallAWaitWithoutAnInstallFails(t *testing.T) {
	t.Parallel()
	root, bin := journeysInstallTree(t)
	if status, out := journeysInstall(t, root, bin, nil, "wait"); status != 1 || !strings.Contains(out, "was not started") {
		t.Errorf("wait without start: status %d, want 1 and why:\n%s", status, out)
	}
	if status, out := journeysInstall(t, root, bin, []string{"STUB_SLEEP=1"}, "start"); status != 0 {
		t.Fatalf("start exited %d:\n%s", status, out)
	}
	if status, out := journeysInstall(t, root, bin, []string{"JOURNEYS_INSTALL_TIMEOUT=0"}, "wait"); status != 1 || !strings.Contains(out, "did not end within 0 s") {
		t.Errorf("wait past its limit: status %d, want 1 and why:\n%s", status, out)
	}
	// The install of this case ends before the directory is removed.
	if status, out := journeysInstall(t, root, bin, nil, "wait"); status != 0 {
		t.Errorf("the second wait exited %d:\n%s", status, out)
	}
}
