package manifest

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
)

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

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

// R-CONAN-012: the manifests Conan wrote give their revisions: ConanCenter's zlib/1.3.1 (testdata/README.md) its recipe revision
// cac0f6daea041b0ccf42934163defb20, and the recipe and the binary Conan 2.35.0 made of acme-links (../archive/testdata/README.md)
// theirs. Microseconds; three manifests of 189 to 233 bytes.
func TestR_CONAN_012_AManifestGivesItsRevision(t *testing.T) {
	for _, c := range []struct {
		file, rev string
		pkg       bool
		paths     int
		path, md5 string
	}{
		{"testdata/zlib-1.3.1-conanmanifest.txt", "cac0f6daea041b0ccf42934163defb20", false, 3, "conanfile.py", "373b2b3b570caa67d7fcce21b9d484c1"},
		{
			"../archive/testdata/acme-links/recipe/conanmanifest.txt", "2539693caf64cb10a9da144f2b3e9ef7", false, 4,
			"export_source/include/acme-link.h", "dc0085507f0e9fcc2cbeceb9460151d6",
		},
		{
			"../archive/testdata/acme-links/package/conanmanifest.txt", "e3aa4b350db5cd8d94ebdcc646a9233c", true, 4,
			"conaninfo.txt", "4dc6d52056ced94383dd77a567ed3703",
		},
	} {
		m, err := Parse(read(t, c.file))
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		check := m.CheckRecipeRevision
		if c.pkg {
			check = m.CheckPackageRevision
		}
		if got := m.SummaryHash(); got != c.rev || check(c.rev) != nil {
			t.Errorf("%s: summary %s, want %s", c.file, got, c.rev)
		}
		if sum, ok := m.MD5(c.path); m.Len() != c.paths || len(m.Paths()) != c.paths || !ok || sum != c.md5 {
			t.Errorf("%s: %d paths, %s %q", c.file, m.Len(), c.path, sum)
		}
	}
}

