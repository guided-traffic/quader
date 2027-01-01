// Command fuzzrotation fuzzes a day's share of the fuzz targets below the directories it is given, within one budget of time
// (Q-ARCH-33440): the nightly job fuzz-readers runs it over every reader below internal/ (make fuzz-readers). The targets stand in one
// order, by package and name; a day takes the next -targets of them, so every target has its turn once in a round of days, and a new
// format lengthens the round and not the night. The builds count against the budget, and what is left of it is shared equally among
// the targets that still wait. A failing target does not stop the others; the run ends red and names each one with the command that
// repeats it. It is a developer tool, not part of the product:
//
//	go run ./internal/tools/fuzzrotation -budget 12m -targets 15 -skip internal/blob/blobcrypt internal
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// leastFuzz is the shortest run that counts as one: a target the budget leaves less for is reported as not fuzzed.
	leastFuzz = 5 * time.Second
	// startCost is taken off a target's share for the build and the start of its test binary; what a build takes beyond it, the
	// targets after it share.
	startCost = 5 * time.Second
	// grace is how long after the budget a run that does not end is killed.
	grace = 2 * time.Minute
	// hang is how long a run may end no input: go test kills workers that hang at the end of the run and answers green.
	hang = 12 * time.Second
)

// target is one fuzz target: the directory of its package, relative to the module, and the function's name.
type target struct{ dir, name string }

// args are the arguments of the go command that fuzzes the target.
func (t target) args(fuzz, minimize time.Duration) []string {
	return []string{"test", "./" + t.dir, "-run", "^$", "-fuzz", "^" + t.name + "$", "-fuzztime", fuzz.String(), "-fuzzminimizetime", minimize.String()}
}

func main() {
	budget := flag.Duration("budget", 12*time.Minute, "the time of the whole run, builds included")
	count := flag.Int("targets", 15, "how many targets a day takes")
	minimize := flag.Duration("minimize", 100*time.Millisecond, "the time spent shrinking each new input")
	day := flag.String("day", time.Now().UTC().Format(time.DateOnly), "the day whose share runs")
	skip := flag.String("skip", "", "directories left out, separated by commas: their targets have a job of their own")
	flag.Parse()
	skipped := strings.FieldsFunc(*skip, func(r rune) bool { return r == ',' })
	if err := run(os.Stdout, *budget, *count, *minimize, *day, flag.Args(), skipped); err != nil {
		fmt.Fprintln(os.Stderr, "fuzzrotation:", err)
		os.Exit(1)
	}
}

func run(out io.Writer, budget time.Duration, count int, minimize time.Duration, day string, dirs, skip []string) error {
	date, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return err
	}
	all, err := find(".", dirs, skip)
	if err != nil {
		return err
	}
	if len(all) == 0 || count < 1 {
		return errors.New("no fuzz target to run: name the directories that hold them, and at least one target a day")
	}
	share := shareOf(all, count, int(date.Unix()/(24*60*60)))
	fmt.Fprintf(out, "%d of %d fuzz targets on %s, each once in %d days, in %s\n", len(share), len(all), day, (len(all)+count-1)/count, budget)
	ctx, cancel := context.WithTimeout(context.Background(), budget+grace)
	defer cancel()
	return fuzzAll(out, share, budget, minimize, time.Now, func(t target, fuzz time.Duration) (string, error) {
		return goTest(ctx, out, t.args(fuzz, minimize))
	})
}

var fuzzFunc = regexp.MustCompile(`(?m)^func (Fuzz\w*)\(\w+ \*testing\.F\)`)

