package ciworkflows

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The reports that reach the coverage evidence record from steps that are not a test job's own target (docs/developer/coverage.md#report-formats):
// tools/step-report.sh, which writes a script's case as a go test -json stream, and the two jobs that use a report the record would
// otherwise miss: the web job's tests on the built UI (R-UI-001, R-BAS-116) and the legs of the platform matrix (R-HA-049).

// stepReport runs tools/step-report.sh and returns its exit status and the report it wrote ("" when it wrote none).
func stepReport(t *testing.T, args ...string) (int, string) {
	t.Helper()
	report := filepath.Join(t.TempDir(), "out", "test-e2e.json")
	cmd := exec.Command("bash", append([]string{filepath.Join(repoRoot, "tools", "step-report.sh"), report}, args...)...) //nolint:gosec // G204: the repository's own script
	err := cmd.Run()
	status := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatal(err)
		}
		status = ee.ExitCode()
	}
	b, err := os.ReadFile(report) //nolint:gosec // G304: the test's own temporary file
	if os.IsNotExist(err) {
		return status, ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return status, string(b)
}

// A step's success is a passed test and its failure a failed one, each in a package that starts and ends (a whole report); an outcome
// that says nothing about the requirement writes no report; a name that would break the JSON is refused.
func TestStepReportWritesTheStepsOutcomeAsOneGoTest(t *testing.T) {
	t.Parallel()
	for outcome, action := range map[string]string{"success": "pass", "failure": "fail"} {
		status, got := stepReport(t, "deploy/dev/k8s-matrix", "TestR_HA_049_X/k8s-min-helm4", outcome)
		lines := strings.Split(strings.TrimSpace(got), "\n")
		if status != 0 || len(lines) != 4 {
			t.Fatalf("%s: exit %d, report:\n%s", outcome, status, got)
		}
		for i, want := range []string{
			`"Action":"start","Package":"deploy/dev/k8s-matrix"}`,
			`"Action":"run","Package":"deploy/dev/k8s-matrix","Test":"TestR_HA_049_X/k8s-min-helm4"}`,
			`"Action":"` + action + `","Package":"deploy/dev/k8s-matrix","Test":"TestR_HA_049_X/k8s-min-helm4","Elapsed":0}`,
			`"Action":"` + action + `","Package":"deploy/dev/k8s-matrix","Elapsed":0}`,
		} {
			if !strings.HasPrefix(lines[i], `{"Time":"`) || !strings.HasSuffix(lines[i], want) {
				t.Errorf("%s: line %d is %s, want it to end in %s", outcome, i+1, lines[i], want)
			}
		}
	}
	for _, outcome := range []string{"cancelled", "skipped", ""} {
		if status, got := stepReport(t, "p", "TestR_HA_049_X", outcome); status != 0 || got != "" {
			t.Errorf("outcome %q: exit %d, report %q; want no report", outcome, status, got)
		}
	}
	if status, got := stepReport(t, "p", `TestR_HA_049_"X`, "success"); status != 2 || got != "" {
		t.Errorf("a quote in the test's name: exit %d, report %q; want the usage error 2 and no report", status, got)
	}
	if status, _ := stepReport(t, "p", "TestR_HA_049_X"); status != 2 {
		t.Errorf("three arguments: exit %d, want 2", status)
	}
}

// fetchedNames is the pattern of the report artifacts tools/fetch-e2e-reports.sh carries from earlier runs.
func fetchedNames(t *testing.T) *regexp.Regexp {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, "tools", "fetch-e2e-reports.sh"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^name_re='([^']+)'$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("tools/fetch-e2e-reports.sh: no name_re")
	}
	return regexp.MustCompile(string(m[1]))
}

// uploadAfter is the step after index i that uploads, whatever became of the steps before it, an artifact whose paths hold file.
func uploadAfter(steps []step, i int, file string) (step, bool) {
	for _, s := range steps[i+1:] {
		if strings.HasPrefix(s.Uses, "actions/upload-artifact@") && strings.HasPrefix(s.If, "always()") &&
			slices.Contains(strings.Fields(s.With["path"]), file) {
			return s, true
		}
	}
	return step{}, false
}

