package postgres

import (
	"bufio"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

// checksumList holds the checksum of every migration on main. A database that applied a file refuses an edited one
// (verifyApplied), so a listed line is never rewritten: a defect is fixed forward with a new file.
const checksumList = "testdata/migration-checksums.txt"

var appendChecksums = flag.Bool("append-migration-checksums", false, "append the migrations missing from "+checksumList+"; a listed line is never rewritten")

// listedChecksum is one line of the list: the step's name and its checksum as hex.
type listedChecksum struct{ name, sum string }

// readChecksumList reads the list's lines "<name> <sha256 hex>", skipping blank lines and comments.
func readChecksumList(path string) ([]listedChecksum, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out []listedChecksum
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("%s:%d: want \"<name> <sha256>\", got %q", path, n, line)
		}
		out = append(out, listedChecksum{fields[0], fields[1]})
	}
	return out, sc.Err()
}

// compareChecksums returns the steps the list does not name yet, and one problem per listed line whose step was edited,
// renamed or removed.
func compareChecksums(steps []Step, listed []listedChecksum) (missing []Step, problems []string) {
	byName := make(map[string]Step, len(steps))
	for _, s := range steps {
		byName[s.Name] = s
	}
	seen := make(map[string]bool, len(listed))
	for _, l := range listed {
		seen[l.name] = true
		s, ok := byName[l.name]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s.sql is listed but no longer embedded: a migration is never renamed or removed", l.name))
		case hex.EncodeToString(s.Checksum[:]) != l.sum:
			problems = append(problems, fmt.Sprintf("%s.sql was edited: a database that applied it refuses to migrate; restore it and fix forward with a new file", l.name))
		}
	}
	for _, s := range steps {
		if !seen[s.Name] {
			missing = append(missing, s)
		}
	}
	return missing, problems
}

// TestR_ARCH_026_AMigrationOnMainIsNeverEdited compares every embedded migration with the checksum listed when it reached main.
// A new migration is appended with -append-migration-checksums; an existing line is never rewritten.
func TestR_ARCH_026_AMigrationOnMainIsNeverEdited(t *testing.T) {
	steps, err := EmbeddedSteps()
	if err != nil {
		t.Fatal(err)
	}
	listed, err := readChecksumList(checksumList)
	if err != nil {
		t.Fatal(err)
	}
	missing, problems := compareChecksums(steps, listed)
	for _, p := range problems {
		t.Error(p)
	}
	if len(missing) == 0 {
		return
	}
	if !*appendChecksums {
		for _, s := range missing {
			t.Errorf("%s.sql is not in %s: append it with go test ./internal/meta/postgres -run %s -append-migration-checksums", s.Name, checksumList, t.Name())
		}
		return
	}
	f, err := os.OpenFile(checksumList, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for _, s := range missing {
		if _, err := fmt.Fprintf(f, "%s %s\n", s.Name, hex.EncodeToString(s.Checksum[:])); err != nil {
			t.Fatal(err)
		}
	}
}

func TestR_ARCH_026_TheChecksumListNamesEveryChange(t *testing.T) {
	a := Step{Name: "00001_a"}
	b := Step{Name: "00002_b"}
	b.Checksum[0] = 1
	sum := func(s Step) string { return hex.EncodeToString(s.Checksum[:]) }
	listed := []listedChecksum{{a.Name, sum(a)}}

	if missing, problems := compareChecksums([]Step{a, b}, listed); len(problems) != 0 || len(missing) != 1 || missing[0].Name != b.Name {
		t.Fatalf("a new step: missing %v, problems %v", missing, problems)
	}
	edited := a
	edited.Checksum[0] = 2
	if _, problems := compareChecksums([]Step{edited}, listed); len(problems) != 1 || !strings.Contains(problems[0], "was edited") {
		t.Fatalf("an edited step: problems %v", problems)
	}
	renamed := a
	renamed.Name = "00001_c"
	if missing, problems := compareChecksums([]Step{renamed}, listed); len(problems) != 1 || !strings.Contains(problems[0], "no longer embedded") || len(missing) != 1 {
		t.Fatalf("a renamed step: missing %v, problems %v", missing, problems)
	}
}
