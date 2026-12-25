package refs

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/guided-traffic/quader/internal/errs"
)

// The examples of this file are Conan's own where a row names a test, from the tag 2.35.0 of conan-io/conan (commit
// 008987c1a5e4555c45c8c8a9a4359b13a9096045): test/unittests/model/test_recipe_reference.py, and the references the integration tests
// test/integration/command/export/export_test.py (test_export_invalid_refs, test_allow_temp_uppercase),
// test/integration/command/test_user_channel_underscore.py and test/integration/conanfile/set_name_version_test.py
// (test_set_version_forbidden_chars, test_set_version_carriage_return) refuse. Conan is MIT licensed (LICENSE.md of that tag).

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// R-CONAN-003: a reference is valid by Conan's rule, read in its text and its path form, and its version text reads back.
func TestR_CONAN_003_ReferencesFollowConansRule(t *testing.T) {
	for _, c := range []struct {
		in                           string
		name, ver, user, channel     string
		str, path, versionText, test string
	}{
		{"pkg/0.1", "pkg", "0.1", "", "", "pkg/0.1", "pkg/0.1/_/_", "0.1", "test_recipe_reference"},
		{"pkg/0.1@", "pkg", "0.1", "", "", "pkg/0.1", "pkg/0.1/_/_", "0.1", "test_recipe_reference"},
		{"pkg/0.1@user", "pkg", "0.1", "user", "", "pkg/0.1@user", "pkg/0.1/user/_", "0.1@user", "test_recipe_reference"},
		{"pkg/0.1@user/", "pkg", "0.1", "user", "", "pkg/0.1@user", "pkg/0.1/user/_", "0.1@user", "RecipeReference.loads"},
		{
			"hello/1.0.0@acme/stable", "hello", "1.0.0", "acme", "stable", "hello/1.0.0@acme/stable", "hello/1.0.0/acme/stable",
			"1.0.0@acme/stable", "Quader's",
		},
		{"zlib/1.3.1", "zlib", "1.3.1", "", "", "zlib/1.3.1", "zlib/1.3.1/_/_", "1.3.1", "ConanCenter's"},
		{"cpp-httplib/0.18.1", "cpp-httplib", "0.18.1", "", "", "cpp-httplib/0.18.1", "cpp-httplib/0.18.1/_/_", "0.18.1", "ConanCenter's"},
		{"date/cci.20240101", "date", "cci.20240101", "", "", "date/cci.20240101", "date/cci.20240101/_/_", "cci.20240101", "ConanCenter's"},
		{
			"_x/1.0-rc.1+b_2@u.s+r/c-h", "_x", "1.0-rc.1+b_2", "u.s+r", "c-h", "_x/1.0-rc.1+b_2@u.s+r/c-h", "_x/1.0-rc.1+b_2/u.s+r/c-h",
			"1.0-rc.1+b_2@u.s+r/c-h", "Quader's",
		},
	} {
		r, err := Parse(c.in)
		if err != nil {
			t.Errorf("%s: Parse(%q): %v", c.test, c.in, err)
			continue
		}
		if r != (Ref{c.name, c.ver, c.user, c.channel}) || r.String() != c.str || r.Path() != c.path || r.VersionText() != c.versionText {
			t.Errorf("%s: Parse(%q) = %+v, %q, %q, %q", c.test, c.in, r, r.String(), r.Path(), r.VersionText())
		}
		p := strings.Split(r.Path(), "/")
		if back, err := FromPath(p[0], p[1], p[2], p[3]); err != nil || back != r {
			t.Errorf("FromPath(%q) = %+v, %v", r.Path(), back, err)
		}
		if back, err := ParseVersionText(r.Name, r.VersionText()); err != nil || back != r {
			t.Errorf("ParseVersionText(%q, %q) = %+v, %v", r.Name, r.VersionText(), back, err)
		}
		if back, err := ParseResult(r.String()); err != nil || back != r {
			t.Errorf("ParseResult(%q) = %+v, %v", r.String(), back, err)
		}
	}

	long := "n" + strings.Repeat("a", 100) + "/" + "1" + strings.Repeat("0", 97) // 200 characters
	if _, err := Parse(long); err != nil || len(long) != MaxLength {
		t.Errorf("a reference of %d characters: %v", len(long), err)
	}
	for _, c := range []struct{ in, test string }{
		{"pkg%/0.1", "test_export_invalid_refs"},
		{"pkg/0.1%", "test_export_invalid_refs"},
		{"pkg/0.1@user%", "test_export_invalid_refs"},
		{"pkg/0.1@user/channel%", "test_export_invalid_refs"},
		{"Pkg/0.1", "test_allow_temp_uppercase"},
		{"pkg/$$$", "test_set_version_forbidden_chars"},
		{"pkg/1.0\n", "test_set_version_carriage_return"},
		{"foobar/1.0.0@_", "test_no_explicit_underscore_requires"},
		{"foobar/1.0.0@_/_", "test_no_explicit_underscore_requires"},
		{"foobar/1.0.0@foo/_", "test_no_explicit_underscore_export"},
		{"pkg/1.0:pid", "test_error_pref"},
		{"pkg/1.0#rrev1:pid#rrev2", "test_error_pref"},
		{long + "0", "Quader's: 201 characters"},
		{"pkg/0.1@/channel", "Quader's: a channel without a user"},
		{"pkg/0.1@user/channel/x", "Quader's"},
		{"pkg/1.0@User/stable", "Quader's"},
		{"pkg", "Quader's"},
		{"pkg/", "Quader's"},
		{"/1.0", "Quader's"},
		{"", "Quader's"},
		{"a/1.0", "Quader's"},
		{"pkg/1", "Quader's"},
		{"-pkg/1.0", "Quader's"},
		{"pkg/.1", "Quader's"},
		{"pkg/0.1@u", "Quader's"},
		{"pkg/1.0/x", "Quader's"},
		{"pkg/" + strings.Repeat("1", 102), "Quader's: a part of 102 characters"},
		{"pkg/1.0@a@b", "Quader's"},
		{"päkg/1.0", "Quader's"},
		{"PKG/1.0", "Quader's"},
	} {
		if _, err := Parse(c.in); code(err) != errs.CodeConanInvalidReference {
			t.Errorf("%s: Parse(%q) = %v, want conan_invalid_reference", c.test, c.in, err)
		}
	}
	for _, p := range [][4]string{{"pkg", "1.0", "_", "stable"}, {"pkg", "1.0", "", ""}, {"pkg", "_", "_", "_"}, {"Pkg", "1.0", "_", "_"}} {
		if _, err := FromPath(p[0], p[1], p[2], p[3]); code(err) != errs.CodeConanInvalidReference {
			t.Errorf("FromPath(%q) = %v, want conan_invalid_reference", p, err)
		}
	}
	// A recipe search's answer may write no user and channel as "_" (zlib/1.3.1@_/_, as ConanCenter answers).
	for in, want := range map[string]string{"zlib/1.3.1@_/_": "zlib/1.3.1", "zlib/1.3.1@_": "zlib/1.3.1", "zlib/1.3.1@acme/_": "zlib/1.3.1@acme"} {
		if r, err := ParseResult(in); err != nil || r.String() != want {
			t.Errorf("ParseResult(%q) = %q, %v", in, r, err)
		}
	}
	for _, in := range []string{"zlib/1.3.1@_/stable", "zlib", "Zlib/1.3.1@_/_", "zlib/@_/_"} {
		if _, err := ParseResult(in); code(err) != errs.CodeConanInvalidReference {
			t.Errorf("ParseResult(%q) = %v", in, err)
		}
	}
}

