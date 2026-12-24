package recipe

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func read(t *testing.T, name string) *Facts {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	f, err := Read(data)
	if err != nil {
		t.Fatalf("Read(%s): %v", name, err)
	}
	return f
}

func TestR_CONAN_027_ARecipeGivesItsFacts(t *testing.T) {
	// The zlib recipe of the conan-center-index project at the revision cac0f6da… (MIT), as ConanCenter serves it.
	got := read(t, "zlib-1.3.1-conanfile.py")
	want := &Facts{
		RequiredConanVersion: ">=1.53.0",
		Name:                 "zlib",
		PackageType:          "library",
		URL:                  "https://github.com/conan-io/conan-center-index",
		Homepage:             "https://zlib.net",
		License:              []string{"Zlib"},
		Description: "A Massively Spiffy Yet Delicately Unobtrusive Compression Library " +
			"(Also Free, Not to Mention Unencumbered by Patents)",
		Topics:   []string{"zlib", "compression"},
		Settings: []string{"os", "arch", "compiler", "build_type"},
		Options: []Option{
			{Name: "shared", Values: []string{"True", "False"}},
			{Name: "fPIC", Values: []string{"True", "False"}},
		},
		DefaultOptions: []Default{{Name: "shared", Value: "False"}, {Name: "fPIC", Value: "True"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("facts:\n got %+v\nwant %+v", got, want)
	}
}

func TestR_CONAN_027_ARecipeIsReadAsWrittenNeverRun(t *testing.T) {
	got := read(t, "acme-facts-conanfile.py")
	want := &Facts{
		RequiredConanVersion: ">=2.0",
		Name:                 "acme",
		Version:              "1.0.0",
		License:              []string{"MIT", "BSD-3-Clause"},
		Author:               `Acme \ Builders`,
		URL:                  "https://example.com/acme",
		Homepage:             "https://example.com/{acme}",
		Description:          "A library of tiny things (ééA)",
		PackageType:          "library",
		Options: []Option{
			{Name: "shared", Values: []string{"True", "False"}},
			{Name: "level", Values: []string{"1", "-2", "None", "ANY"}},
			{Name: "with_zlib", Values: []string{"True", "False"}},
		},
		DefaultOptions: []Default{
			{Name: "shared", Value: "False"},
			{Name: "level", Value: "-2"},
			{Name: "*:shared", Value: "True"},
			{Name: "with_zlib", Value: "True"},
		},
		Deprecated:  true,
		Replacement: "acme-ng",
		Requirements: []Requirement{
			{Requires, "zlib/[>=1.2.11 <2]"},
			{Requires, "openssl/3.0.0"},
			{TestRequires, "gtest/1.14.0"},
			{ToolRequires, "cmake/[>=3.20]"},
			{Requires, "fmt/10.2.1"},
			{Requires, "spdlog/1.14.1"},
			{Requires, "zlib/1.3.1"},
			{ToolRequires, "ninja/1.12.1"},
			{TestRequires, "catch2/3.5.0"},
			{BuildRequires, "make/4.4"},
		},
	}
	// Left out, as computed: topics changed by +=, settings assigned again under a condition, build_requires read from a file, the
	// requirements of an f-string with a field, a variable, None, bytes, a method's result and a keyword. Not the recipe's: the class
	// _Base and a second class, a module's version, a method's local name.
	if !reflect.DeepEqual(got, want) {
		t.Errorf("facts:\n got %+v\nwant %+v", got, want)
	}
}

func TestR_CONAN_027_StringsOfEveryFormAreRead(t *testing.T) {
	for _, c := range []struct {
		name, literal string
		want          string // "" for a value left out
	}{
		{"single quotes", `'a'`, "a"},
		{"double quotes", `"a"`, "a"},
		{"triple single quotes across lines", "'''a\nb'''", "a\nb"},
		{"triple double quotes with a quote inside", `"""a"b"""`, `a"b`},
		{"raw keeps a backslash", `r"a\nb"`, `a\nb`},
		{"raw keeps an escaped quote", `r"a\"b"`, `a\"b`},
		{"upper-case prefixes", `RB"x" if 0 else U"a"`, ""},
		{"a unicode prefix", `U"a"`, "a"},
		{"escapes", `"\t\x41\101\u00e9\U0001F600\q"`, "\tAAé😀\\q"},
		{"a line continued in a string", "\"a\\\nb\"", "ab"},
		{"a named character is not known to the reader", `"\N{BULLET}"`, ""},
		{"strings side by side", `"a" 'b' """c"""`, "abc"},
		{"an f-string without a field", `f"a{{b}}"`, "a{b}"},
		{"a raw f-string", `rf"a\{{b}}"`, `a\{b}`},
		{"an f-string with a field", `f"a{b}"`, ""},
		{"an f-string with a nested quote", `f"a{x["k"]:>{w}}"`, ""},
		{"an f-string beside a string", `"a" f"{b}"`, ""},
		{"a t-string", `t"a"`, ""},
		{"bytes", `b"a"`, ""},
		{"bytes beside a string", `b"a" "b"`, ""},
		{"a call on a string", `"a".upper()`, ""},
		{"a sum", `"a" + "b"`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := "from conan import ConanFile\nclass P(ConanFile):\n    name = " + c.literal + "\n"
			f, err := Read([]byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if f.Name != c.want {
				t.Errorf("name = %q, want %q", f.Name, c.want)
			}
		})
	}
}

func TestR_CONAN_027_TheRecipesClassIsFoundAsConanFindsIt(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"a dotted base", "import conan\nclass P(conan.ConanFile):\n    name = \"p\"\n", "p"},
		{"several bases", "class P(Mixin, ConanFile, metaclass=M):\n    name = \"p\"\n", "p"},
		{"a body on the class's line", "class P(ConanFile): name = \"p\"; version = \"1\"\n", "p"},
		{"indentation by tabs", "class P(ConanFile):\n\tname = \"p\"\n\tdef f(self):\n\t\tname = \"q\"\n", "p"},
		{"the last assignment", "class P(ConanFile):\n    name = \"p\"\n    name = \"q\"\n", "q"},
		{"an annotated assignment", "class P(ConanFile):\n    name: str = \"p\"\n", "p"},
		{"a chained assignment", "class P(ConanFile):\n    name = version = \"p\"\n", "p"},
		{"a computed one clears", "class P(ConanFile):\n    name = \"p\"\n    name = compute()\n", ""},
		{"unpacking clears", "class P(ConanFile):\n    name = \"p\"\n    name, version = \"q\", \"1\"\n", ""},
		{"a class named with _", "class _P(ConanFile):\n    name = \"p\"\n", ""},
		{"a class of another base", "class P(ConanFileBase):\n    name = \"p\"\n", ""},
		{"match as a name", "class P(ConanFile):\n    match = 1\n    name = \"p\"\n", "p"},
		{"a nested class", "class P(ConanFile):\n    class Q:\n        name = \"q\"\n    name = \"p\"\n", "p"},
		{"a byte-order mark", "\ufeffclass P(ConanFile):\n    name = \"p\"\n", "p"},
		{"Windows line ends", "class P(ConanFile):\r\n    name = (\"p\"\r\n        \"q\")\r\n", "pq"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := Read([]byte(c.src))
			if err != nil {
				t.Fatal(err)
			}
			if f.Name != c.want {
				t.Errorf("name = %q, want %q", f.Name, c.want)
			}
		})
	}
	f, err := Read([]byte("class P(ConanFile):\n    deprecated = True\n"))
	if err != nil || !f.Deprecated || f.Replacement != "" {
		t.Errorf("deprecated = True: %+v, %v", f, err)
	}
	f, err = Read([]byte("class P(ConanFile):\n    deprecated = False\n    license = (\"MIT\", 1)\n    options = {\"a\": \"ANY\"}\n"))
	if err != nil || f.Deprecated || f.License != nil || f.Options != nil {
		t.Errorf("deprecated = False, a license with a number, options not a dict of lists: %+v, %v", f, err)
	}
}

