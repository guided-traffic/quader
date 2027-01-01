package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const repoRoot = "../../.."

func names(ts []target) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.dir+" "+t.name)
	}
	return out
}

// The run finds the fuzz targets by the form gofmt gives them, in the test files alone, without the kit's own test format.
func TestR_ARCH_028_TheFuzzTargetsAreFoundInTheTestFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for path, src := range map[string]string{
		"formats/b/b_test.go":                  "package b\n\nfunc FuzzTwo(f *testing.F) { kit(f) }\n\nfunc FuzzOne(f *testing.F) {\n}\n\nfunc TestOne(t *testing.T) {}\n",
		"formats/a/deep/a_test.go":             "package a\n\nfunc FuzzRead(f *testing.F) {\n}\n",
		"formats/a/helper.go":                  "package a\n\nfunc FuzzHelper(f *testing.F) {\n}\n",
		"formats/a/a_test.go":                  "package a\n\n// func FuzzComment(f *testing.F) {\n\nfunc FuzzArgs(f *testing.F, n int) {\n}\n",
		"formats/a/testdata/x_test.go":         "package x\n\nfunc FuzzData(f *testing.F) {\n}\n",
		"formats/formattest/form/form_test.go": "package form\n\nfunc FuzzKit(f *testing.F) {\n}\n",
		"formats/skipped/deep/s_test.go":       "package s\n\nfunc FuzzSkipped(f *testing.F) {\n}\n",
		"other/o_test.go":                      "package o\n\nfunc FuzzOther(f *testing.F) {\n}\n",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := find(root, []string{"formats"}, []string{"formats/skipped"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"formats/a/deep FuzzRead", "formats/b FuzzOne", "formats/b FuzzTwo"}; !slices.Equal(names(got), want) {
		t.Errorf("found %q, want %q", names(got), want)
	}
	if _, err := find(root, []string{"moved"}, nil); err == nil {
		t.Error("a directory that is not there is no error: the job would fuzz less and stay green")
	}
	if _, err := find(root, []string{"formats"}, []string{"formats/moved"}); err == nil {
		t.Error("a skipped directory that is not there is no error: its targets would run in two jobs")
	}
}

// Every target has its turn within one round of days, wherever the round starts, and a day never takes more than its count, however
// many targets there are: a new format lengthens the round and not the night.
func TestR_ARCH_028_EveryFuzzTargetHasItsTurnInARound(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 14, 15, 16, 117, 150} {
		all := make([]target, n)
		for i := range all {
			all[i] = target{dir: "d", name: strings.Repeat("x", i+1)}
		}
		round := (n + 14) / 15
		for _, first := range []int{0, 1, 20814} {
			seen := map[target]bool{}
			for day := first; day < first+round; day++ {
				share := shareOf(all, 15, day)
				if len(share) != min(15, n) {
					t.Fatalf("%d targets: day %d takes %d", n, day, len(share))
				}
				for _, s := range share {
					seen[s] = true
				}
			}
			if len(seen) != n {
				t.Errorf("%d targets: %d had their turn in the %d days from day %d", n, len(seen), round, first)
			}
		}
	}
}

// The run stays within its budget: a slow build shortens the turns after it, a target the budget leaves nothing for is named and turns
// the run red, a failing target does not stop the others, and a target that ran no input counts as failed.
func TestR_ARCH_028_TheFuzzRunSharesItsBudget(t *testing.T) {
	t.Parallel()
	const line = "fuzz: elapsed: 3s, execs: 12 (4/sec), new interesting: 0 (total: 1)\nfuzz: elapsed: 6s, execs: 34 (4/sec), new interesting: 0 (total: 1)\nPASS\n"
	share := []target{{"p", "FuzzA"}, {"p", "FuzzB"}, {"q", "FuzzC"}, {"q", "FuzzD"}}
	type answer struct {
		build  time.Duration
		output string
		err    error
	}
	fuzz := func(answers map[string]answer) (slots map[string]time.Duration, spent time.Duration, err error) {
		clock := time.Unix(0, 0)
		slots = map[string]time.Duration{}
		err = fuzzAll(io.Discard, share, 4*time.Minute, time.Second, func() time.Time { return clock }, func(tg target, d time.Duration) (string, error) {
			a, ok := answers[tg.name]
			if !ok {
				a = answer{build: startCost, output: line}
			}
			slots[tg.name] = d
			clock = clock.Add(d + a.build)
			return a.output, a.err
		})
		return slots, clock.Sub(time.Unix(0, 0)), err
	}

	slots, spent, err := fuzz(nil)
	if err != nil || spent != 4*time.Minute || slots["FuzzA"] != 55*time.Second || slots["FuzzD"] != 55*time.Second {
		t.Errorf("four targets in four minutes: %v, %v spent, %v", slots, spent, err)
	}
	slots, spent, err = fuzz(map[string]answer{"FuzzA": {build: 95 * time.Second, output: line}})
	if err != nil || spent != 4*time.Minute || slots["FuzzB"] != 25*time.Second || slots["FuzzD"] != 25*time.Second {
		t.Errorf("after a build of 95 s: %v, %v spent, %v", slots, spent, err)
	}
	slots, _, err = fuzz(map[string]answer{"FuzzA": {build: 4 * time.Minute, output: line}})
	if len(slots) != 1 || err == nil || !strings.Contains(err.Error(), "q FuzzD: not fuzzed") {
		t.Errorf("after a build that takes the budget: %v, %v", slots, err)
	}
	slots, _, err = fuzz(map[string]answer{"FuzzB": {output: line, err: errors.New("exit status 1")}, "FuzzC": {output: "testing: warning: no fuzz tests to fuzz\nPASS\n"}})
	if len(slots) != 4 || err == nil {
		t.Fatalf("a failing target ended the run: %v, %v", slots, err)
	}
	for _, want := range []string{
		"2 of 4 targets failed", "p FuzzB: exit status 1", "go test ./p -run '^$' -fuzz '^FuzzB$' -fuzztime 1m0s -fuzzminimizetime 1s", "q FuzzC: it ran no input",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks %q:\n%v", want, err)
		}
	}
}

