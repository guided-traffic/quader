package cran

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_CRAN_002_Paths: every path of R-CRAN-002's table is classified and routed, and the boundaries of the grammar hold: an R minor
// version of two numbers (4.6, 4.10, not 4), windows as no system of R 4.6's tree, contrib as no build, a file name with a backslash or
// of 256 bytes, Meta/ with another file than archive.rds. Unit, milliseconds, no data.
func TestR_CRAN_002_Paths(t *testing.T) {
	f := New()
	long := strings.Repeat("a", 251) + ".zip"
	cases := []struct {
		path  string
		route string // "" for a path no route takes
		kind  pathKind
		dir   string
		name  string
	}{
		{"src/contrib/PACKAGES", routeIndexGet, kindIndex, "src/contrib", ""},
		{"src/contrib/PACKAGES.gz", routeIndexGet, kindIndex, "src/contrib", ""},
		{"src/contrib/PACKAGES.rds", routeIndexGet, kindIndex, "src/contrib", ""},
		{"bin/windows/contrib/4.6/PACKAGES.gz", routeIndexGet, kindIndex, "bin/windows/contrib/4.6", ""},
		{"bin/macosx/contrib/4.5/PACKAGES", routeIndexGet, kindIndex, "bin/macosx/contrib/4.5", ""},
		{"bin/macosx/big-sur-arm64/contrib/4.6/PACKAGES.rds", routeIndexGet, kindIndex, "bin/macosx/big-sur-arm64/contrib/4.6", ""},
		{"bin/linux/noble-x86_64/contrib/4.6/PACKAGES", routeIndexGet, kindIndex, "bin/linux/noble-x86_64/contrib/4.6", ""},
		{"src/contrib/acmehello_1.0.0.tar.gz", routeFileGet, kindFile, "src/contrib", "acmehello"},
		{"src/contrib/Archive/acmehello/acmehello_0.9.tar.gz", routeArchivedGet, kindArchived, "src/contrib", "acmehello"},
		{"src/contrib/Meta/archive.rds", routeArchiveGet, kindArchiveIndex, "src/contrib", ""},
		{"bin/windows/contrib/4.6/acmehello_1.0.0.zip", routeFileGet, kindFile, "bin/windows/contrib/4.6", "acmehello"},
		{"bin/windows/contrib/4.10/acmehello_1.0.0.zip", routeFileGet, kindFile, "bin/windows/contrib/4.10", "acmehello"},
		{"bin/macosx/contrib/4.5/acmehello_1.0.0.tgz", routeFileGet, kindFile, "bin/macosx/contrib/4.5", "acmehello"},
		{"bin/macosx/big-sur-arm64/contrib/4.6/acmehello_1.0.0.tgz", routeFileGet, kindFile, "bin/macosx/big-sur-arm64/contrib/4.6", "acmehello"},
		{"bin/linux/noble-x86_64/contrib/4.6/acmehello_1.0.0_R_x86_64-pc-linux-gnu.tar.xz", routeFileGet, kindFile, "bin/linux/noble-x86_64/contrib/4.6", "acmehello"},
		{"src/contrib/3.5.0/Recommended/Matrix_1.7-4.tar.gz", routePathGet, kindNested, "src/contrib", "Matrix"},
		{"src/contrib/Archive/a/b/acmehello_1.0.tar.gz", routePathGet, kindNested, "src/contrib", "acmehello"},
		{"bin/windows/contrib/4.6/" + long, routeFileGet, kindFile, "bin/windows/contrib/4.6", ""},
		// The boundaries: a minor version of one number, windows as a system of R 4.6's tree, contrib as a build, a backslash, 256 bytes.
		{"bin/windows/contrib/4/acmehello_1.0.0.zip", "", 0, "", ""},
		{"bin/windows/release/contrib/4.6/acmehello_1.0.0.zip", "", 0, "", ""},
		{"bin/linux/contrib/contrib/4.6/acmehello_1.0.0.tar.xz", "", 0, "", ""},
		{`src/contrib/acme\hello_1.0.0.tar.gz`, "", 0, "", ""},
		{"bin/windows/contrib/4.6/a" + long, "", 0, "", ""},
		{"src/contrib/Meta/current.rds", "", 0, "", ""},
		{"src/PACKAGES", "", 0, "", ""},
		{"PACKAGES", "", 0, "", ""},
		{"bin/Linux/noble/contrib/4.6/acmehello_1.0.0.tar.xz", "", 0, "", ""},
		{"src/contrib/acmehello_1.0.0.tar.gz/", "", 0, "", ""},
	}
	for _, c := range cases {
		l, ok := parsePath(c.path)
		if ok != (c.route != "") {
			t.Errorf("parsePath(%q) ok = %v, want %v", c.path, ok, c.route != "")
			continue
		}
		r, _, err := f.Match(http.MethodGet, c.path)
		if c.route == "" {
			if err == nil {
				t.Errorf("Match(GET %q) = %s, want 404", c.path, r.Name)
			}
			continue
		}
		switch {
		case err != nil:
			t.Errorf("Match(GET %q): %v", c.path, err)
		case r.Name != c.route:
			t.Errorf("Match(GET %q) = %s, want %s", c.path, r.Name, c.route)
		case l.kind != c.kind || l.dir.String() != c.dir || l.name != c.name:
			t.Errorf("parsePath(%q) = kind %d, dir %q, name %q; want %d, %q, %q", c.path, l.kind, l.dir, l.name, c.kind, c.dir, c.name)
		case l.path() != c.path:
			t.Errorf("parsePath(%q).path() = %q", c.path, l.path())
		}
	}
	// A query string is no part of the path a route reads (R-CRAN-002): the host strips it, so an escaped question mark is a character
	// of the file's name, which names no package.
	if _, ps, err := f.Match(http.MethodGet, "src/contrib/acmehello_1.0.0.tar.gz%3Fx"); err != nil || ps[paramName] != "" {
		t.Errorf("an escaped question mark: params %v, %v; want a file that names no package", ps, err)
	}
	// The PUT takes every file path of the grammar, so that a misplaced upload hears where it belongs, and never an index.
	for p, want := range map[string]bool{
		"src/contrib/acmehello_1.0.0.tar.gz": true, "src/contrib/Archive/acmehello/acmehello_1.0.0.tar.gz": true,
		"src/contrib/a/acmehello_1.0.0.tar.gz": true, "src/contrib/PACKAGES": false, "src/contrib/Meta/archive.rds": false,
	} {
		r, _, err := f.Match(http.MethodPut, p)
		if got := err == nil && r.Name == routeFilePut; got != want {
			t.Errorf("Match(PUT %q) takes the upload = %v, want %v", p, got, want)
		}
	}
	// Classify: a package file is content of its version wherever it lies; an index is rendered.
	for p, want := range map[string]formats.PathInfo{
		"bin/macosx/contrib/4.5/acmehello_1.0-2.tgz": {Kind: formats.Content, Package: "acmehello", Version: "1.0-2"},
		"src/contrib/PACKAGES.rds":                   {Kind: formats.PathComputed, NameFiltered: true},
		"src/contrib/notes.txt":                      {Kind: formats.PathMetadata},
		"bin/windows/contrib/4/acmehello_1.0.0.zip":  {Kind: formats.PathMetadata},
	} {
		if got := f.Classify(formats.Path{Path: p}); got != want {
			t.Errorf("Classify(%q) = %+v, want %+v", p, got, want)
		}
	}
}

// TestR_CRAN_002_FileNames: a package file's name gives its package and version, <pkg>_<ver> followed by its extension or, for R 4.6's
// binaries, "_" and what R writes after it; a name and a version are R's (R-CRAN-003). Unit, microseconds.
func TestR_CRAN_002_FileNames(t *testing.T) {
	for file, want := range map[string][2]string{
		"acmehello_1.0.0.tar.gz": {"acmehello", "1.0.0"}, "data.table_1.17.8.zip": {"data.table", "1.17.8"}, "Matrix_1.7-4.tgz": {"Matrix", "1.7-4"},
		"acmehello_1.0.0_R_x86_64-pc-linux-gnu.tar.xz": {"acmehello", "1.0.0"}, "R6_2.6.1.tar.zstd": {"R6", "2.6.1"},
		"acmehello_1.tar.gz": {}, "acmehello.tar.gz": {}, "_1.0.tar.gz": {}, "acmehello_1.0.0.tar": {}, "a_1.0.tar.gz": {},
	} {
		name, v, ok := fileName(file)
		if ok != (want[0] != "") || name != want[0] || v != want[1] {
			t.Errorf("fileName(%q) = %q %q %v, want %q %q", file, name, v, ok, want[0], want[1])
		}
	}
}
