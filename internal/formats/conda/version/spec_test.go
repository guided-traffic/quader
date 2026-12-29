package version_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/version"
)

// TestR_CONDA_023_AVersionSpecIsReadAsCondaReadsIt: the clauses of conda's VersionSpec (conda/models/version.py, 26.11.0) over versions
// that sit on each edge: exact by VersionOrder, a prefix that is no text prefix (1.2.* takes 1.2a1 and not 1.20), conda's dropped ".*"
// after an operator, "~=", a pattern, "," before "|", parentheses, a build after the version, spaces; and the specs that are refused.
// Literals, microseconds.
func TestR_CONDA_023_AVersionSpecIsReadAsCondaReadsIt(t *testing.T) {
	cases := []struct {
		spec    string
		in, out []string
	}{
		{"1.7", []string{"1.7", "1.7.0", "1.7.0.0"}, []string{"1.7.1", "1.70", "1.6"}},
		{"==1.7", []string{"1.7.0"}, []string{"1.7.1"}},
		{"==1.7.*", []string{"1.7"}, []string{"1.7.1"}},
		{"1.7.*", []string{"1.7", "1.7.1", "1.7a1", "1.7.0rc1"}, []string{"1.70", "1.8", "1.6.9"}},
		{"1.7*", []string{"1.7.1"}, []string{"1.70"}},
		{"=1.7", []string{"1.7.3"}, []string{"1.8"}},
		{"!=1.7.*", []string{"1.8", "1.70"}, []string{"1.7.2"}},
		{"!=1.7", []string{"1.7.1"}, []string{"1.7.0"}},
		{">=3.10,<3.11.0a0", []string{"3.10", "3.10.19"}, []string{"3.11.0", "3.11.0rc1", "3.9.25"}},
		{">= 3.10 , < 3.11.0a0", []string{"3.10.1"}, []string{"3.11.0"}},
		{">=1.8.*", []string{"1.8"}, []string{"1.7.9"}},
		{"<2", []string{"1.99", "2.0dev1"}, []string{"2", "2.0.0"}},
		{"<=2", []string{"2.0.0"}, []string{"2.0.1"}},
		{">2.0rc1", []string{"2.0", "2.0rc2"}, []string{"2.0rc1", "2.0b1"}},
		{"~=1.2.3", []string{"1.2.3", "1.2.9"}, []string{"1.3.0", "1.2.2"}},
		{"1.6.*|>=1.8,<2", []string{"1.6.1", "1.9"}, []string{"1.7", "2.0"}},
		{"1.*.3", []string{"1.0.3", "1.12.3"}, []string{"1.0.4", "2.0.3"}},
		{"*", []string{"0.1", "2!1.0"}, nil},
		{"1!1.0.*", []string{"1!1.0.2"}, []string{"1.0.2"}},
		{"1.2+abc.*", []string{"1.2+abc"}, []string{"1.2+abd", "1.2"}},
		{"3.*.1", []string{"3.9.1", "3.10.2.1"}, []string{"3.9.2", "4.0.1"}},
		{"(>=3.8)", []string{"3.8"}, []string{"3.7"}},
		{"(>=1.26|<1.20),!=1.25", []string{"1.26", "1.19"}, []string{"1.25", "1.20"}},
		{"!=1.25, ( <1.20 | >=1.26 )", []string{"1.26", "1.19"}, []string{"1.25", "1.20"}},
		{"((1.5|((1.6|1.7),!=1.7.0),1.6.* |2.0))|2.1", []string{"1.5", "1.6", "2.0", "2.1"}, []string{"1.7", "1.6.1", "1.8"}},
		{"1.5|(1.6|1.7),>=1.7|2.*.3", []string{"1.5", "1.7", "2.4.3"}, []string{"1.6", "2.4.4"}},
		{"=*=cuda*", []string{"0.1", "2!1.0"}, nil},
		{"*=cpu*", []string{"0.1"}, nil},
		{"=1.8=py_0", []string{"1.8", "1.8.0"}, []string{"1.8.1"}},
		{"=1.8.*=*_openblas", []string{"1.8", "1.8.1"}, []string{"1.9"}},
		{"==1.7.1.*=*_1", []string{"1.7.1"}, []string{"1.7.1.2"}},
		{">=1.2,<2=py39_0", []string{"1.9"}, []string{"2"}},
	}
	for _, c := range cases {
		s, err := version.ParseSpec(c.spec)
		if err != nil {
			t.Errorf("%q: %v", c.spec, err)
			continue
		}
		for _, v := range c.in {
			if !s.Holds(parse(t, v)) {
				t.Errorf("%q does not hold %s", c.spec, v)
			}
		}
		for _, v := range c.out {
			if s.Holds(parse(t, v)) {
				t.Errorf("%q holds %s", c.spec, v)
			}
		}
	}
	for _, bad := range []string{
		"", ">=", "1.2,", "~=1", "~=1.2.*", "=>1.2", ">=1.2-3", "()", "(1.2", "1.2)", "(1.2|)", "(1.2)1.3", "1.2(1.3)", "1.2=", "1.2=a-b",
		">1.12*", "=1.*.3",
	} {
		if _, err := version.ParseSpec(bad); err == nil {
			t.Errorf("%q is read", bad)
		}
	}
	s, _ := version.ParseSpec("3.10.*|>=3.12")
	var ops []version.Op
	alts, _ := s.Alternatives(2)
	for _, alt := range alts {
		for _, c := range alt {
			ops = append(ops, c.Op)
		}
	}
	if !slices.Equal(ops, []version.Op{version.OpPrefix, version.OpGe}) {
		t.Errorf("alternatives %v", ops)
	}
}

