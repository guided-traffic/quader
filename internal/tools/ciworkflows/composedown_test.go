package ciworkflows

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestAComposeDownThatFailsIsTriedOnceMoreAndSaysSo: test/integration/compose-down.sh tries a failed `docker compose down` a second time,
// leaves the first failure in the output with the processes that can hold a container, and fails when the second attempt does. docker is
// a stub whose first STUB_FAILS calls of compose exit with 17. Unit, tens of milliseconds.
func TestAComposeDownThatFailsIsTriedOnceMoreAndSaysSo(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not on PATH")
	}
	const stub = `#!/usr/bin/env bash
if [ "$1" = run ]; then
  printf 'Name:\tshim\nState:\tS (sleeping)\nTgid:\t7\nPid:\t7\nPPid:\t1\nName:\tweed\nState:\tZ (zombie)\nTgid:\t9\nPid:\t9\nPPid:\t7\n'
  exit 0
fi
echo "$*" >> "$STUB_LOG"
[ "$(wc -l < "$STUB_LOG")" -gt "$STUB_FAILS" ] || exit 17
`
	const held = "process 9 thread 9 (weed) Z, parent 7 (shim) S"
	for _, c := range []struct {
		name, fails string
		calls, code int
		says        bool
	}{
		{"the first attempt ends every container", "0", 1, 0, false},
		{"the second attempt does", "1", 2, 0, true},
		{"neither does", "2", 2, 17, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write(t, filepath.Join(dir, "docker"), stub)
			if err := os.Chmod(filepath.Join(dir, "docker"), 0o755); err != nil { //nolint:gosec // G302: a stub the script runs
				t.Fatal(err)
			}
			log := filepath.Join(dir, "calls")
			cmd := exec.Command("bash", filepath.Join(repoRoot, "test/integration/compose-down.sh"), "-p", "x", "down", "-v")
			cmd.Env = []string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"), "STUB_LOG=" + log, "STUB_FAILS=" + c.fails}
			out, err := cmd.CombinedOutput()
			code := 0
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != c.code {
				t.Errorf("exit %d, want %d\n%s", code, c.code, out)
			}
			raw, err := os.ReadFile(log) //nolint:gosec // G304: a file of this test
			if err != nil {
				t.Fatal(err)
			}
			if got, want := string(raw), strings.Repeat("compose -p x down -v\n", c.calls); got != want {
				t.Errorf("docker was called with\n%swant\n%s", got, want)
			}
			if said := strings.Contains(string(out), "trying once more") && strings.Contains(string(out), held); said != c.says {
				t.Errorf("the output names the failure and what holds the container: %t, want %t\n%s", said, c.says, out)
			}
		})
	}
}
