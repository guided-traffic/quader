package pep440

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// TestR_PYPI_004_SpecifiersMatchAsPEP440: the examples of the specification's section on each operator, and the cases R-PYPI-004 names.
func TestR_PYPI_004_SpecifiersMatchAsPEP440(t *testing.T) {
	for _, c := range []struct {
		spec, version string
		match         bool
	}{
		// R-PYPI-004's criteria.
		{">=3.9", "3.13.1", true},
		{">=3.9", "3.8.20", false},
		{"==2.5.*", "2.5.1+cu121", true},
		// Compatible release: ~=2.2 is >=2.2, ==2.*; ~=1.4.5 is >=1.4.5, ==1.4.*; the suffix is ignored for the prefix.
		{"~=2.2", "2.2", true},
		{"~=2.2", "2.3", true},
		{"~=2.2", "3.0", false},
		{"~=2.2", "2.1", false},
		{"~=1.4.5", "1.4.5", true},
		{"~=1.4.5", "1.4.9", true},
		{"~=1.4.5", "1.5.0", false},
		{"~=2.2.post3", "2.3", true},
		{"~=2.2.post3", "2.2", false},
		{"~=2.2.post3", "2.2.post3", true},
		{"~=1.4.5a4", "1.4.5", true},
		{"~=1.4.5a4", "1.4.5a3", false},
		{"~=1.4.5a4", "1.5", false},
		{"~=2.2.0", "2.2.1", true},
		{"~=2.2.0", "2.3", false},
		{"~=1.4.5.0", "1.4.5.1", true},
		{"~=1.4.5.0", "1.4.6", false},
		{"~=1!2.2", "1!2.5", true},
		{"~=1!2.2", "2.5", false},
		{"~=2.2", "2.4+local", true},
		// Version matching: strict apart from zero padding, a local label ignored unless the clause names one.
		{"==1.1", "1.1.post1", false},
		{"==1.1.post1", "1.1.post1", true},
		{"==1.1.*", "1.1.post1", true},
		{"==1.1", "1.1a1", false},
		{"==1.1a1", "1.1a1", true},
		{"==1.1.*", "1.1a1", true},
		{"==1.1", "1.1.0", true},
		{"==1.1.0", "1.1", true},
		{"==1.1", "1.1+local", true},
		{"==1.1+local", "1.1", false},
		{"==1.1+local", "1.1+local", true},
		{"==1.1+Local", "1.1+local.0", false},
		{"==1.1+local", "1.1+LOCAL", true},
		{"==1.1.*", "1.10", false},
		{"==1.*", "1", true},
		{"==1.0.*", "1", true},
		{"==1.0.0.*", "1.0rc1", true},
		{"==1!1.*", "1.0", false},
		{"==1!1.*", "1!1.3", true},
		{"==v1.0", "1", true},
		// Version exclusion.
		{"!=1.1", "1.1.0", false},
		{"!=1.1", "1.1.post1", true},
		{"!=1.1.*", "1.2", true},
		{"!=1.1.*", "1.1.9", false},
		// Inclusive ordered comparison: local labels ignored.
		{">=1.0", "1.0+local", true},
		{"<=1.0", "1.0+local", true},
		{"<=1.0", "1.0.post1", false},
		{">=1.0", "1.0rc1", false},
		// Exclusive ordered comparison.
		{">1.7", "1.7.1", true},
		{">1.7", "1.7.0.post1", false},
		{">1.7", "1.7+local", false},
		{">1.7", "1.7", false},
		{">1.7.post2", "1.7.1", true},
		{">1.7.post2", "1.7.0.post3", true},
		{">1.7.post2", "1.7.post2+local", false},
		{"<1.7", "1.6", true},
		{"<1.7", "1.7rc1", false},
		{"<1.7", "1.7.dev1", false},
		{"<1.7", "1.6.9rc1", true},
		{"<1.7rc2", "1.7rc1", true},
		{"<1.7", "1.7", false},
		// Arbitrary equality: the normal form compared as a string without regard to case.
		{"===1.0", "1.0", true},
		{"===1.0", "1.0.0", false},
		{"===1.0RC1", "1.0rc1", true},
		{"===foobar", "1.0", false},
		// Sets: every clause; the empty set matches everything.
		{">=1.0, !=1.3.4.*, <2.0", "1.3.4.1", false},
		{">=1.0, !=1.3.4.*, <2.0", "1.5", true},
		{">=1.0, !=1.3.4.*, <2.0", "2.0", false},
		{"", "1.0", true},
		{" , ", "0.dev0", true},
		{">=3.9,", "3.9", true},
	} {
		set, err := ParseSpecifiers(c.spec)
		if err != nil {
			t.Errorf("ParseSpecifiers(%q): %v", c.spec, err)
			continue
		}
		if got := set.Match(MustParse(c.version)); got != c.match {
			t.Errorf("%q matches %q: %v, want %v", c.spec, c.version, got, c.match)
		}
	}
}

