package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The integration tier's binaries write their coverage data in Go's binary form through test/coverage/exec.sh -pods, and covermerge
// -pods turns it into text (make test-integration). On a fixture module, the integration profile made that way, and the combined
// report of the unit and the integration profile merged as report.sh merges them, hold the same blocks and the same covered blocks
// as when every binary writes its text profile: a file only the integration build has, a package of the run without tests, a package
// no binary links, and a package two binaries cover. It runs go test on the fixture (go on the PATH), with the race detector when
// this binary has it, so that the standard library comes from the run's build cache.
func TestThePodsOfTheIntegrationTierHoldTheBlocksOfItsTextProfiles(t *testing.T) {
	t.Parallel()
	dir := copyFixture(t, filepath.Join("testdata", "pods"))
	execSh, err := filepath.Abs(filepath.Join("..", "..", "..", "test", "coverage", "exec.sh"))
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	goTest := func(args ...string) {
		t.Helper()
		cmd := exec.Command("go", slices.Concat([]string{"test", "-count=1", "-covermode=atomic", "-coverpkg=./..."}, raceFlags, args)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go test %s: %v\n%s", strings.Join(args, " "), err, b)
		}
	}
	merge := func(out, pods string, ins ...string) {
		t.Helper()
		if err := mergeWithPods(out, pods, ins); err != nil {
			t.Fatal(err)
		}
	}

	// The unit tier as make test runs it.
	unit := filepath.Join(out, "unit.out")
	goTest("-exec", execSh, "-coverprofile="+unit, "./...")
	merge(unit, "", unit)

	// The integration tier with a text profile per binary, as before -pods.
	text := filepath.Join(out, "integration-text.out")
	goTest("-tags", "integration", "-coverprofile="+text, "./it/...")
	merge(text, "", text)

	// The integration tier as make test-integration runs it.
	pods := filepath.Join(out, "pods")
	if err := os.Mkdir(pods, 0o755); err != nil {
		t.Fatal(err)
	}
	viaPods := filepath.Join(out, "integration-pods.out")
	goTest("-tags", "integration", "-exec", fmt.Sprintf("%q -pods %q", execSh, pods), "-coverprofile="+viaPods, "./it/...")
	// Go test's own profile holds the package without tests, the binaries' blocks are in the directory.
	if got := files(t, readProfile(t, viaPods)); !slices.Equal(got, []string{"example.test/pods/it/helper/helper.go"}) {
		t.Errorf("go test's own profile names %v, want only the package without tests: the binaries wrote text", got)
	}
	merge(viaPods, pods, viaPods)

	textBlocks, podBlocks := readProfile(t, text), readProfile(t, viaPods)
	sameBlocks(t, "the integration profile", textBlocks, podBlocks)
	for _, file := range []string{"example.test/pods/lib/lib.go", "example.test/pods/lib/tagged.go", "example.test/pods/it/helper/helper.go"} {
		if !slices.Contains(files(t, podBlocks), file) {
			t.Errorf("the integration profile has no block of %s", file)
		}
	}

	combinedText, combinedPods := filepath.Join(out, "combined-text.out"), filepath.Join(out, "combined-pods.out")
	merge(combinedText, "", unit, text)
	merge(combinedPods, "", unit, viaPods)
	sameBlocks(t, "the combined report", readProfile(t, combinedText), readProfile(t, combinedPods))
	if got := files(t, readProfile(t, combinedPods)); !slices.Contains(got, "example.test/pods/alone/alone.go") {
		t.Errorf("the combined report names %v, without the package no binary links", got)
	}
}

