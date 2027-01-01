package ciworkflows

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// The ignore file of each scan: the container scan of the built image gates the release; the scan of the images the chart runs
// and Quader does not build reports and gates nothing (Q-ARCH-596).
var scanIgnoreFiles = map[string]string{
	"container-scan":      ".trivyignore.yaml",
	"upstream-image-scan": ".trivyignore-upstream.yaml",
}

// TestAcceptedFindingsAreScopedAndEnd holds the form of both ignore files: an accepted finding names one identifier, the paths in
// the image it is accepted at, the day it ends and why it does not apply. A file-wide entry or one without an end would switch a
// finding off for the whole image for good; the container scan itself fails again on the day an entry ends.
func TestAcceptedFindingsAreScopedAndEnd(t *testing.T) {
	for _, name := range []string{".trivyignore.yaml", ".trivyignore-upstream.yaml"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		var file map[string][]struct {
			ID        string   `yaml:"id"`
			Paths     []string `yaml:"paths"`
			ExpiredAt string   `yaml:"expired_at"`
			Statement string   `yaml:"statement"`
		}
		if err := yaml.Unmarshal(raw, &file); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for kind, entries := range file {
			for _, e := range entries {
				what := name + " " + kind + " " + e.ID
				if strings.TrimSpace(e.ID) == "" {
					t.Errorf("%s %s: an entry without an identifier", name, kind)
				}
				if len(e.Paths) == 0 {
					t.Errorf("%s: no paths: the finding would be accepted in the whole image", what)
				}
				for _, p := range e.Paths {
					if p == "" || strings.ContainsAny(p, "*?") {
						t.Errorf("%s: path %q is empty or a pattern; name the file", what, p)
					}
				}
				if _, err := time.Parse("2006-01-02", e.ExpiredAt); err != nil {
					t.Errorf("%s: expired_at %q is not a day (YYYY-MM-DD): the entry would never end", what, e.ExpiredAt)
				}
				if len(strings.Fields(e.Statement)) < 8 {
					t.Errorf("%s: the statement does not say why the finding does not apply", what)
				}
			}
		}
	}
}

// imageScan is what a step gives `make scan-image`, by the variable's name; ok is false for a step that runs no scan.
func imageScan(s step) (given map[string]string, ok bool) {
	args, ok := strings.CutPrefix(strings.TrimSpace(s.Run), "make scan-image ")
	if !ok {
		return nil, false
	}
	given = map[string]string{}
	for _, a := range strings.Fields(args) {
		k, v, _ := strings.Cut(a, "=")
		given[k] = strings.Trim(v, `"`)
	}
	return given, true
}

// isGateScan: the scan runs with the defaults of `make scan-image`, which fail the job on a finding.
func isGateScan(scan map[string]string) bool {
	return len(scan) == 2 && scan["IMAGE"] != "" && scan["IGNORE"] != ""
}

// isReportScan: the scan writes the SARIF report and fails on no finding.
func isReportScan(scan map[string]string) bool {
	return len(scan) == 5 && scan["IMAGE"] != "" && scan["IGNORE"] != "" && scan["FORMAT"] == "sarif" && scan["OUTPUT"] != "" && scan["EXIT_CODE"] == "0"
}

// The scans run the pinned Trivy by `make scan-image`: no workflow and no action of the repository uses an action of Trivy's publisher,
// whose code would run beside the jobs' Docker Hub login for a command line (ADR-130). Milliseconds.
func TestNoWorkflowUsesAnActionOfTheAnalysersPublisher(t *testing.T) {
	t.Parallel()
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				if strings.HasPrefix(s.Uses, "aquasecurity/") {
					t.Errorf("%s job %s step %q uses %s; scan with make scan-image", file, name, s.Name, s.Uses)
				}
			}
		}
	}
	actions, err := filepath.Glob(filepath.Join(repoRoot, ".github", "actions", "*", "action.yml"))
	if err != nil || len(actions) == 0 {
		t.Fatalf("no action of the repository found: %v", err)
	}
	for _, a := range actions {
		raw, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "uses: aquasecurity/") {
			t.Errorf("%s uses an action of aquasecurity; scan with make scan-image", a)
		}
	}
}

