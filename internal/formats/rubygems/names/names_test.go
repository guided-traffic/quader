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

// R-GEMS-002: a file's full name and its paths are written as RubyGems writes them and read back, every reading of an ambiguous one.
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
		if got := ParseGemPath(c.gem); len(got) != 1 || got[0].String() != c.full {
			t.Errorf("ParseGemPath(%q) = %v", c.gem, got)
		}
		if got := ParseSpecPath(SpecPath(c.f)); len(got) != 1 || got[0].String() != c.full {
			t.Errorf("ParseSpecPath(%q) = %v", SpecPath(c.f), got)
		}
	}
	two := ParseFull("a-1.0-1.0-java")
	if len(two) != 2 || two[0].Name != "a-1.0" || two[0].Platform != "java" || two[1].Name != "a" || two[1].Platform != "1.0-java" {
		t.Errorf("ParseFull(a-1.0-1.0-java) = %+v", two)
	}
	if got := ParseFull("foo-2-1.0"); len(got) != 1 || got[0].Name != "foo-2" || !got[0].IsRuby() {
		t.Errorf("ParseFull(foo-2-1.0) = %+v", got)
	}
	for _, bad := range []string{
		"gems/rack.gem", "gems/rack-3.2.9", "gems/rack-3.2.9.gem/x", "gems/x/rack-3.2.9.gem", "gems/rack-1.0-1x.gem", "gems/rack-1.0-ruby.gem",
		"gems/rack-1.0-i686-linux.gem", "gems/.rack-1.0.gem", "other/rack-1.0.gem", "quick/Marshal.4.8/x.rz", "gems/rack-v1.gem",
	} {
		if got := ParseGemPath(bad); len(got) != 0 {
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

// R-GEMS-002: whatever the path, the parsers never panic, and every reading they return is written back as the path they read.
func FuzzR_GEMS_002_ParsePaths(f *testing.F) {
	for _, p := range []string{"gems/rack-3.2.9.gem", "quick/Marshal.4.8/a-1.0-1.0-java.gemspec.rz", "info/rack", "gems/a--1.gem"} {
		f.Add(p)
	}
	f.Fuzz(func(t *testing.T, p string) {
		for _, full := range ParseGemPath(p) {
			if GemPath(full) != p {
				t.Fatalf("ParseGemPath(%q) read %+v, written %q", p, full, GemPath(full))
			}
		}
		for _, full := range ParseSpecPath(p) {
			if SpecPath(full) != p {
				t.Fatalf("ParseSpecPath(%q) read %+v, written %q", p, full, SpecPath(full))
			}
		}
		if name, ok := ParseInfoPath(p); ok && (InfoPath(name) != p || Valid(name) != nil) {
			t.Fatalf("ParseInfoPath(%q) = %q", p, name)
		}
	})
}
