package ciworkflows

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

type step struct {
	ID             string            `yaml:"id"`
	Name           string            `yaml:"name"`
	If             string            `yaml:"if"`
	Uses           string            `yaml:"uses"`
	With           map[string]string `yaml:"with"`
	Env            map[string]string `yaml:"env"`
	Run            string            `yaml:"run"`
	TimeoutMinutes yaml.Node         `yaml:"timeout-minutes"`
	// ContinueOnError is the raw value of continue-on-error (true or an expression).
	ContinueOnError string `yaml:"continue-on-error"`
}

type job struct {
	Name string `yaml:"name"`
	// Uses and With are a job that calls a reusable workflow; loadWorkflows expands it into the called job.
	Uses           string            `yaml:"uses"`
	With           map[string]string `yaml:"with"`
	If             string            `yaml:"if"`
	RunsOn         string            `yaml:"runs-on"`
	Outputs        map[string]string `yaml:"outputs"`
	Needs          yaml.Node         `yaml:"needs"`
	Env            map[string]string `yaml:"env"`
	Strategy       yaml.Node         `yaml:"strategy"`
	Permissions    map[string]string `yaml:"permissions"`
	TimeoutMinutes yaml.Node         `yaml:"timeout-minutes"`
	Concurrency    yaml.Node         `yaml:"concurrency"`
	Steps          []step            `yaml:"steps"`
	// ContinueOnError is the raw value of continue-on-error (true or an expression).
	ContinueOnError string `yaml:"continue-on-error"`
}

type workflow struct {
	On          yaml.Node      `yaml:"on"`
	Concurrency yaml.Node      `yaml:"concurrency"`
	Jobs        map[string]job `yaml:"jobs"`
}

// calledInput is an input of a reusable workflow (on: workflow_call).
type calledInput struct {
	Type     string `yaml:"type"`
	Required bool   `yaml:"required"`
	Default  string `yaml:"default"`
}

// loadWorkflows reads every workflow a run starts by an event, by file name. A job that calls a reusable workflow of the
// repository is expanded into the job it calls (expandCall), so every rule below reads the steps a leg runs; the reusable
// workflow itself is no entry of the map. The files are parsed once per test binary (parsedWorkflows), and each caller gets a
// copy of its own, which it may change without changing another test's.
func loadWorkflows(t *testing.T) map[string]workflow {
	t.Helper()
	parsed, err := parsedWorkflows()
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]workflow, len(parsed))
	for file, w := range parsed {
		out[file] = w.clone()
	}
	return out
}

// parsedWorkflows is what loadWorkflows answers, parsed once per test binary: a parse costs about 0.3 CPU seconds under the race
// detector, and some thirty tests read the workflows (docs/developer/build-and-test.md#the-tests-of-the-ci-scripts).
var parsedWorkflows = sync.OnceValues(parseWorkflows)

