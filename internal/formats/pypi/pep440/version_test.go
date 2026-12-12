package pep440

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// TestR_PYPI_004_VersionsNormalizeAsPEP440: every spelling of the specification's section "Normalization" and of R-PYPI-004 parses to
// its normal form; what the grammar does not take is no version.
func TestR_PYPI_004_VersionsNormalizeAsPEP440(t *testing.T) {
	for _, c := range []struct{ in, normal string }{
		// Case sensitivity and integer normalization.
		{"1.1RC1", "1.1rc1"},
		{"1.0RC1", "1.0rc1"},
		{"00", "0"},
		{"09000", "9000"},
		{"1.0.0", "1.0.0"},
		// Pre-release separators, spellings and the implicit number.
		{"1.1.a1", "1.1a1"},
		{"1.1-a1", "1.1a1"},
		{"1.1_a1", "1.1a1"},
		{"1.1a.1", "1.1a1"},
		{"1.1a-1", "1.1a1"},
		{"1.0alpha1", "1.0a1"},
		{"1.0beta2", "1.0b2"},
		{"1.0c1", "1.0rc1"},
		{"1.0pre1", "1.0rc1"},
		{"1.0preview1", "1.0rc1"},
		{"1.2a", "1.2a0"},
		// Post-release separators, spellings, the implicit number and the implicit post-release.
		{"1.2-post2", "1.2.post2"},
		{"1.2_post2", "1.2.post2"},
		{"1.2post2", "1.2.post2"},
		{"1.0-post2", "1.0.post2"},
		{"1.0-r4", "1.0.post4"},
		{"1.0rev4", "1.0.post4"},
		{"1.2.post", "1.2.post0"},
		{"1.0-1", "1.0.post1"},
		// Development release separators and the implicit number.
		{"1.2-dev2", "1.2.dev2"},
		{"1.2_dev2", "1.2.dev2"},
		{"1.2dev2", "1.2.dev2"},
		{"1.2.dev", "1.2.dev0"},
		// Local version segments.
		{"1.0+ubuntu-1", "1.0+ubuntu.1"},
		{"1.0+ubuntu_1", "1.0+ubuntu.1"},
		{"1.0+Ubuntu.1", "1.0+ubuntu.1"},
		{"1.0+abc.05", "1.0+abc.5"},
		{"1.0+foo0100", "1.0+foo0100"},
		{"2.5.1+cu121", "2.5.1+cu121"},
		// A preceding v and white space.
		{"v1.0", "1.0"},
		{"V1.0", "1.0"},
		{" \t1.0\n\r\f\v", "1.0"},
		// Epochs.
		{"1!1.0", "1!1.0"},
		{"0!1.0", "1.0"},
		{"01!01.02", "1!1.2"},
		// Every segment at once.
		{"1!1.0RC1-POST2.DEV3+Local-7", "1!1.0rc1.post2.dev3+local.7"},
		{"1.0-1.dev2", "1.0.post1.dev2"},
		{"1.0a1-dev1", "1.0a1.dev1"},
		{"1.0.post1.dev2", "1.0.post1.dev2"},
		{"123456789012345678901234567890.1", "123456789012345678901234567890.1"},
	} {
		v, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.in, err)
			continue
		}
		if v.String() != c.normal || v.Original() != c.in {
			t.Errorf("Parse(%q) = %q (original %q), want %q", c.in, v.String(), v.Original(), c.normal)
		}
	}
	for _, in := range []string{
		"", " ", "1.0-", "1..0", ".1", "1.", "1.0+", "1.0+abc..1", "1.0+.abc", "a1.0", "1.0a1a2", "1.0 1", "vv1.0", "1.0.*", "1.0_",
		">=1", "1!", "!1.0", "1.0post1post2", "1.0-1-1", "1.0+ä", "1.0+\u212a", "\uff11.0", "1.0dev1dev2", strings.Repeat("1", MaxLength+1),
	} {
		if v, err := Parse(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) = %q, %v; want ErrInvalid", in, v.String(), err)
		}
	}
	if !Valid(strings.Repeat("1", MaxLength)) {
		t.Errorf("a version of %d bytes is refused", MaxLength)
	}
}