// R-CONAN-012: what Conan's reader reads alike is read alike (lines in any order, empty lines, no final newline, spaces and underscores
// in the time, ": " inside a path), and the revision is checked as Conan computes it: a 32-digit revision is the summary hash, a
// 40-digit one is an scm commit taken as written for a recipe (H-4340) and refused for a binary. Microseconds.
func TestR_CONAN_012_ARevisionIsTheHashOfItsManifest(t *testing.T) {
	const a, b = "0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"
	sorted, err := Parse([]byte("1765284693\nconanfile.py: " + a + "\ninclude/x: y.h: " + b + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"1765284693\n\ninclude/x: y.h: " + b + "\n\nconanfile.py: " + a,
		" 1_765_284_693 \r\nconanfile.py: " + a + "\ninclude/x: y.h: " + b + "\n",
		"-1\nconanfile.py: " + a + "\ninclude/x: y.h: " + b + "\n",
	} {
		m, err := Parse([]byte(text))
		if err != nil || m.SummaryHash() != sorted.SummaryHash() {
			t.Errorf("%q: %v", text, err)
		}
	}
	if sum, ok := sorted.MD5("include/x: y.h"); !ok || sum != b {
		t.Errorf("a path with \": \": %q", sum)
	}
	rev := sorted.SummaryHash()
	for _, c := range []struct {
		rev       string
		pkg       bool
		wantError string
	}{
		{rev, false, ""},
		{rev, true, ""},
		{"0123456789abcdef0123456789abcdef01234567", false, ""},
		{a, false, "The revision " + a + " is not the hash of its manifest, " + rev + "."},
		{a, true, "The package revision " + a + " is not the hash of its manifest, " + rev + "."},
		{"0123456789abcdef0123456789abcdef01234567", true, "is not a package revision"},
		{strings.ToUpper(rev), false, "is not a recipe revision"},
		{rev[:31], false, "is not a recipe revision"},
	} {
		check := sorted.CheckRecipeRevision
		if c.pkg {
			check = sorted.CheckPackageRevision
		}
		err := check(c.rev)
		switch {
		case c.wantError == "" && err != nil:
			t.Errorf("%s: %v", c.rev, err)
		case c.wantError != "" && (code(err) != errs.CodeConanRevisionMismatch || !strings.Contains(err.Error(), c.wantError)):
			t.Errorf("%s (package %v): %v, want %q", c.rev, c.pkg, err, c.wantError)
		}
	}
}

// R-CONAN-012: a manifest Conan cannot have written is refused with the line that shows it: the time, a line's form, its MD5, a path
// Conan's walk of a folder never writes, a file Conan never lists, a path twice, and the bounds of 16 MiB and 100,000 lines (declared
// sizes, about 16 MiB of memory once). Milliseconds.
func TestR_CONAN_012_AManifestConanDoesNotWriteIsRefused(t *testing.T) {
	const sum = "0123456789abcdef0123456789abcdef"
	for name, c := range map[string]struct {
		text, want string
	}{
		"empty":                  {"", `its first line "" is not the time`},
		"a time of letters":      {"today\nconanfile.py: " + sum, `its first line "today" is not the time`},
		"a time of two signs":    {"--1\n", "is not the time"},
		"a time of a trailing _": {"1_\n", "is not the time"},
		"no separator":           {"1\nconanfile.py " + sum, `line 2 is not a path, ": " and an MD5`},
		"an upper-case MD5":      {"1\nconanfile.py: " + strings.ToUpper(sum), "which is no MD5 in lower-case hexadecimal"},
		"a short MD5":            {"1\nconanfile.py: " + sum[:31], "which is no MD5"},
		"a line ended by CR":     {"1\r\nconanfile.py: " + sum + "\r\n", "which is no MD5"},
		"an absolute path":       {"1\n/etc/passwd: " + sum, `line 2 names the path "/etc/passwd"`},
		"a path through ..":      {"1\ninclude/../../x: " + sum, "which Conan does not write"},
		"a path with .":          {"1\n./x: " + sum, "which Conan does not write"},
		"an empty segment":       {"1\ninclude//x: " + sum, "which Conan does not write"},
		"a trailing slash":       {"1\ninclude/: " + sum, "which Conan does not write"},
		"a backslash":            {"1\ninclude\\x: " + sum, "which Conan does not write"},
		"a NUL":                  {"1\nx\x00y: " + sum, "which Conan does not write"},
		"no path":                {"1\n: " + sum, "which Conan does not write"},
		"the manifest itself":    {"1\nconanmanifest.txt: " + sum, "names conanmanifest.txt, which Conan never lists"},
		"an archive":             {"1\nconan_package.tzst: " + sum, "names conan_package.tzst, which Conan never lists"},
		"a path twice":           {"1\na: " + sum + "\na: " + sum, `it names "a" twice`},
		"not UTF-8":              {"1\n\xff: " + sum, "it is not UTF-8"},
		"100,001 lines":          {"1" + strings.Repeat("\n", MaxLines+1), "it has more than 100000 lines"},
		"16 MiB and a byte":      {"1\n" + strings.Repeat("a", MaxBytes-1), "larger than 16777216 bytes"},
	} {
		_, err := Parse([]byte(c.text))
		if code(err) != errs.CodeConanInvalidManifest || !strings.Contains(err.Error(), c.want) ||
			!strings.HasPrefix(detail(err), "The manifest is not one Conan writes: ") {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	if _, err := Parse([]byte("1" + strings.Repeat("\n", MaxLines))); err != nil {
		t.Errorf("100,000 lines: %v", err)
	}
	if _, err := Parse([]byte("1\nlib/libz.so.1: " + sum + "\nshare/man/man3/IO::Handle.3pm: " + sum + "\nü/ß: " + sum)); err != nil {
		t.Errorf("paths Conan writes: %v", err)
	}
}

// R-CONAN-012, R-CUR-034: a manifest of 2 MB of line feeds is refused by the count of its lines, before anything is allocated per line,
// and a remote's download names the bound as Quader's own. Milliseconds; the 2 MB are made here.
func TestR_CONAN_012_TooManyLinesAreCountedBeforeTheyAreTakenApart(t *testing.T) {
	data := append([]byte("1"), bytes.Repeat([]byte("\n"), 2_000_000)...)
	var err error
	used := crafted.Allocated(func() { _, err = Parse(data) })
	if code(err) != errs.CodeConanInvalidManifest || !strings.Contains(detail(err), "it has more than 100000 lines") {
		t.Fatalf("%v, want 400 conan_invalid_manifest", err)
	}
	if used > 2*uint64(len(data)) {
		t.Errorf("Parse allocated %d bytes to refuse %d", used, len(data))
	}
	if b, ok := errs.BoundOf(err); !ok || b != (errs.Bound{Key: errs.BoundUpstreamDocumentLines, Limit: MaxLines, Value: 2_000_000}) {
		t.Errorf("the bound %+v (%t)", b, ok)
	}
}