func parseWorkflows() (map[string]workflow, error) {
	dir := filepath.Join(repoRoot, ".github", "workflows")
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil {
		return nil, fmt.Errorf("the workflow files: %w", err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no workflow files in %s", dir)
	}
	read := map[string]workflow{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var w workflow
		if err := yaml.Unmarshal(raw, &w); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		read[filepath.Base(f)] = w
	}
	out := map[string]workflow{}
	for file, w := range read {
		if onlyCalled(w) {
			continue
		}
		for name, j := range w.Jobs {
			if j.Uses == "" {
				continue
			}
			leg, err := expandCall(file+" "+name, j, read)
			if err != nil {
				return nil, err
			}
			w.Jobs[name] = leg
		}
		out[file] = w
	}
	return out, nil
}

// clone is a copy of the workflow that shares no map, slice or node with it.
func (w workflow) clone() workflow {
	w.On, w.Concurrency = cloneNode(w.On), cloneNode(w.Concurrency)
	if w.Jobs != nil {
		jobs := make(map[string]job, len(w.Jobs))
		for name, j := range w.Jobs {
			jobs[name] = j.clone()
		}
		w.Jobs = jobs
	}
	return w
}

func (j job) clone() job {
	j.With, j.Outputs, j.Env, j.Permissions = maps.Clone(j.With), maps.Clone(j.Outputs), maps.Clone(j.Env), maps.Clone(j.Permissions)
	j.Needs, j.Strategy = cloneNode(j.Needs), cloneNode(j.Strategy)
	j.TimeoutMinutes, j.Concurrency = cloneNode(j.TimeoutMinutes), cloneNode(j.Concurrency)
	if j.Steps != nil {
		steps := make([]step, len(j.Steps))
		for i, s := range j.Steps {
			s.With, s.Env, s.TimeoutMinutes = maps.Clone(s.With), maps.Clone(s.Env), cloneNode(s.TimeoutMinutes)
			steps[i] = s
		}
		j.Steps = steps
	}
	return j
}

// cloneNode is a copy of the node and of every node below it, an alias's target included.
func cloneNode(n yaml.Node) yaml.Node {
	if n.Alias != nil {
		a := cloneNode(*n.Alias)
		n.Alias = &a
	}
	if n.Content != nil {
		content := make([]*yaml.Node, len(n.Content))
		for i, c := range n.Content {
			copied := cloneNode(*c)
			content[i] = &copied
		}
		n.Content = content
	}
	return n
}

// onlyCalled: the workflow has no trigger but workflow_call.
func onlyCalled(w workflow) bool {
	if w.On.Kind != yaml.MappingNode || len(w.On.Content) != 2 {
		return false
	}
	return w.On.Content[0].Value == "workflow_call"
}

// calledInputs are the inputs a reusable workflow declares.
func calledInputs(where string, w workflow) (map[string]calledInput, error) {
	var on struct {
		Call struct {
			Inputs map[string]calledInput `yaml:"inputs"`
		} `yaml:"workflow_call"`
	}
	if err := w.On.Decode(&on); err != nil {
		return nil, fmt.Errorf("%s: %w", where, err)
	}
	return on.Call.Inputs, nil
}

var (
	wholeInput = regexp.MustCompile(`\$\{\{\s*inputs\.([A-Za-z0-9_-]+)\s*\}\}`)
	inputRef   = regexp.MustCompile(`\binputs\.([A-Za-z0-9_-]+)`)
	expression = regexp.MustCompile(`^\$\{\{\s*(.*?)\s*\}\}$`)
)

// expandCall is the job a calling job runs: the called workflow's one job with the caller's inputs in place of inputs.<name>,
// under the caller's name, condition, needs, matrix, permissions and concurrency, as GitHub runs it. ${{ inputs.x }} takes the
// value as it is written in the caller (an expression of the caller's matrix stays one); inputs.x inside an expression or a
// condition takes it as a literal of the input's type, or the caller's expression in parentheses.
func expandCall(where string, caller job, read map[string]workflow) (job, error) {
	file, ok := strings.CutPrefix(caller.Uses, "./.github/workflows/")
	called, found := read[file]
	if !ok || !found {
		return job{}, fmt.Errorf("%s calls %s, which is no workflow of this repository", where, caller.Uses)
	}
	if len(called.Jobs) != 1 {
		return job{}, fmt.Errorf("%s calls %s, which has %d jobs; the expansion reads one", where, caller.Uses, len(called.Jobs))
	}
	inputs, err := calledInputs(caller.Uses, called)
	if err != nil {
		return job{}, err
	}
	raw, literal := map[string]string{}, map[string]string{}
	for name, in := range inputs {
		v, given := caller.With[name]
		if !given {
			if in.Required {
				return job{}, fmt.Errorf("%s does not give %s the required input %s", where, caller.Uses, name)
			}
			v = in.Default
		}
		raw[name] = v
		switch m := expression.FindStringSubmatch(v); {
		case m != nil:
			literal[name] = "(" + m[1] + ")"
		case in.Type == "boolean" || in.Type == "number":
			literal[name] = v
		default:
			literal[name] = "'" + v + "'"
		}
	}
	for name := range caller.With {
		if _, ok := inputs[name]; !ok {
			return job{}, fmt.Errorf("%s gives %s the input %s, which it does not declare", where, caller.Uses, name)
		}
	}
	sub := func(s string) string {
		s = wholeInput.ReplaceAllStringFunc(s, func(m string) string { return raw[wholeInput.FindStringSubmatch(m)[1]] })
		return inputRef.ReplaceAllStringFunc(s, func(m string) string { return literal[inputRef.FindStringSubmatch(m)[1]] })
	}
	subMap := func(in map[string]string) map[string]string {
		if in == nil {
			return nil
		}
		out := make(map[string]string, len(in))
		for k, v := range in {
			out[k] = sub(v)
		}
		return out
	}
	subNode := func(n yaml.Node) yaml.Node {
		if n.Kind == yaml.ScalarNode {
			n.Value = sub(n.Value)
		}
		return n
	}
	var leg job
	for _, j := range called.Jobs {
		leg = j
	}
	out := caller
	out.RunsOn = sub(leg.RunsOn)
	out.TimeoutMinutes = subNode(leg.TimeoutMinutes)
	out.Env = subMap(leg.Env)
	out.Outputs = subMap(leg.Outputs)
	if out.Permissions == nil {
		out.Permissions = leg.Permissions
	}
	out.Steps = make([]step, len(leg.Steps))
	for i, s := range leg.Steps {
		s.Name, s.If, s.Run, s.ContinueOnError = sub(s.Name), sub(s.If), sub(s.Run), sub(s.ContinueOnError)
		s.With, s.Env = subMap(s.With), subMap(s.Env)
		s.TimeoutMinutes = subNode(s.TimeoutMinutes)
		out.Steps[i] = s
	}
	return out, nil
}

// minutes is a timeout-minutes value; ok is false when it is absent or an expression.
func minutes(n yaml.Node) (int, bool) {
	if n.Kind != yaml.ScalarNode {
		return 0, false
	}
	v, err := strconv.Atoi(n.Value)
	return v, err == nil
}

// installsPackages: the step installs OS packages, through the script or the build-tools action that calls it.
func installsPackages(s step) bool {
	return strings.Contains(s.Run, "apt-install.sh") || strings.HasPrefix(s.Uses, "./.github/actions/build-tools")
}

// downloads names what a step fetches from the network outside the job's main make target, or "" when it fetches nothing of
// that kind: the package install, the actions that download a toolchain, the Go modules and tools (from the cache or the module
// proxy), the clients and Quader images, go install, the ClamAV database and npm ci.
func downloads(s step) string {
	if installsPackages(s) {
		return "OS packages"
	}
	actions := []string{
		"actions/setup-go@", "actions/setup-node@", "azure/setup-helm@", "azure/setup-kubectl@", "./.github/actions/install-buildx",
		"./.github/actions/go-modules", "./.github/actions/go-tool", "./.github/actions/client-images", "./.github/actions/quader-image",
	}
	for _, a := range actions {
		if strings.HasPrefix(s.Uses, a) {
			return a
		}
	}
	for _, r := range []string{"go install ", "freshclam", "npm ci", "make web-ci", "make test-release-tooling"} {
		if strings.Contains(s.Run, r) {
			return r
		}
	}
	return ""
}

// scriptWorstCase is the longest apt-install.sh can take, from its own bounds: two updates, two downloads and the unpacking,
// each followed by the KILL delay.
func scriptWorstCase(t *testing.T) int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".github", "scripts", "apt-install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	value := func(name string) int {
		m := regexp.MustCompile(`(?m)^` + name + `=(\d+)$`).FindSubmatch(raw)
		if m == nil {
			t.Fatalf("apt-install.sh does not set %s", name)
		}
		v, _ := strconv.Atoi(string(m[1]))
		return v
	}
	k := value("kill_after")
	return 2*(value("update_seconds")+k) + 2*(value("download_seconds")+k) + value("unpack_seconds") + k
}