// TestR_CONDA_023_ASpecIsWrittenWithoutItsParentheses: a spec's alternatives, each the clauses a version meets all of; none past the
// limit, also of a spec of groups whose alternatives double with each one; and what a pattern's versions all start with. Literals of at
// most 256 bytes, microseconds.
func TestR_CONDA_023_ASpecIsWrittenWithoutItsParentheses(t *testing.T) {
	for spec, want := range map[string]string{
		"1|2,3": "1|2 3", "(1|2),3": "1 3|2 3", "(1|2),(3|4),5": "1 3 5|1 4 5|2 3 5|2 4 5", "((1))": "1", "(1,2)|3": "1 2|3",
	} {
		s, err := version.ParseSpec(spec)
		if err != nil {
			t.Fatalf("%q: %v", spec, err)
		}
		alts, ok := s.Alternatives(4)
		var got []string
		for _, alt := range alts {
			var cs []string
			for _, c := range alt {
				cs = append(cs, c.Text)
			}
			got = append(got, strings.Join(cs, " "))
		}
		if !ok || strings.Join(got, "|") != want {
			t.Errorf("%q: %q %v, want %q", spec, got, ok, want)
		}
	}
	for _, spec := range []string{"1|2|3|4|5", "(1|2),(3|4),(5|6)", strings.TrimSuffix(strings.Repeat("(1|2),", 42), ",")} {
		s, err := version.ParseSpec(spec)
		if err != nil {
			t.Fatalf("%q: %v", spec, err)
		}
		if alts, ok := s.Alternatives(4); ok || alts != nil {
			t.Errorf("%q: %d alternatives, want none past 4", spec, len(alts))
		}
	}
	for spec, want := range map[string]string{
		"3.*.1": "3", "3.1*.2": "3", "3.10.*.2": "3.10", "3*.1": "", "*.1": "", "3.a.*.1": "", "3..*.1": "", "3.10.*": "",
	} {
		s, err := version.ParseSpec(spec)
		if err != nil {
			t.Fatalf("%q: %v", spec, err)
		}
		if alts, _ := s.Alternatives(1); alts[0][0].PatternPrefix() != want {
			t.Errorf("%q starts with %q, want %q", spec, alts[0][0].PatternPrefix(), want)
		}
	}
}

// TestR_CONDA_023_TheReleaseNumbersOfAVersion: the epoch and the leading numbers of the first components, "0" where a component starts
// with a letter or is not written. Literals, microseconds.
func TestR_CONDA_023_TheReleaseNumbersOfAVersion(t *testing.T) {
	for in, want := range map[string][]string{
		"1.2.3.4": {"0", "1", "2", "3"}, "1.0rc1": {"0", "1", "0", "0"}, "2024.10": {"0", "2024", "10", "0"}, "2!0.1": {"2", "0", "1", "0"},
		"1.a.007": {"0", "1", "0", "7"}, "1.1_": {"0", "1", "1", "0"},
	} {
		v := parse(t, in)
		if got := append([]string{v.Epoch()}, v.Numbers(3)...); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", in, got, want)
		}
	}
}
