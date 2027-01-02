package ciworkflows

import (
	"bufio"
	"encoding/json"
	"iter"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The rules of F-156 and F-158 (docs/developer/releasing.md#what-the-jobs-fetch-and-what-is-cached): what does not change
// between runs comes from the GitHub Actions cache or from the job image of the run, and a download that is left is bounded.

// goModulesExempt are the jobs that set up Go without the module cache, with the reason: they build nothing of go.sum, so a restore
// of the whole download cache would be for nothing, or they publish what they build (Q-ARCH-1682).
var goModulesExempt = map[string]string{
	"release.yml/image":             "make image builds in Docker; the job's Go runs only `go env` for the Makefile",
	"release.yml/container-scan":    "make image builds in Docker; the job's Go runs only `go env` for the Makefile",
	"release.yml/workflows":         "builds actionlint, a tool outside go.sum, through go-tool",
	"release.yml/malware-scan":      "ClamAV over the tree; the job's Go runs only `go env` for the Makefile",
	"release.yml/release-tooling":   "npm and Node.js; the job's Go runs only `go env` for the Makefile",
	"performance.yml/k8s-matrix":    "builds kind only, a tool outside go.sum, through go-tool; make dev-charts runs only `go env` for the Makefile",
	"performance.yml/image":         "make image builds in Docker; the job's Go runs only `go env` for the Makefile",
	"release.yml/client-images":     "builds the forwarder for the key, which imports the standard library alone; the images build in Docker",
	"performance.yml/client-images": "builds the forwarder for the key, which imports the standard library alone; the images build in Docker",
	"build.yml/terraform-provider":  "publishes what it builds: it downloads the modules itself, checked against go.sum",
}

// publishingJobs are the jobs that can publish: they hold contents, id-token or pages to write, or the token of the organisation's
// GitHub App with which release.yml/semantic-release makes the release.
func publishingJobs(t *testing.T) map[string]job {
	t.Helper()
	jobs := map[string]job{}
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			if j.Permissions["contents"] == "write" || j.Permissions["id-token"] == "write" || j.Permissions["pages"] == "write" ||
				(file == "release.yml" && name == "semantic-release") {
				jobs[file+"/"+name] = j
			}
		}
	}
	return jobs
}

// A job that publishes restores nothing from a cache that a test job can write (Q-ARCH-1682, H-80): the Go module cache, the caches of
// the Go tools and builds, and what a setup action or actions/cache restores. The two actions it may use read the repository's pins, and
// check a cached archive against one of them.
func TestAJobThatPublishesRestoresNoSharedCache(t *testing.T) {
	t.Parallel()
	checked := []string{"./.github/actions/load-pins", "./.github/actions/install-buildx"}
	jobs := publishingJobs(t)
	for _, name := range []string{"build.yml/terraform-provider", "release.yml/semantic-release"} {
		if _, ok := jobs[name]; !ok {
			t.Errorf("%s is not read as a job that publishes: this test misses the jobs it is about", name)
		}
	}
	for where, j := range jobs {
		for _, s := range j.Steps {
			switch {
			case strings.HasPrefix(s.Uses, "./") && !slices.Contains(checked, s.Uses):
				t.Errorf("%s step %q uses %s: a job that publishes takes nothing a test job can write unless it checks it against a pin", where, s.Name, s.Uses)
			case strings.HasPrefix(s.Uses, "actions/cache"):
				t.Errorf("%s step %q restores a cache a test job can write", where, s.Name)
			case strings.HasPrefix(s.Uses, "actions/setup-") && s.With["cache"] != "" && s.With["cache"] != "false":
				t.Errorf("%s step %q restores the cache %q of its setup action, which a test job can write", where, s.Name, s.With["cache"])
			}
		}
	}
}

// A job that holds the token of the organisation's GitHub App installs npm packages without their install scripts (Q-ARCH-1683), so that
// npm audit signatures checks them before any of their code runs. The job release-tooling installs the same set the same way through
// make, so a package that needs its script goes red there and not in the release.
func TestAJobWithTheAppsTokenRunsNoInstallScripts(t *testing.T) {
	t.Parallel()
	install := regexp.MustCompile(`(?m)\bnpm (?:ci|install|i)\b.*$`)
	installs := map[string]int{}
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			if stepIndex(j, func(s step) bool { return strings.HasPrefix(s.Uses, "actions/create-github-app-token@") }) < 0 {
				continue
			}
			where := file + "/" + name
			for _, s := range j.Steps {
				for _, line := range install.FindAllString(s.Run, -1) {
					installs[where]++
					if !strings.Contains(line, " --ignore-scripts") {
						t.Errorf("%s step %q: %q runs the packages' install scripts beside the App's token", where, s.Name, line)
					}
				}
			}
		}
	}
	if installs["release.yml/semantic-release"] == 0 {
		t.Error("release.yml/semantic-release installs nothing beside the App's token: this test checks nothing")
	}
	_, recipe, ok := strings.Cut(readRepoFile(t, "Makefile"), "\ntest-release-tooling:")
	recipe, _, _ = strings.Cut(recipe, "\n\n")
	_, recipe, _ = strings.Cut(recipe, "\n")
	lines := install.FindAllString(recipe, -1)
	if !ok || len(lines) == 0 {
		t.Fatal("make test-release-tooling installs nothing")
	}
	for _, line := range lines {
		if !strings.Contains(line, " --ignore-scripts") {
			t.Errorf("make test-release-tooling: %q runs the packages' install scripts; the release installs without them", line)
		}
	}
}

