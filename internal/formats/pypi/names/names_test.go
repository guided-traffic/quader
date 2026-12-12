package names

import (
	"errors"
	"strings"
	"testing"
)

// TestR_PYPI_003_NamesNormalizeAsPEP503: the examples of the name normalization specification and of R-PYPI-003 are one project each;
// a name of more than 214 characters, one that does not start and end with a letter or digit, and one with another character are
// refused.
func TestR_PYPI_003_NamesNormalizeAsPEP503(t *testing.T) {
	for _, c := range []struct{ in, normal string }{
		{"friendly-bard", "friendly-bard"},
		{"Friendly-Bard", "friendly-bard"},
		{"FRIENDLY-BARD", "friendly-bard"},
		{"friendly.bard", "friendly-bard"},
		{"friendly_bard", "friendly-bard"},
		{"friendly--bard", "friendly-bard"},
		{"FrIeNdLy-._.-bArD", "friendly-bard"},
		{"Foo.Bar", "foo-bar"},
		{"foo_bar", "foo-bar"},
		{"FOO--bar", "foo-bar"},
		{"zope.interface", "zope-interface"},
		{"a", "a"},
		{"0", "0"},
		{"Django", "django"},
		{"backports.zoneinfo", "backports-zoneinfo"},
		{"a1_.-2B", "a1-2b"},
		{strings.Repeat("a", MaxLength), strings.Repeat("a", MaxLength)},
	} {
		got, err := Parse(c.in)
		if err != nil || got != c.normal {
			t.Errorf("Parse(%q) = %q, %v; want %q", c.in, got, err, c.normal)
		}
	}
	for _, in := range []string{
		"", strings.Repeat("a", MaxLength+1), "foo.", "foo-", "_foo", ".foo", "-", "foo bar", "foo/bar", "föö", "foo+bar", "foo\x00",
		"foo\u202ebar",
	} {
		if got, err := Parse(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) = %q, %v; want ErrInvalid", in, got, err)
		}
	}
	if !Same("Foo.Bar", "foo_bar") || Same("foobar", "foo-bar") {
		t.Error("Same does not compare normalized names")
	}
}