// TestR_PYPI_004_VersionsOrderAsPEP440: the specification's example list is in ascending order, epochs order before everything, and
// the stored sort key orders as Compare does.
func TestR_PYPI_004_VersionsOrderAsPEP440(t *testing.T) {
	order := []string{
		// The list of "Summary of permitted suffixes and relative ordering".
		"1.dev0", "1.0.dev456", "1.0a1", "1.0a2.dev456", "1.0a12.dev456", "1.0a12", "1.0b1.dev456", "1.0b2", "1.0b2.post345.dev456",
		"1.0b2.post345", "1.0rc1.dev456", "1.0rc1", "1.0", "1.0+abc.5", "1.0+abc.7", "1.0+5", "1.0.post456.dev34", "1.0.post456",
		"1.0.15", "1.1.dev1",
		// Numbers compare by value, the epoch first.
		"1.9", "1.10", "2.0.dev1", "2.0", "2!0.1",
	}
	for i := range order {
		for j := range order {
			a, b := MustParse(order[i]), MustParse(order[j])
			want := compareInts(i, j)
			if got := Compare(a, b); sign(got) != want {
				t.Errorf("Compare(%q, %q) = %d, want %d", order[i], order[j], got, want)
			}
			if got := bytes.Compare(SortKey(order[i]), SortKey(order[j])); got != want {
				t.Errorf("the sort keys of %q and %q order %d, want %d", order[i], order[j], got, want)
			}
		}
	}
	// Local labels: none first, a prefix first, alphanumeric segments before numeric ones.
	locals := []string{"1.0", "1.0+abc", "1.0+abc.5", "1.0+abc.10", "1.0+abd", "1.0+0", "1.0+5", "1.0+5.a", "1.0+10"}
	for i := 1; i < len(locals); i++ {
		if Compare(MustParse(locals[i-1]), MustParse(locals[i])) >= 0 {
			t.Errorf("%q does not sort before %q", locals[i-1], locals[i])
		}
	}
	if bytes.Compare(SortKey("not a version"), SortKey("0.dev0")) >= 0 {
		t.Error("a string that is no version sorts after a version")
	}
}

// TestR_PYPI_004_OneVersionWhateverItsTrailingZeros: 1.0, 1.0.0 and v1 are one version with one canonical form (Q-PYPI-3); their stored
// sort keys keep the strings apart and order them next to each other.
func TestR_PYPI_004_OneVersionWhateverItsTrailingZeros(t *testing.T) {
	for _, c := range []struct{ in, canonical string }{
		{"1.0", "1"},
		{"1.0.0", "1"},
		{"1", "1"},
		{"v1.0.0", "1"},
		{"0.0", "0"},
		{"1.0+cu121", "1+cu121"},
		{"2.5.1+CU121", "2.5.1+cu121"},
		{"1!1.0.0rc1", "1!1rc1"},
		{"1.10.0", "1.10"},
		{"1.0.0.post1", "1.post1"},
	} {
		if got := MustParse(c.in).Canonical(); got != c.canonical {
			t.Errorf("Canonical(%q) = %q, want %q", c.in, got, c.canonical)
		}
	}
	one, two := MustParse("1.0"), MustParse("1.0.0")
	if !one.Equal(two) || !bytes.Equal(one.Precedence(), two.Precedence()) {
		t.Error("1.0 and 1.0.0 are two versions")
	}
	if bytes.Equal(SortKey("1.0"), SortKey("1.0.0")) {
		t.Error("two strings share a stored sort key")
	}
	if MustParse("1.1").Equal(MustParse("1.10")) {
		t.Error("1.1 and 1.10 are one version")
	}
	v := MustParse("1!2.0.0rc1.post2.dev3+Cu.7")
	if v.Public() != "1!2.0.0rc1.post2.dev3" || v.BaseVersion() != "1!2.0.0" || v.Local() != "cu.7" || v.Epoch() != "1" ||
		strings.Join(v.Release(), ".") != "2.0.0" || !v.IsPrerelease() || !v.IsPostrelease() || !v.IsDevrelease() || !v.IsLocal() {
		t.Errorf("the parts of %q: public %q, base %q, local %q", v.Original(), v.Public(), v.BaseVersion(), v.Local())
	}
	if MustParse("1.0.post1").IsPrerelease() || !MustParse("1.0.dev1").IsPrerelease() || !MustParse("1.0b1").IsPrerelease() {
		t.Error("a pre-release is one that carries a, b, rc or .dev")
	}
}

// FuzzR_PYPI_004_TheNormalFormIsIdempotent: a version's normal form and canonical form are versions with the same precedence, and
// their forms do not change when parsed again; the order is antisymmetric.
func FuzzR_PYPI_004_TheNormalFormIsIdempotent(f *testing.F) {
	for _, s := range []string{
		"1.0", "v1.0.0", "1!2.0RC1-post2.dev3+Local-7", "1.0-1", "1.2a", "00", "1.0+abc.05", "2.5.1+cu121", "1.0.post.dev", "x",
	} {
		f.Add(s, "1.0")
	}
	f.Fuzz(func(t *testing.T, s, o string) {
		v, err := Parse(s)
		if err != nil {
			return
		}
		for _, form := range []string{v.String(), v.Canonical()} {
			w, err := Parse(form)
			if err != nil {
				t.Fatalf("the form %q of %q is no version: %v", form, s, err)
			}
			if w.String() != form || w.Canonical() != v.Canonical() || Compare(v, w) != 0 {
				t.Fatalf("%q: the form %q parses to %q (canonical %q, compare %d)", s, form, w.String(), w.Canonical(), Compare(v, w))
			}
		}
		if w, err := Parse(o); err == nil {
			ab, ba := Compare(v, w), Compare(w, v)
			if sign(ab) != -sign(ba) || (ab == 0) != (v.Canonical() == w.Canonical()) {
				t.Fatalf("Compare(%q, %q) = %d, reverse %d, canonical %q and %q", s, o, ab, ba, v.Canonical(), w.Canonical())
			}
		}
	})
}

func compareInts(a, b int) int { return sign(a - b) }

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
