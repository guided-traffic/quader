package names

import (
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
)

// R-GEMS-003: a gem name follows Gem::SpecificationPolicy#validate_name, with Quader's bound of 128 characters.
func TestR_GEMS_003_NamesFollowRubyGemsRules(t *testing.T) {
	for _, ok := range []string{"rack", "Acme_Tools", "acme-tools", "a", "1a", "a.b", "rails4", "0x", strings.Repeat("a", MaxLength)} {
		if err := Valid(ok); err != nil {
			t.Errorf("Valid(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"", "1", "12.3", ".a", "-a", "_a", "a b", "a/b", "ä", "a+b", "a:b", "a,b", "a&b", strings.Repeat("a", MaxLength+1)} {
		var e *errs.Error
		if err := Valid(bad); !errors.As(err, &e) || e.Code != errs.CodeRubyGemsInvalidName {
			t.Errorf("Valid(%q) = %v", bad, err)
		}
	}
	if Fold("Rack") != Fold("rack") || Fold("Acme_Tools") != "acme_tools" {
		t.Error("Fold does not fold case")
	}
}

// R-GEMS-002: a file's full name and its paths are written as RubyGems writes them and read back, each path as one file.
func TestR_GEMS_002_FullNamesAndPathsAreWrittenAndRead(t *testing.T) {
	rack := Full{Name: "rack", Version: gemver.MustParse("3.2.9"), Platform: gemver.Ruby}
	noko := Full{Name: "nokogiri", Version: gemver.MustParse("1.19.7"), Platform: "x86_64-linux-gnu"}
	for _, c := range []struct {
		f         Full
		full, gem string
	}{
		{rack, "rack-3.2.9", "gems/rack-3.2.9.gem"},
		{noko, "nokogiri-1.19.7-x86_64-linux-gnu", "gems/nokogiri-1.19.7-x86_64-linux-gnu.gem"},
		{Full{Name: "a", Version: gemver.MustParse("1.0-1")}, "a-1.0.pre.1", "gems/a-1.0.pre.1.gem"},
	} {
		if c.f.String() != c.full || GemPath(c.f) != c.gem || SpecPath(c.f) != "quick/Marshal.4.8/"+c.full+".gemspec.rz" {
			t.Errorf("%+v: %q %q %q", c.f, c.f.String(), GemPath(c.f), SpecPath(c.f))
		}
		if got, ok := ParseGemPath(c.gem); !ok || got.String() != c.full {
			t.Errorf("ParseGemPath(%q) = %v", c.gem, got)
		}
		if got, ok := ParseSpecPath(SpecPath(c.f)); !ok || got.String() != c.full {
			t.Errorf("ParseSpecPath(%q) = %v", SpecPath(c.f), got)
		}
	}
	for _, bad := range []string{
		"gems/rack.gem", "gems/rack-3.2.9", "gems/rack-3.2.9.gem/x", "gems/x/rack-3.2.9.gem", "gems/rack-1.0-1x.gem", "gems/rack-1.0-ruby.gem",
		"gems/.rack-1.0.gem", "other/rack-1.0.gem", "quick/Marshal.4.8/x.rz", "gems/rack-v1.gem",
	} {
		if got, ok := ParseGemPath(bad); ok {
			t.Errorf("ParseGemPath(%q) = %+v", bad, got)
		}
	}
	if name, ok := ParseInfoPath("info/Acme_Tools"); !ok || name != "Acme_Tools" || InfoPath(name) != "info/Acme_Tools" {
		t.Errorf("ParseInfoPath(info/Acme_Tools) = %q %v", name, ok)
	}
	for _, bad := range []string{"info/.bad", "info/", "info/a/b", "versions", "info/a b"} {
		if name, ok := ParseInfoPath(bad); ok {
			t.Errorf("ParseInfoPath(%q) = %q", bad, name)
		}
	}
}

// R-GEMS-003: the last part of a file name is a platform of today, a content address of 8 to 64 lower-case hexadecimal digits, a platform
// in a spelling of its own none of whose parts begins with a digit, or a Windows platform with the Ruby versions it was built for. What
// is none of these leaves no file of the gem: no gem file's name, or another gem's, such as version 17 of rack-1.0-java.
func TestR_GEMS_003_TheLastPartOfAFileName(t *testing.T) {
	digits := strings.Repeat("0123456789abcdef", 4)
	for _, part := range []string{
		"6a6bdd36", "0123456789ab", digits, "20261224",
		"mswin32", "i386-mingw32", "jruby", "i686-linux", "x86_64-darwin10.7.0", "x86_64-netbsd", "universal-hpux", "Ruby",
		"x86-mingw32-1.9.1", "x86-mswin32-1.8", "x64-mingw32-2.0.0", "x64-mingw-ucrt-3.2", "x64-mingw-ucrt-3.2-3.2.2",
	} {
		for _, p := range []string{"gems/rack-1.0-" + part + ".gem", "quick/Marshal.4.8/rack-1.0-" + part + ".gemspec.rz"} {
			parse := ParseGemPath
			if strings.HasPrefix(p, "quick/") {
				parse = ParseSpecPath
			}
			if got, ok := parse(p); !ok || got.Name != "rack" || got.Version.String() != "1.0" || got.Platform != part || ReadsBack(got) != nil {
				t.Errorf("%s reads as %+v, %v", p, got, ok)
			}
		}
		if hexed := strings.Trim(part, "0123456789abcdef") == ""; Address(part) != hexed {
			t.Errorf("Address(%q) = %v", part, !hexed)
		}
	}
	for _, part := range []string{
		"6a6bdd3", "6A6BDD36", digits + "0", "universal-rubinius-1.2", "java-17", "1.1.1", "universal-.net", "linux-", "a--b", "a_b+c",
		"x86-mingw32-1.9.1-2.0-2.1", "x86-mingw32-19-", "x64-mingw-ucrt-3.2.rc1", "x86_64-linux-3.2.0", strings.Repeat("a", gemver.MaxPlatformLength+1),
	} {
		if got, _ := ParseFull("rack-1.0-" + part); got.Name == "rack" {
			t.Errorf("rack-1.0-%s reads as %+v", part, got)
		}
		if Address(part) {
			t.Errorf("Address(%q)", part)
		}
	}
}

// R-GEMS-002: a full name has one reading, the shortest name whose rest is a version and a last part.
func TestR_GEMS_002_AFullNameHasOneReading(t *testing.T) {
	for _, c := range []struct{ full, name, version, platform string }{
		{"sorbet-static-0.5.1-universal-darwin-20", "sorbet-static", "0.5.1", "universal-darwin-20"},
		{"x-1.0-x86_64-darwin-19", "x", "1.0", "x86_64-darwin-19"},
		{"oldgem-0.9.1-x86-mswin32-60", "oldgem", "0.9.1", "x86-mswin32-60"},
		{"nokogiri-1.19.7-x86_64-linux-gnu", "nokogiri", "1.19.7", "x86_64-linux-gnu"},
		{"foo-2-1.0", "foo-2", "1.0", gemver.Ruby},
		{"foo-2-1.0-java", "foo-2", "1.0", "java"},
		{"http-2-next-1.0.3", "http-2-next", "1.0.3", gemver.Ruby},
		{"a-1.0-1.0-java", "a-1.0", "1.0", "java"},
		{"jruby-jars-9.4.0", "jruby-jars", "9.4.0", gemver.Ruby},
		{"mswin32-tools-1.0", "mswin32-tools", "1.0", gemver.Ruby},
		{"foo-2-deadbeef-1.0", "foo-2-deadbeef", "1.0", gemver.Ruby},
		{"shopify-proxy-2-jit-3.6.5-aarch64-linux-musl", "shopify-proxy-2-jit", "3.6.5", "aarch64-linux-musl"},
		{"foo-1.0-20261224", "foo", "1.0", "20261224"},
	} {
		got, ok := ParseFull(c.full)
		if !ok || got.Name != c.name || got.Version.String() != c.version || got.Platform != c.platform {
			t.Errorf("ParseFull(%q) = %+v, %v", c.full, got, ok)
		}
		if err := ReadsBack(got); err != nil {
			t.Errorf("ReadsBack(%q) = %v", c.full, err)
		}
	}
}

// R-GEMS-003: a gem whose own full name reads as another gem's is refused with the way its file name reads.
func TestR_GEMS_003_AFileNameThatReadsAsAnotherGemsIsRefused(t *testing.T) {
	for _, c := range []struct {
		f    Full
		says string
	}{
		{
			Full{Name: "foo-1.0-universal-darwin", Version: gemver.MustParse("20")},
			"foo-1.0-universal-darwin-20.gem reads as version 1.0 of the gem foo for the platform universal-darwin-20",
		},
		{Full{Name: "foo-1.0", Version: gemver.MustParse("20261224")}, "foo-1.0-20261224.gem reads as version 1.0 of the gem foo with the content address 20261224"},
		{Full{Name: ".foo", Version: gemver.MustParse("1.0")}, ".foo-1.0.gem reads as no gem file's name"},
	} {
		var e *errs.Error
		if err := ReadsBack(c.f); !errors.As(err, &e) || e.Code != errs.CodeRubyGemsInvalidName || !strings.Contains(e.Detail, c.says) {
			t.Errorf("ReadsBack(%s) = %v", c.f, err)
		}
	}
}

// R-GEMS-002: whatever the path, the parsers never panic, and what they read is written back as the path and reads as itself.
func FuzzR_GEMS_002_ParsePaths(f *testing.F) {
	for _, p := range []string{
		"gems/rack-3.2.9.gem", "quick/Marshal.4.8/a-1.0-1.0-java.gemspec.rz", "info/rack", "gems/a--1.gem",
		"gems/sorbet-static-0.5.1-universal-darwin-20.gem", "gems/rack-1.0-6a6bdd36.gem", "gems/rack-1.0-i386-mingw32.gem",
		"quick/Marshal.4.8/rack-1.0-x64-mingw-ucrt-3.2-3.2.2.gemspec.rz",
	} {
		f.Add(p)
	}
	f.Fuzz(func(t *testing.T, p string) {
		if full, ok := ParseGemPath(p); ok {
			if GemPath(full) != p || ReadsBack(full) != nil {
				t.Fatalf("ParseGemPath(%q) read %+v, written %q", p, full, GemPath(full))
			}
		}
		if full, ok := ParseSpecPath(p); ok {
			if SpecPath(full) != p || ReadsBack(full) != nil {
				t.Fatalf("ParseSpecPath(%q) read %+v, written %q", p, full, SpecPath(full))
			}
		}
		if name, ok := ParseInfoPath(p); ok && (InfoPath(name) != p || Valid(name) != nil) {
			t.Fatalf("ParseInfoPath(%q) = %q", p, name)
		}
	})
}
