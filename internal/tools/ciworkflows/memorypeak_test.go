package ciworkflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestTheUnitJobSaysItsMemory: the unit job runs its tests through .github/scripts/memory-peak.sh, which keeps the command's exit code and
// says at its end what the run held, on a red run too. Unit tier, a few milliseconds a case, three files of bytes.
func TestTheUnitJobSaysItsMemory(t *testing.T) {
	const script = ".github/scripts/memory-peak.sh"
	unit := loadWorkflows(t)["release.yml"].Jobs["unit"]
	if !slices.ContainsFunc(unit.Steps, func(s step) bool { return strings.TrimSpace(s.Run) == script+" make test" }) {
		t.Errorf("the job unit does not run %s make test", script)
	}

	cgroup := t.TempDir()
	for name, text := range map[string]string{
		"memory.stat": "anon 3221225472\nfile 5368709120\nkernel 1073741824\nshmem 536870912\nsock 0\nslab_reclaimable 536870912\n",
		"memory.peak": "10737418240\n",
		"memory.max":  "max\n",
	} {
		if err := os.WriteFile(filepath.Join(cgroup, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ name, cgroup, want string }{
		{"a cgroup", cgroup, "at most 4.0 GiB that cannot be given back, memory.peak with the page cache 10.0 GiB, memory.max no limit"},
		{"no cgroup", t.TempDir(), "at most unknown that cannot be given back, memory.peak with the page cache unknown, memory.max unknown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cmd := exec.Command("bash", script, "bash", "-c", "sleep 0.3; echo the tests; exit 7")
			cmd.Dir, cmd.Env = repoRoot, append(os.Environ(), "QUADER_CGROUP="+c.cgroup)
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState.ExitCode() != 7 {
				t.Errorf("exit %d (%v), want the command's 7", cmd.ProcessState.ExitCode(), err)
			}
			if got := string(out); !strings.HasPrefix(got, "the tests\n") || !strings.Contains(got, c.want) {
				t.Errorf("output:\n%swant the command's and then %q", got, c.want)
			}
		})
	}
}
