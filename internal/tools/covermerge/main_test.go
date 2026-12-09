package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProfile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// What go test writes with -coverpkg: the blocks of every test binary one after the other, each block once per binary. The
// merged profile has a line per block, sorted, with the largest count, and it may replace its input.
func TestAProfileOfManyTestBinariesBecomesOneLinePerBlock(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	unit := writeProfile(t, dir, "unit.out", `mode: atomic
m/b/b.go:3.2,5.1 2 0
m/a/a.go:1.1,2.1 1 4
m/b/b.go:3.2,5.1 2 7
m/a/a.go:1.1,2.1 1 0
m/a/a.go:9.1,9.9 3 0
`)
	integration := writeProfile(t, dir, "integration-9.1-a.out", `mode: atomic
m/a/a.go:9.1,9.9 3 2
m/c/c.go:1.1,1.5 1 0
`)
	if err := mergeFiles(unit, []string{unit}); err != nil {
		t.Fatal(err)
	}
	want := `mode: atomic
m/a/a.go:1.1,2.1 1 4
m/a/a.go:9.1,9.9 3 0
m/b/b.go:3.2,5.1 2 7
`
	if got, _ := os.ReadFile(unit); string(got) != want {
		t.Errorf("unit.out merged in place:\n%s\nwant:\n%s", got, want)
	}
	combined := filepath.Join(dir, "combined.out")
	if err := mergeFiles(combined, []string{unit, integration}); err != nil {
		t.Fatal(err)
	}
	want = `mode: atomic
m/a/a.go:1.1,2.1 1 4
m/a/a.go:9.1,9.9 3 2
m/b/b.go:3.2,5.1 2 7
m/c/c.go:1.1,1.5 1 0
`
	if got, _ := os.ReadFile(combined); string(got) != want {
		t.Errorf("combined.out:\n%s\nwant:\n%s", got, want)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 3 {
		t.Errorf("the directory holds %d files after two merges, want the three profiles and no temporary file", len(entries))
	}
}

// A file that is no profile, two modes, a broken line and a block whose statements differ between the inputs end the merge with
// the input's name, and the output is not written.
func TestWhatIsNoProfileOfOneSourceEndsTheMerge(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		second string
		want   string
	}{
		"no profile":         {"PASS\n", `b.out: "PASS" is no mode line`},
		"empty":              {"", "b.out: no mode line"},
		"another mode":       {"mode: set\nm/a/a.go:1.1,2.1 1 1\n", `b.out: "mode: set", the profiles before it "mode: atomic"`},
		"a broken line":      {"mode: atomic\nm/a/a.go:1.1,2.1 1\n", "b.out:2: "},
		"a count no number":  {"mode: atomic\nm/a/a.go:1.1,2.1 1 x\n", "b.out:2: "},
		"another statements": {"mode: atomic\nm/a/a.go:1.1,2.1 2 1\n", "has 2 statements here and 1 before"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			a := writeProfile(t, dir, "a.out", "mode: atomic\nm/a/a.go:1.1,2.1 1 0\n")
			b := writeProfile(t, dir, "b.out", c.second)
			out := filepath.Join(dir, "combined.out")
			err := mergeFiles(out, []string{a, b})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("merge: %v, want an error with %q", err, c.want)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("the output exists after a failed merge: %v", err)
			}
		})
	}
}
