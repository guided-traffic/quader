package ciworkflows

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// An artifact upload ends a job red when GitHub's artifact service drops the connection, even after every test of the job passed:
// run 50673394172's e2e (access-long) passed its 76 tests and failed on "Failed to FinalizeArtifact: Unable to make request:
// ECONNRESET" (2026-12-20). An upload that only keeps logs, pictures or a cluster's state for a person to read later must not fail its
// job, so it carries continue-on-error. An upload whose artifact a later step reads (a test report, a coverage profile, an image, the
// coverage record) stays strict: without it the reader would decide on missing data and say nothing.

// ghExpression is a GitHub ghExpression inside an artifact's name; for matching, it stands for any text.
var ghExpression = regexp.MustCompile(`\$\{\{[^}]*\}\}`)

// TestOnlyAnUploadThatALaterStepReadsCanFailItsJob holds every artifact upload of the workflows to that rule.
func TestOnlyAnUploadThatALaterStepReadsCanFailItsJob(t *testing.T) {
	read := readArtifacts(t)
	uploads := 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				if !strings.HasPrefix(s.Uses, "actions/upload-artifact@") {
					continue
				}
				uploads++
				artifact := s.With["name"]
				where := file + " job " + name + " step " + s.Name
				switch strict, by := read.matches(artifact); {
				case strict && s.ContinueOnError != "":
					t.Errorf("%s: the artifact %s is read by %s, so a failed upload must fail the job; it has continue-on-error", where, artifact, by)
				case !strict && s.ContinueOnError != "true":
					t.Errorf("%s: nothing reads the artifact %s later, so a failed upload must not fail the job; it needs continue-on-error: true", where, artifact)
				}
			}
		}
	}
	if uploads < 50 {
		t.Fatalf("only %d uploads found; the test reads the workflows wrongly", uploads)
	}
}

// artifactReaders are the names and patterns of artifacts some step reads, each with who reads it.
type artifactReaders struct {
	globs   map[string]string
	regexes map[*regexp.Regexp]string
}

// The journeys' results are uploaded also after a run that was killed. What Playwright is still writing then stands in a folder of its own
// per worker, .playwright-artifacts-<n>, below the results of whichever configuration ran; a file there has passed none of the steps that
// take a credential out of it (web/e2e/trail.ts, redact.ts), so no upload takes the folder. Milliseconds.
func TestNoUploadTakesWhatPlaywrightIsStillWriting(t *testing.T) {
	t.Parallel()
	uploads := 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				if !strings.HasPrefix(s.Uses, "actions/upload-artifact@") || !strings.Contains(s.With["path"], ".out/playwright") {
					continue
				}
				uploads++
				if got := strings.Fields(s.With["path"]); !slices.Equal(got, []string{".out/playwright/", "!.out/playwright/**/.playwright-artifacts-*/**"}) || s.With["include-hidden-files"] != "" {
					t.Errorf("%s job %s step %q uploads %q; want .out/playwright/ without Playwright's working folders", file, name, s.Name, got)
				}
			}
		}
	}
	if uploads < 8 {
		t.Fatalf("%d uploads of .out/playwright/ found, want 8 or more: the test reads the workflows wrongly", uploads)
	}
}

// matches reports whether a reader reads the artifact an upload names, and which.
func (r artifactReaders) matches(artifact string) (bool, string) {
	name := ghExpression.ReplaceAllString(artifact, "x")
	keys := make([]string, 0, len(r.globs))
	for g := range r.globs {
		keys = append(keys, g)
	}
	sort.Strings(keys)
	for _, g := range keys {
		if ok, _ := path.Match(g, name); ok {
			return true, r.globs[g]
		}
	}
	for re, by := range r.regexes {
		if re.MatchString(name) {
			return true, by
		}
	}
	return false, ""
}

// readArtifacts collects the readers: every download step of the workflows and of the repository's actions, the coverage record's
// publisher (tools/publish-coverage-record.sh, by the names it selects) and the carrier of the e2e reports
// (tools/fetch-e2e-reports.sh, by its name_re).
func readArtifacts(t *testing.T) artifactReaders {
	t.Helper()
	r := artifactReaders{globs: map[string]string{}, regexes: map[*regexp.Regexp]string{}}
	add := func(s step, by string) {
		if !strings.HasPrefix(s.Uses, "actions/download-artifact@") {
			return
		}
		for _, key := range []string{"name", "pattern"} {
			if p := s.With[key]; p != "" && !ghExpression.MatchString(p) {
				r.globs[p] = by
			}
		}
	}
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				add(s, file+" job "+name)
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
		var action struct {
			Runs struct {
				Steps []step `yaml:"steps"`
			} `yaml:"runs"`
		}
		if err := yaml.Unmarshal(raw, &action); err != nil {
			t.Fatalf("%s: %v", a, err)
		}
		rel, _ := filepath.Rel(repoRoot, a)
		for _, s := range action.Runs.Steps {
			add(s, rel)
		}
	}
	publish := "tools/publish-coverage-record.sh"
	selected := regexp.MustCompile(`select\(\.name == "([^"]+)"`).FindAllStringSubmatch(readRepoFile(t, publish), -1)
	if len(selected) == 0 {
		t.Fatalf("%s selects no artifact by name; the test reads it wrongly", publish)
	}
	for _, m := range selected {
		r.globs[m[1]] = publish
	}
	fetch := "tools/fetch-e2e-reports.sh"
	m := regexp.MustCompile(`(?m)^name_re='([^']+)'`).FindStringSubmatch(readRepoFile(t, fetch))
	if m == nil {
		t.Fatalf("%s has no name_re; the test reads it wrongly", fetch)
	}
	r.regexes[regexp.MustCompile(m[1])] = fetch
	return r
}
