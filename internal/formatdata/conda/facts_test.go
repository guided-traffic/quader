package conda

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
)

// fileRecord is the stored record of a package file of acme 1.0 that depends on depends.
func fileRecord(t *testing.T, build string, depends ...string) []byte {
	t.Helper()
	if depends == nil {
		depends = []string{}
	}
	b, err := json.Marshal(map[string]any{
		"name": "acme", "version": "1.0", "build": build, "build_number": 0, "subdir": "linux-64", "depends": depends,
		"md5": strings.Repeat("0", 32), "sha256": strings.Repeat("0", 64), "size": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_VULN_038_ACondaVersionDeclaresThePythonOfItsFiles: the runtime a conda version declares is the python its live files depend on,
// each alternative of each file a PEP 440 need (R-CONDA-023): a range as written, "3.10.*" as "==3.10.*", a bare "3.10" as "==3.10";
// parentheses as their alternatives, a pattern as what its versions start with; a file that runs on any Python, a spec that is not read
// and one the table cannot keep whole declare nothing for the whole version. Literals, microseconds.
func TestR_VULN_038_ACondaVersionDeclaresThePythonOfItsFiles(t *testing.T) {
	python := func(ss ...string) []runtimes.Need {
		var out []runtimes.Need
		for _, s := range ss {
			out = append(out, runtimes.Need{Product: "python", Declared: s})
		}
		return out
	}
	cases := []struct {
		name  string
		files [][]string
		want  []runtimes.Need
	}{
		{"a range", [][]string{{"python >=3.10,<3.11.0a0", "numpy"}}, python(">=3.10,<3.11.0a0")},
		{"a prefix with its build", [][]string{{"python 3.12.* *_cpython"}}, python("==3.12.*")},
		{"alternatives", [][]string{{"python 3.9|>=3.11,!=3.12.*"}}, python("==3.9", ">=3.11,!=3.12.*")},
		{
			"one need per build",
			[][]string{{"python >=3.10,<3.11.0a0"}, {"python >=3.11,<3.12.0a0"}, {"python >=3.10,<3.11.0a0"}},
			python(">=3.10,<3.11.0a0", ">=3.11,<3.12.0a0"),
		},
		{"compatible", [][]string{{"python ~=3.10.2"}}, python("~=3.10.2")},
		{"any python", [][]string{{"python"}}, nil},
		{"no python", [][]string{{"numpy >=1.26"}}, nil},
		{"a file on any python", [][]string{{"python >=3.10"}, {"libgcc"}}, nil},
		{"a pattern", [][]string{{"python 3.*.1,!=3.9.1"}}, python("==3.*,!=3.9.1")},
		{"a pattern without a start", [][]string{{"python *.1"}}, nil},
		{"parentheses", [][]string{{"python (3.9.*|>=3.11),!=3.12.0"}}, python("==3.9.*,!=3.12.0", ">=3.11,!=3.12.0")},
		{"more alternatives than the table keeps", [][]string{{"python (3|4),(3|4),(3|4),(3|4),(3|4)"}}, nil},
		{"an alternative longer than the table keeps", [][]string{{"python " + strings.Repeat("3*,", 60) + "3*"}}, nil},
		{"a build after the version", [][]string{{"python =3.10.*=*_cpython"}}, python("==3.10.*")},
		{"a spec that is not read", [][]string{{"python (>=3.8"}}, nil},
	}
	for _, c := range cases {
		var recs [][]byte
		for i, deps := range c.files {
			recs = append(recs, fileRecord(t, "h"+string(rune('0'+i)), deps...))
		}
		if got := Runtimes(recs); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestR_API_086_ACondaVersionDependsOnItsFilesDepends: the dependencies of a conda version are the names and version parts of its files'
// depends, each once, the build dropped; a virtual package is no row. Literals, microseconds.
func TestR_API_086_ACondaVersionDependsOnItsFilesDepends(t *testing.T) {
	got := Dependencies([][]byte{
		fileRecord(t, "h0", "python >=3.10,<3.11.0a0", "numpy >=1.26 py310*", "__glibc >=2.17", "libgcc"),
		fileRecord(t, "h1", "numpy >=1.26", "zlib 1.3.*"),
		[]byte("{}"),
	})
	want := []dependents.Dependency{
		{Name: "python", Range: ">=3.10,<3.11.0a0"}, {Name: "numpy", Range: ">=1.26"}, {Name: "libgcc"}, {Name: "zlib", Range: "1.3.*"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("dependencies: %v, want %v", got, want)
	}
}