// The web job's tests on the built UI write their go test -json stream into the artifact test-web, which the evidence job requires,
// uploaded also when a test failed: the unit job skips them on the placeholder, so without it no report would hold them passed.
func TestTheEmbeddedBuildsTestsReachTheEvidenceRecord(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)["release.yml"]
	web := w.Jobs["web"]
	at := slices.IndexFunc(web.Steps, func(s step) bool { return strings.TrimSpace(s.Run) == "make web-embed-test" })
	if at < 0 {
		t.Fatal("the web job runs no make web-embed-test")
	}
	if up, ok := uploadAfter(web.Steps, at, ".out/test-web-embed.json"); !ok || up.With["name"] != "test-web" {
		t.Errorf("the web job uploads .out/test-web-embed.json in no artifact test-web after make web-embed-test, whatever its end")
	}
	mk, err := os.ReadFile(filepath.Join(repoRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	target := regexp.MustCompile(`(?ms)^web-embed-test:.*?\n\n`).Find(mk)
	for _, want := range []string{"QUADER_UI_BUILT=1", "-json", "tee .out/test-web-embed.json", "TestR_BAS_116_TheEmbeddedBundleCarriesItsNotices", "TestR_UI_001_ThirdPartyNotices"} {
		if !strings.Contains(string(target), want) {
			t.Errorf("the target web-embed-test does not hold %q:\n%s", want, target)
		}
	}
	var present string
	for _, s := range w.Jobs["coverage-evidence"].Steps {
		if s.Name == "Every expected report is present" {
			present = s.Run
		}
	}
	if !strings.Contains(present, ".out/reports/test-web/test-web-embed.json") {
		t.Errorf("the evidence job does not require the report of the embedded build:\n%s", present)
	}
}

// Each leg of the platform matrix is a test of R-HA-049 in a report the evidence record carries from the nightly: the step that runs
// the leg has an id, the report is written from that step's outcome whatever became of it, and it is uploaded under a name
// tools/fetch-e2e-reports.sh carries.
func TestThePlatformMatrixLegsReachTheEvidenceRecord(t *testing.T) {
	t.Parallel()
	leg := loadWorkflows(t)["performance.yml"].Jobs["k8s-matrix"]
	run := slices.IndexFunc(leg.Steps, func(s step) bool { return strings.Contains(s.Run, "deploy/dev/k8s-matrix.sh") })
	if run < 0 || leg.Steps[run].ID == "" {
		t.Fatal("the job k8s-matrix has no step with an id that runs deploy/dev/k8s-matrix.sh")
	}
	id := leg.Steps[run].ID
	rep := slices.IndexFunc(leg.Steps, func(s step) bool { return strings.Contains(s.Run, "tools/step-report.sh") })
	if rep <= run {
		t.Fatalf("the job k8s-matrix writes no report after the leg (step %d, the leg %d)", rep, run)
	}
	s := leg.Steps[rep]
	fields := strings.Fields(s.Run)
	if !strings.HasPrefix(s.If, "always()") || s.Env["OUTCOME"] != "${{ steps."+id+".outcome }}" || len(fields) < 4 ||
		!strings.Contains(s.Run, "TestR_HA_049_") || !strings.Contains(s.Run, `"$OUTCOME"`) {
		t.Fatalf("the report step runs if %q with OUTCOME %q: %s; want it always, from the leg's outcome, naming R-HA-049", s.If, s.Env["OUTCOME"], s.Run)
	}
	up, ok := uploadAfter(leg.Steps, rep, fields[1])
	if !ok {
		t.Fatalf("the job k8s-matrix uploads %s in no artifact after the report, whatever its end", fields[1])
	}
	name := strings.ReplaceAll(up.With["name"], "${{ matrix.leg }}", "k8s-min-helm4")
	if !fetchedNames(t).MatchString(name) {
		t.Errorf("the report's artifact %q is no name tools/fetch-e2e-reports.sh carries", up.With["name"])
	}
}
