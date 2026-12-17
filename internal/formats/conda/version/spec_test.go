package version_test

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/version"
)

// TestR_CONDA_023_AVersionSpecIsReadAsCondaReadsIt: the clauses of conda's VersionSpec (conda/models/version.py, 26.11.0) over versions
// that sit on each edge: exact by VersionOrder, a prefix that is no text prefix (1.2.* takes 1.2a1 and not 1.20), conda's dropped ".*"
// after an operator, "~=", a pattern, "," before "|", spaces; and the specs conda refuses. Literals, microseconds.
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
	for _, bad := range []string{"", ">=", "1.2,", "(>=1|<2),<3", "~=1", "~=1.2.*", "=>1.2", ">=1.2-3"} {
		if _, err := version.ParseSpec(bad); err == nil {
			t.Errorf("%q is read", bad)
		}
	}
	s, _ := version.ParseSpec("3.10.*|>=3.12")
	var ops []version.Op
	for _, alt := range s.Alternatives() {
		for _, c := range alt {
			ops = append(ops, c.Op)
		}
	}
	if !slices.Equal(ops, []version.Op{version.OpPrefix, version.OpGe}) {
		t.Errorf("alternatives %v", ops)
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