// R-CONAN-003: the versions of a package sort by Conan's version, then user, then channel; a text that is no version text first.
func TestR_CONAN_003_VersionTextsSortAsConanSortsReferences(t *testing.T) {
	ordered := []string{"Bad", "1.0-rc1", "1.0", "1.0@acme", "1.0@acme/stable", "1.0@acme/testing", "1.0@beta", "1.2", "1.10", "cci.20240101"}
	for i := range ordered {
		for j := range ordered {
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if got := CompareVersionTexts(ordered[i], ordered[j]); got != want {
				t.Errorf("CompareVersionTexts(%s, %s) = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
	if slices.Equal(VersionKey("1.0"), VersionKey("1.0.0")) {
		t.Error("1.0 and 1.0.0 have one key")
	}
	for _, s := range []string{"", "1.0@/x", "1.0@_", "1.0@a/b/c"} {
		if VersionKey(s)[0] != 0x00 {
			t.Errorf("the key of %q is a version's", s)
		}
	}
}

// R-CONAN-003: the recipe search's pattern matches as the reference server's fnmatch over a reference's prefixes does. Every row was
// checked against Python 3.14's fnmatch.translate and re with RecipeReference.partial_match of Conan 2.35.0.
func TestR_CONAN_003_TheSearchPatternIsConans(t *testing.T) {
	refs := []Ref{
		{"zlib", "1.3.1", "", ""},
		{"zlib", "1.3.1", "acme", "stable"},
		{"zlib-ng", "2.0", "", ""},
		{"hello", "1.0.0", "acme", ""},
		{"boost", "1.86.0", "", ""},
		{"libpng", "1.6.44", "k-x", "testing"},
	}
	all := []string{"zlib/1.3.1", "zlib/1.3.1@acme/stable", "zlib-ng/2.0", "hello/1.0.0@acme", "boost/1.86.0", "libpng/1.6.44@k-x/testing"}
	zlib := []string{"zlib/1.3.1", "zlib/1.3.1@acme/stable"}
	for _, c := range []struct {
		q          string
		ignoreCase bool
		want       []string
	}{
		{"zlib", true, zlib},
		{"zlib/", true, zlib},
		{"zlib/*", true, zlib},
		{"ZLIB*", true, []string{"zlib/1.3.1", "zlib/1.3.1@acme/stable", "zlib-ng/2.0"}},
		{"ZLIB*", false, nil},
		{"zlib/1.3.1@", true, []string{"zlib/1.3.1@acme/stable"}},
		{"zlib/1.3.1@acme", true, []string{"zlib/1.3.1@acme/stable"}},
		{"zlib/1.3.1@acme/", true, []string{"zlib/1.3.1@acme/stable"}},
		{"*@acme/*", true, []string{"zlib/1.3.1@acme/stable"}},
		{"*boost*", true, []string{"boost/1.86.0"}},
		{"zl?b", true, zlib},
		{"z[a-m]ib", true, zlib},
		{"z[!a-m]ib", true, nil},
		{"z[!l]ib*", true, nil},
		{"[b-a]*", true, nil},
		{"[!b-a]*", true, all},
		{"[z-a-]*", true, nil},
		{"[-]*", true, nil},
		{"[[]*", true, nil},
		{"[*", true, nil},
		{"*[", true, nil},
		{"he*@acme", true, []string{"hello/1.0.0@acme"}},
		{"hello/1.0.0@acme/", true, nil},
		{"lib[o-q]ng*", true, []string{"libpng/1.6.44@k-x/testing"}},
		{"libpng/*@K-X/*", true, []string{"libpng/1.6.44@k-x/testing"}},
		{"libpng/*@K-X/*", false, nil},
		{"*/2*", true, []string{"zlib-ng/2.0"}},
		{"Z[A-Z]IB", true, zlib},
		{"Z[A-Z]IB", false, nil},
		{"z[^l]ib", true, zlib},
		{"z[^a]ib", true, nil},
		{"zlib/1.3.?", true, zlib},
		{"*.1", true, zlib},
		{"*1", true, zlib},
		{"**zlib", true, zlib},
		{"z[!]]ib", true, zlib},
		{"z[]l]ib", true, zlib},
		{"*@\u212a-X*", true, []string{"libpng/1.6.44@k-x/testing"}},
		{"*@\u212a-x*", false, nil},
		{"boo\u017ft*", true, []string{"boost/1.86.0"}},
		{"BOO\u017fT*", false, nil},
		{"*", true, all},
		{"z[!a-ce-z]ib", true, nil},
		{"[a-cx-z]lib*", true, []string{"zlib/1.3.1", "zlib/1.3.1@acme/stable", "zlib-ng/2.0"}},
		{"[!a-cx-z]*", true, []string{"hello/1.0.0@acme", "libpng/1.6.44@k-x/testing"}},
		{"[b-a!-z]*", true, []string{"hello/1.0.0@acme", "boost/1.86.0", "libpng/1.6.44@k-x/testing"}},
		// Quader's cases: no pattern answers every recipe, as the reference server does; a pattern of more characters than a
		// reference has matches none.
		{"", true, all},
		{strings.Repeat("?", MaxLength+1), true, nil},
		{strings.Repeat("*?", MaxLength) + "*", true, nil},
	} {
		p := CompilePattern(c.q, c.ignoreCase)
		from, to := p.Names()
		var got []string
		for _, r := range refs {
			if p.Match(r) {
				got = append(got, r.String())
				if r.Name < from || r.Name >= to {
					t.Errorf("CompilePattern(%q, %v).Names() = %q, %q leaves out %s", c.q, c.ignoreCase, from, to, r)
				}
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("CompilePattern(%q, %v) matches %q, want %q", c.q, c.ignoreCase, got, c.want)
		}
	}
	// What a search of the rows reads: the one name a pattern spells, the names that start with its first characters, or nothing.
	for _, c := range []struct {
		q          string
		ignoreCase bool
		from, to   string
	}{
		{"zlib/*", true, "zlib", "zlib\x01"},
		{"ZLIB/1.3.1", true, "zlib", "zlib\x01"},
		{"zl*b", true, "zl", "zl\x7f"},
		{"zlib", true, "zlib", "zlib\x01"},
		{"zlib*", true, "zlib", "zlib\x7f"},
		{"z\u212a", true, "z", "z\x7f"},
		{"*", true, "", "\x7f"},
		{"", true, "", "\x7f"},
		{"Zlib*", false, "", ""},
		{"z\x00*", true, "", ""},
		{strings.Repeat("a", MaxLength+1), true, "", ""},
	} {
		if from, to := CompilePattern(c.q, c.ignoreCase).Names(); from != c.from || to != c.to {
			t.Errorf("CompilePattern(%q, %v).Names() = %q, %q, want %q, %q", c.q, c.ignoreCase, from, to, c.from, c.to)
		}
	}
	if !CompilePattern(strings.Repeat("?", MaxLength), true).Match(Ref{"n" + strings.Repeat("a", 100), "1" + strings.Repeat("0", 97), "", ""}) {
		t.Error("200 characters do not match a reference of 200")
	}
	for _, c := range []struct {
		value string
		given bool
		want  bool
	}{{"", false, true}, {"False", true, false}, {"false", true, false}, {"FALSE", true, false}, {"True", true, true}, {"0", true, true}, {"", true, true}} {
		if got := IgnoreCase(c.value, c.given); got != c.want {
			t.Errorf("IgnoreCase(%q, %v) = %v", c.value, c.given, got)
		}
	}
}

// written is a set as it is written: its characters and its ranges, asked one by one.
type written struct {
	negate bool
	chars  string
	ranges [][2]rune
}

func (w written) has(c rune, ignoreCase bool) bool {
	fold := []rune{c}
	for f := unicode.SimpleFold(c); ignoreCase && f != c; f = unicode.SimpleFold(f) {
		fold = append(fold, f)
	}
	in := func(f rune) bool {
		return strings.ContainsRune(w.chars, f) || slices.ContainsFunc(w.ranges, func(r [2]rune) bool { return r[0] <= f && f <= r[1] })
	}
	return slices.ContainsFunc(fold, in) != w.negate
}

// R-CONAN-003: a set answers every character of a reference as its characters and ranges asked one by one do. What each set holds is
// Python 3.14's reading of it; its re also takes U+0130 and U+0131 for a case of i, which Unicode's simple case folding does not.
func TestR_CONAN_003_ASetMatchesTheCharactersItIsWrittenWith(t *testing.T) {
	for _, c := range []struct {
		set  string
		want written
	}{
		{"[abz]", written{chars: "abz"}},
		{"[AbZ]", written{chars: "AbZ"}},
		{"[!abZ]", written{negate: true, chars: "abZ"}},
		{"[a-fX-Z0-3_]", written{chars: "_", ranges: [][2]rune{{'a', 'f'}, {'X', 'Z'}, {'0', '3'}}}},
		{"[!a-f.]", written{negate: true, chars: ".", ranges: [][2]rune{{'a', 'f'}}}},
		{"[+-z]", written{ranges: [][2]rune{{'+', 'z'}}}},
		{"[a-c-e]", written{chars: "-e", ranges: [][2]rune{{'a', 'c'}}}},
		{"[-a]", written{chars: "-a"}},
		{"[a-]", written{chars: "a-"}},
		{"[!-a]", written{negate: true, chars: "-a"}},
		{"[]a]", written{chars: "]a"}},
		{"[!]-a]", written{negate: true, ranges: [][2]rune{{']', 'a'}}}},
		{"[^a]", written{chars: "^a"}},
		{"[\u00e9-\u2100]", written{ranges: [][2]rune{{'\u00e9', '\u2100'}}}}, // across the long s
		{"[a\u017f-\u0180]", written{chars: "a", ranges: [][2]rune{{'\u017f', '\u0180'}}}},
		{"[!z-\uffff]", written{negate: true, ranges: [][2]rune{{'z', '\uffff'}}}},
		{"[\u212a]", written{chars: "\u212a"}}, // the Kelvin sign
		{"[!\u212a1]", written{negate: true, chars: "\u212a1"}},
		{"[\u00e9]", written{}},
		{"[b-a]", written{}},
		{"[xb-ay]", written{chars: "xy"}},
		{"[!b-a]", written{negate: true}},
		{"[!]]", written{negate: true, chars: "]"}},
		// A dropped range may leave a "!" at the start, which negates.
		{"[b-a!z]", written{negate: true, chars: "z"}},
		{"[b-a!-z]", written{negate: true, chars: "-z"}},
		{"[b-a!-z0-3]", written{negate: true, chars: "-z", ranges: [][2]rune{{'0', '3'}}}},
	} {
		for _, ignoreCase := range []bool{true, false} {
			p := CompilePattern(c.set, ignoreCase)
			if len(p.tokens) != 1 {
				t.Errorf("%q is %d tokens", c.set, len(p.tokens))
				continue
			}
			for r := rune(0); r <= unicode.MaxASCII; r++ {
				if got, want := p.one(p.tokens[0], r), c.want.has(r, ignoreCase); got != want {
					t.Errorf("CompilePattern(%q, %v) matches %q: %v, want %v", c.set, ignoreCase, r, got, want)
				}
			}
		}
	}
}

// R-CONAN-003: a set of any length is one table, that of its distinct characters.
func TestR_CONAN_003_ALongSetIsTheSetOfItsDistinctCharacters(t *testing.T) {
	const long = 50_000
	for _, c := range []struct{ short, more string }{{"Bx1", "1xB"}, {"!Bx1", "1xB"}, {"a-cX1", "a-cX1"}} {
		for _, ignoreCase := range []bool{true, false} {
			want := CompilePattern("*["+c.short+"]", ignoreCase)
			got := CompilePattern("*["+c.short+strings.Repeat(c.more, long/len(c.more))+"]", ignoreCase)
			if !slices.Equal(got.tokens, want.tokens) {
				t.Errorf("[%s] and %d characters more of it (%v) are another set", c.short, long, ignoreCase)
			}
		}
	}
}