// No package of the web workspace runs a script at its install (Q-ARCH-140640): web/.npmrc says so to every npm of the folder, on a
// workstation, in CI and in the image build, whose context holds the file. npm then leaves out the pre and post scripts of the
// workspace's own scripts too, so it has none.
func TestTheWebWorkspaceRunsNoInstallScripts(t *testing.T) {
	t.Parallel()
	if npmrc := readRepoFile(t, "web/.npmrc"); !slices.Contains(strings.Split(npmrc, "\n"), "ignore-scripts=true") {
		t.Error("web/.npmrc does not set ignore-scripts=true")
	}
	var manifest struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal([]byte(readRepoFile(t, "web/package.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Scripts) == 0 {
		t.Fatal("web/package.json has no scripts: this test checks nothing")
	}
	// The scripts npm runs by itself, at an install or around another script.
	for _, name := range []string{"install", "prepare", "prepublish", "preprepare", "postprepare"} {
		if _, has := manifest.Scripts[name]; has {
			t.Errorf("web/package.json: npm no longer runs the script %q by itself", name)
		}
	}
	for name := range manifest.Scripts {
		for _, around := range []string{"pre" + name, "post" + name, "preinstall", "postinstall"} {
			if _, has := manifest.Scripts[around]; has {
				t.Errorf("web/package.json: npm no longer runs the script %q by itself", around)
			}
		}
	}
	_, stage, _ := strings.Cut(readRepoFile(t, "Containerfile"), " AS web\n")
	stage, _, _ = strings.Cut(stage, "\nFROM ")
	files, install := strings.Index(stage, "\nCOPY web/ web/\n"), strings.Index(stage, "npm ci")
	if files < 0 || install < files {
		t.Error("the Containerfile's stage web does not copy the whole folder web/ before its npm ci: web/.npmrc may be missing there")
	}
	for _, line := range strings.Split(readRepoFile(t, ".dockerignore"), "\n") {
		pattern := strings.TrimPrefix(strings.Trim(strings.TrimSpace(line), "/"), "**/")
		for _, part := range []string{"web", "web/.npmrc", ".npmrc"} {
			if out, err := path.Match(pattern, part); err != nil || out {
				t.Errorf(".dockerignore: %q leaves web/.npmrc out of the image build (%v)", line, err)
			}
		}
	}
}

// stepIndex is the index of the first step of the job that match accepts, or -1.
func stepIndex(j job, match func(step) bool) int {
	return slices.IndexFunc(j.Steps, match)
}

func isSetupGo(s step) bool      { return strings.HasPrefix(s.Uses, "actions/setup-go@") }
func isGoModules(s step) bool    { return s.Uses == "./.github/actions/go-modules" }
func isClientImages(s step) bool { return s.Uses == "./.github/actions/client-images" }

// Every job that sets up Go turns the cache of actions/setup-go off (it held what the first job to finish needed, F-156) and,
// unless it builds nothing of go.sum, restores and completes the module cache in the step right after, under the same
// condition, before any step that runs make or go.
func TestEveryGoJobRestoresTheCompleteModuleCache(t *testing.T) {
	t.Parallel()
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			at := stepIndex(j, isSetupGo)
			if at < 0 {
				continue
			}
			where := file + " job " + name
			for _, s := range j.Steps {
				if isSetupGo(s) && s.With["cache"] != "false" {
					t.Errorf("%s step %q: actions/setup-go caches the modules of the first job only; set cache: false and use .github/actions/go-modules", where, s.Name)
				}
			}
			if reason, exempt := goModulesExempt[file+"/"+name]; exempt {
				if stepIndex(j, isGoModules) >= 0 {
					t.Errorf("%s is exempt from the module cache (%s) but uses it; drop one of the two", where, reason)
				}
				continue
			}
			if at+1 >= len(j.Steps) || !isGoModules(j.Steps[at+1]) {
				t.Errorf("%s: the step after %q is not .github/actions/go-modules", where, j.Steps[at].Name)
				continue
			}
			if j.Steps[at+1].If != j.Steps[at].If {
				t.Errorf("%s: the module step runs if %q, the Go setup if %q", where, j.Steps[at+1].If, j.Steps[at].If)
			}
			for i, s := range j.Steps[:at+1] {
				if runsGoOrMake(s.Run) {
					t.Errorf("%s step %d %q runs make or go before the module cache is complete", where, i, s.Name)
				}
			}
		}
	}
}