// find lists the fuzz targets of the test files below dirs, by package and name, without those below a directory of skip. The
// conformance kit's own test format is no reader of the product and left out.
func find(root string, dirs, skip []string) ([]target, error) {
	var all []target
	for _, dir := range skip {
		if _, err := os.Stat(filepath.Join(root, dir)); err != nil {
			return nil, fmt.Errorf("-skip: %w", err)
		}
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error { // #nosec G703 -- a directory of the checkout
			switch {
			case err != nil:
				return err
			case d.IsDir() && (d.Name() == "testdata" || d.Name() == "formattest" || slices.ContainsFunc(skip, func(s string) bool { return path == filepath.Join(root, s) })):
				return filepath.SkipDir
			case d.IsDir() || !strings.HasSuffix(path, "_test.go"):
				return nil
			}
			src, err := os.ReadFile(path) // #nosec G304 G122 -- a test file of the checkout
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, filepath.Dir(path))
			if err != nil {
				return err
			}
			for _, m := range fuzzFunc.FindAllSubmatch(src, -1) {
				all = append(all, target{dir: filepath.ToSlash(rel), name: string(m[1])})
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(all, func(a, b target) int {
		return strings.Compare(a.dir+" "+a.name, b.dir+" "+b.name)
	})
	return slices.Compact(all), nil
}

// shareOf is the day's share: count targets from where the day before stopped, around the end of the list.
func shareOf(all []target, count, day int) []target {
	count = min(count, len(all))
	share := make([]target, 0, count)
	for i := range count {
		share = append(share, all[(day*count+i)%len(all)])
	}
	return share
}

// fuzzAll runs the targets one after the other within the budget and answers an error that names each one that failed or got no time.
func fuzzAll(out io.Writer, share []target, budget, minimize time.Duration, now func() time.Time, fuzz func(target, time.Duration) (string, error)) error {
	end := now().Add(budget)
	var failed, rows []string
	for i, t := range share {
		slot := (end.Sub(now())/time.Duration(len(share)-i) - startCost).Truncate(time.Second)
		if slot < leastFuzz {
			failed = append(failed, fmt.Sprintf("%s %s: not fuzzed, the budget was spent before its turn", t.dir, t.name))
			continue
		}
		fmt.Fprintf(out, "\n=== %s %s for %s\n", t.dir, t.name, slot)
		output, err := fuzz(t, slot)
		n, still := inputs(output)
		switch {
		case err != nil:
		case n == 0:
			err = errors.New("it ran no input")
		case still >= hang:
			err = fmt.Errorf("no input ended in the last %s: a reader hangs on one", still)
		}
		result := "ok"
		if err != nil {
			result = "FAILED"
			failed = append(failed, fmt.Sprintf("%s %s: %v\n    go %s", t.dir, t.name, err, shellLine(t.args(time.Minute, minimize))))
		}
		rows = append(rows, fmt.Sprintf("%-6s  %4s  %10d inputs  %s %s", result, slot, n, t.dir, t.name))
	}
	fmt.Fprintf(out, "\n%s\n", strings.Join(rows, "\n"))
	if len(failed) > 0 {
		return fmt.Errorf("%d of %d targets failed:\n  %s", len(failed), len(share), strings.Join(failed, "\n  "))
	}
	return nil
}

func shellLine(args []string) string {
	quoted := slices.Clone(args)
	for i, a := range quoted {
		if strings.ContainsAny(a, "^$") {
			quoted[i] = "'" + a + "'"
		}
	}
	return strings.Join(quoted, " ")
}

var progress = regexp.MustCompile(`(?m)^fuzz: elapsed: (\S+), execs: (\d+) `)

// inputs reads the progress lines of a fuzz run: how many inputs it ran, 0 without a line (go test ends green when the pattern matches
// no target), and for how long before its end that number stood still.
func inputs(output string) (n int, still time.Duration) {
	var since, last time.Duration
	for _, m := range progress.FindAllStringSubmatch(output, -1) {
		at, err := time.ParseDuration(m[1])
		if err != nil {
			continue
		}
		ran, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		if ran != n {
			n, since = ran, at
		}
		last = at
	}
	return n, last - since
}

func goTest(ctx context.Context, out io.Writer, args []string) (string, error) {
	var seen bytes.Buffer
	cmd := exec.CommandContext(ctx, "go", args...) // #nosec G204 -- the go command over a package of the checkout
	cmd.Stdout = io.MultiWriter(out, &seen)
	cmd.Stderr = cmd.Stdout
	cmd.WaitDelay = 10 * time.Second // the workers of a killed run hold its output open
	err := cmd.Run()
	return seen.String(), err
}