// Strings side by side up to the reader's bound of tokens, about 1 MiB of recipe, are joined in linear time: appending each string to the
// value took 2.3 s on this recipe, the linear form takes about 13 ms.
func TestR_CONAN_027_StringsSideBySideAtTheBoundAreJoinedInLinearTime(t *testing.T) {
	const n, word = 65_000, "abcdefghijkl"
	src := "from conan import ConanFile\n\nclass R(ConanFile):\n    description = (" + strings.Repeat(" \""+word+"\"", n) + ")\n"
	f, err := Read([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Repeat(word, n); f.Description != want {
		t.Fatalf("the description has %d bytes, want %d", len(f.Description), len(want))
	}
}

// emptyLines are recipes whose class has a line of nothing but white space and a backslash before an empty line, or before the file's end:
// a line Python takes for a blank one.
func emptyLines() map[string]string {
	const class = "class P(ConanFile):\n"
	return map[string]string{
		"the body's first line":          class + "    \\\n\n    name = \"p\"\n    version = \"1\"\n",
		"deeper than the body it opens":  class + "        \\\n\n    name = \"p\"\n    version = \"1\"\n",
		"between two attributes":         class + "    name = \"p\"\n    \\\n\n    version = \"1\"\n",
		"two backslashes":                class + "    name = \"p\"\n    \\\n  \\\n\n    version = \"1\"\n",
		"a comment after the backslash":  class + "    name = \"p\"\n    \\\n    # c\n    version = \"1\"\n",
		"Windows line ends":              class + "    name = \"p\"\r\n    \\\r\n\r\n    version = \"1\"\r\n",
		"the file's end":                 class + "    name = \"p\"\n    version = \"1\"\n    \\\n",
		"the file's end after an indent": class + "    name = \"p\"\n    version = \"1\"\n    \\\n    ",
		"without an indentation":         class + "    name = \"p\"\n\\\n\n    version = \"1\"\n",
	}
}

func TestR_CONAN_027_AnEmptyContinuationLineIsABlankLine(t *testing.T) {
	for name, src := range emptyLines() {
		t.Run(name, func(t *testing.T) {
			f, err := Read([]byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if f.Name != "p" || f.Version != "1" {
				t.Errorf("name = %q, version = %q, want p and 1", f.Name, f.Version)
			}
		})
	}
}

// Whatever the bytes, the reader gives facts or one of its two errors.
func FuzzR_CONAN_027_Read(f *testing.F) {
	for _, src := range emptyLines() {
		f.Add([]byte(src))
	}
	for _, name := range []string{"zlib-1.3.1-conanfile.py", "acme-facts-conanfile.py"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		facts, err := Read(data)
		if (facts == nil) != (errors.Is(err, ErrTooLarge) || errors.Is(err, ErrSyntax)) {
			t.Errorf("Read = %+v, %v", facts, err)
		}
	})
}

func TestR_CONAN_027_TheReaderIsBounded(t *testing.T) {
	for _, c := range []struct {
		name string
		src  string
		want error
	}{
		{"past 1 MiB", "#" + strings.Repeat("a", MaxBytes), ErrTooLarge},
		{"a statement of too many tokens", "x = [" + strings.Repeat("1,", maxLineTokens) + "]\n", ErrTooLarge},
		{"too many brackets", "x = " + strings.Repeat("(", maxBrackets+1) + strings.Repeat(")", maxBrackets+1) + "\n", ErrSyntax},
		{"a string not closed", "name = \"acme\n", ErrSyntax},
		{"a triple-quoted string not closed", "name = '''acme\n", ErrSyntax},
		{"a bracket not closed", "name = (\"acme\"\n", ErrSyntax},
		{"a bracket closing another", "name = (\"acme\"]\n", ErrSyntax},
		{"an f-string's field not closed", "name = f\"{acme\"\n", ErrSyntax},
		{"a single closing brace in an f-string", "name = f\"a}\"\n", ErrSyntax},
		{"a backslash not at a line's end", "name = \\ \"acme\"\n", ErrSyntax},
		{"not UTF-8", "name = \"\xff\"\n", ErrSyntax},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Read([]byte(c.src)); !errors.Is(err, c.want) {
				t.Errorf("Read = %v, want %v", err, c.want)
			}
		})
	}
	src := "x = " + strings.Repeat("(", maxBrackets) + strings.Repeat(")", maxBrackets) + "\nrequired_conan_version = \">=2\"\n"
	if f, err := Read([]byte(src)); err != nil || f.RequiredConanVersion != ">=2" {
		t.Errorf("%d brackets: %+v, %v", maxBrackets, f, err)
	}
}