// The command line of `make scan-image`: by default the gate's, which ends in an error on a vulnerability of CRITICAL or HIGH with a fix
// and on a secret or a misconfiguration of CRITICAL or HIGH; the values a step gives take the place of the defaults; the SARIF report holds every finding the ignore
// file does not accept. One flag less would be a gate that passes. `make -n`, about a second each.
func TestTheImageScanRunsThePinnedTrivyWithTheGatesFlags(t *testing.T) {
	t.Parallel()
	const gate = " image --pkg-types os,library --ignore-unfixed --severity CRITICAL,HIGH --scanners vuln,secret,misconfig --format table --exit-code 1 --ignorefile .trivyignore.yaml quader:scan"
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"IGNORE=.trivyignore.yaml"}, gate},
		{
			[]string{"IGNORE=.trivyignore-upstream.yaml", "FORMAT=json", "OUTPUT=o.json", "SCANNERS=vuln", "EXIT_CODE=0"},
			" image --pkg-types os,library --ignore-unfixed --severity CRITICAL,HIGH --scanners vuln --format json --exit-code 0 --output o.json --ignorefile .trivyignore-upstream.yaml quader:scan",
		},
		{
			[]string{"IGNORE=.trivyignore.yaml", "FORMAT=sarif", "OUTPUT=o.sarif", "EXIT_CODE=0"},
			" image --pkg-types os,library --scanners vuln,secret,misconfig --format sarif --exit-code 0 --output o.sarif --ignorefile .trivyignore.yaml quader:scan",
		},
	} {
		out := makeDryRun(t, append([]string{"scan-image", "IMAGE=quader:scan"}, c.args...)...)
		i := strings.LastIndex(strings.TrimSpace(out), "\n")
		last := strings.TrimSpace(out)[i+1:]
		bin, flags, _ := strings.Cut(last, " ")
		if !regexp.MustCompile(`^\.bin/trivy-[0-9.]+-[0-9a-f]{12}/trivy$`).MatchString(bin) || " "+strings.Join(strings.Fields(flags), " ") != c.want {
			t.Errorf("make scan-image %s runs\n%s\nwant the binary of make trivy with\n%s", strings.Join(c.args, " "), last, c.want)
		}
	}
}

// scanStepFaults is what keeps a scan from being the one its command line says: a failure of the step that does not fail the job, and the
// settings Trivy reads from TRIVY_ variables where no flag gives them (files to skip, a policy of what to ignore).
func scanStepFaults(j job, s step) []string {
	var faults []string
	if s.ContinueOnError != "" {
		faults = append(faults, "continue-on-error lets a failed scan pass")
	}
	if j.ContinueOnError != "" {
		faults = append(faults, "continue-on-error of the job lets a failed scan pass")
	}
	if len(s.Env) > 0 {
		faults = append(faults, "the step has an env; what a scan does stands on its command line")
	}
	for name := range j.Env {
		if strings.HasPrefix(name, "TRIVY_") {
			faults = append(faults, "the job sets "+name+", which Trivy reads beside its command line")
		}
	}
	return faults
}

func TestAScanStepFailsItsJobAndTakesItsSettingsFromItsCommandLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		job  job
		step step
		want int
	}{
		{"the command line alone", job{Env: map[string]string{"GOFLAGS": "-mod=readonly"}}, step{}, 0},
		{"a failure that passes", job{}, step{ContinueOnError: "true"}, 1},
		{"a failure that passes by an expression", job{}, step{ContinueOnError: "${{ github.event_name == 'push' }}"}, 1},
		{"a job whose failure passes", job{ContinueOnError: "true"}, step{}, 1},
		{"files skipped by the step", job{}, step{Env: map[string]string{"TRIVY_SKIP_FILES": "/quader"}}, 1},
		{"a policy of the job", job{Env: map[string]string{"TRIVY_IGNORE_POLICY": "policy.rego"}}, step{}, 1},
	} {
		if got := scanStepFaults(c.job, c.step); len(got) != c.want {
			t.Errorf("%s: %d faults %q, want %d", c.name, len(got), got, c.want)
		}
	}
}

