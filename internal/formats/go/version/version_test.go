package version

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/semver"
)

// TestR_GO_004_AVersionIsCanonicalAndAgreesWithThePath: canonical versions with a leading v, at most 128 bytes, the major version
// agreeing with the path's suffix, `+incompatible` only on v2 and up of a path without one.
func TestR_GO_004_AVersionIsCanonicalAndAgreesWithThePath(t *testing.T) {
	for _, c := range []struct {
		path, v string
		ok      bool
	}{
		{"example.com/lib", "v1.2.3", true},
		{"example.com/lib", "v0.1.0-rc.1", true},
		{"example.com/lib", "v0.0.0-20261213101500-0123456789ab", true},
		{"example.com/lib", "v1.2.4-0.20261213101500-0123456789ab", true},
		{"example.com/lib", "v1.0.0-" + strings.Repeat("a", MaxBytes-len("v1.0.0-")), true},
		{"example.com/lib", "v1.0.0-" + strings.Repeat("a", MaxBytes-len("v1.0.0-")+1), false},
		{"example.com/lib", "v1.2", false},
		{"example.com/lib", "1.2.3", false},
		{"example.com/lib", "v1.2.3+build", false},
		{"example.com/lib", "v01.2.3", false},
		{"example.com/lib", "master", false},
		{"example.com/lib", "", false},
		{"example.com/lib", "v2.0.0", false},    // v2 needs /v2
		{"example.com/lib/v2", "v1.0.0", false}, // /v2 needs v2
		{"example.com/lib/v2", "v2.1.0", true},
		{"gopkg.in/yaml.v3", "v3.0.1", true},
		{"gopkg.in/yaml.v3", "v2.4.0", false},
		{"example.com/lib", "v3.1.0+incompatible", true},
		{"example.com/lib/v3", "v3.1.0+incompatible", false}, // a suffix takes no +incompatible
		{"example.com/lib", "v1.0.0+incompatible", false},    // only v2 and up
	} {
		err := Check(c.path, c.v)
		if (err == nil) != c.ok {
			t.Errorf("Check(%q, %.30q) = %v, want ok %v", c.path, c.v, err, c.ok)
		}
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Errorf("Check(%q, %.30q) = %v, not ErrInvalid", c.path, c.v, err)
		}
		if c.ok != Canonical(c.v) && c.ok {
			t.Errorf("Canonical(%.30q) = %v", c.v, !c.ok)
		}
	}
	if err := CheckIncompatible("v3.1.0+incompatible", true); !errors.Is(err, ErrInvalid) {
		t.Errorf("+incompatible with a go.mod: %v", err)
	}
	for _, c := range []struct {
		v        string
		hasGoMod bool
	}{{"v3.1.0+incompatible", false}, {"v3.1.0", true}, {"v3.1.0", false}} {
		if err := CheckIncompatible(c.v, c.hasGoMod); err != nil {
			t.Errorf("CheckIncompatible(%q, %v) = %v", c.v, c.hasGoMod, err)
		}
	}
}

// TestR_GO_004_VersionsSortAsTheGoCommandSortsThem: releases, pre-releases and pseudo-versions in semantic version precedence, a
// pseudo-version a pre-release of the version it precedes, `+incompatible` after the same version; Compare, Sort and the bytes of the
// sort key agree with semver.Sort.
func TestR_GO_004_VersionsSortAsTheGoCommandSortsThem(t *testing.T) {
	want := []string{
		"v0.0.0-20250101000000-aaaaaaaaaaaa",
		"v0.0.0-20261213101500-0123456789ab",
		"v0.1.0",
		"v1.0.0-alpha",
		"v1.0.0-alpha.1",
		"v1.0.0-alpha.beta",
		"v1.0.0-beta",
		"v1.0.0-beta.2",
		"v1.0.0-beta.11",
		"v1.0.0-rc.1",
		"v1.0.0",
		"v1.2.3",
		"v1.2.4-0.20261213101500-0123456789ab",
		"v1.2.4",
		"v1.10.0",
		"v3.1.0",
		"v3.1.0+incompatible",
		"v10.0.0",
	}
	got := slices.Clone(want)
	rand.New(rand.NewPCG(1, 2)).Shuffle(len(got), func(i, j int) { got[i], got[j] = got[j], got[i] })
	ref := slices.Clone(got)
	semver.Sort(ref)
	Sort(got)
	if !slices.Equal(got, want) || !slices.Equal(ref, want) {
		t.Fatalf("Sort = %v\nsemver.Sort = %v\nwant %v", got, ref, want)
	}
	for i, a := range want {
		for j, b := range want {
			c := sign(i - j)
			if got := Compare(a, b); got != c {
				t.Errorf("Compare(%s, %s) = %d, want %d", a, b, got, c)
			}
			if got := sign(bytes.Compare(SortKey(a), SortKey(b))); got != c {
				t.Errorf("SortKey(%s) vs SortKey(%s) = %d, want %d", a, b, got, c)
			}
		}
	}
	if bytes.Compare(SortKey("master"), SortKey(want[0])) >= 0 {
		t.Error("a string that is no version sorts after a version")
	}
	for v, kind := range map[string][2]bool{
		"v1.2.4-0.20261213101500-0123456789ab": {true, false},
		"v0.0.0-20261213101500-0123456789ab":   {true, false},
		"v1.0.0-rc.1":                          {false, true},
		"v1.0.0":                               {false, false},
	} {
		if IsPseudo(v) != kind[0] || IsPrerelease(v) != kind[1] {
			t.Errorf("%s: IsPseudo %v, IsPrerelease %v; want %v", v, IsPseudo(v), IsPrerelease(v), kind)
		}
	}
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
