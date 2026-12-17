package names

import (
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// R-CARGO-004: a crate name follows crates.io's rules, the Cargo Book's list in doc/book/src/reference/registry-index.md
// ("Name restrictions") at the tag rust-1.100.0 of rust-lang/cargo: ASCII only; alphanumeric, - and _; the first character alphabetic;
// at most 64; no reserved name of Windows. Each rule is shown by a name that breaks it alone.
func TestR_CARGO_004_ACrateNameFollowsCratesIosRules(t *testing.T) {
	for _, name := range []string{
		"a", "serde", "Acme_Core", "acme-core", "a1", "A-b_c-9", strings.Repeat("a", 64), "nul1", "com10",
		"console",
	} {
		if err := Valid(name); err != nil {
			t.Errorf("Valid(%q): %v", name, err)
		}
	}
	for name, rule := range map[string]string{
		"":                       "it is empty",
		"1a":                     "first character",
		"_a":                     "first character",
		"-a":                     "first character",
		"a.b":                    "a character other than",
		"a b":                    "a character other than",
		"ä":                      "first character",
		"aä":                     "a character other than",
		strings.Repeat("a", 65):  "longer than 64",
		"Nul":                    "reserved name of Windows",
		"con":                    "reserved name of Windows",
		"COM1":                   "reserved name of Windows",
		"lpt9":                   "reserved name of Windows",
		"aux":                    "reserved name of Windows",
		"a\u202e":                "a character other than",
		"a/b":                    "a character other than",
		"a\x00":                  "a character other than",
		strings.Repeat("ab", 40): "longer than 64",
	} {
		err := Valid(name)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != errs.CodeCargoInvalidName || !strings.Contains(e.Detail, rule) {
			t.Errorf("Valid(%q) = %v, want cargo_invalid_name for %q", name, err, rule)
		}
	}
}

// R-CARGO-004: the canonical name is the name in lower case with - read as _; the index file is the lower-case name in the Book's
// directory of it (registry-index.md, "Index files", tag rust-1.100.0), whose {prefix} keeps the case.
func TestR_CARGO_004_TheCanonicalNameAndTheIndexFile(t *testing.T) {
	for name, want := range map[string]string{"Acme-Core": "acme_core", "acme_core": "acme_core", "ACME-CORE": "acme_core", "a-b-c": "a_b_c"} {
		if got := Canonical(name); got != want {
			t.Errorf("Canonical(%q) = %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"a": "1/a", "ab": "2/ab", "abc": "3/a/abc", "cargo": "ca/rg/cargo", "Acme_Core": "ac/me/acme_core", "MyCrate": "my/cr/mycrate",
		"Abc": "3/a/abc",
	} {
		if got := IndexPath(name); got != want {
			t.Errorf("IndexPath(%q) = %q, want %q", name, got, want)
		}
		if lname, ok := ParseIndexPath(want); !ok || lname != strings.ToLower(name) {
			t.Errorf("ParseIndexPath(%q) = %q %v", want, lname, ok)
		}
	}
	if got := Prefix("MyCrate"); got != "My/Cr" {
		t.Errorf("Prefix(MyCrate) = %q, the Book's {prefix} is My/Cr", got)
	}
	for _, p := range []string{
		"3/L/Log", "3/l/Log", "ab/cd/xyz", "ac/me/Acme_core", "ac/me/acme-core/x", "acme_core", "", "/", "1/ab",
		"2/a", "3/a/bcd", "ac/me/", "../ac/me/acme_core", "1/1", "3/n/nul",
	} {
		if lname, ok := ParseIndexPath(p); ok {
			t.Errorf("ParseIndexPath(%q) = %q, want no index path", p, lname)
		}
	}
	if lname, ok := ParseIndexPath("ac/me/acme-core"); !ok || lname != "acme-core" {
		t.Errorf("the other spelling has its own file: %q %v", lname, ok)
	}
}

// R-CARGO-004 (R-CARGO-002, Q-CARGO-3): a version's .crate is stored at crates/<name>/<name>-<version>.crate, the name in its spelling.
func TestR_CARGO_004_TheCratesStoragePathKeepsItsSpelling(t *testing.T) {
	if got := CratePath("Acme_Core", "0.1.0+b.7"); got != "crates/Acme_Core/Acme_Core-0.1.0+b.7.crate" {
		t.Errorf("CratePath = %q", got)
	}
	for p, want := range map[string][2]string{
		"crates/Acme_Core/Acme_Core-0.1.0+b.7.crate": {"Acme_Core", "0.1.0+b.7"},
		"crates/a-b/a-b-1.0.0-rc.1.crate":            {"a-b", "1.0.0-rc.1"},
		"crates/a/a-1-0.0.0.crate":                   {"", ""},
	} {
		name, version, ok := ParseCratePath(p)
		if want[0] == "" {
			if ok {
				t.Errorf("ParseCratePath(%q) = %q %q", p, name, version)
			}
			continue
		}
		if !ok || name != want[0] || version != want[1] {
			t.Errorf("ParseCratePath(%q) = %q %q %v", p, name, version, ok)
		}
	}
	for _, p := range []string{
		"crates/acme_core/Acme_Core-0.1.0.crate", "crates/a/a-1.0.crate", "crates/a/a-1.0.0.tgz", "files/a/a-1.0.0.crate",
		"crates/a/b/a-1.0.0.crate", "crates/1a/1a-1.0.0.crate", "crates/a/a-v1.0.0.crate",
	} {
		if name, version, ok := ParseCratePath(p); ok {
			t.Errorf("ParseCratePath(%q) = %q %q", p, name, version)
		}
	}
}

// R-CARGO-004: whatever the path, the parsers of index and storage paths never panic, and what they accept is the path they print.
func FuzzR_CARGO_004_ParsePaths(f *testing.F) {
	for _, p := range []string{"ac/me/acme_core", "3/l/log", "crates/a/a-1.0.0.crate", "1/a"} {
		f.Add(p)
	}
	f.Fuzz(func(t *testing.T, p string) {
		if lname, ok := ParseIndexPath(p); ok && IndexPath(lname) != p {
			t.Fatalf("ParseIndexPath(%q) = %q, printed %q", p, lname, IndexPath(lname))
		}
		if name, version, ok := ParseCratePath(p); ok && CratePath(name, version) != p {
			t.Fatalf("ParseCratePath(%q) = %q %q", p, name, version)
		}
	})
}