// TestBothScanStepsReadTheAcceptedFindings: every step of release.yml that scans an image reads the ignore file of its job, and only the
// two scan jobs scan. In the container scan a scan runs with the gate's defaults, which fail the job, or writes the SARIF
// report; a report that lists what the gate accepted would send its reader after a finding that is decided. Nothing beside the command
// line changes a scan (scanStepFaults).
func TestBothScanStepsReadTheAcceptedFindings(t *testing.T) {
	w := loadWorkflows(t)["release.yml"]
	for name, j := range w.Jobs {
		want, scanJob := scanIgnoreFiles[name]
		steps := 0
		for _, s := range j.Steps {
			scan, ok := imageScan(s)
			if !ok {
				if strings.Contains(s.Run, "scan-image") || strings.Contains(s.Run, "trivy image") {
					t.Errorf("job %s step %q scans beside other commands: %s", name, s.Name, s.Run)
				}
				continue
			}
			steps++
			if !scanJob {
				t.Errorf("job %s step %q scans an image; only %v do", name, s.Name, slices.Sorted(maps.Keys(scanIgnoreFiles)))
				continue
			}
			for _, fault := range scanStepFaults(j, s) {
				t.Errorf("job %s step %q: %s", name, s.Name, fault)
			}
			if got := scan["IGNORE"]; got != want {
				t.Errorf("job %s step %q reads the ignore file %q, want %q", name, s.Name, got, want)
			}
			if name == "container-scan" && !isGateScan(scan) && !isReportScan(scan) {
				t.Errorf("job %s step %q is neither the gate's scan (IMAGE and IGNORE alone) nor a SARIF report: %s", name, s.Name, s.Run)
			}
		}
		if scanJob && steps == 0 {
			t.Errorf("job %s runs no scan", name)
		}
	}
	for name := range scanIgnoreFiles {
		if _, ok := w.Jobs[name]; !ok {
			t.Errorf("release.yml has no job %s", name)
		}
	}
}

// pinnedImage is an image line of a chart's values: a reference by digest.
var pinnedImage = regexp.MustCompile(`(?m)^\s*image:\s*([^\s#]+@sha256:[a-f0-9]{64})`)

// Every image a chart runs by digest is scanned (H-1003, H-1109, Q-ARCH-596): each such value of the charts' values.yaml is a pin of
// tools/versions.env, and the job upstream-image-scan scans that pin by name. The job holds no release: Semantic Release does not
// need it, and no scan of it fails on a finding (exit-code 0), because a finding in an upstream build is fixed by its publisher and
// a raise of the pin, not by a change of Quader. A third-party image added to a chart without its scan fails here.
func TestTheImagesTheChartRunsAreScannedAndHoldNoRelease(t *testing.T) {
	w := loadWorkflows(t)["release.yml"]
	j, ok := w.Jobs["upstream-image-scan"]
	if !ok {
		t.Fatal("release.yml has no job upstream-image-scan")
	}
	release := w.Jobs["semantic-release"]
	var needs []string
	if err := release.Needs.Decode(&needs); err != nil {
		t.Fatalf("the needs of semantic-release: %v", err)
	}
	if slices.Contains(needs, "upstream-image-scan") {
		t.Error("semantic-release needs upstream-image-scan; a finding in an image Quader does not build must not hold a release")
	}
	if _, ok := minutes(j.TimeoutMinutes); !ok {
		t.Error("job upstream-image-scan has no timeout-minutes")
	}
	scanned := map[string]bool{}
	envRef := regexp.MustCompile(`^\$([A-Z0-9_]+)$`)
	for _, s := range j.Steps {
		scan, ok := imageScan(s)
		if !ok {
			continue
		}
		if scan["EXIT_CODE"] != "0" {
			t.Errorf("step %q fails on a finding (EXIT_CODE %q); the scan reports and gates nothing", s.Name, scan["EXIT_CODE"])
		}
		if _, ok := minutes(s.TimeoutMinutes); !ok {
			t.Errorf("step %q has no timeout-minutes", s.Name)
		}
		m := envRef.FindStringSubmatch(scan["IMAGE"])
		if m == nil {
			t.Errorf("step %q scans %q; scan a pin of tools/versions.env as \"$<PIN>\"", s.Name, scan["IMAGE"])
			continue
		}
		scanned[m[1]] = true
	}

	pins := map[string]string{}
	for _, line := range strings.Split(readRepoFile(t, filepath.Join("tools", "versions.env")), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(k, "#") {
			pins[v] = k
		}
	}
	seen := 0
	for _, values := range []string{"deploy/helm/quader/values.yaml", "deploy/helm/quader-bastion/values.yaml"} {
		for _, m := range pinnedImage.FindAllStringSubmatch(readRepoFile(t, values), -1) {
			seen++
			pin, ok := pins[m[1]]
			if !ok {
				t.Errorf("%s runs %s, which is no pin of tools/versions.env", values, m[1])
				continue
			}
			if !scanned[pin] {
				t.Errorf("%s runs %s (%s), which job upstream-image-scan does not scan", values, pin, m[1])
			}
		}
	}
	if seen == 0 {
		t.Error("no image by digest found in the charts' values; the test reads nothing")
	}
}