// The workflows are parsed once per test binary, and each caller of loadWorkflows gets a copy of its own: a test that changes every
// value of its copy (every string, number and flag, in every map, slice and node) leaves the next caller's copy as a parse of the
// files gives it.
func TestEveryCallerOfLoadWorkflowsGetsACopyOfItsOwn(t *testing.T) {
	changeEverything(reflect.ValueOf(loadWorkflows(t)))
	fresh, err := parseWorkflows()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loadWorkflows(t), fresh) {
		t.Fatal("a change of one caller's workflows reached the next caller's: loadWorkflows shares a map, a slice or a node")
	}
}

// changeEverything changes every value v reaches that a test could change: a string, a number, a flag, an entry of a map.
func changeEverything(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		v.SetString(v.String() + " changed")
	case reflect.Int, reflect.Int64:
		v.SetInt(v.Int() + 1)
	case reflect.Uint32:
		v.SetUint(v.Uint() + 1)
	case reflect.Bool:
		v.SetBool(!v.Bool())
	case reflect.Pointer:
		if !v.IsNil() {
			changeEverything(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Field(i).CanSet() {
				changeEverything(v.Field(i))
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			changeEverything(v.Index(i))
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			e := reflect.New(v.Type().Elem()).Elem()
			e.Set(v.MapIndex(k))
			changeEverything(e)
			v.SetMapIndex(k, e)
		}
	}
}

// No file under .github calls apt-get, apt or aptitude itself: only apt-install.sh does, so the next call site cannot bring
// back a package index that hangs a job.
func TestNothingUnderGithubRunsAptGetItself(t *testing.T) {
	bare := regexp.MustCompile(`\bapt-get\b|\baptitude\b|\bapt +(install|update|upgrade)\b`)
	helper := filepath.Join(repoRoot, ".github", "scripts", "apt-install.sh")
	err := filepath.WalkDir(filepath.Join(repoRoot, ".github"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path == helper {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if bare.MatchString(line) {
				t.Errorf("%s:%d calls apt itself; install OS packages with .github/scripts/apt-install.sh: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The script lives in the checkout, so every step that installs packages comes after actions/checkout in its job.
func TestEveryPackageInstallFollowsTheCheckout(t *testing.T) {
	for file, w := range loadWorkflows(t) {
		for name, j := range w.Jobs {
			checkedOut := false
			for _, s := range j.Steps {
				if strings.HasPrefix(s.Uses, "actions/checkout@") {
					checkedOut = true
				}
				if installsPackages(s) && !checkedOut {
					t.Errorf("%s job %s step %q installs packages before actions/checkout", file, name, s.Name)
				}
			}
		}
	}
}

// The jobs that gate Semantic Release bound every step that downloads, so a host that does not answer fails the step in
// minutes, visibly, instead of holding the job until its limit; a package step's bound lies above the script's own worst
// case (the script reports first) and below the job's limit.
func TestTheGatingJobsBoundTheirDownloads(t *testing.T) {
	w := loadWorkflows(t)["release.yml"]
	release, ok := w.Jobs["semantic-release"]
	if !ok {
		t.Fatal("release.yml has no job semantic-release")
	}
	var needs []string
	if err := release.Needs.Decode(&needs); err != nil || len(needs) == 0 {
		t.Fatalf("the needs of semantic-release: %v %v", needs, err)
	}
	worst := scriptWorstCase(t)
	for _, name := range append(slices.Clone(needs), "semantic-release") {
		j, ok := w.Jobs[name]
		if !ok {
			t.Errorf("semantic-release needs %s, which release.yml does not define", name)
			continue
		}
		jobLimit, jobLimitKnown := minutes(j.TimeoutMinutes)
		for _, s := range j.Steps {
			what := downloads(s)
			if what == "" {
				continue
			}
			where := fmt.Sprintf("job %s step %q (%s)", name, s.Name, what)
			limit, ok := minutes(s.TimeoutMinutes)
			if !ok {
				t.Errorf("%s has no timeout-minutes", where)
				continue
			}
			if installsPackages(s) && limit*60 <= worst {
				t.Errorf("%s: timeout-minutes %d is not above the %d s apt-install.sh can take", where, limit, worst)
			}
			if jobLimitKnown && limit >= jobLimit {
				t.Errorf("%s: timeout-minutes %d is not below the job's %d", where, limit, jobLimit)
			}
		}
	}
}

// ownLimit are the gating jobs whose bound is still a limit of its own: a step of theirs has no bound, or the job's does not cover
// them (Q-ARCH-64480). A job leaves the list with the change that bounds its steps; none joins it.
var ownLimit = []string{
	"versions", "nuget-vectors", "build-no-node", "unit", "web", "malware-scan", "chart", "image", "sbom-generator", "container-scan",
	"coverage", "semantic-release",
}

// A gating job's bound never ends a job whose steps are all inside theirs: every step has a bound, and the job's covers their sum and
// the five minutes left for what the runner does before the first step and after the last (Q-ARCH-64480).
func TestAGatingJobsBoundCoversItsSteps(t *testing.T) {
	const runnersOwn = 5
	w := loadWorkflows(t)["release.yml"]
	release := w.Jobs["semantic-release"]
	var needs []string
	if err := release.Needs.Decode(&needs); err != nil || len(needs) == 0 {
		t.Fatalf("the needs of semantic-release: %v %v", needs, err)
	}
	for _, name := range append(needs, "semantic-release") {
		j := w.Jobs[name]
		sum, unbounded := 0, []string{}
		for _, s := range j.Steps {
			limit, ok := minutes(s.TimeoutMinutes)
			if !ok {
				unbounded = append(unbounded, s.Name)
			}
			sum += limit
		}
		limit, ok := minutes(j.TimeoutMinutes)
		covers := ok && len(unbounded) == 0 && limit >= sum+runnersOwn
		switch listed := slices.Contains(ownLimit, name); {
		case !covers && !listed:
			t.Errorf("job %s: timeout-minutes %d, its steps' bounds are %d in all and the runner needs %d; steps without a bound: %q",
				name, limit, sum, runnersOwn, unbounded)
		case covers && listed:
			t.Errorf("job %s covers its steps now: take it out of ownLimit", name)
		}
	}
}

// The layout checks of the UI run in Test and Release on every push (owner, 2026-11-19; R-UI-176, Q-ARCH-510): their fixtures and the
// states of the dialogs once, in the job ui-layout-fixtures, and the screens of the push in the legs of ui-layout, each the part
// SHARD=i/n with i the leg's number and n the number of legs (Q-ARCH-1071). Which screens are the push's is the output screens of
// e2e-scope, passed as UI_RENDERS_FORMATS (Q-ARCH-1096: the screens of no format, every format's budget, the whole of the formats it
// names; web/e2e/renders/selection.ts), and the job runs whatever became of e2e-scope, whose empty output renders every screen. A
// part is every n-th pair of screen and kind of user of the run's selection (web/e2e/renders/paths.ts), so the legs together render
// each pair once exactly when the matrix numbers them 1 to n and holds nothing else, since strategy.job-total counts every
// combination; ui-layout-fixtures compares the parts' lists with the whole pass's for that number of legs, for the nightly's pass and
// a push's (make ui-renders-parts-check). No leg narrows its part further, no leg cancels the others. The nightly's job ui-layout runs
// the same steps with no selection, so it renders every screen. Until the first stable release they hold no release back: Semantic
// Release needs neither job (Q-ARCH-457). With the first stable release this test changes with the gate. Milliseconds.
func TestTheUILayoutChecksRenderEveryScreenNightlyAndEachFormatsBudgetOnAPush(t *testing.T) {
	t.Parallel()
	all := loadWorkflows(t)
	w := all["release.yml"]
	fixtures, ok := w.Jobs["ui-layout-fixtures"]
	if !ok {
		t.Fatal("release.yml has no job ui-layout-fixtures")
	}
	legs, ok := w.Jobs["ui-layout"]
	if !ok {
		t.Fatal("release.yml has no job ui-layout")
	}
	if fixtures.If != "" {
		t.Errorf("job ui-layout-fixtures runs only if %q; it runs on every push", fixtures.If)
	}
	if legs.If != "${{ !cancelled() }}" {
		t.Errorf("job ui-layout runs if %q; it runs on every push, also when e2e-scope failed", legs.If)
	}
	var needs []string
	if err := legs.Needs.Decode(&needs); err != nil {
		var one string
		if err := legs.Needs.Decode(&one); err != nil {
			t.Fatalf("the needs of ui-layout: %v", err)
		}
		needs = []string{one}
	}
	if !slices.Equal(needs, []string{"e2e-scope"}) {
		t.Errorf("job ui-layout needs %v; it needs e2e-scope alone, for the screens of the push", needs)
	}
	if want := "${{ steps.decide.outputs.screens }}"; w.Jobs["e2e-scope"].Outputs["screens"] != want {
		t.Errorf("e2e-scope outputs screens %q, want %q", w.Jobs["e2e-scope"].Outputs["screens"], want)
	}
	if want := "${{ needs.e2e-scope.outputs.screens }}"; legs.Env["UI_RENDERS_FORMATS"] != want {
		t.Errorf("job ui-layout sets UI_RENDERS_FORMATS %q, want %q", legs.Env["UI_RENDERS_FORMATS"], want)
	}
	var checks, states bool
	for _, s := range fixtures.Steps {
		checks = checks || strings.Contains(s.Run, "make ui-layout-test")
		states = states || strings.Contains(s.Run, "make ui-states")
	}
	if !checks || !states {
		t.Errorf("job ui-layout-fixtures runs the fixtures: %v, the dialog states: %v; want both", checks, states)
	}
	for _, s := range legs.Steps {
		if strings.Contains(s.Run, "make ui-layout-test") || strings.Contains(s.Run, "make ui-states") {
			t.Errorf("job ui-layout step %q runs %q in every leg; the fixtures and the dialog states run once, in ui-layout-fixtures", s.Name, s.Run)
		}
	}

	var strategy struct {
		FailFast *bool                `yaml:"fail-fast"`
		Matrix   map[string]yaml.Node `yaml:"matrix"`
	}
	if err := legs.Strategy.Decode(&strategy); err != nil {
		t.Fatalf("the strategy of job ui-layout: %v", err)
	}
	if strategy.FailFast == nil || *strategy.FailFast {
		t.Error("job ui-layout does not set fail-fast: false; a red leg would cancel the others and hide their findings")
	}
	for key := range strategy.Matrix {
		if key != "shard" {
			t.Errorf("the matrix of job ui-layout has %q; it holds the part's number alone, or strategy.job-total is not the number of parts", key)
		}
	}
	var parts []string
	if n, ok := strategy.Matrix["shard"]; ok && n.Kind == yaml.SequenceNode {
		for _, v := range n.Content {
			parts = append(parts, v.Value)
		}
	}
	if len(parts) < 2 {
		t.Fatalf("job ui-layout runs the parts %v; want a matrix of parts", parts)
	}
	for i, v := range parts {
		if v != strconv.Itoa(i+1) {
			t.Errorf("job ui-layout runs the parts %v; want 1 to %d in order", parts, len(parts))
			break
		}
	}

	// The check of the parts against the whole pass runs once, for the number of legs the matrix has.
	check := "make ui-renders-parts-check PARTS=" + strconv.Itoa(len(parts))
	if !slices.ContainsFunc(fixtures.Steps, func(s step) bool { return strings.TrimSpace(s.Run) == check }) {
		t.Errorf("job ui-layout-fixtures does not run %q; the matrix of ui-layout has %d legs", check, len(parts))
	}

	const render = "make ui-renders SHARD=${{ matrix.shard }}/${{ strategy.job-total }}"
	var renders int
	for _, s := range legs.Steps {
		if !strings.Contains(s.Run, "make ui-renders") {
			continue
		}
		renders++
		if strings.TrimSpace(s.Run) != render {
			t.Errorf("job ui-layout step %q runs %q; want %q", s.Name, strings.TrimSpace(s.Run), render)
		}
		for _, narrow := range []string{"GREP", "UI_RENDERS_"} {
			for k := range s.Env {
				if strings.Contains(k, narrow) {
					t.Errorf("job ui-layout step %q narrows its part with %s", s.Name, k)
				}
			}
		}
	}
	if renders != 1 {
		t.Errorf("job ui-layout runs make ui-renders in %d steps; want one", renders)
	}
	for k := range legs.Env {
		if k != "UI_RENDERS_FORMATS" {
			t.Errorf("job ui-layout sets %s; a leg renders its part of the push's screens at the three widths and nothing else narrows it", k)
		}
	}
	// Each leg's evidence under a name of its own: two legs that uploaded under one name would fail the second upload.
	for _, s := range legs.Steps {
		if strings.HasPrefix(s.Uses, "actions/upload-artifact@") && !strings.Contains(s.With["name"], "${{ matrix.shard }}") {
			t.Errorf("job ui-layout step %q uploads %q, a name every leg shares", s.Name, s.With["name"])
		}
	}

	release := w.Jobs["semantic-release"]
	var releaseNeeds []string
	if err := release.Needs.Decode(&releaseNeeds); err != nil {
		t.Fatalf("the needs of semantic-release: %v", err)
	}
	for _, id := range []string{"ui-layout-fixtures", "ui-layout"} {
		if slices.Contains(releaseNeeds, id) {
			t.Errorf("semantic-release needs %s; until the first stable release it gates no release (Q-ARCH-457)", id)
		}
	}

	// The nightly: the same parts and the same steps after select-leg, each only for a selected leg, and no selection anywhere.
	night, ok := all["performance.yml"].Jobs["ui-layout"]
	if !ok {
		t.Fatal("performance.yml has no job ui-layout: nothing would render the screens a push leaves out")
	}
	var nightStrategy struct {
		Matrix map[string]yaml.Node `yaml:"matrix"`
	}
	if err := night.Strategy.Decode(&nightStrategy); err != nil {
		t.Fatalf("the strategy of the nightly's ui-layout: %v", err)
	}
	var nightParts []string
	for _, v := range nightStrategy.Matrix["shard"].Content {
		nightParts = append(nightParts, v.Value)
	}
	if !slices.Equal(nightParts, parts) {
		t.Errorf("the nightly's ui-layout runs the parts %v, Test and Release %v; make ui-renders-parts-check checks one number", nightParts, parts)
	}
	for k := range night.Env {
		if strings.HasPrefix(k, "UI_RENDERS_") {
			t.Errorf("the nightly's ui-layout sets %s; it renders every screen", k)
		}
	}
	var mine []step
	for _, s := range night.Steps {
		for k := range s.Env {
			if strings.HasPrefix(k, "UI_RENDERS_") {
				t.Errorf("the nightly's ui-layout step %q sets %s; it renders every screen", s.Name, k)
			}
		}
		switch {
		case s.Uses == "./.github/actions/select-leg" || s.Name == "Checkout":
		case !strings.Contains(s.If, "steps.leg.outputs.run == 'true'"):
			t.Errorf("the nightly's ui-layout step %q runs if %q; it runs only for a selected leg", s.Name, s.If)
			mine = append(mine, s)
		default:
			mine = append(mine, s)
		}
	}
	var theirs []step
	for _, s := range legs.Steps {
		if s.Name != "Checkout" {
			theirs = append(theirs, s)
		}
	}
	if len(mine) != len(theirs) {
		t.Fatalf("the nightly's ui-layout has %d steps after select-leg, Test and Release's %d", len(mine), len(theirs))
	}
	for i := range mine {
		a, b := mine[i], theirs[i]
		if a.Name != b.Name || a.Run != b.Run || a.Uses != b.Uses || !maps.Equal(a.With, b.With) {
			t.Errorf("step %d of the nightly's ui-layout is %q, Test and Release's %q: the two jobs run the same steps", i+1, a.Name, b.Name)
		}
	}
}
