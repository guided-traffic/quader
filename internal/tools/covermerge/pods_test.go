package main

import (
	"fmt"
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