// Two test programs of one meta-data hash that end at the same clock reading, through test/coverage/exec.sh -pods: the toolchain names
// a program's temporary meta-data file by hash and clock alone, so in one directory both would write one file, and the program whose
// file the other has renamed ends before it writes its counters. Each program has a directory of its own, and the merged profile holds
// the blocks of both. The fixture's two integration binaries share their hash (each links only lib of the covered packages) and write
// their data once; testdata/ending.sh then stands in for each and ends as the toolchain does with the clock standing still, both past
// the opening of their file before either renames it.
func TestTwoProgramsOfOneHashThatEndAtOneClockReadingKeepTheirCoverage(t *testing.T) {
	t.Parallel()
	dir := copyFixture(t, filepath.Join("testdata", "pods"))
	out := t.TempDir()
	bins := filepath.Join(out, "bin")
	flags := []string{"-tags", "integration", "-covermode=atomic", "-coverpkg=./..."}
	build := exec.Command("go", slices.Concat([]string{"test", "-c", "-o", bins + "/"}, flags, raceFlags, []string{"./it/area", "./it/other"})...)
	build.Dir = dir
	build.Env = append(os.Environ(), "GOWORK=off")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go test -c: %v\n%s", err, b)
	}
	names := []string{"area", "other"}
	var metas, texts []string
	for _, name := range names {
		data, text := filepath.Join(out, name), filepath.Join(out, name+".out")
		if err := os.Mkdir(data, 0o755); err != nil {
			t.Fatal(err)
		}
		run := exec.Command(filepath.Join(bins, name+".test"), "-test.gocoverdir="+data, "-test.coverprofile="+text)
		run.Env = append(os.Environ(), "GORACE=atexit_sleep_ms=0") // no second's wait at a race binary's end
		if b, err := run.CombinedOutput(); err != nil {
			t.Fatalf("%s.test: %v\n%s", name, err, b)
		}
		meta, err := filepath.Glob(filepath.Join(data, "covmeta.*"))
		if err != nil || len(meta) != 1 {
			t.Fatalf("%s.test wrote the meta-data files %v (%v), want one", name, meta, err)
		}
		metas, texts = append(metas, filepath.Base(meta[0])), append(texts, text)
	}
	if metas[0] != metas[1] {
		t.Fatalf("the fixture's binaries write %v: they no longer share a hash, so this test shows nothing", metas)
	}

	pods := filepath.Join(out, "pods")
	if err := os.Mkdir(pods, 0o755); err != nil {
		t.Fatal(err)
	}
	area, other := startEnding(t, pods, filepath.Join(out, "area")), startEnding(t, pods, filepath.Join(out, "other"))
	if area.dir == other.dir || filepath.Dir(area.dir) != pods || filepath.Dir(other.dir) != pods {
		t.Errorf("the programs write into %s and %s, want a directory each below %s", area.dir, other.dir, pods)
	}
	area.end(t)
	other.end(t)

	want, got := filepath.Join(out, "want.out"), filepath.Join(out, "got.out")
	if err := mergeWithPods(want, "", texts); err != nil {
		t.Fatal(err)
	}
	if err := mergeWithPods(got, pods, nil); err != nil {
		t.Fatal(err)
	}
	sameBlocks(t, "the profile of both programs", readProfile(t, want), readProfile(t, got))
}

// ending is testdata/ending.sh started through exec.sh -pods; it has opened its meta-data file in dir and waits for a line.
type ending struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr *bytes.Buffer
	dir    string
}

// startEnding starts a program that ends with the coverage data in data, and returns once its meta-data file is open.
func startEnding(t *testing.T, pods, data string) *ending {
	t.Helper()
	cmd := exec.Command(filepath.Join("..", "..", "..", "test", "coverage", "exec.sh"), "-pods", pods, //nolint:gosec // G204: the repository's own script
		filepath.Join("testdata", "ending.sh"), "-test.gocoverdir="+t.TempDir())
	cmd.Env = append(os.Environ(), "DATA="+data)
	e := &ending{cmd: cmd, stderr: &bytes.Buffer{}}
	cmd.Stderr = e.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	e.stdin = stdin
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		_ = stdin.Close()
		t.Fatalf("the program opened no meta-data file: %v, %v\n%s", err, cmd.Wait(), e.stderr)
	}
	e.dir = strings.TrimSuffix(line, "\n")
	return e
}

// end lets the program write its data and waits for it.
func (e *ending) end(t *testing.T) {
	t.Helper()
	if _, err := io.WriteString(e.stdin, "end\n"); err != nil {
		t.Error(err)
	}
	if err := e.cmd.Wait(); err != nil {
		t.Errorf("a program that ends at the clock reading of another: %v\n%s", err, e.stderr)
	}
}

// copyFixture copies the fixture module at src into a directory of the test's own and returns it.
func copyFixture(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(path) //nolint:gosec // G304: the test's own fixture
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644) //nolint:gosec // G306: a fixture's source file
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// profileBlock is a block's statements and its count, by "<file>:<start>,<end>".
type profileBlock struct{ stmts, count uint64 }

func readProfile(t *testing.T, name string) map[string]profileBlock {
	t.Helper()
	m := newMerger()
	if err := readFile(m, name); err != nil {
		t.Fatal(err)
	}
	out := make(map[string]profileBlock, len(m.names))
	for i, n := range m.names {
		out[n] = profileBlock{m.blocks[i].stmts, m.blocks[i].count}
	}
	return out
}

// files returns the files a profile has blocks of, sorted.
func files(t *testing.T, blocks map[string]profileBlock) []string {
	t.Helper()
	set := map[string]bool{}
	for key := range blocks {
		file, _, ok := strings.Cut(key, ":")
		if !ok {
			t.Fatalf("%q is no block", key)
		}
		set[file] = true
	}
	return slices.Sorted(maps.Keys(set))
}

// sameBlocks fails when want and got differ in a block, its statements, or whether it ran.
func sameBlocks(t *testing.T, what string, want, got map[string]profileBlock) {
	t.Helper()
	if len(want) == 0 {
		t.Fatalf("%s: no block", what)
	}
	var diff []string
	for _, key := range slices.Sorted(maps.Keys(want)) {
		w, ok := got[key]
		switch {
		case !ok:
			diff = append(diff, "missing "+key)
		case w.stmts != want[key].stmts || (w.count > 0) != (want[key].count > 0):
			diff = append(diff, fmt.Sprintf("%s: %d statements, count %d; want %d, %d", key, w.stmts, w.count, want[key].stmts, want[key].count))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[key]; !ok {
			diff = append(diff, "more "+key)
		}
	}
	if len(diff) > 0 {
		t.Errorf("%s: the blocks through -pods differ from the text profiles':\n%s", what, strings.Join(diff, "\n"))
	}
}
