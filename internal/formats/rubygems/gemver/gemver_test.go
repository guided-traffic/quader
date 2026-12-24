package gemver

import (
	"bytes"
	"errors"
	"sort"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// The expectations of the tables below are the answers of Gem::Version, Gem::Requirement and Gem::Platform of RubyGems 4.0.20 in the
// image ruby:4.0.10-slim-trixie (2026-12-18), for cases taken from RubyGems' own tests (test_gem_version.rb, test_gem_requirement.rb,
// test_gem_platform.rb) and rubygems.org's info/nokogiri.

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// R-GEMS-003: a version is read as Gem::Version reads one; white space and the empty string, which RubyGems reads, are refused.
func TestR_GEMS_003_AVersionIsReadAsGemVersionReadsIt(t *testing.T) {
	for _, c := range []struct {
		in string
		ok bool
	}{
		{"1", true},
		{"1.0", true},
		{"1.0.a", true},
		{"1.0-1", true},
		{"1.0-a.b-c", true},
		{"1.0.0.rc1", true},
		{" 1.0", false},
		{"1.0 ", false},
		{"", false}, // RubyGems: true, true, true (Quader refuses)
		{"a1", false},
		{"1..0", false},
		{"1.0.", false},
		{"1.0-", false},
		{"-1", false},
		{"1_0", false},
		{"v1.0", false},
		{"1.0--1", false},
		{"1.0-a.-b", false}, // RubyGems: true; its .pre. reading leaves an empty part
		{"1.x", true},
	} {
		v, err := Parse(c.in)
		if (err == nil) != c.ok {
			t.Errorf("Parse(%q) = %v, %v; want ok %v", c.in, v, err, c.ok)
			continue
		}
		if err != nil && code(err) != errs.CodeRubyGemsInvalidVersion {
			t.Errorf("Parse(%q): code %q", c.in, code(err))
		}
		if err == nil {
			if back, err := Parse(v.String()); err != nil || back != v {
				t.Errorf("Parse(%q).String() = %q does not read back: %v", c.in, v, err)
			}
		}
	}
	if _, err := Parse("1." + string(bytes.Repeat([]byte("1"), MaxLength))); code(err) != errs.CodeRubyGemsInvalidVersion {
		t.Errorf("a version longer than %d: %v", MaxLength, err)
	}
	if got := MustParse("1.0.0-1").String(); got != "1.0.0.pre.1" {
		t.Errorf("1.0.0-1 = %q, want 1.0.0.pre.1", got)
	}
}

// R-GEMS-003: versions are ordered as Gem::Version#<=> orders them, and the sort key keeps that order.
func TestR_GEMS_003_VersionsAreOrderedAsRubyGemsOrdersThem(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.0", "1.0.0", 0},
		{"1.0", "1.0.a", 1},
		{"1.8.2", "0.0.0", 1},
		{"1.8.2", "1.8.2.a", 1},
		{"1.8.2.b", "1.8.2.a", 1},
		{"1.8.2.a10", "1.8.2.a9", 1},
		{"0.beta.1", "0.0.beta.1", 0},
		{"0.0.beta", "0.0.beta.1", -1},
		{"5.a", "5.0.0.rc2", -1},
		{"5.x", "5.0.0.rc2", 1},
		{"1.9.3", "1.9.3.0", 0},
		{"1.0.0-1", "1.0.0.pre.1", 0},
		{"1.1.a", "1.1", -1},
		{"2.0.0.rc1", "2.0.0.rc10", -1},
		{"1.0.0.a", "1.0.0.A", 1},
		{"1.01", "1.1", 0},
		{"1.99999999999999999999", "1.100000000000000000000", -1},
		{"1.0.a.1", "1.0.a", 1},
		{"3.0.0", "3.0.0.0.1", -1},
		{"1.0.0", "1.0.0.0.a", 1},
		{"0", "0.0", 0},
		{"0.a", "0", -1},
		{"1.a", "1.0.a", 0},
		{"1.0a", "1.a", 0},
		{"10.0", "10", 0},
		{"1.0.1", "1.0.0.9", 1},
		{"1.0.b1", "1.0.a.2", 1},
		{"2.0.0.pre", "2.0.0.pre.1", -1},
		{"1.2.3-alpha", "1.2.3.alpha", 1},
		{"1.0.0.0.a", "1.0.0.a.0", 0},
	} {
		a, b := MustParse(c.a), MustParse(c.b)
		if got := Compare(a, b); got != c.want {
			t.Errorf("Compare(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := Compare(b, a); got != -c.want {
			t.Errorf("Compare(%s, %s) = %d, want %d", c.b, c.a, got, -c.want)
		}
		ka, kb := a.SortKey(), b.SortKey()
		got := bytes.Compare(ka, kb)
		switch {
		case c.want == 0 && a.String() != b.String() && got == 0:
			t.Errorf("SortKey(%s) and SortKey(%s) are one key", c.a, c.b)
		case c.want != 0 && got != c.want:
			t.Errorf("SortKey(%s) vs SortKey(%s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// R-GEMS-003: a list sorted by sort key is sorted by Compare, whatever its versions.
func TestR_GEMS_003_TheSortKeyOrdersAListAsCompareDoes(t *testing.T) {
	list := []string{
		"0", "0.a", "0.0.1", "0.1", "0.1.a", "1", "1.0.a", "1.0.0.a1", "1.0.0", "1.0.1", "1.0.0.1", "1.1", "1.1.a", "1.10", "1.9",
		"2.0.0.pre", "2.0.0.pre.1", "2.0.0.rc1", "2.0.0", "10", "1.0.0.0.0.1", "1.0.0.0.0.a", "1.b.0.1", "1.b",
	}
	byKey := append([]string(nil), list...)
	sort.SliceStable(byKey, func(i, j int) bool { return bytes.Compare(SortKeyOf(byKey[i]), SortKeyOf(byKey[j])) < 0 })
	for i := 1; i < len(byKey); i++ {
		if Compare(MustParse(byKey[i-1]), MustParse(byKey[i])) > 0 {
			t.Errorf("by key %s comes before %s", byKey[i-1], byKey[i])
		}
	}
	if k := SortKeyOf("not a version"); bytes.Compare(k, SortKeyOf("0")) >= 0 {
		t.Error("a string that is no version sorts after a version")
	}
}

// R-GEMS-003: the release of a version and its bump, which "~>" reads, are Gem::Version's.
func TestR_GEMS_003_ReleaseAndBumpAreRubyGems(t *testing.T) {
	for _, c := range []struct {
		in, str, bump, release string
		pre                    bool
	}{
		{"5.3.1", "5.3.1", "5.4", "5.3.1", false},
		{"5.3.1.b.2", "5.3.1.b.2", "5.4", "5.3.1", true},
		{"5", "5", "6", "5", false},
		{"5.0.a", "5.0.a", "6", "5.0", true},
		{"1.0.0.rc1", "1.0.0.rc1", "1.1", "1.0.0", true},
		{"1.0.0-1", "1.0.0.pre.1", "1.1", "1.0.0", true},
		{"19.0.0.0", "19.0.0.0", "19.0.1", "19.0.0.0", false},
		{"2.3", "2.3", "3", "2.3", false},
		{"0.1.a.2.b", "0.1.a.2.b", "1", "0.1", true},
		{"9.99", "9.99", "10", "9.99", false},
	} {
		v := MustParse(c.in)
		if v.String() != c.str || v.Bump().String() != c.bump || v.Release().String() != c.release || v.Prerelease() != c.pre {
			t.Errorf("%s: %s, bump %s, release %s, pre %v; want %s, %s, %s, %v", c.in, v, v.Bump(), v.Release(), v.Prerelease(),
				c.str, c.bump, c.release, c.pre)
		}
	}
}

// R-GEMS-003: a requirement is met as Gem::Requirement#satisfied_by? meets it; ~> with one, two and three segments.
func TestR_GEMS_003_RequirementsMatchAsRubyGemsMatches(t *testing.T) {
	for _, c := range []struct {
		req, v string
		want   bool
	}{
		{"~> 1.4", "1.4", true},
		{"~> 1.4", "1.5", true},
		{"~> 1.4", "1.9.9", true},
		{"~> 1.4", "2.0", false},
		{"~> 1.4", "1.3", false},
		{"~> 1.4", "1.4.a", false},
		{"~> 1.4.4", "1.4.4", true},
		{"~> 1.4.4", "1.4.5", true},
		{"~> 1.4.4", "1.5.0", false},
		{"~> 1.4.4", "1.4.3", false},
		{"~> 1", "1.0", true},
		{"~> 1", "1.9", true},
		{"~> 1", "2.0", false},
		{"~> 1", "0.9", false},
		{"~> 3.0", "3.0.0.a", false},
		{"~> 3.0", "3.0", true},
		{"~> 3.0", "3.9", true},
		{"~> 3.0", "4.0.a", false},
		{"~> 3.0.a", "3.0.0.a", true},
		{"~> 3.0.a", "3.0.a", true},
		{"~> 3.0.a", "3.0.b", true},
		{"~> 3.0.a", "4.0", false},
		{"~> 3.0.a", "3.9", true},
		{"> 0.a", "0.0.1", true},
		{"> 0.a", "0", true},
		{"> 0.a", "0.a", false},
		{"> 0.a", "0.b", true},
		{"!= 1.0", "1.0", false},
		{"!= 1.0", "1.0.0", false},
		{"!= 1.0", "1.1", true},
		{"= 1.0", "1.0.0", true},
		{"= 1.0", "1.0.0.0", true},
		{"= 1.0", "1.0.1", false},
		{"< 2", "1.9", true},
		{"< 2", "2.0", false},
		{"< 2", "2.0.a", true},
		{"<= 2", "2.0.0", true},
		{"<= 2", "2.0.1", false},
		{">= 1.0.a", "1.0.a", true},
		{">= 1.0.a", "0.9", false},
		{"1.0", "1.0.0", true},
		{"1.0", "1.1", false},
		{"~> 2.0.0.pre", "2.0.0", true},
		{"~> 2.0.0.pre", "2.0.1", true},
		{"~> 2.0.0.pre", "2.1.0", false},
		{"~> 2.0.0.pre", "2.0.0.pre.1", true},
		{"~> 0.0.1", "0.0.1", true},
		{"~> 0.0.1", "0.0.2", true},
		{"~> 0.0.1", "0.1.0", false},
	} {
		r, err := ParseRequirement(c.req, ", ")
		if err != nil {
			t.Fatalf("ParseRequirement(%q): %v", c.req, err)
		}
		if got := r.Satisfied(MustParse(c.v)); got != c.want {
			t.Errorf("%q satisfied by %s = %v, want %v", c.req, c.v, got, c.want)
		}
	}
}

// R-GEMS-003: a requirement is read and written as Gem::Requirement writes it, in a gemspec's text and in a compact index line.
func TestR_GEMS_003_RequirementsAreReadAndWritten(t *testing.T) {
	for _, c := range []struct {
		in, sep, text, line string
		def                 bool
	}{
		{"~> 1.4", ", ", "~> 1.4", "~> 1.4", false},
		{">= 2.0, < 3", ", ", ">= 2.0, < 3", ">= 2.0&< 3", false},
		{"< 4.1.dev&>= 3.2", "&", "< 4.1.dev, >= 3.2", "< 4.1.dev&>= 3.2", false},
		{"  >=  1.0-1 ", ", ", ">= 1.0.pre.1", ">= 1.0.pre.1", false},
		{"1.0", ", ", "= 1.0", "= 1.0", false},
		{"", ", ", ">= 0", ">= 0", true},
		{">= 0", ", ", ">= 0", ">= 0", true},
		{">=0", ", ", ">= 0", ">= 0", true},
	} {
		r, err := ParseRequirement(c.in, c.sep)
		if err != nil {
			t.Fatalf("ParseRequirement(%q): %v", c.in, err)
		}
		if r.String() != c.text || r.Join("&") != c.line || r.IsDefault() != c.def {
			t.Errorf("%q: %q, %q, default %v", c.in, r.String(), r.Join("&"), r.IsDefault())
		}
	}
	for _, bad := range []string{"=> 1.0", "~>", ">= 1.0 extra", "~ 1.0", ">= v1", ">= 1.0,", "= = 1"} {
		if _, err := ParseRequirement(bad, ", "); code(err) != errs.CodeRubyGemsInvalidRequirement {
			t.Errorf("ParseRequirement(%q) = %v", bad, err)
		}
	}
	many := ">= 1" + string(bytes.Repeat([]byte(", >= 1"), MaxConstraints))
	if _, err := ParseRequirement(many, ", "); code(err) != errs.CodeRubyGemsInvalidRequirement {
		t.Errorf("more than %d constraints: %v", MaxConstraints, err)
	}
	if _, err := NewConstraint("=~", MustParse("1")); code(err) != errs.CodeRubyGemsInvalidRequirement {
		t.Errorf("NewConstraint(=~): %v", err)
	}
}

// R-GEMS-025: a requirement's ceiling, by which a gem's required Ruby lies wholly below a line of Ruby: "<" from its version on, "<=" and
// "=" above it, "~>" from its bump on; a pre-release ceiling such as rubygems.org's "< 4.1.dev" is under 4.1.0.
func TestR_GEMS_025_ARequirementsCeilingIsRead(t *testing.T) {
	for _, c := range []struct {
		req, v string
		want   bool
	}{
		{"< 3.0", "3.0.0", true},
		{"< 3.0", "2.7.0", false},
		{"<= 2.7", "2.7.0", false},
		{"<= 2.7", "3.0.0", true},
		{"= 2.6.3", "2.7.0", true},
		{"~> 2.7", "3.0.0", true},
		{"~> 2.7", "2.9.0", false},
		{"~> 2.7.0", "2.8.0", true},
		{"< 4.1.dev, >= 3.2", "4.1.0", true},
		{"< 4.1.dev, >= 3.2", "4.0.0", false},
		{">= 2.5", "9.0.0", false},
		{"!= 3.0.0", "3.0.0", false},
		{"> 2.7", "2.7.0", false},
	} {
		r, err := ParseRequirement(c.req, ", ")
		if err != nil {
			t.Fatalf("ParseRequirement(%q): %v", c.req, err)
		}
		if got := r.Below(MustParse(c.v)); got != c.want {
			t.Errorf("%q below %s = %v, want %v", c.req, c.v, got, c.want)
		}
	}
}

// R-GEMS-003: a platform is read as Gem::Platform reads it; one written as RubyGems writes it is a gem file's platform, every platform of
// rubygems.org's info/nokogiri included.
func TestR_GEMS_003_PlatformsAreReadAsRubyGemsReadsThem(t *testing.T) {
	const none = "\x00" // RubyGems' nil
	for _, c := range []struct {
		in, str, cpu, os, version string
	}{
		{"java", "java", none, "java", none},
		{"x86-mingw32", "x86-mingw32", "x86", "mingw32", none},
		{"x64-mingw32", "x64-mingw32", "x64", "mingw32", none},
		{"x86_64-darwin", "x86_64-darwin", "x86_64", "darwin", none},
		{"arm64-darwin", "arm64-darwin", "arm64", "darwin", none},
		{"x64-mingw-ucrt", "x64-mingw-ucrt", "x64", "mingw", "ucrt"},
		{"x86-linux", "x86-linux", "x86", "linux", none},
		{"x86_64-linux", "x86_64-linux", "x86_64", "linux", none},
		{"x86-mswin32-60", "x86-mswin32-60", "x86", "mswin32", "60"},
		{"aarch64-linux", "aarch64-linux", "aarch64", "linux", none},
		{"arm-linux", "arm-linux", "arm", "linux", none},
		{"x86_64-linux-musl", "x86_64-linux-musl", "x86_64", "linux", "musl"},
		{"x86_64-linux-gnu", "x86_64-linux-gnu", "x86_64", "linux", "gnu"},
		{"arm-linux-musl", "arm-linux-musl", "arm", "linux", "musl"},
		{"arm-linux-gnu", "arm-linux-gnu", "arm", "linux", "gnu"},
		{"aarch64-linux-musl", "aarch64-linux-musl", "aarch64", "linux", "musl"},
		{"aarch64-linux-gnu", "aarch64-linux-gnu", "aarch64", "linux", "gnu"},
		{"x86-mswin32", "x86-mswin32", "x86", "mswin32", none},
		{"x86_64-darwin-19", "x86_64-darwin-19", "x86_64", "darwin", "19"},
		{"jruby", "java", none, "java", none},
		{"i386-mswin32", "x86-mswin32", "x86", "mswin32", none},
		{"mswin32", "x86-mswin32", "x86", "mswin32", none},
		{"i686-linux", "x86-linux", "x86", "linux", none},
		{"universal-darwin-8", "universal-darwin-8", "universal", "darwin", "8"},
		{"powerpc-darwin", "powerpc-darwin", "powerpc", "darwin", none},
		{"x86_64-freebsd-13", "x86_64-freebsd-13", "x86_64", "freebsd", "13"},
		{"sparc-solaris-2.10", "sparc-solaris-2.10", "sparc", "solaris", "2.10"},
		{"x86-openbsd-7.4", "x86-openbsd-7.4", "x86", "openbsd", "7.4"},
		{"universal-java-17", "universal-java-17", "universal", "java", "17"},
		{"x86_64-unknown", "x86_64-unknown", "x86_64", "unknown", none},
		{"foo", "unknown", none, "unknown", none},
		{"dalvik15", "dalvik15", none, "dalvik", "15"},
		{"x86_64-linux-", "x86_64-linux", "x86_64", "linux", none},
		{"universal-dotnet-4.0", "universal-dotnet-4.0", "universal", "dotnet", "4.0"},
		{"x86_64-wasi", "x86_64-wasi", "x86_64", "wasi", none},
		{"mswin64", "mswin64", none, "mswin64", none},
		{"x64-mswin64-140", "x64-mswin64-140", "x64", "mswin64", "140"},
		{"x86_64-openbsd", "x86_64-openbsd", "x86_64", "openbsd", none},
		{"arm-linux-gnueabihf", "arm-linux-gnueabihf", "arm", "linux", "gnueabihf"},
		{"x86-cygwin", "x86-cygwin", "x86", "cygwin", none},
		{"i386-linux-gnu", "x86-linux-gnu", "x86", "linux", "gnu"},
	} {
		p := NewPlatform(c.in)
		cpu, version := p.CPU, p.Version
		if !p.HasCPU {
			cpu = none
		}
		if !p.HasVersion {
			version = none
		}
		if p.String() != c.str || cpu != c.cpu || p.OS != c.os || version != c.version {
			t.Errorf("NewPlatform(%q) = %q %+v; want %q %q %q %q", c.in, p.String(), p, c.str, c.cpu, c.os, c.version)
		}
		_, err := ParsePlatform(c.in)
		if want := c.in == c.str; (err == nil) != want {
			t.Errorf("ParsePlatform(%q) = %v; want ok %v", c.in, err, want)
		}
	}
	if p, err := ParsePlatform(Ruby); err != nil || p.String() != Ruby {
		t.Errorf("ParsePlatform(ruby) = %+v, %v", p, err)
	}
	for _, bad := range []string{"", "x86_64 linux", "x86_64-linux/gnu", "jruby", "i686-linux", "1.0-java", "1.0-darwin", string(bytes.Repeat([]byte("a"), MaxPlatformLength)) + "-linux"} {
		if _, err := ParsePlatform(bad); code(err) != errs.CodeRubyGemsInvalidPlatform {
			t.Errorf("ParsePlatform(%q) = %v", bad, err)
		}
	}
}

// R-GEMS-003: whatever the text, the requirement and version parsers return a value or their refusal and never panic, and what they
// accept they write so that it reads back the same.
func FuzzR_GEMS_003_ParseRequirement(f *testing.F) {
	for _, s := range []string{"~> 1.4", ">= 2.0, < 3", "< 4.1.dev&>= 3.2", "1.0-1", "", "!=1.0.a", "~> 0.0.1.rc1", ">= 0"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, sep := range []string{", ", "&"} {
			r, err := ParseRequirement(s, sep)
			if err != nil {
				if code(err) != errs.CodeRubyGemsInvalidRequirement {
					t.Fatalf("ParseRequirement(%q): %v", s, err)
				}
				continue
			}
			back, err := ParseRequirement(r.Join(sep), sep)
			if err != nil || back.String() != r.String() {
				t.Fatalf("%q: %q reads back as %q, %v", s, r.Join(sep), back, err)
			}
			for _, c := range r {
				_ = c.Satisfied(c.Version) // the matching of any version it read must not panic
				_ = c.Version.SortKey()
			}
		}
		if v, err := Parse(s); err == nil {
			if back, err := Parse(v.String()); err != nil || back != v {
				t.Fatalf("Parse(%q) = %q does not read back: %v", s, v, err)
			}
		}
		_ = NewPlatform(s).String()
	})
}

// R-GEMS-003: for any two versions, the bytewise order of their sort keys is Compare's.
func FuzzR_GEMS_003_TheSortKeyOrdersAsCompare(f *testing.F) {
	f.Add("1.0", "1.0.0")
	f.Add("1.0.0.0.a", "1.0.a.1")
	f.Add("0.a", "0")
	f.Add("1.00.1", "1.0.0.1")
	f.Fuzz(func(t *testing.T, x, y string) {
		a, errA := Parse(x)
		b, errB := Parse(y)
		if errA != nil || errB != nil {
			return
		}
		want, got := Compare(a, b), bytes.Compare(a.SortKey(), b.SortKey())
		if want != 0 && got != want || want == 0 && (got == 0) != (a.String() == b.String()) {
			t.Fatalf("Compare(%s, %s) = %d, keys %d", a, b, want, got)
		}
	})
}
