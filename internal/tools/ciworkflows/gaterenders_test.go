package ciworkflows

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gateMake stands in for make in the gate: every call is a line of STUB/calls. A pass of the renders fails while STUB/red exists; while
// STUB/older exists it fails as a refused seed does, with the file in the instance's state folder, until `ui-dev-down` ends the data.
const gateMake = `#!/usr/bin/env bash
echo "$*" >> "$STUB/calls"
case "$1" in
ui-renders)
  if [ -e "$STUB/older" ]; then mkdir -p "$STUB/state"; touch "$STUB/state/renders-older-seed"; exit 1; fi
  [ ! -e "$STUB/red" ] ;;
ui-dev-down) rm -rf "$STUB/state" "$STUB/older" ;;
esac
`

// TestTheGateEndsAnOlderSeedsDataAndRendersOnceMore: hack/lander/gate.sh runs a pass of the renders once more, on an instance without
// data, when its seed was refused because the instance holds an older seed's, and says each step in its summary; another failure of the
// renders stays one, and instance 1 keeps its data. Unit, under a second of shell with stand-ins for make, go and node, no data.
func TestTheGateEndsAnOlderSeedsDataAndRendersOnceMore(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not on PATH")
	}
	for _, c := range []struct {
		name, state, instance string
		exit                  int
		renders               []string
		purges                int
	}{
		{
			name: "an older seed's data", state: "older", instance: "3",
			renders: []string{"renders-en FAILED(1)", "renders-en-purge ok", "renders-en ok", "renders-de ok"}, purges: 1,
		},
		{name: "another failure", state: "red", instance: "3", exit: 1, renders: []string{"renders-en FAILED(1)", "renders-de FAILED(1)"}},
		{name: "instance 1", state: "older", instance: "1", exit: 1, renders: []string{"renders-en FAILED(1)", "renders-de FAILED(1)"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			stub, bin, checkout := t.TempDir(), t.TempDir(), t.TempDir()
			write(t, filepath.Join(stub, c.state), "")
			for name, body := range map[string]string{"make": gateMake, "go": "#!/usr/bin/env bash\n", "node": "#!/usr/bin/env bash\n"} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			profile := filepath.Join(checkout, "deploy", "ui-dev")
			if err := os.MkdirAll(profile, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(profile, "instance.sh"), "ui_instance() { UI_INSTANCE="+c.instance+` UI_STATE="$STUB/state"; }`+"\n")
			cmd := exec.Command("bash", filepath.Join(repoRoot, "hack", "lander", "gate.sh"), checkout)
			cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "STUB=" + stub, "HOME=" + stub, "GREP=files"}
			raw, err := cmd.CombinedOutput()
			var ended *exec.ExitError
			if err != nil && !errors.As(err, &ended) {
				t.Fatal(err)
			}
			if got := cmd.ProcessState.ExitCode(); got != c.exit {
				t.Errorf("exit %d, want %d:\n%s", got, c.exit, raw)
			}
			summary, err := os.ReadFile(filepath.Join(checkout, ".out", "lander", "gate.txt"))
			if err != nil {
				t.Fatal(err)
			}
			var renders []string
			for _, line := range regexp.MustCompile(`(?m)^(renders-\S+ \S+) \d+s$`).FindAllStringSubmatch(string(summary), -1) {
				renders = append(renders, line[1])
			}
			if strings.Join(renders, "\n") != strings.Join(c.renders, "\n") {
				t.Errorf("the summary's renders:\n%s\nwant:\n%s", strings.Join(renders, "\n"), strings.Join(c.renders, "\n"))
			}
			calls, err := os.ReadFile(filepath.Join(stub, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Count(string(calls), "ui-dev-down PURGE=1"); got != c.purges {
				t.Errorf("the instance's data was ended %d times, want %d", got, c.purges)
			}
		})
	}
}
