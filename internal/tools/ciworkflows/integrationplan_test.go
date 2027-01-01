package ciworkflows

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The plan of the integration shards (test/integration/shards.sh, Q-ARCH-1219) places every package by its area's seconds in CI,
// heaviest first, into the shard that holds the fewest seconds so far; test/integration/weights.txt holds the seconds; and
// test/integration/report.sh names what a run left red or unfinished, also when the job's limit stopped it. These tests run the
// scripts on small inputs: milliseconds, no stack.

func runIntegrationScript(t *testing.T, stdin string, script string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("sh", append([]string{filepath.Join(repoRoot, "test", "integration", script)}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(), "GITHUB_ACTIONS=")
	out, err := cmd.Output()
	return string(out), err
}

const pkgPrefix = "github.com/guided-traffic/quader/test/integration/"

func TestTheShardPlanPlacesTheHeaviestAreaIntoTheLightestShard(t *testing.T) {
	t.Parallel()
	weights := filepath.Join(t.TempDir(), "weights.txt")
	if err := os.WriteFile(weights, []byte("# a comment\ndefault 20\nbig 100\nmid 60 # the line's comment\nsmall 30\nother 30\ntiny 5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var in strings.Builder
	for _, a := range []string{"tiny", "small", "big", "new", "other", "mid", "cmd/seed"} {
		in.WriteString(pkgPrefix + a + "\n")
	}
	// Heaviest first, two equal ones by name, each into the lightest shard, the first of two equal ones: big 100 to a (a and b
	// at 0, c starts at 10); mid 60 to b; other 30 to c (10 -> 40); small 30 to c again (40 against b's 60, -> 70);
	// cmd/seed and new weigh the default 20: cmd/seed to b (60 -> 80), new to c (70 -> 90); tiny 5 to b (80 -> 85).
	plan, err := runIntegrationScript(t, in.String(), "shards.sh", weights, "a", "b", "c+10")
	if err != nil {
		t.Fatalf("shards.sh: %v", err)
	}
	want := strings.Join([]string{
		"a " + pkgPrefix + "big",
		"b " + pkgPrefix + "mid",
		"c " + pkgPrefix + "other",
		"c " + pkgPrefix + "small",
		"b " + pkgPrefix + "cmd/seed",
		"c " + pkgPrefix + "new",
		"b " + pkgPrefix + "tiny",
	}, "\n") + "\n"
	if plan != want {
		t.Errorf("the plan:\n%s\nwant:\n%s", plan, want)
	}
	sums, err := runIntegrationScript(t, in.String(), "shards.sh", "-s", weights, "a", "b", "c+10")
	if err != nil {
		t.Fatalf("shards.sh -s: %v", err)
	}
	if want := "a 100 1\nb 85 3\nc 90 3\n"; sums != want {
		t.Errorf("the shards' seconds:\n%s\nwant:\n%s", sums, want)
	}

	// A line that is not "<area> <seconds>" stops the plan: an empty plan would run no package, or the module's root.
	if err := os.WriteFile(weights, []byte("big 100\nmid sixty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runIntegrationScript(t, in.String(), "shards.sh", weights, "a", "b"); err == nil {
		t.Errorf("shards.sh took a malformed weights file and printed %q", out)
	}
	// An area without a weight and no default stops it as well.
	if err := os.WriteFile(weights, []byte("big 100\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := runIntegrationScript(t, in.String(), "shards.sh", weights, "a", "b"); err == nil {
		t.Errorf("shards.sh placed areas the file does not weigh without a default: %q", out)
	}
}

// Every area test/integration/weights.txt weighs is an integration package, and the file has a default for the areas it does not
// name yet: a weight of an area that is gone or renamed would weigh nothing, and its successor the default.
func TestTheWeightsNameIntegrationAreas(t *testing.T) {
	t.Parallel()
	f, err := os.Open(filepath.Join(repoRoot, "test", "integration", "weights.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sawDefault := false
	areas := 0
	s := bufio.NewScanner(f)
	for s.Scan() {
		line, _, _ := strings.Cut(s.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			t.Errorf("weights.txt: %q is not <area> <seconds>", s.Text())
			continue
		}
		if fields[0] == "default" {
			sawDefault = true
			continue
		}
		areas++
		matches, _ := filepath.Glob(filepath.Join(repoRoot, "test", "integration", filepath.FromSlash(fields[0]), "*.go"))
		if len(matches) == 0 {
			t.Errorf("weights.txt weighs %s, which is no package below test/integration", fields[0])
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if !sawDefault {
		t.Error("weights.txt has no default for an area it does not name")
	}
	if areas < 10 {
		t.Errorf("weights.txt weighs %d areas; the file is read wrongly", areas)
	}
}

func TestTheReportNamesWhatARunLeftRedOrUnfinished(t *testing.T) {
	t.Parallel()
	report := filepath.Join(t.TempDir(), "report.json")
	events := []string{
		`{"Time":"t","Action":"start","Package":"` + pkgPrefix + `green"}`,
		`{"Time":"t","Action":"run","Package":"` + pkgPrefix + `green","Test":"TestA"}`,
		`{"Time":"t","Action":"pass","Package":"` + pkgPrefix + `green","Test":"TestA","Elapsed":1}`,
		`{"Time":"t","Action":"pass","Package":"` + pkgPrefix + `green","Elapsed":1.2}`,
		`{"Time":"t","Action":"start","Package":"` + pkgPrefix + `red"}`,
		`{"Time":"t","Action":"run","Package":"` + pkgPrefix + `red","Test":"TestB"}`,
		`{"Time":"t","Action":"run","Package":"` + pkgPrefix + `red","Test":"TestB/case"}`,
		`{"Time":"t","Action":"fail","Package":"` + pkgPrefix + `red","Test":"TestB/case","Elapsed":1}`,
		`{"Time":"t","Action":"fail","Package":"` + pkgPrefix + `red","Test":"TestB","Elapsed":1}`,
		`{"Time":"t","Action":"fail","Package":"` + pkgPrefix + `red","Elapsed":2}`,
		`{"Time":"t","Action":"start","Package":"` + pkgPrefix + `cut"}`,
		`{"Time":"t","Action":"run","Package":"` + pkgPrefix + `cut","Test":"TestC"}`,
		`{"Time":"t","Action":"fail","Package":"` + pkgPrefix + `cut","Test":"TestC","Elapsed":60}`,
		`{"Time":"t","Action":"run","Package":"` + pkgPrefix + `cut","Test":"TestD"}`,
	}
	if err := os.WriteFile(report, []byte(strings.Join(events, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := runIntegrationScript(t, "", "report.sh", report, pkgPrefix+"green", pkgPrefix+"red", pkgPrefix+"cut", pkgPrefix+"later", pkgPrefix+"last")
	if err != nil {
		t.Fatalf("report.sh: %v", err)
	}
	want := "red: failed: TestB\ncut: stopped before it ended, in TestD; failed before: TestC\nnever started: later, last\n"
	if got != want {
		t.Errorf("the report:\n%s\nwant:\n%s", got, want)
	}
	if err := os.WriteFile(report, []byte(strings.Join(events[:4], "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := runIntegrationScript(t, "", "report.sh", report, pkgPrefix+"green"); err != nil || got != "every package passed (1 packages)\n" {
		t.Errorf("report.sh of a green run: %q, %v", got, err)
	}
}

// The run of `make test-integration` takes the test binaries and the quader binary that `make integration-bin` built: with the same
// flags `go test -o` finds each binary up to date and links none again, which with -p 1 stood between every two packages, and
// testenv.QuaderBinary finds the quader binary up to date where each area that runs quader linked one of its own (Q-ARCH-1219).
// `make -n` prints the recipes without running them: a second or two for the package list, no stack.
func TestTheIntegrationRunTakesTheBinariesItsBuildLinked(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not on PATH")
	}
	cmd := exec.Command("make", "-n", "-f", "Makefile", "integration-bin", "test-integration", "SHARD=a")
	cmd.Dir = repoRoot
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name != "MAKEFLAGS" && name != "MFLAGS" && name != "MAKELEVEL" && name != "SHARD" {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n: %v\n%s", err, out)
	}
	const dir = "-o .out/integration-bin/ "
	var build, run, quader string
	for _, l := range strings.Split(string(out), "\n") {
		switch {
		case strings.Contains(l, "go test -c "+dir):
			build = l
		case strings.Contains(l, "go test -count=1 -p 1 "+dir):
			run = l
		case strings.Contains(l, "go build -o .out/integration-bin/quader ./cmd/quader"):
			quader = l
		}
	}
	if build == "" || run == "" || quader == "" {
		t.Fatalf("make -n names no build of the test binaries, no run that takes them or no build of quader into .out/integration-bin:\n%s", out)
	}
	// The build's flags are those between the output directory and the first package.
	flags := build[strings.Index(build, dir)+len(dir):]
	if i := strings.Index(flags, " "+strings.TrimSuffix(pkgPrefix, "test/integration/")); i >= 0 {
		flags = flags[:i]
	}
	if !strings.Contains(flags, "-coverpkg=") || !strings.Contains(run, dir+flags+" ") {
		t.Errorf("the run's go test does not carry the build's flags %q after %q, so it links every binary again:\n%s", flags, dir, run)
	}
	if !strings.Contains(quader, "CGO_ENABLED=0 go build") {
		t.Errorf("make integration-bin builds quader without CGO_ENABLED=0, which testenv.QuaderBinary builds with, so every area links it again: %s", quader)
	}
	src, err := os.ReadFile(filepath.Join(repoRoot, "test", "integration", "testenv", "quaderbinary.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`QuaderBinaryPath = ".out/integration-bin/quader"`, `ChildEnv("CGO_ENABLED=0")`, `"go", "build", "-o", quaderPath, "./cmd/quader"`} {
		if !strings.Contains(string(src), want) {
			t.Errorf("testenv.QuaderBinary no longer builds as make integration-bin does: quaderbinary.go lacks %s", want)
		}
	}
}

// Two runs of one shard in one checkout, each on an instance of its own, write no file both name but the binaries, which one build at a
// time links (Q-ARCH-1219): instance 1, and so CI, has the plain names, every other its number behind them, and the report reads the
// file its run wrote. `make -n` on one package, without a package list: under a second, no stack.
func TestTwoRunsOfOneShardOnTwoInstancesShareNoFile(t *testing.T) {
	t.Parallel()
	file := regexp.MustCompile(`\.out/[\w./-]+`)
	files := func(target, shard, instance string) []string {
		out := makeDryRun(t, target, "SHARD="+shard, "INSTANCE="+instance, "INTEGRATION_PKGS=./test/integration/smoke/", "INTEGRATION_ALL=./test/integration/smoke/")
		var names []string
		for _, f := range file.FindAllString(out, -1) {
			if !strings.HasPrefix(f, ".out/integration-bin") && f != ".out/coverage" && !slices.Contains(names, f) {
				names = append(names, f)
			}
		}
		slices.Sort(names)
		return names
	}
	for _, tc := range []struct{ shard, instance, suffix string }{{"a", "1", "-a"}, {"a", "2", "-a-i2"}, {"", "9", "-i9"}} {
		report := ".out/test-integration" + tc.suffix + ".json"
		want := []string{".out/coverage/integration" + tc.suffix + ".out", ".out/coverage/pods-integration" + tc.suffix, report}
		if got := files("test-integration", tc.shard, tc.instance); !slices.Equal(got, want) {
			t.Errorf("shard %q on instance %s writes %q, want %q", tc.shard, tc.instance, got, want)
		}
		if got := files("integration-report", tc.shard, tc.instance); !slices.Equal(got, []string{report}) {
			t.Errorf("the report of shard %q on instance %s reads %q, want %q", tc.shard, tc.instance, got, report)
		}
	}
	build := makeDryRun(t, "integration-bin", "INTEGRATION_PKGS=./test/integration/smoke/")
	lock, link := strings.Index(build, "lockf -s 8"), strings.Index(build, "go test -c ")
	if !strings.Contains(build, "8>>.out/integration-bin.lock") || !strings.Contains(build, "flock 8") || lock < 0 || link < lock {
		t.Errorf("make integration-bin links the binaries without the checkout's lock:\n%s", build)
	}
}
