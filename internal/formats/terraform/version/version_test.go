package version

import (
	"slices"
	"testing"
)

// TestR_TF_003_TheVersionGrammar: semantic versioning 2.0.0, a leading "v" of an upload dropped, build metadata refused (R-TF-003).
func TestR_TF_003_TheVersionGrammar(t *testing.T) {
	for _, c := range []struct {
		in, stored string
		ok         bool
	}{
		{"1.2.0", "1.2.0", true},
		{"v1.2.0", "1.2.0", true},
		{"0.0.0", "0.0.0", true},
		{"1.0.0-rc.1", "1.0.0-rc.1", true},
		{"1.0.0-alpha-1.x", "1.0.0-alpha-1.x", true},
		{"1.0.0+build.5", "", false},
		{"v1.0.0+5", "", false},
		{"1.0", "", false},
		{"01.0.0", "", false},
		{"1.0.0-01", "", false},
		{"1.0.0-", "", false},
		{"1.0.0-a..b", "", false},
		{"1.0.0-ä", "", false},
		{"vv1.0.0", "", false},
		{"V1.0.0", "", false},
		{"", "", false},
	} {
		v, err := ParseUpload(c.in)
		if (err == nil) != c.ok || (c.ok && v.String != c.stored) {
			t.Errorf("ParseUpload(%q) = %q, %v; want %q, ok %v", c.in, v.String, err, c.stored, c.ok)
		}
	}
	if Valid("v1.0.0") {
		t.Error("the stored form has no leading v")
	}
}

// TestR_TF_003_VersionsOrderByPrecedence: the key orders by the precedence of semantic versioning; a string that is no version first.
func TestR_TF_003_VersionsOrderByPrecedence(t *testing.T) {
	want := []string{
		"not-a-version", "0.9.0", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2",
		"1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.2.0", "1.10.0", "2.0.0",
	}
	got := slices.Clone(want)
	slices.Reverse(got)
	slices.SortFunc(got, Compare)
	if !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}
