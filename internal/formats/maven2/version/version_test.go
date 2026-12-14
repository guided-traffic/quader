package version

import (
	"bytes"
	"cmp"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// referencePairs expands the tables of vectors_test.go into ordered pairs: every row, every pair of a sequence, and the loops of
// ComparableVersionTest.
func referencePairs() []pair {
	ps := slices.Concat(resolverPairs, resolverPairsMore, comparablePairs)
	for _, seq := range slices.Concat(resolverSequences, comparableSequences) {
		for i := range seq {
			for _, b := range seq[i+1:] {
				want, ok := comparableExceptions[[2]string{seq[i], b}]
				if !ok {
					want = lt
				}
				ps = append(ps, pair{seq[i], want, b})
			}
		}
	}
	// testVersionEqualWithLeadingZeroes, testVersionZeroEqualWithLeadingZeroes: 1 to 19 digits.
	for n := 1; n < 19; n++ {
		ps = append(ps, pair{strings.Repeat("0", n) + "1", eq, "1"}, pair{strings.Repeat("0", n+1), eq, "0"})
	}
	// testMng7644: 1.0.0.X1 < 1.0.0-X2, and 2-X = 2.0.X = 2.0.0.X, for any string X.
	for _, x := range []string{"abc", "alpha", "a", "beta", "b", "def", "milestone", "m", "RC"} {
		ps = append(ps, pair{"1.0.0." + x + "1", lt, "1.0.0-" + x + "2"},
			pair{"2-" + x, eq, "2.0." + x}, pair{"2-" + x, eq, "2.0.0." + x}, pair{"2.0." + x, eq, "2.0.0." + x})
	}
	return ps
}

// TestR_MVN_004_VersionsOrderAsMavenResolverOrdersThem: every pair of Maven's reference tests in the order of Maven Resolver 2.0.27 both
// ways; Compare breaks a tie by the text (Q-MVN-4), a string that is no version first; the sort key's bytes order as Compare.
func TestR_MVN_004_VersionsOrderAsMavenResolverOrdersThem(t *testing.T) {
	ps := referencePairs()
	for _, p := range ps {
		if got := Order(p.a, p.b); got != p.want {
			t.Errorf("Order(%q, %q) = %d, want %d", p.a, p.b, got, p.want)
		}
		if got := Order(p.b, p.a); got != -p.want {
			t.Errorf("Order(%q, %q) = %d, want %d", p.b, p.a, got, -p.want)
		}
		want := p.want
		switch {
		case Check(p.a) != nil || Check(p.b) != nil:
			want = cmp.Compare(boolInt(Check(p.a) == nil), boolInt(Check(p.b) == nil))
			if want == 0 {
				want = strings.Compare(p.a, p.b)
			}
		case want == eq:
			want = strings.Compare(p.a, p.b)
		}
		if got := Compare(p.a, p.b); got != want {
			t.Errorf("Compare(%q, %q) = %d, want %d", p.a, p.b, got, want)
		}
		if got := bytes.Compare(SortKey(p.a), SortKey(p.b)); got != want {
			t.Errorf("SortKey(%q) vs SortKey(%q) = %d, want %d", p.a, p.b, got, want)
		}
	}
	if len(ps) < 1000 {
		t.Fatalf("only %d reference pairs", len(ps))
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestR_MVN_004_TheSortKeyOrdersAsCompare: versions built of numbers, qualifiers, strings, min and max with every delimiter, the
// shapes where runs of numbers and of qualifiers meet and pads stand inside a run. The sort key's bytes order every pair of the first 60
// as Compare does; of all 1,000, sorted by Compare, every neighbour, so that a sort by the keys is the sort by Compare. Unit, 0.01 s
// (0.3 s with the race detector and coverage, as make test runs it).
func TestR_MVN_004_TheSortKeyOrdersAsCompare(t *testing.T) {
	tokens := []string{
		"0", "1", "2", "10", "007", "1234567890123", "alpha", "a1", "b", "m2", "rc", "SNAPSHOT", "ga", "final", "sp",
		"foo", "x", "min", "max",
	}
	delims := []string{".", "-", "_", ""}
	r := rand.New(rand.NewPCG(1, 2))
	vs := []string{"1", "1.0", "1-ga", "0", "ga", "min", "1.min", "1.0.min", "1-ga-min", "1-ga.0-foo", "1-ga-foo"}
	for len(vs) < 1000 {
		var b strings.Builder
		for n := 1 + r.IntN(5); n > 0; n-- {
			b.WriteString(tokens[r.IntN(len(tokens))])
			if n > 1 {
				b.WriteString(delims[r.IntN(len(delims))])
			}
		}
		vs = append(vs, b.String())
	}
	keys := make(map[string][]byte, len(vs))
	for _, v := range vs {
		keys[v] = SortKey(v)
	}
	agree := func(a, b string) {
		if got, want := bytes.Compare(keys[a], keys[b]), Compare(a, b); got != want {
			t.Fatalf("SortKey(%q) vs SortKey(%q) = %d, Compare = %d", a, b, got, want)
		}
	}
	for _, a := range vs[:60] {
		for _, b := range vs[:60] {
			agree(a, b)
		}
	}
	byCompare := slices.Clone(vs)
	Sort(byCompare)
	for i := 1; i < len(byCompare); i++ {
		agree(byCompare[i-1], byCompare[i])
	}
}

// TestR_MVN_004_AVersionIsLettersDigitsAndFourMarks: 1 to 128 characters of A-Za-z0-9._+-, not ending in a dot.
func TestR_MVN_004_AVersionIsLettersDigitsAndFourMarks(t *testing.T) {
	for _, c := range []struct {
		v  string
		ok bool
	}{
		{"1.0", true},
		{"4.3-SNAPSHOT", true},
		{"1.0+build.7", true},
		{"2.0_RC1", true},
		{"-1", true},
		{strings.Repeat("1", MaxBytes), true},
		{strings.Repeat("1", MaxBytes+1), false},
		{"", false},
		{"1.0.", false},
		{".", false},
		{"..", false},
		{"1.0 beta", false},
		{"1/0", false},
		{"1;build=7", false},
		{"ζέβρα", false},
		{"1.0\x00", false},
	} {
		err := Check(c.v)
		if (err == nil) != c.ok {
			t.Errorf("Check(%.40q) = %v, want ok %v", c.v, err, c.ok)
		}
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Errorf("Check(%.40q) = %v, not ErrInvalid", c.v, err)
		}
	}
}

// TestR_MVN_004_SnapshotsAndPreReleases: a snapshot version ends in -SNAPSHOT after a base; a pre-release holds a qualifier below the
// release, every snapshot version among them; a service pack, an unknown qualifier and a string that is no version are none.
func TestR_MVN_004_SnapshotsAndPreReleases(t *testing.T) {
	for _, c := range []struct {
		v          string
		base       string
		snapshot   bool
		prerelease bool
	}{
		{"4.3-SNAPSHOT", "4.3", true, true},
		{"1.0-alpha-2-SNAPSHOT", "1.0-alpha-2", true, true},
		{"1.0-snapshot", "", false, true}, // a pre-release by its qualifier; Maven spells a snapshot version in capitals
		{"-SNAPSHOT", "", false, true},
		{"SNAPSHOT", "", false, true},
		{"1.0SNAPSHOT", "", false, true},
		{"1.0-alpha-1", "", false, true},
		{"1.0b2", "", false, true},
		{"2.0.0-M1", "", false, true},
		{"5.0.0.RC1", "", false, true},
		{"1.0-cr", "", false, true},
		{"1.0", "", false, false},
		{"1.0-ga", "", false, false},
		{"1.0-sp1", "", false, false},
		{"1.0-preview", "", false, false},
		{"1.0-b", "", false, false}, // b without a number after it is a string, after the release
		{"1.0 alpha", "", false, false},
	} {
		base, ok := Base(c.v)
		if ok != c.snapshot || base != c.base || IsSnapshot(c.v) != c.snapshot {
			t.Errorf("Base(%q) = %q, %v; want %q, %v", c.v, base, ok, c.base, c.snapshot)
		}
		if got := IsPrerelease(c.v); got != c.prerelease {
			t.Errorf("IsPrerelease(%q) = %v, want %v", c.v, got, c.prerelease)
		}
	}
}

// TestR_MVN_004_RangesAreMavenResolversRanges: the cases of GenericVersionRangeTest and GenericVersionSchemeTest of Maven Resolver
// 2.0.27, and the spec's examples; a range written again parses to the same range.
func TestR_MVN_004_RangesAreMavenResolversRanges(t *testing.T) {
	for _, c := range []struct {
		constraint  string
		contains    []string
		notContains []string
	}{
		{"[1,2]", []string{"1", "1.1-SNAPSHOT", "2"}, []string{"0.9", "2.0.1"}},
		{"[1.2.3.4.5,1.2.3.4.6)", []string{"1.2.3.4.5"}, []string{"1.2.3.4.6"}},
		{"(1a,1b]", []string{"1b"}, []string{"1a"}},
		{"(1,3)", []string{"2-SNAPSHOT"}, []string{"1", "3"}},
		{"[1]", []string{"1", "1.0"}, []string{"1.1"}},
		{"[1,1]", []string{"1"}, nil},
		{"[1.2.*]", []string{"1.2-alpha-1", "1.2-SNAPSHOT", "1.2", "1.2.9999999"}, []string{"1.3-rc-1", "1.1"}},
		{"1.0", []string{"1.0", "1"}, []string{"1.1"}},
		{"[1.0]", []string{"1.0"}, nil},
		{"[1.0],[2.0]", []string{"1.0", "2.0"}, []string{"1.5"}},
		{"[1.0],[2.0],[3.0]", []string{"1.0", "2.0", "3.0"}, []string{"1.5"}},
		{"[1,3),(3,5)", []string{"1", "2", "4"}, []string{"3", "5"}},
		{"[1,3),(3,)", []string{"1", "2", "4"}, []string{"3"}},
		{"[1.0,2.0)", []string{"1.0", "1.5", "2.0-SNAPSHOT"}, []string{"2.0", "0.9"}},
		{"(,1.5]", []string{"0.1", "1.5"}, []string{"1.5.1"}},
		{"[ 1.0 , 2.0 ) , [3.0,)", []string{"1.0", "3.0", "9"}, []string{"2.5"}},
	} {
		got, err := ParseConstraint(c.constraint)
		if err != nil {
			t.Errorf("ParseConstraint(%q) = %v", c.constraint, err)
			continue
		}
		for _, v := range c.contains {
			if !got.Contains(v) {
				t.Errorf("%q does not contain %q", c.constraint, v)
			}
		}
		for _, v := range c.notContains {
			if got.Contains(v) {
				t.Errorf("%q contains %q", c.constraint, v)
			}
		}
		again, err := ParseConstraint(got.String())
		if err != nil || again.String() != got.String() {
			t.Errorf("%q written as %q reads as %q, %v", c.constraint, got.String(), again.String(), err)
		}
	}
	if c, _ := ParseConstraint("[1.0]"); c.String() != "[1.0,1.0]" || c.IsRange() != true {
		t.Errorf("[1.0] is written %q", c.String())
	}
	for _, s := range []string{"1.0", "1.0]", "1.0)", "[1.0", "(1.0", "[1,2,3]", "(1,2,3)", "[1,2,3)", "(1]", "[2,1]"} {
		if _, err := ParseRange(s); !errors.Is(err, ErrInvalidRange) {
			t.Errorf("ParseRange(%q) = %v, want ErrInvalidRange", s, err)
		}
	}
	for _, s := range []string{"[1,", "[1,2],(3,", "[1,2],3", "[1.0,2.0)x", "(1]"} {
		if _, err := ParseConstraint(s); !errors.Is(err, ErrInvalidRange) {
			t.Errorf("ParseConstraint(%q) = %v, want ErrInvalidRange", s, err)
		}
	}
}
