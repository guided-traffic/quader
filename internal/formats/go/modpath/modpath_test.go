package modpath

import (
	"errors"
	"strings"
	"testing"
)

// TestR_GO_003_AModulePathIsWhatTheGoCommandTakes: a module path is module.CheckPath's, at most 512 bytes.
func TestR_GO_003_AModulePathIsWhatTheGoCommandTakes(t *testing.T) {
	long := "example.com/" + strings.Repeat("a", MaxBytes-len("example.com/"))
	for _, c := range []struct {
		path string
		ok   bool
	}{
		{"golang.org/x/text", true},
		{"github.com/Azure/azure-sdk", true},
		{"git.example.com/acme/lib/v2", true},
		{"gopkg.in/yaml.v3", true},
		{"example.com/lib/v10", true},
		{long, true},
		{long + "a", false},
		{"example/lib", false},             // no dot in the first element
		{"Example.com/lib", false},         // an upper-case host
		{"example.com/lib/v1", false},      // /v1 is no suffix
		{"example.com/lib/v02", false},     // a suffix with a leading zero
		{"example.com/.hidden/lib", false}, // an element that begins with a dot
		{"example.com/lib/", false},
		{"example.com//lib", false},
		{"example.com/lib@v1", false},
		{"", false},
	} {
		err := Check(c.path)
		if (err == nil) != c.ok {
			t.Errorf("Check(%.40q) = %v, want ok %v", c.path, err, c.ok)
		}
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Errorf("Check(%.40q) = %v, not ErrInvalid", c.path, err)
		}
	}
}

// TestR_GO_003_TheCaseEscapeAndItsInverse: a URL and a storage path carry `!` and the lower-case letter for an upper-case one, and one
// path has one form.
func TestR_GO_003_TheCaseEscapeAndItsInverse(t *testing.T) {
	for p, e := range map[string]string{
		"github.com/Azure/azure-sdk": "github.com/!azure/azure-sdk",
		"github.com/BurntSushi/toml": "github.com/!burnt!sushi/toml",
		"golang.org/x/text":          "golang.org/x/text",
		"github.com/Sirupsen/logrus": "github.com/!sirupsen/logrus",
		"github.com/sirupsen/logrus": "github.com/sirupsen/logrus",
		"example.com/lib/v2":         "example.com/lib/v2",
	} {
		got, err := Escape(p)
		if err != nil || got != e {
			t.Errorf("Escape(%q) = %q, %v; want %q", p, got, err, e)
		}
		back, err := Unescape(e)
		if err != nil || back != p {
			t.Errorf("Unescape(%q) = %q, %v; want %q", e, back, err, p)
		}
	}
	for _, e := range []string{"github.com/Azure/azure-sdk", "github.com/!!azure/x", "github.com/azure!", "github.com/!1/x", "example/lib"} {
		if p, err := Unescape(e); !errors.Is(err, ErrInvalid) {
			t.Errorf("Unescape(%q) = %q, %v; want ErrInvalid", e, p, err)
		}
	}
	if _, err := Escape("Example.com/lib"); !errors.Is(err, ErrInvalid) {
		t.Errorf("Escape of an invalid path: %v", err)
	}
	if e, err := EscapeVersion("v1.0.0-RC1"); err != nil || e != "v1.0.0-!r!c1" {
		t.Errorf("EscapeVersion = %q, %v", e, err)
	}
	if v, err := UnescapeVersion("v1.0.0-!r!c1"); err != nil || v != "v1.0.0-RC1" {
		t.Errorf("UnescapeVersion = %q, %v", v, err)
	}
	if _, err := UnescapeVersion("v1.0.0-RC1"); !errors.Is(err, ErrInvalid) {
		t.Errorf("UnescapeVersion of an upper-case letter: %v", err)
	}
}

// TestR_GO_003_TheMajorVersionSuffix: a path splits into its prefix and `/vN` or gopkg.in's `.vN`.
func TestR_GO_003_TheMajorVersionSuffix(t *testing.T) {
	for p, want := range map[string][2]string{
		"example.com/lib":    {"example.com/lib", ""},
		"example.com/lib/v2": {"example.com/lib", "/v2"},
		"gopkg.in/yaml.v3":   {"gopkg.in/yaml", ".v3"},
		"golang.org/x/text":  {"golang.org/x/text", ""},
	} {
		if prefix, major := SplitMajor(p); prefix != want[0] || major != want[1] {
			t.Errorf("SplitMajor(%q) = %q, %q; want %q", p, prefix, major, want)
		}
	}
}

// TestR_GO_003_TheCaseConfusionIsFound: two paths that differ only by case are confused; a path is not confused with itself.
func TestR_GO_003_TheCaseConfusionIsFound(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"github.com/Sirupsen/logrus", "github.com/sirupsen/logrus", true},
		{"github.com/Azure/azure-sdk", "github.com/azure/Azure-SDK", true},
		{"github.com/sirupsen/logrus", "github.com/sirupsen/logrus", false},
		{"github.com/sirupsen/logrus", "github.com/sirupsen/logrus/v2", false},
	} {
		if got := Confused(c.a, c.b); got != c.want {
			t.Errorf("Confused(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// TestR_GO_003_ThePrefixMatchOfGONOSUMDB: a pattern matches a prefix of the path's elements, as GONOSUMDB and GOPRIVATE match.
func TestR_GO_003_ThePrefixMatchOfGONOSUMDB(t *testing.T) {
	for _, c := range []struct {
		globs, path string
		want        bool
	}{
		{"git.example.com/acme", "git.example.com/acme/lib/v2", true},
		{"git.example.com/acme", "git.example.com/acme", true},
		{"git.example.com/acme", "git.example.com/acmex/lib", false},
		{"*.corp.example.com", "git.corp.example.com/team/lib", true},
		{"golang.org/x,git.example.com/acme/", "git.example.com/acme/lib", true},
		{"git.example.com/acme", "github.com/acme/lib", false},
		{"", "github.com/acme/lib", false},
	} {
		if got := MatchPrefix(c.globs, c.path); got != c.want {
			t.Errorf("MatchPrefix(%q, %q) = %v", c.globs, c.path, got)
		}
	}
}
