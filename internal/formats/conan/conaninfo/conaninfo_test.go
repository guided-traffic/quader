package conaninfo

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// zlibMacos is the conaninfo.txt of ConanCenter's binary 2f813e311fb9c41521c47949c9a19c12f085829b of zlib/1.3.1#cac0f6da…, the
// "content" of its binary search, read on 2026-12-19 (formats/conan.md, "Client behaviour this page relies on").
const zlibMacos = "[settings]\narch=armv8\nbuild_type=Release\ncompiler=apple-clang\ncompiler.version=17\nos=Macos\n[options]\nshared=True\n"

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func detail(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Detail
	}
	return ""
}

// R-CONAN-012: the conaninfo.txt Conan 2.35.0 wrote for acme-links (testdata/README.md) and ConanCenter's of a zlib binary are read
// into their sections, and their SHA-1 is their package ID. Microseconds; 170 and 99 bytes.
func TestR_CONAN_012_ConaninfoGivesItsSectionsAndPackageID(t *testing.T) {
	acme, err := os.ReadFile("testdata/acme-links-conaninfo.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		data              string
		pkgid             string
		settings, options []KV
		requires          []string
	}{
		{
			string(acme), "4291b82e03e20218a2d8c4e9929bc84aa12008a6",
			[]KV{{"arch", "x86_64"}, {"build_type", "Release"}, {"os", "Linux"}},
			[]KV{{"shared", "False"}},
			[]string{"tiny/1.0.0#d78e200565592aad0b494c7530d03965:da39a3ee5e6b4b0d3255bfef95601890afd80709"},
		},
		{
			zlibMacos, "2f813e311fb9c41521c47949c9a19c12f085829b",
			[]KV{{"arch", "armv8"}, {"build_type", "Release"}, {"compiler", "apple-clang"}, {"compiler.version", "17"}, {"os", "Macos"}},
			[]KV{{"shared", "True"}},
			nil,
		},
	} {
		info, err := Parse([]byte(c.data))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(info.Settings(), c.settings) || !reflect.DeepEqual(info.Options(), c.options) ||
			!reflect.DeepEqual(info.Requires(), c.requires) || info.Values("requires") != nil && c.requires != nil {
			t.Errorf("%s: %+v", c.pkgid, info)
		}
		if PackageID([]byte(c.data)) != c.pkgid || CheckPackageID([]byte(c.data), c.pkgid) != nil {
			t.Errorf("%s: package ID %s", c.pkgid, PackageID([]byte(c.data)))
		}
	}
	err = CheckPackageID([]byte(zlibMacos), "4291b82e03e20218a2d8c4e9929bc84aa12008a6")
	if code(err) != errs.CodeConanRevisionMismatch || detail(err) !=
		"conaninfo.txt is not the binary 4291b82e03e20218a2d8c4e9929bc84aa12008a6: its SHA-1 is 2f813e311fb9c41521c47949c9a19c12f085829b." {
		t.Errorf("another binary's conaninfo.txt: %v", err)
	}
	if PackageID(nil) != "da39a3ee5e6b4b0d3255bfef95601890afd80709" {
		t.Error("the package ID of a binary without settings, options and requirements")
	}
}

// R-CONAN-012: a conaninfo.txt is read as Conan's TextINIParse reads it (lines split as splitlines splits them, stripped, comments and
// empty lines left out, the rest of a section's line not read, the last value of a key kept), and what it refuses is refused with the
// line that shows it. Microseconds, and one file of 1 MiB and a byte.
func TestR_CONAN_012_ConaninfoIsReadAsConanReadsIt(t *testing.T) {
	info, err := Parse([]byte("# made by hand\r\n[settings] os\r\n  os = Linux \r\n\r\narch=x86_64\vos=Windows\f[conf]\u2028tools.build:jobs=4\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []KV{{"os", "Windows"}, {"arch", "x86_64"}}; !reflect.DeepEqual(info.Settings(), want) ||
		info.Value("conf", "tools.build:jobs") != "4" || info.Value("settings", "compiler") != "" || info.Values("options") != nil {
		t.Errorf("%+v", info)
	}
	for name, c := range map[string]struct{ text, want string }{
		"a section in upper case": {"[Settings]\nos=Linux\n", `the line "[Settings]" opens no section`},
		"a section of one letter": {"[s]\n", `the line "[s]" opens no section`},
		"a section not closed":    {"[settings\n", "opens no section"},
		"a section of 51 letters": {"[" + strings.Repeat("a", 51) + "]\n", "opens no section"},
		"a section twice":         {"[settings]\n[options]\n[settings]\n", "the section [settings] stands twice"},
		"a line before a section": {"os=Linux\n[settings]\n", `the line "os=Linux" stands before the first section`},
		"not UTF-8":               {"[settings]\nos=\xff\n", "it is not UTF-8"},
		"1 MiB and a byte":        {"[settings]\n" + strings.Repeat("a", MaxBytes-10), "larger than 1048576 bytes"},
	} {
		_, err := Parse([]byte(c.text))
		if code(err) != errs.CodeConanInvalidConaninfo || !strings.Contains(err.Error(), c.want) ||
			!strings.HasPrefix(detail(err), "conaninfo.txt is not one Conan reads: ") {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	if _, err := Parse([]byte("[" + strings.Repeat("a", 50) + "]\n")); err != nil {
		t.Errorf("a section of 50 letters: %v", err)
	}
}