// The exemptions name real jobs, so a renamed job does not keep a stale exemption that hides nothing.
func TestTheModuleCacheExemptionsNameJobsThatSetUpGo(t *testing.T) {
	t.Parallel()
	w := loadWorkflows(t)
	for key, reason := range goModulesExempt {
		file, name, _ := strings.Cut(key, "/")
		j, ok := w[file].Jobs[name]
		if !ok {
			t.Errorf("exemption %s names no job", key)
			continue
		}
		if stepIndex(j, isSetupGo) < 0 {
			t.Errorf("exemption %s (%s): the job sets up no Go", key, reason)
		}
	}
}

// runsGoOrMake says whether a step's script runs make or the go command: as a command of its own on a line, or after &&, || or ;.
func runsGoOrMake(run string) bool {
	return regexp.MustCompile(`(?m)(^\s*|&&\s*|\|\|\s*|;\s*)(make|go) [a-z]`).MatchString(run)
}

// No step installs a Go tool with go install itself: .github/actions/go-tool restores it from the cache or builds it within a
// bound, so a job does not ask the module proxy for a tool whose pin did not change (Q-ARCH-525). The make targets that build a
// tool into .bin find the binary go-tool put there.
func TestEveryGoToolComesFromTheToolCache(t *testing.T) {
	t.Parallel()
	needs := map[string]string{"make lint": "golangci-lint", "make gosec": "golangci-lint", "make vuln": "govulncheck", "make cyclo": "gocyclo"}
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for i, s := range j.Steps {
				if strings.Contains(s.Run, "go install ") {
					t.Errorf("%s job %s step %q runs go install; use .github/actions/go-tool", file, name, s.Name)
				}
				for target, tool := range needs {
					if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(target) + `\b`).MatchString(s.Run) {
						continue
					}
					ok := slices.ContainsFunc(j.Steps[:i], func(p step) bool {
						return p.Uses == "./.github/actions/go-tool" && p.With["name"] == tool
					})
					if !ok {
						t.Errorf("%s job %s step %q runs %s without a go-tool step for %s before it", file, name, s.Name, target, tool)
					}
				}
			}
		}
	}
}

// clientsOfSets reads deploy/dev/e2e.sh: for each e2e set, the clients image sets of .github/scripts/client-images.sets its
// client pods use (NPM_CLIENTS=1 and so on in the set's line of the case statement).
func clientsOfSets(t *testing.T) map[string][]string {
	t.Helper()
	f, err := os.Open(filepath.Join(repoRoot, "deploy", "dev", "e2e.sh"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	line := regexp.MustCompile(`^  ([a-z0-9|-]+)\) (.*;;)\s*$`)
	// A set's client pods are <SET>_CLIENTS=1 for each set of client-images.sets; a variable of another name is a set it lacks.
	sets := clientImageSets(t)
	out := map[string][]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := line.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		var need []string
		for _, v := range regexp.MustCompile(`\b([A-Z]+)_CLIENTS=1\b`).FindAllStringSubmatch(m[2], -1) {
			set := strings.ToLower(v[1])
			if _, ok := sets[set]; !ok {
				t.Errorf("deploy/dev/e2e.sh: the set %s loads %s_CLIENTS, which is no set of .github/scripts/client-images.sets", m[1], v[1])
			}
			need = append(need, set)
		}
		for _, s := range strings.Split(m[1], "|") {
			out[s] = need
		}
	}
	if len(out["nuget"]) == 0 || len(out["ci"]) != 2 {
		t.Fatalf("the case statement of deploy/dev/e2e.sh did not parse: nuget %v, ci %v", out["nuget"], out["ci"])
	}
	return out
}

// setsOfJob names the e2e sets a job runs: the sets of its matrix (one dimension, the rows of a list or the JSON of a fromJSON expression) and
// any literal `make e2e SET=<set>`.
func setsOfJob(j job) []string {
	var text strings.Builder
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n == nil {
			return
		}
		text.WriteString(n.Value + "\n")
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&j.Strategy)
	for _, s := range j.Steps {
		text.WriteString(s.Run + "\n")
	}
	found := map[string]bool{}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`"set":"([a-z0-9-]+)"`),
		regexp.MustCompile(`make e2e SET=([a-z0-9-]+)`),
	} {
		for _, m := range re.FindAllStringSubmatch(text.String(), -1) {
			found[m[1]] = true
		}
	}
	// A plain matrix: the value, or the list of values, after a key "set".
	var pairs func(n *yaml.Node)
	pairs = func(n *yaml.Node) {
		if n == nil {
			return
		}
		for i := 0; i+1 < len(n.Content); i++ {
			if n.Kind == yaml.MappingNode && i%2 == 0 && n.Content[i].Value == "set" {
				for _, v := range append([]*yaml.Node{n.Content[i+1]}, n.Content[i+1].Content...) {
					if v.Kind == yaml.ScalarNode {
						found[v.Value] = true
					}
				}
			}
		}
		for _, c := range n.Content {
			pairs(c)
		}
	}
	pairs(&j.Strategy)
	out := make([]string, 0, len(found))
	for s := range found {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

var (
	matrixExpression = regexp.MustCompile(`\$\{\{(?:[^}]|\}[^}])*\}\}`)
	matrixValue      = regexp.MustCompile(`^matrix\.([\w-]+)$`)
	matrixLookup     = regexp.MustCompile(`^fromJSON\('(\{[^']*\})'\)\[matrix\.([\w-]+)\]$`)
	matrixChoice     = regexp.MustCompile(`^matrix\.([\w-]+) == '([^']*)' && '([^']*)' \|\| '([^']*)'$`)
)

// ofEntry is the text with the values of one matrix entry in the three forms the workflows take them: ${{ matrix.<key> }},
// ${{ fromJSON('{...}')[matrix.<key>] }} and ${{ matrix.<key> == 'a' && 'b' || 'c' }}. Any other expression stays as it is.
func ofEntry(text string, entry map[string]string) string {
	return matrixExpression.ReplaceAllStringFunc(text, func(whole string) string {
		e := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(whole, "${{"), "}}"))
		if m := matrixValue.FindStringSubmatch(e); m != nil {
			return entry[m[1]]
		}
		if m := matrixLookup.FindStringSubmatch(e); m != nil {
			var table map[string]string
			if json.Unmarshal([]byte(m[1]), &table) == nil {
				return table[entry[m[2]]]
			}
		}
		if m := matrixChoice.FindStringSubmatch(e); m != nil {
			if entry[m[1]] == m[2] {
				return m[3]
			}
			return m[4]
		}
		return whole
	})
}

