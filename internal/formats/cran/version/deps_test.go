package version

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
)

func depFields(t *testing.T) []string {
	t.Helper()
	f, err := os.Open("testdata/deps.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		out = append(out, strings.NewReplacer(`\n`, "\n", `\t`, "\t").Replace(sc.Text()))
	}
	return out
}

// TestR_CRAN_003_Dependencies holds the reading of dependency fields to R 4.6.2's tools:::.split_dependencies over testdata/deps.txt:
// the same entries with the same names, operators and versions (R prints a version's canonical form), across lines and with free white
// space.
func TestR_CRAN_003_Dependencies(t *testing.T) {
	fields := depFields(t)
	want := map[int][][]string{}
	for _, row := range answers(t, "dep") {
		line, _ := strconv.Atoi(row[0])
		want[line] = append(want[line], row[2:])
	}
	for i, field := range fields {
		deps, err := ParseDependencies(field)
		if err != nil {
			t.Errorf("%q: %v", field, err)
			continue
		}
		w := want[i+1]
		if len(deps) != len(w) {
			t.Errorf("%q: %d entries, R: %d", field, len(deps), len(w))
			continue
		}
		for j, d := range deps {
			op, ver := "-", "-"
			if d.Condition != nil {
				op, ver = string(d.Condition.Op), d.Condition.Version.Canonical()
			}
			if d.Name != w[j][0] || op != w[j][1] || ver != w[j][2] {
				t.Errorf("%q entry %d: %s %s %s, R: %v", field, j+1, d.Name, op, ver, w[j])
			}
		}
	}
}

// TestR_CRAN_003_DependencyForms: every operator, no white space at all, R's own version, empty entries passed over, a repeated name as
// a second condition, the entries' offsets and their form as R writes them.
func TestR_CRAN_003_DependencyForms(t *testing.T) {
	deps, err := ParseDependencies("R(>=4.1),aa(==1.0),bb (!=2.0-1) ,cc(<3.0),dd(<=4.0.1),ee(>0.9),, ff ,\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range deps {
		got = append(got, d.String())
	}
	if s := strings.Join(got, "; "); s != "R (>= 4.1); aa (== 1.0); bb (!= 2.0-1); cc (< 3.0); dd (<= 4.0.1); ee (> 0.9); ff" {
		t.Errorf("entries %s", s)
	}
	if !deps[0].IsR() || deps[1].IsR() || deps[1].Offset != 9 {
		t.Errorf("R %v, a %v at %d", deps[0].IsR(), deps[1].IsR(), deps[1].Offset)
	}

	bounds, err := ParseDependencies("xx (>= 1.0), xx (< 2.0), yy")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		v    string
		want bool
	}{{"0.9", false}, {"1.0", true}, {"1.9.9", true}, {"2.0", false}, {"2.0.0", false}} {
		if got := Holds(bounds, "xx", parse(t, c.v)); got != c.want {
			t.Errorf("xx %s holds %v", c.v, got)
		}
	}
	if !Holds(bounds, "yy", parse(t, "0.1")) || !Holds(bounds, "zz", parse(t, "0.1")) {
		t.Error("a name without a condition, or not named, holds")
	}
	if deps, err := ParseDependencies(" \n\t, ,"); err != nil || len(deps) != 0 {
		t.Errorf("a field of empty entries: %v, %v", deps, err)
	}
}

// TestR_CRAN_003_DependencyRefusals refuses a malformed field with the entry and the byte it concerns.
func TestR_CRAN_003_DependencyRefusals(t *testing.T) {
	cases := []struct {
		in            string
		entry, offset int
		want          string
	}{
		{"aa, (>= 1.0)", 2, 4, "starts with a package name"},
		{"aa, 1abc", 2, 4, "not a package name"},
		{"aa, bb.", 2, 4, "not a package name"},
		{"aa, x", 2, 4, "not a package name"},
		{"aa, foo-bar", 2, 7, "ends with its condition"},
		{"aa (>= 1.0) junk", 1, 12, "ends with its condition"},
		{"aa bb", 1, 3, "ends with its condition"},
		{"aa (=> 1.0)", 1, 4, "operator is one of"},
		{"aa (= 1.0)", 1, 4, "operator is one of"},
		{"aa (1.0)", 1, 4, "operator is one of"},
		{"aa (>= 1)", 1, 7, `the version "1" is refused: a version has at least two parts`},
		{"aa (>= 1.1234567890)", 1, 7, "more than nine digits"},
		{"aa (>= )", 1, 7, "at least two numbers"},
		{"R (>= r56550)", 1, 6, "not a revision"},
		{"aa (>= 1.0", 1, 10, "ends with ')'"},
		{"aa (>= 1.0a)", 1, 10, "ends with ')'"},
		{"stats,\n  utils (>= 4.0, methods", 2, 22, "ends with ')'"},
		{strings.Repeat("a1,", MaxDependencies) + "b1", MaxDependencies + 1, 3 * MaxDependencies, "more than 1,000"},
	}
	for _, c := range cases {
		_, err := ParseDependencies(c.in)
		var e *Error
		if !errors.As(err, &e) {
			t.Errorf("%q: %v, want an *Error", c.in, err)
			continue
		}
		if e.Entry != c.entry || e.Offset != c.offset || !strings.Contains(e.Reason, c.want) {
			t.Errorf("%q: entry %d byte %d %q, want entry %d byte %d %q", c.in, e.Entry, e.Offset, e.Reason, c.entry, c.offset, c.want)
		}
		if !strings.HasPrefix(e.Error(), "dependency "+strconv.Itoa(c.entry)+" at byte "+strconv.Itoa(c.offset)) {
			t.Errorf("%q: message %q", c.in, e.Error())
		}
	}
	if _, err := ParseDependencies(strings.Repeat("a1,", MaxDependencies)); err != nil {
		t.Errorf("1,000 dependencies: %v", err)
	}
}