// TestR_PYPI_004_PreReleasesAreAdmittedOnlyWhenNamed: a pre-release matches a set it is admitted by only when a clause names a
// pre-release or no other version matches (PEP 440, "Handling of pre-releases").
func TestR_PYPI_004_PreReleasesAreAdmittedOnlyWhenNamed(t *testing.T) {
	for _, c := range []struct {
		spec, version string
		admits        bool
	}{
		{">=1.0", "2.0a1", false},
		{">=1.0a1", "2.0a1", true},
		{">=1.0", "2.0.dev1", false},
		{"==2.0rc1", "2.0rc1", true},
		{"!=1.0a1", "2.0a1", false},
		{"<2.0a1", "1.0a1", false},
		{">1.0a1", "2.0a1", false},
		{">=1.0", "2.0", true},
		{"", "1.0a1", false},
		{"===1.0a1", "1.0a1", true},
	} {
		set, _ := ParseSpecifiers(c.spec)
		if got := set.Admits(MustParse(c.version)); got != c.admits {
			t.Errorf("%q admits %q: %v, want %v", c.spec, c.version, got, c.admits)
		}
	}
	filter := func(spec string, vs ...string) []string {
		set, _ := ParseSpecifiers(spec)
		in := make([]Version, len(vs))
		for i, s := range vs {
			in[i] = MustParse(s)
		}
		var out []string
		for _, v := range set.Filter(in) {
			out = append(out, v.Original())
		}
		return out
	}
	if got := filter(">=0.5", "0.9", "1.0a1"); !slices.Equal(got, []string{"0.9"}) {
		t.Errorf("a final release and a pre-release: %v", got)
	}
	if got := filter(">=0.9", "1.0a1", "1.0b1", "0.1"); !slices.Equal(got, []string{"1.0a1", "1.0b1"}) {
		t.Errorf("only pre-releases match: %v", got)
	}
	if got := filter(">=2", "1.0", "1.0a1"); got != nil {
		t.Errorf("nothing matches: %v", got)
	}
}

// TestR_PYPI_004_SpecifiersAreChecked: a clause PEP 440 does not permit is refused, with every clause written back as given.
func TestR_PYPI_004_SpecifiersAreChecked(t *testing.T) {
	for _, in := range []string{
		"~=1", "~=1.0.*", ">=1.0.*", ">=1.0+local", "<1+l", "~=1.0+l", "==1.0a1.*", "==1.0+l.*", "== 1.0 .*", "1.0", "=>1.0", "==",
		"<>1.0", ">=1.0, foo", "==1.0.*.*", "===", "===a b", "===a;b", "== 1.0 1", strings.Repeat(">=1,", MaxSpecifierLength/4+1),
	} {
		if set, err := ParseSpecifiers(in); !errors.Is(err, ErrInvalidSpecifier) {
			t.Errorf("ParseSpecifiers(%q) = %v, %v; want ErrInvalidSpecifier", in, set, err)
		}
	}
	set, err := ParseSpecifiers(" >= 3.9 , != 3.9.1 ,==3.*, ~=3.10, ===odd, <4 ")
	if err != nil || set.String() != ">=3.9,!=3.9.1,==3.*,~=3.10,===odd,<4" {
		t.Errorf("the set is written back as %q, %v", set.String(), err)
	}
	if set[2].Op != OpEqual || !set[2].Prefix || set[2].Text != "3" {
		t.Errorf("the prefix clause: %+v", set[2])
	}
}

// TestR_VULN_038_ASpecifierSetBelowAVersion: Below tells a set that matches nothing from a version on, the ceiling the end of life of a
// runtime reads (vulnerability-scanning.md Q-VULN-378). Literals, microseconds.
func TestR_VULN_038_ASpecifierSetBelowAVersion(t *testing.T) {
	for _, tc := range []struct {
		set, at string
		below   bool
	}{
		{"<2.1", "2.1.0", true},
		{"<2.1.0rc1", "2.1.0", true},
		{"<2.2", "2.1.0", false},
		{"<=2.0.1", "2.1.0", true},
		{"<=2.1", "2.1.0", false},
		{"==2.0.*", "2.1.0", true},
		{"==2.*", "2.1.0", false},
		{"==1.*", "2.1.0", true},
		{"==2.0.1", "2.1.0", true},
		{"===2.0.1", "2.1.0", true},
		{"===foo", "2.1.0", false},
		{"~=2.0.1", "2.1.0", true},
		{"~=2.0", "2.1.0", false},
		{">=1.5,<2.1", "2.1.0", true},
		{">=1.5", "2.1.0", false},
		{"!=2.0", "2.1.0", false},
		{"", "2.1.0", false},
	} {
		set, err := ParseSpecifiers(tc.set)
		if err != nil {
			t.Fatalf("%s: %v", tc.set, err)
		}
		if got := set.Below(MustParse(tc.at)); got != tc.below {
			t.Errorf("%q below %s: %v, want %v", tc.set, tc.at, got, tc.below)
		}
	}
}
