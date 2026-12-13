package ciworkflows

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A format's browser journeys run in its own e2e leg (Q-ARCH-1095): they live in web/e2e/formats/<format>/, a change of them starts that
// leg alone, a test of the format's set runs each of them, and the legs that run the set install them. What access-long runs
// (web/e2e/tests, TestE1_11Journeys on every change) is what is the same for every format: a journey there that is a format's, by its
// name or by a format's protocol route or creation form other than the reference format npm's (the platform's journeys use npm and
// generic as their carriers), fails here, and so does a journey named after a format anywhere outside that format's folder. Milliseconds,
// no network.
func TestAFormatsBrowserJourneysRunInItsOwnLeg(t *testing.T) {
	t.Parallel()
	e2eDir := filepath.Join(repoRoot, "web", "e2e")
	words := regexp.MustCompile(`[/._-]+`)
	// One pattern for every format but the carrier npm, read once over a file: a pattern per format read each file once per format.
	var carrierFree []string
	for _, f := range e2eFormats {
		if f != "npm" {
			carrierFree = append(carrierFree, regexp.QuoteMeta(f))
		}
	}
	formatRoute := regexp.MustCompile(`(/api/|repositories/new/)(` + strings.Join(carrierFree, "|") + `)\b`)
	journeys := map[string][]string{} // format -> spec files of web/e2e/formats/<format>/
	err := filepath.WalkDir(e2eDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(e2eDir, path)
		rel = filepath.ToSlash(rel)
		// The render set is the layout checks, not journeys (Q-ARCH-1071); node_modules is no source.
		if d.IsDir() && (rel == "renders" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(rel, ".spec.ts") {
			return nil
		}
		named := slices.DeleteFunc(slices.Clone(words.Split(strings.TrimSuffix(rel, ".spec.ts"), -1)), func(w string) bool {
			return !slices.Contains(e2eFormats, w)
		})
		if dir, file, ok := strings.Cut(strings.TrimPrefix(rel, "formats/"), "/"); ok && strings.HasPrefix(rel, "formats/") {
			if !slices.Contains(e2eFormats, dir) {
				t.Errorf("web/e2e/%s: formats/%s is no format with an e2e leg (%v)", rel, dir, e2eFormats)
				return nil
			}
			for _, f := range named {
				if f != dir {
					t.Errorf("web/e2e/%s is named after %s and lives in the folder of %s", rel, f, dir)
				}
			}
			journeys[dir] = append(journeys[dir], file)
			return nil
		}
		for _, f := range named {
			t.Errorf("web/e2e/%s is a journey of the format %s outside its leg: move it to web/e2e/formats/%s/", rel, f, f)
		}
		if strings.HasPrefix(rel, "tests/") {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			first := map[string][]byte{} // format -> its first route in the file
			for _, m := range formatRoute.FindAllSubmatch(raw, -1) {
				if f := string(m[2]); first[f] == nil {
					first[f] = m[0]
				}
			}
			for _, f := range slices.Sorted(maps.Keys(first)) {
				t.Errorf("web/e2e/%s, a journey of access-long, drives %s's %q: a format's journey belongs to web/e2e/formats/%s/, its leg", rel, f, first[f], f)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(journeys) == 0 {
		t.Fatal("no journey under web/e2e/formats; the walk reads the tree wrongly")
	}

	// The two Playwright configurations: access-long's loads web/e2e/tests alone, the formats' web/e2e/formats.
	for file, dir := range map[string]string{"playwright.config.ts": "./tests", "playwright.formats.config.ts": "./formats"} {
		if !strings.Contains(readRepoFile(t, "web/e2e/"+file), "testDir: '"+dir+"'") {
			t.Errorf("web/e2e/%s does not load %s alone", file, dir)
		}
	}

	// A change of a format's journey starts that format's leg alone.
	var paths []string
	for f, files := range journeys {
		for _, file := range files {
			paths = append(paths, "web/e2e/formats/"+f+"/"+file)
		}
	}
	for path, class := range classifyPaths(t, paths) {
		f := strings.Split(path, "/")[3]
		if class != f {
			t.Errorf("%s starts %q; want the leg %s alone (format_paths of .github/scripts/e2e-legs.sh names web/e2e/formats/%s/)", path, class, f, f)
		}
	}

	// Each journey is run by a test of its format's set, in a file that is the format's.
	runs := journeyRunners(t)
	sets := e2eSets(t)
	var goFiles []string
	for _, r := range runs {
		goFiles = append(goFiles, r.file)
	}
	goClass := classifyPaths(t, goFiles)
	for _, r := range runs {
		if !slices.Contains(journeys[r.format], r.spec) {
			t.Errorf("%s: %s runs web/e2e/formats/%s/%s, which does not exist", r.file, r.test, r.format, r.spec)
		}
	}
	for f, files := range journeys {
		set, ok := sets[f]
		if !ok {
			t.Errorf("deploy/dev/e2e.sh has no set %s to run its journeys", f)
			continue
		}
		for _, file := range files {
			i := slices.IndexFunc(runs, func(r journeyRun) bool { return r.format == f && r.spec == file })
			if i < 0 {
				t.Errorf("web/e2e/formats/%s/%s is run by no test: call runFormatJourney(t, %q, %q) from a test of the set %s", f, file, f, file, f)
				continue
			}
			r := runs[i]
			if !set.run.MatchString(r.test) || (set.skip != nil && set.skip.MatchString(r.test)) {
				t.Errorf("%s runs web/e2e/formats/%s/%s, but the set %s (run %q, skip %v) does not run %s", r.file, f, file, f, set.run, set.skip, r.test)
			}
			if goClass[r.file] != f {
				t.Errorf("%s, which runs a journey of %s, starts %q; name it %s_…_test.go", r.file, f, goClass[r.file], f)
			}
		}
	}

	// The legs that run a format's set install the journeys before make e2e: Test and Release's e2e-<format> and the nightly's job.
	all := loadWorkflows(t)
	for f := range journeys {
		jobs := map[string]job{"release.yml e2e-" + f: all["release.yml"].Jobs["e2e-"+f]}
		for name, j := range all["performance.yml"].Jobs {
			if slices.Contains(setsOfJob(j), f) && strings.HasPrefix(name, "format-") {
				jobs["performance.yml "+name] = j
			}
		}
		if len(jobs) != 2 {
			t.Errorf("the jobs that run the set %s: %v; want release.yml's e2e-%s and one format- job of performance.yml", f, slices.Collect(maps.Keys(jobs)), f)
		}
		for name, j := range jobs {
			if msg := installsJourneysBeforeTheTests(j); msg != "" {
				t.Errorf("%s: %s", name, msg)
			}
		}
	}
	if msg := installsJourneysBeforeTheTests(all["release.yml"].Jobs["e2e"]); msg != "" {
		t.Errorf("release.yml e2e (access-long): %s", msg)
	}
}

// installsJourneysBeforeTheTests says what is wrong with the order start, wait, make e2e of a job's steps, or nothing.
func installsJourneysBeforeTheTests(j job) string {
	at := func(want string) int {
		return slices.IndexFunc(j.Steps, func(s step) bool { return strings.Contains(s.Run, want) })
	}
	start, wait, tests := at("journeys-install.sh start"), at("journeys-install.sh wait"), at("make e2e SET=")
	switch {
	case start < 0 || wait < 0:
		return "no step runs .github/scripts/journeys-install.sh start and wait"
	case tests < 0:
		return "no step runs make e2e"
	case start >= wait || wait >= tests:
		return "the install is not started, then waited for, before make e2e"
	case !slices.ContainsFunc(j.Steps[:start], func(s step) bool { return strings.HasPrefix(s.Uses, "actions/setup-node@") }):
		return "the install starts before actions/setup-node"
	}
	return ""
}

type journeyRun struct{ file, test, format, spec string }

// journeyRunners are the calls of runFormatJourney in test/e2e, each with the top-level test it stands in.
func journeyRunners(t *testing.T) []journeyRun {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repoRoot, "test", "e2e", "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	fn := regexp.MustCompile(`(?m)^func (Test\w+)\(`)
	call := regexp.MustCompile(`runFormatJourney\(t, "([a-z0-9]+)", "([^"]+)"`)
	var runs []journeyRun
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// Most of the files call no journey: their functions are not read.
		if !bytes.Contains(raw, []byte("runFormatJourney(")) {
			continue
		}
		rel, _ := filepath.Rel(repoRoot, path)
		tests := fn.FindAllSubmatchIndex(raw, -1)
		for _, m := range call.FindAllSubmatchIndex(raw, -1) {
			test := ""
			for _, f := range tests {
				if f[0] < m[0] {
					test = string(raw[f[2]:f[3]])
				}
			}
			runs = append(runs, journeyRun{filepath.ToSlash(rel), test, string(raw[m[2]:m[3]]), string(raw[m[4]:m[5]])})
		}
	}
	if len(runs) == 0 {
		t.Fatal("no call of runFormatJourney in test/e2e; the pattern reads the tests wrongly")
	}
	return runs
}

type e2eSet struct{ run, skip *regexp.Regexp }

// e2eSets are the sets of deploy/dev/e2e.sh with the tests they run and skip.
func e2eSets(t *testing.T) map[string]e2eSet {
	t.Helper()
	line := regexp.MustCompile(`(?m)^  ([a-z0-9-]+)\) run='([^']*)'(?:; skip='([^']*)')?`)
	sets := map[string]e2eSet{}
	for _, m := range line.FindAllStringSubmatch(readRepoFile(t, "deploy/dev/e2e.sh"), -1) {
		s := e2eSet{run: regexp.MustCompile(m[2])}
		if m[3] != "" {
			s.skip = regexp.MustCompile(m[3])
		}
		sets[m[1]] = s
	}
	if len(sets) < 10 {
		t.Fatalf("only %d sets in deploy/dev/e2e.sh; the pattern reads it wrongly", len(sets))
	}
	return sets
}

// classifyPaths runs e2e-legs.sh --classify over the paths: the legs each starts, as the script prints them.
func classifyPaths(t *testing.T, paths []string) map[string]string {
	t.Helper()
	cmd := exec.Command("bash", filepath.Join(".github", "scripts", "e2e-legs.sh"), "--classify")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GITHUB_OUTPUT="+os.DevNull)
	cmd.Stdin = bytes.NewReader([]byte(strings.Join(paths, "\n") + "\n"))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("e2e-legs.sh --classify: %v", err)
	}
	classes := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if path, class, ok := strings.Cut(l, "\t"); ok {
			classes[path] = class
		}
	}
	return classes
}