// matrixLegs are the jobs GitHub makes of a job with a literal matrix (an include list or one dimension): one per entry, with the
// entry's values in the runner and the steps' inputs (ofEntry), and with that entry alone in its matrix. Any other job is its one leg.
func matrixLegs(t *testing.T, j job) []job {
	t.Helper()
	var s struct {
		Matrix map[string]yaml.Node `yaml:"matrix"`
	}
	if j.Strategy.Decode(&s) != nil || len(s.Matrix) != 1 {
		return []job{j}
	}
	var entries []map[string]string
	for key, values := range s.Matrix {
		if key == "include" {
			if values.Decode(&entries) != nil {
				return []job{j}
			}
			continue
		}
		for _, v := range matrixValues(j.Strategy, key) {
			entries = append(entries, map[string]string{key: v})
		}
	}
	legs := make([]job, 0, len(entries))
	for _, entry := range entries {
		leg := j.clone()
		leg.RunsOn = ofEntry(leg.RunsOn, entry)
		if strings.Contains(leg.RunsOn, "matrix.") {
			t.Fatalf("runs-on %q takes the matrix in a form ofEntry does not read", leg.RunsOn)
		}
		for _, st := range leg.Steps {
			for k, v := range st.With {
				st.With[k] = ofEntry(v, entry)
			}
		}
		if err := leg.Strategy.Encode(map[string]any{"matrix": map[string]any{"include": []map[string]string{entry}}}); err != nil {
			t.Fatal(err)
		}
		legs = append(legs, leg)
	}
	return legs
}

// legsOf yields the legs of every job of the workflow, each under its job's key.
func legsOf(t *testing.T, w workflow) iter.Seq2[string, job] {
	return func(yield func(string, job) bool) {
		for name, j := range w.Jobs {
			for _, leg := range matrixLegs(t, j) {
				if !yield(name, leg) {
					return
				}
			}
		}
	}
}

// runnerKind is the cache kind of a leg's runner: "ubuntu-24.04" for the GitHub-hosted runners, "self-hosted" for both
// self-hosted classes (the same runner image). Both have zstd on PATH (the self-hosted runners in their image, Q-ARCH-1061),
// so an entry is shared; a kind without zstd would write a gzip entry of its own, which is why the rows stay per kind.
func runnerKind(leg job) string {
	if strings.HasPrefix(leg.RunsOn, "ubuntu-") {
		return "ubuntu-24.04"
	}
	return "self-hosted"
}

// needsOf is the list of a job's needs.
func needsOf(j job) []string {
	var needs []string
	if err := j.Needs.Decode(&needs); err != nil {
		var one string
		if err := j.Needs.Decode(&one); err == nil {
			needs = []string{one}
		}
	}
	return needs
}

// builderRows are the rows of a workflow's job client-images, as "set runner": the literal matrix of the nightly, or for Test
// and Release the rows e2e-scope can emit (each row's JSON in the script of its step "The clients images the legs need").
func builderRows(t *testing.T, w workflow) []string {
	t.Helper()
	b, ok := w.Jobs["client-images"]
	if !ok {
		return nil
	}
	var rows []string
	sets, runners := matrixValues(b.Strategy, "images"), matrixValues(b.Strategy, "runner")
	if len(sets) > 0 && len(sets) == len(runners) {
		for i := range sets {
			rows = append(rows, sets[i]+" "+runners[i])
		}
		return rows
	}
	scope := w.Jobs["e2e-scope"]
	i := stepIndex(scope, func(s step) bool { return s.ID == "images" })
	if i < 0 {
		t.Fatal("the job client-images has no literal matrix and e2e-scope no step images")
	}
	for _, m := range regexp.MustCompile(`\{"images":"([a-z]+)","runner":"([a-z0-9.-]+)"\}`).FindAllStringSubmatch(scope.Steps[i].Run, -1) {
		rows = append(rows, m[1]+" "+m[2])
	}
	return rows
}