// go test ends green when the target's name matches nothing and when every worker hangs on an input; the progress lines tell both.
func TestR_ARCH_028_AFuzzRunThatStandsStillIsSeen(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, output string
		n            int
		still        time.Duration
	}{
		{"no target", "testing: warning: no fuzz tests to fuzz\nPASS\n", 0, 0},
		{"a run that works to its end", "fuzz: elapsed: 57s, execs: 900 (9/sec), new\nfuzz: elapsed: 1m0s, execs: 950 (9/sec), new\nfuzz: elapsed: 1m1s, execs: 950 (0/sec), new\n", 950, time.Second},
		{"a run that stands still", "fuzz: elapsed: 0s, gathering baseline coverage: 1/1 completed\nfuzz: elapsed: 3s, execs: 7 (2/sec), new\nfuzz: elapsed: 6s, execs: 7 (0/sec), new\nfuzz: elapsed: 1m3s, execs: 7 (0/sec), new\n", 7, time.Minute},
	} {
		if n, still := inputs(c.output); n != c.n || still != c.still {
			t.Errorf("%s: %d inputs, still for %s, want %d and %s", c.name, n, still, c.n, c.still)
		}
	}
	err := fuzzAll(io.Discard, []target{{"p", "FuzzA"}}, time.Minute, time.Second, time.Now, func(target, time.Duration) (string, error) {
		return "fuzz: elapsed: 3s, execs: 7 (2/sec), new\nfuzz: elapsed: 40s, execs: 7 (0/sec), new\n", nil
	})
	if err == nil || !strings.Contains(err.Error(), "a reader hangs") {
		t.Errorf("a run that stood still passed: %v", err)
	}
}

// makeVar is the default the Makefile gives the variable, as words.
func makeVar(t *testing.T, name string) []string {
	t.Helper()
	mk, err := os.ReadFile(filepath.Join(repoRoot, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(mk), "\n"+name+" ?= ")
	line, _, _ := strings.Cut(rest, "\n")
	if !ok {
		t.Fatalf("the Makefile sets no %s", name)
	}
	return strings.Fields(line)
}

// Every fuzz target below internal/ has its turn at night: in the rotation, or in the job of the stored format. The kit's own test format
// is no reader of the product. The targets are looked for with a wider pattern than the run's, so one that gofmt's form hides is named.
func TestR_ARCH_028_EveryFuzzTargetHasItsTurnAtNight(t *testing.T) {
	t.Parallel()
	all, err := find(repoRoot, makeVar(t, "READERS_FUZZ_DIRS"), makeVar(t, "READERS_FUZZ_SKIP"))
	if err != nil {
		t.Fatal(err)
	}
	turn := map[string]bool{}
	formats := map[string]bool{}
	for _, tg := range all {
		turn[tg.dir+" "+tg.name] = true
		if rest, ok := strings.CutPrefix(tg.dir, "internal/formats/"); ok {
			format, _, _ := strings.Cut(rest, "/")
			formats[format] = true
		}
	}
	for _, name := range makeVar(t, "STORED_FORMAT_FUZZ_TARGETS") {
		turn["internal/blob/blobcrypt "+name] = true
	}
	declared := regexp.MustCompile(`(?m)^func\s+(Fuzz\w*)\s*\(\s*\w*\s*\*testing\.F\s*\)`)
	found := 0
	err = filepath.WalkDir(filepath.Join(repoRoot, "internal"), func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (d.Name() == "testdata" || d.Name() == "formattest"):
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, "_test.go"):
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dir, err := filepath.Rel(repoRoot, filepath.Dir(path))
		if err != nil {
			return err
		}
		for _, m := range declared.FindAllSubmatch(src, -1) {
			found++
			if at := filepath.ToSlash(dir) + " " + string(m[1]); !turn[at] {
				t.Errorf("%s has no turn at night", at)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found < 100 {
		t.Errorf("%d fuzz targets found below internal/", found)
	}
	kits, err := filepath.Glob(filepath.Join(repoRoot, "internal", "formats", "*", "conformance_test.go"))
	if err != nil || len(kits) < 20 {
		t.Fatalf("%d format packages found: %v", len(kits), err)
	}
	for _, k := range kits {
		if format := filepath.Base(filepath.Dir(k)); !formats[format] {
			t.Errorf("the format %s has no fuzz target", format)
		}
	}
}
