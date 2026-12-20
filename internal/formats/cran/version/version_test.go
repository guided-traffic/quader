package version

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// answers reads testdata/answers.txt, R 4.6.2's answers written once by testdata/make.R: the rows of one kind, split at tabs.
func answers(t *testing.T, kind string) [][]string {
	t.Helper()
	f, err := os.Open("testdata/answers.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out [][]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		cols := strings.Split(sc.Text(), "\t")
		if cols[0] == kind {
			out = append(out, cols[1:])
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatalf("no rows %q in testdata/answers.txt; run testdata/make.R", kind)
	}
	return out
}

func parse(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return v
}

// differsFromR are the versions R 4.6.2 takes and R-CRAN-003's bound refuses: a part of ten digits, and one of eleven that R itself
// turns into NA.
var differsFromR = map[string]bool{"1.1234567890": true, "1.99999999999": true}

// TestR_CRAN_003_RVersionOrder holds the grammar, the order and the sort key to R 4.6.2's answers: which strings package_version takes
// and how it prints them, and for every pair the comparison and all six operators.
func TestR_CRAN_003_RVersionOrder(t *testing.T) {
	for _, row := range answers(t, "version") {
		in, rOK, canonical := row[0], row[1] == "TRUE", row[2]
		v, err := Parse(in)
		switch {
		case differsFromR[in]:
			if err == nil || !strings.Contains(err.Error(), "more than nine digits") {
				t.Errorf("%s: %v, want the bound of nine digits (R: %v)", in, err, rOK)
			}
		case rOK != (err == nil):
			t.Errorf("%s: error %v, R takes it: %v", in, err, rOK)
		case rOK && v.Canonical() != canonical:
			t.Errorf("%s: canonical %s, R prints %s", in, v.Canonical(), canonical)
		case rOK && v.String() != in:
			t.Errorf("%s: String %s", in, v.String())
		}
	}
	ops := []Op{LT, LE, EQ, NE, GE, GT}
	pairs := answers(t, "pair")
	for _, row := range pairs {
		a, b := parse(t, row[0]), parse(t, row[1])
		want, _ := strconv.Atoi(row[2])
		if got := Compare(a, b); got != want {
			t.Errorf("Compare(%s, %s) = %d, R: %d", a, b, got, want)
		}
		if got := Compare(b, a); got != -want {
			t.Errorf("Compare(%s, %s) = %d, R: %d", b, a, got, -want)
		}
		for i, r := range strings.Fields(row[3]) {
			if got := (Condition{Op: ops[i], Version: b}).Holds(a); got != (r == "TRUE") {
				t.Errorf("%s %s %s = %v, R: %s", a, ops[i], b, got, r)
			}
		}
		ka, kb := SortKey(row[0]), SortKey(row[1])
		if c := bytes.Compare(ka, kb); want != 0 && c != want {
			t.Errorf("keys of %s and %s compare %d, R: %d", a, b, c, want)
		}
		if want == 0 && row[0] != row[1] && bytes.Equal(ka, kb) {
			t.Errorf("%s and %s share a key; the written bytes tell them apart", a, b)
		}
	}
	// The keys of every version of the table sort as Compare sorts them.
	var vs []string
	for _, row := range pairs {
		vs = append(vs, row[0], row[1])
	}
	byKey := append([]string(nil), vs...)
	sort.Slice(byKey, func(i, j int) bool { return bytes.Compare(SortKey(byKey[i]), SortKey(byKey[j])) < 0 })
	for i := 1; i < len(byKey); i++ {
		if Compare(parse(t, byKey[i-1]), parse(t, byKey[i])) > 0 {
			t.Errorf("by key %s before %s", byKey[i-1], byKey[i])
		}
	}
}

// TestR_CRAN_003_VersionRefusals names what is wrong; a string that is no version has the key class NotVersion.
func TestR_CRAN_003_VersionRefusals(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "empty"},
		{"1", "at least two parts"},
		{"1.0a", "only digits"},
		{"1..0", "a number"},
		{"1.0-", "a number"},
		{"100" + strings.Repeat(".0", 31), "longer than 64 bytes"},
		{"1.1234567890", "more than nine digits"},
	}
	for _, c := range cases {
		_, err := Parse(c.in)
		var e *Error
		if !errors.As(err, &e) || !strings.Contains(e.Reason, c.want) {
			t.Errorf("%q: %v, want %q", c.in, err, c.want)
		}
		if k := SortKey(c.in); k[0] != versionkey.NotVersion {
			t.Errorf("%q: key class %d", c.in, k[0])
		}
	}
	if _, err := Parse("10" + strings.Repeat(".0", 31)); err != nil {
		t.Errorf("a version of 64 bytes: %v", err)
	}
	if k := SortKey("1.0"); k[0] != versionkey.Version {
		t.Errorf("key class %d", k[0])
	}
	if got := parse(t, "1.0-2").Parts(); len(got) != 3 || got[2] != 2 {
		t.Errorf("Parts %v", got)
	}
}

// TestR_CRAN_003_Names holds the name rule to R 4.6.2's valid_package_name, in ASCII alone, and its bound.
func TestR_CRAN_003_Names(t *testing.T) {
	for _, row := range answers(t, "name") {
		in, r := row[0], row[1] == "TRUE"
		want := r
		if in == "café" {
			want = false // R's [[:alpha:]] takes 'é' in a UTF-8 locale; Quader takes ASCII alone (R-CRAN-003)
		}
		if got := ValidName(in); got != want {
			t.Errorf("ValidName(%q) = %v, R: %v", in, got, r)
		}
	}
	if !ValidName("a" + strings.Repeat("b", 127)) {
		t.Error("a name of 128 bytes")
	}
	if ValidName("a" + strings.Repeat("b", 128)) {
		t.Error("a name of 129 bytes")
	}
}