// clientsImageSwitch switched off tells deploy/dev/e2e.sh that every clients image its set loads is in the local Docker already.
const clientsImageSwitch = "QUADER_E2E_CLIENTS_IMAGE_BUILD"

// Every kind leg whose sets start client pods loads each clients image through .github/actions/client-images, before it runs
// the set, and tells deploy/dev/e2e.sh not to build the image again (F-158: the build inside a leg installed packages from the
// Ubuntu archive in every run and failed with it). It builds none beside the run's job (Q-ARCH-638): its steps leave the input build at
// its default, it needs the job client-images of its workflow, and that job has a row for each of its sets on its runner kind, so
// a run builds each set once per kind and the legs wait for that build instead of making their own beside it.
func TestEveryLegThatUsesAClientsImageGetsItFromTheCache(t *testing.T) {
	t.Parallel()
	clients := clientsOfSets(t)
	legs := 0
	for file, w := range loadWorkflows(t) {
		rows := builderRows(t, w)
		for name, j := range legsOf(t, w) {
			run := stepIndex(j, func(s step) bool { return strings.Contains(s.Run, "make e2e SET=") })
			if run < 0 {
				continue
			}
			var need []string
			for _, set := range setsOfJob(j) {
				for _, c := range clients[set] {
					if !slices.Contains(need, c) {
						need = append(need, c)
					}
				}
			}
			if len(need) > 0 && !slices.Contains(needsOf(j), "client-images") {
				t.Errorf("%s job %s loads clients images but does not need the job client-images", file, name)
			}
			for _, c := range need {
				legs++
				where := file + " job " + name + " (" + c + " clients)"
				at := stepIndex(j, func(s step) bool { return isClientImages(s) && s.With["set"] == c })
				if at < 0 {
					t.Errorf("%s: no .github/actions/client-images step with set %s", where, c)
				} else if at > run {
					t.Errorf("%s: the clients image step comes after the step that runs the set", where)
				} else if b := j.Steps[at].With["build"]; b != "" && b != "false" {
					t.Errorf("%s: the leg's step passes build %q; only the job client-images builds", where, b)
				}
				if j.Env[clientsImageSwitch] != "0" {
					t.Errorf("%s: env %s is %q; it must be \"0\" so that deploy/dev/e2e.sh does not build the image again", where, clientsImageSwitch, j.Env[clientsImageSwitch])
				}
				if kind := runnerKind(j); !slices.Contains(rows, c+" "+kind) {
					t.Errorf("%s: the job client-images has no row %s on %s (rows %v)", where, c, kind, rows)
				}
			}
		}
	}
	if legs == 0 {
		t.Fatal("no leg uses a clients image; the test reads the workflows wrongly")
	}
}

// The job client-images is the one place that builds a clients image (Q-ARCH-638): its step passes build 'true', it runs on
// the runner of its row, it sets up Buildx with the docker driver (the build then takes the base images client-images.sh pulled
// within their bounds), and no other job passes build at all. Test and Release takes its rows from e2e-scope, with every row as
// the fallback when that job gave none.
func TestOnlyTheJobClientImagesBuildsAClientsImage(t *testing.T) {
	t.Parallel()
	builders := 0
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				if !isClientImages(s) {
					continue
				}
				if b := s.With["build"]; b != "" && b != "false" && name != "client-images" {
					t.Errorf("%s job %s step %q builds clients images; only the job client-images does", file, name, s.Name)
				}
			}
		}
		b, ok := w.Jobs["client-images"]
		if !ok {
			continue
		}
		builders++
		where := file + " job client-images"
		at := stepIndex(b, func(s step) bool {
			return isClientImages(s) && s.With["build"] == "true" && s.With["set"] == "${{ matrix.images }}"
		})
		if at < 0 {
			t.Errorf("%s has no client-images step with build 'true' and the set of its row", where)
		}
		if b.RunsOn != "${{ matrix.runner }}" {
			t.Errorf("%s runs on %q, not the runner of its row", where, b.RunsOn)
		}
		docker := stepIndex(b, func(s step) bool {
			return strings.HasPrefix(s.Uses, "docker/setup-buildx-action@") && s.With["driver"] == "docker"
		})
		if docker < 0 || (at >= 0 && docker > at) {
			t.Errorf("%s does not set up Buildx with the docker driver before it builds", where)
		}
		if m, ok := minutes(b.Steps[max(at, 0)].TimeoutMinutes); !ok || m > 20 {
			t.Errorf("%s: the build step's limit is %d minutes; a healthy build and one stalled fetch's retries fit in 20", where, m)
		}
		rows := builderRows(t, w)
		if len(rows) == 0 {
			t.Errorf("%s has no rows", where)
		}
		if file == "release.yml" {
			fallback := regexp.MustCompile(`\{"images":"([a-z]+)","runner":"([a-z0-9.-]+)"\}`).FindAllStringSubmatch(b.Strategy.Content[len(b.Strategy.Content)-1].Content[1].Value, -1)
			var all []string
			for _, m := range fallback {
				all = append(all, m[1]+" "+m[2])
			}
			// An empty decision runs what an undecided change runs (npm, bastion, vuln): the rows of npm's and NuGet's images.
			var undecided []string
			for _, r := range rows {
				if strings.HasPrefix(r, "npm ") || strings.HasPrefix(r, "nuget ") {
					undecided = append(undecided, r)
				}
			}
			slices.Sort(all)
			slices.Sort(undecided)
			if !slices.Equal(all, undecided) {
				t.Errorf("%s: the fallback rows %v differ from the npm and NuGet rows e2e-scope can give %v", where, all, undecided)
			}
			if !slices.Contains(needsOf(b), "e2e-scope") {
				t.Errorf("%s does not need e2e-scope, whose rows it builds", where)
			}
		}
	}
	if builders != 2 {
		t.Errorf("%d workflows have a job client-images, want Test and Release and the nightly", builders)
	}
}

// A leg's step restores and loads, and builds a set only when the cache has lost it since the job client-images (Q-ARCH-1529). So its limit
// is the builder's, and Buildx at its pin and the login to Docker Hub come before it, as in the builder: without them the base images of a
// build are pulled as an anonymous client. Milliseconds.
func TestALegsClientsImageStepCanBuildWhatTheCacheHasLost(t *testing.T) {
	t.Parallel()
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			if name == "client-images" {
				continue
			}
			for i, s := range j.Steps {
				if !isClientImages(s) {
					continue
				}
				where := file + " job " + name + " step " + s.Name
				if m, ok := minutes(s.TimeoutMinutes); !ok || m != 20 {
					t.Errorf("%s: limit %v minutes, want the 20 of the job client-images", where, s.TimeoutMinutes.Value)
				}
				if strings.Contains(s.Name, "build") {
					t.Errorf("%s: the step loads the images its run has; its name says so", where)
				}
				for _, before := range []string{"./.github/actions/install-buildx", "docker/login-action@"} {
					if !slices.ContainsFunc(j.Steps[:i], func(p step) bool { return strings.HasPrefix(p.Uses, before) }) {
						t.Errorf("%s: no step %s before it", where, before)
					}
				}
			}
		}
	}
}

// The composite saves a set only in the builder: an entry a leg saved would push out the next one its run still needs, in a cache that is
// full, or the leg would not have built. Its build runs in the daemon's builder, which takes the base images the script pulled, whatever
// builder the leg set up, and the leg gives back the disk of the build (Q-ARCH-1529). Milliseconds.
func TestTheClientImagesActionSavesOnlyInTheBuilder(t *testing.T) {
	t.Parallel()
	var a struct {
		Runs struct {
			Steps []step `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal([]byte(readRepoFile(t, filepath.Join(".github", "actions", "client-images", "action.yml"))), &a); err != nil {
		t.Fatal(err)
	}
	saves, load, back := 0, -1, -1
	for i, s := range a.Runs.Steps {
		if strings.HasPrefix(s.Uses, "actions/cache/save@") {
			saves++
			if !strings.Contains(s.If, "inputs.build == 'true'") {
				t.Errorf("the save runs if %q; only the builder saves", s.If)
			}
		}
		if strings.HasPrefix(s.Uses, "actions/cache@") {
			t.Errorf("step %q saves in its post step, in a leg too", s.Name)
		}
		if s.ID == "load" {
			load = i
		}
		if strings.Contains(s.If, "steps.load.outputs.bases != ''") {
			back = i
		}
	}
	if saves != 1 || load < 0 || back < load {
		t.Fatalf("%d saves, the load at step %d, the disk given back at step %d; want one save and the load before the disk", saves, load, back)
	}
	for _, i := range []int{load, back} {
		if s := a.Runs.Steps[i]; s.Env["BUILDX_BUILDER"] != "default" {
			t.Errorf("step %q: BUILDX_BUILDER is %q, want default", s.Name, s.Env["BUILDX_BUILDER"])
		}
	}
	if s := a.Runs.Steps[back]; !strings.Contains(s.Run, "docker image rm") || !strings.Contains(s.Run, "docker buildx prune --all") {
		t.Errorf("step %q does not remove the base images and the build cache:\n%s", s.Name, s.Run)
	}
}

// No workflow step builds a clients image itself or runs a bare docker build: the build of a clients image goes through
// .github/scripts/client-images.sh, which only builds when the cache has no image of the same inputs.
func TestNoJobBuildsAClientsImageItself(t *testing.T) {
	t.Parallel()
	bare := regexp.MustCompile(`make [a-z]+-clients-image|test/e2e/[a-z]+/build\.sh|docker (buildx )?build\b`)
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			for _, s := range j.Steps {
				if m := bare.FindString(s.Run); m != "" {
					t.Errorf("%s job %s step %q runs %q; build clients images through .github/actions/client-images", file, name, s.Name, m)
				}
			}
		}
	}
}

// The kind legs deploy the Quader image the job `image` of their run built (Q-ARCH-522): they need that job, load its artifact
// and build no image of the Containerfile themselves. The upgrade leg's second image (make image-marked) is not that image.
func TestTheKindLegsLoadTheQuaderImageOfTheRun(t *testing.T) {
	t.Parallel()
	for file, w := range loadWorkflows(t) {
		img, hasImageJob := w.Jobs["image"]
		uploads := hasImageJob && slices.ContainsFunc(img.Steps, func(s step) bool {
			return strings.HasPrefix(s.Uses, "actions/upload-artifact@") && s.With["name"] == "quader-image"
		})
		for name, j := range w.Jobs {
			if stepIndex(j, func(s step) bool { return strings.Contains(s.Run, "make dev-up") }) < 0 {
				continue
			}
			where := file + " job " + name
			for _, s := range j.Steps {
				if regexp.MustCompile(`(?m)\bmake image( |$)`).MatchString(s.Run) {
					t.Errorf("%s step %q builds the Quader image; load the one of the run with .github/actions/quader-image", where, s.Name)
				}
			}
			if stepIndex(j, func(s step) bool { return s.Uses == "./.github/actions/quader-image" }) < 0 {
				t.Errorf("%s runs make dev-up without loading the Quader image of the run", where)
				continue
			}
			var needs []string
			if err := j.Needs.Decode(&needs); err != nil {
				var one string
				if err := j.Needs.Decode(&one); err == nil {
					needs = []string{one}
				}
			}
			if !slices.Contains(needs, "image") {
				t.Errorf("%s loads the Quader image of the run but does not need the job image (needs %v)", where, needs)
			}
			if !uploads {
				t.Errorf("%s: the job image uploads no artifact quader-image for %s", file, name)
			}
		}
	}
}

// bastionSets are the sets of deploy/dev/e2e.sh that install a Bastion with deploy/dev/bastion.sh: the Bastion's suites and the set
// oci, whose case TestOCI_R_BAS_051_ThroughABastion installs one (R-BAS-049, R-BAS-060).
var bastionSets = []string{"bastion", "bastion-long", "oci"}

// The Bastion runs its own image (R-BAS-001): the job image of each workflow builds it with make image-bastion beside the Quader
// image and uploads it as the artifact quader-bastion-image; the kind legs whose sets install a Bastion load it through
// .github/actions/quader-image with bastion: 'true' and name it as QUADER_BASTION_IMAGE, which deploy/dev/bastion.sh runs, and no
// other leg downloads it. Milliseconds.
func TestTheBastionLegsLoadTheBastionImageOfTheRun(t *testing.T) {
	t.Parallel()
	for file, w := range loadWorkflows(t) {
		img, hasImageJob := w.Jobs["image"]
		uploads := hasImageJob && slices.ContainsFunc(img.Steps, func(s step) bool {
			return strings.HasPrefix(s.Uses, "actions/upload-artifact@") && s.With["name"] == "quader-bastion-image"
		}) && slices.ContainsFunc(img.Steps, func(s step) bool {
			return strings.Contains(s.Run, "make image-bastion IMAGE_BASTION=guidedtraffic/quader-bastion:dev")
		})
		for name, j := range w.Jobs {
			at := stepIndex(j, func(s step) bool { return s.Uses == "./.github/actions/quader-image" })
			if at < 0 {
				continue
			}
			where := file + " job " + name
			sets := setsOfJob(j)
			wants := slices.ContainsFunc(sets, func(set string) bool { return slices.Contains(bastionSets, set) })
			loads := j.Steps[at].With["bastion"] == "true"
			switch {
			case wants && !loads:
				t.Errorf("%s runs a set that installs a Bastion (%v) without loading the Bastion's image (bastion: 'true')", where, sets)
			case !wants && loads:
				t.Errorf("%s loads the Bastion's image but runs no set that installs a Bastion (%v)", where, sets)
			case wants && j.Env["QUADER_BASTION_IMAGE"] != "guidedtraffic/quader-bastion:dev":
				t.Errorf("%s: QUADER_BASTION_IMAGE is %q, want the tag the job image saved", where, j.Env["QUADER_BASTION_IMAGE"])
			case wants && !uploads:
				t.Errorf("%s: the job image builds and uploads no artifact quader-bastion-image for %s", file, name)
			}
		}
	}
}

// goBuildCacheJobs are the jobs that restore the Go build cache of the lint (Q-ARCH-1303), with what they do with it: golangci-lint
// loads every package through the build cache, which no other cache keeps (Q-ARCH-523).
var goBuildCacheJobs = map[string]string{
	"release.yml/lint":  "restores and, once a day, trims and saves",
	"release.yml/gosec": "restores; it loads the same packages with the same build tags as the lint, whose save holds them",
}

func isGoBuildCache(s step) bool { return s.Uses == "./.github/actions/go-build-cache" }

// The lint and GoSec jobs restore the build cache after the module cache and before golangci-lint runs; only the lint saves, after
// its make lint, also after findings, and only when its own restore ran and found no entry of the day. No other job uses the cache,
// so an entry of the day stays one (about 0.8 GB zstd).
func TestTheLintJobsShareOneGoBuildCacheOfTheDay(t *testing.T) {
	t.Parallel()
	targets := map[string]string{"release.yml/lint": "make lint", "release.yml/gosec": "make gosec"}
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			key := file + "/" + name
			where := file + " job " + name
			uses := stepIndex(j, isGoBuildCache)
			if _, ok := goBuildCacheJobs[key]; !ok {
				if uses >= 0 {
					t.Errorf("%s uses .github/actions/go-build-cache; only the jobs of goBuildCacheJobs share the lint's entry", where)
				}
				continue
			}
			restore, saves, run := -1, []int{}, -1
			for i, s := range j.Steps {
				switch {
				case isGoBuildCache(s) && s.With["save"] == "true":
					saves = append(saves, i)
				case isGoBuildCache(s):
					if restore >= 0 {
						t.Errorf("%s restores the build cache twice", where)
					}
					restore = i
				case regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(targets[key]) + `\b`).MatchString(s.Run):
					run = i
				}
			}
			lastModules := -1
			for i, s := range j.Steps {
				if isGoModules(s) {
					lastModules = i
				}
			}
			if restore < 0 || run < 0 || restore < lastModules || restore > run {
				t.Errorf("%s: the restore of the build cache (step %d) is not between the module cache (step %d) and %s (step %d)", where, restore, lastModules, targets[key], run)
			}
			if key != "release.yml/lint" {
				if len(saves) > 0 {
					t.Errorf("%s saves the build cache; only the lint saves it", where)
				}
				continue
			}
			if len(saves) != 1 {
				t.Fatalf("%s: %d saves of the build cache, want one", where, len(saves))
			}
			save := j.Steps[saves[0]]
			id := j.Steps[restore].ID
			for _, want := range []string{"always()", "steps." + id + ".outcome == 'success'", "steps." + id + ".outputs.cache-hit != 'true'"} {
				if id == "" || !strings.Contains(save.If, want) {
					t.Errorf("%s step %q runs if %q; it needs %s (restore id %q)", where, save.Name, save.If, want, id)
				}
			}
			if saves[0] < run {
				t.Errorf("%s saves the build cache before %s", where, targets[key])
			}
		}
	}
}

// The entry's key holds the runner's environment, OS, architecture, Go version and the UTC day, a miss of the day restores the newest
// entry of an earlier day, and the save first deletes the files the job did not use, so the entry does not grow from day to day.
func TestTheGoBuildCacheIsKeyedByTheDayAndTrimmedBeforeItsSave(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".github", "actions", "go-build-cache", "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var a struct {
		Runs struct {
			Steps []step `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	byID := map[string]step{}
	for _, s := range a.Runs.Steps {
		byID[s.ID] = s
	}
	k := byID["key"]
	for _, want := range []string{"${{ runner.environment }}", "${RUNNER_OS}", "${RUNNER_ARCH}", "$(go env GOVERSION)", "$(go env GOCACHE)", "date -u +%Y-%m-%d"} {
		if !strings.Contains(k.Run+k.Env["ENVIRONMENT"], want) {
			t.Errorf("the key step does not use %s", want)
		}
	}
	r := byID["restore"]
	if !strings.HasPrefix(r.Uses, "actions/cache/restore@") || r.With["key"] != "${{ steps.key.outputs.prefix }}${{ steps.key.outputs.day }}" ||
		r.With["restore-keys"] != "${{ steps.key.outputs.prefix }}" || r.Env["SEGMENT_DOWNLOAD_TIMEOUT_MINS"] == "" {
		t.Errorf("the restore: key %q, restore-keys %q, segment timeout %q", r.With["key"], r.With["restore-keys"], r.Env["SEGMENT_DOWNLOAD_TIMEOUT_MINS"])
	}
	trim, save := -1, -1
	for i, s := range a.Runs.Steps {
		if strings.Contains(s.Run, "-type f ! -newer") && strings.Contains(s.Run, "-delete") {
			trim = i
		}
		if strings.HasPrefix(s.Uses, "actions/cache/save@") {
			save = i
			if s.With["key"] != r.With["key"] {
				t.Errorf("the save's key %q is not the restore's %q", s.With["key"], r.With["key"])
			}
		}
	}
	if trim < 0 || save < 0 || trim > save {
		t.Errorf("the trim (step %d) does not come before the save (step %d)", trim, save)
	}
}
