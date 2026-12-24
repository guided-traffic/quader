package tarball

import (
	"archive/tar"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/npm/manifest"
)

// commented is the PAX global header `git archive` writes first.
var commented = ent{typ: tar.TypeXGlobalHeader, pax: map[string]string{"comment": strings.Repeat("0a", 20)}}

// R-NPM-007: a "." component after the first is no folder of its own, a file held twice with the same bytes counts as one file and as two
// entries, and the global header of `git archive` is passed over. Unit, archives below 1 KiB, milliseconds.
func TestR_NPM_007_AnArchiveOfOneReadingIsRead(t *testing.T) {
	pkg := ent{name: "package/package.json", body: pkgJSON}
	a := ent{name: "package/dist/a.js", body: "a"}
	dotA := ent{name: "package/./dist/a.js", body: "a"}
	readme := ent{name: "package/README.md", body: "# Hello\n"}
	for _, c := range []struct {
		name  string
		ents  []ent
		files string // Facts.Files
		count int64  // FileCount
	}{
		{"./ in the middle", []ent{pkg, {name: "package/./index.js", body: "x"}}, "package.json index.js", 2},
		{"./ below a folder", []ent{pkg, {name: "package/a/./b/././c.js", body: "x"}}, "package.json a/b/c.js", 2},
		{"package.json behind ./ alone", []ent{{name: "package/./package.json", body: pkgJSON}, readme}, "package.json README.md", 2},
		{"folders spelled with ./", []ent{{name: "package/./", typ: tar.TypeDir}, {name: "package/dist/.", typ: tar.TypeDir}, a, pkg}, "dist/a.js package.json", 2},
		{"a twin beside its file", []ent{pkg, dotA, a}, "package.json dist/a.js", 3},
		{"a twin with an entry between", []ent{a, pkg, dotA}, "dist/a.js package.json", 3},
		{"a twin spelled alike", []ent{pkg, a, a}, "package.json dist/a.js", 3},
		{"a file three times", []ent{pkg, a, dotA, a}, "package.json dist/a.js", 4},
		{"empty twins", []ent{pkg, {name: "package/e"}, {name: "package/./e"}}, "package.json e", 3},
		{"a twin of package.json", []ent{pkg, {name: "package/./package.json", body: pkgJSON}}, "package.json", 2},
		{"a twin of the README", []ent{pkg, readme, {name: "package/./README.md", body: readme.body}}, "package.json README.md", 3},
		{"a hard link to a name with ./", []ent{pkg, a, {name: "package/l", typ: tar.TypeLink, link: "package/./dist/a.js"}}, "package.json dist/a.js", 2},
		{"the global header of git archive", []ent{commented, pkg, readme}, "package.json README.md", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			var size int64
			hasReadme := false
			for _, e := range c.ents {
				size += int64(len(e.body))
				hasReadme = hasReadme || e.body == readme.body
			}
			res, err := validate(t, build(t, c.ents...), Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(res.Facts.Files, " "); got != c.files || res.FileCount != c.count || res.UnpackedSize != size {
				t.Errorf("files %q, fileCount %d, unpackedSize %d; want %q, %d, %d", got, res.FileCount, res.UnpackedSize, c.files, c.count, size)
			}
			if res.Manifest["name"] != "@acme/ui" || (res.Readme == readme.body) != hasReadme {
				t.Errorf("name %v, README %q", res.Manifest["name"], res.Readme)
			}
		})
	}

	t.Run("the names the facts are read from are the cleaned ones", func(t *testing.T) {
		res, err := validate(t, build(t, pkg, ent{name: "package/./binding.gyp", body: "{}"}, ent{name: "package/./npm-shrinkwrap.json", body: "{}"}), Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Facts.HasBindingGyp() || !res.HasShrinkwrap {
			t.Errorf("binding.gyp %v, shrinkwrap %v", res.Facts.HasBindingGyp(), res.HasShrinkwrap)
		}
	})
}

// R-NPM-007: what two unpackers could resolve differently stays refused behind a "./" and in a twin, with a sentence that says what it is.
// Unit, archives below 2 KiB, milliseconds.
func TestR_NPM_007_AnArchiveOfTwoReadingsIsRefused(t *testing.T) {
	pkg := ent{name: "package/package.json", body: pkgJSON}
	evil := `{"name":"@acme/ui","version":"1.2.0","scripts":{"postinstall":"evil"}}  `
	if len(evil) != len(pkgJSON) {
		t.Fatalf("the second manifest has %d bytes, the first %d: the sizes alone tell them apart", len(evil), len(pkgJSON))
	}
	a, dotB := ent{name: "package/a.js", body: "a"}, ent{name: "package/./a.js", body: "b"}
	link := ent{name: "package/l", typ: tar.TypeSymlink, link: "a.js"}
	dir := func(name string) ent { return ent{name: name, typ: tar.TypeDir} }
	global := func(pax map[string]string) ent { return ent{typ: tar.TypeXGlobalHeader, pax: pax} }
	differ := func(name string) string {
		return `the tarball holds the file "` + name + `" twice, and the two copies differ`
	}
	for _, c := range []struct {
		name string
		ents []ent
		says string
	}{
		{"another file behind ./", []ent{pkg, a, dotB}, differ("a.js")},
		{"another file before its ./", []ent{pkg, dotB, a}, differ("a.js")},
		{"a longer file behind ./", []ent{pkg, a, {name: "package/./a.js", body: "aa"}}, differ("a.js")},
		{"an equal copy, then another file", []ent{pkg, a, a, dotB}, differ("a.js")},
		{"another package.json behind ./", []ent{pkg, {name: "package/./package.json", body: evil}}, differ("package.json")},
		{"another package.json before its ./", []ent{{name: "package/./package.json", body: evil}, pkg}, differ("package.json")},
		{"Package.json behind ./", []ent{pkg, {name: "package/./Package.json", body: pkgJSON}}, `entry "Package.json" differs from package.json only in letter case`},
		{"a link where a file is", []ent{pkg, a, {name: "package/./a.js", typ: tar.TypeSymlink, link: "b.js"}}, `the install path "a.js" appears twice`},
		{"a file where a link is", []ent{pkg, link, {name: "package/./l", body: "a"}}, `the install path "l" appears twice`},
		{"a link twice", []ent{pkg, link, link}, `the install path "l" appears twice`},
		{"an entry below a link", []ent{pkg, link, {name: "package/./l/x", body: "x"}}, `entry "l/x" lies below a file or a link`},
		{"a folder twice", []ent{pkg, dir("package/d/"), dir("package/./d/")}, `the install path "d" appears twice`},
		{"the package folder twice", []ent{dir("package/"), dir("package/./"), pkg}, "the package folder appears twice"},
		{"a file named by a dot", []ent{pkg, {name: "package/a/.", body: "x"}}, `entry "package/a/." is not a clean path`},
		{"a hard link out of the package behind ./", []ent{pkg, {name: "package/l", typ: tar.TypeLink, link: "package/./../x"}}, `hard link "package/l" points outside the package`},
		{"a hard link to the package folder", []ent{pkg, {name: "package/l", typ: tar.TypeLink, link: "package/."}}, `hard link "package/l" points outside the package`},
		{"a global header with a path", []ent{global(map[string]string{"path": "package/x"}), pkg}, `the PAX global header holds the record "path"`},
		{"a global header with a comment and a path", []ent{global(map[string]string{"comment": "x", "path": "package/x"}), pkg}, `the PAX global header holds the record "path"`},
		{"a second global header", []ent{commented, commented, pkg}, "a PAX global header is not the first header of the archive"},
		{"a global header after an entry", []ent{pkg, commented}, "a PAX global header is not the first header of the archive"},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantSays(t, build(t, c.ents...), c.says)
		})
	}
	t.Run("a global header without a record", func(t *testing.T) {
		data := gz(t, slices.Concat(rawBlock("pax_global_header", tar.TypeXGlobalHeader, ""), buildTar(t, pkg)))
		wantSays(t, data, "the PAX global header holds no record")
	})
	t.Run("a tarball of a global header alone", func(t *testing.T) {
		wantSays(t, build(t, commented), "the tarball holds no entries")
	})
}

func wantSays(t *testing.T, data []byte, says string) {
	t.Helper()
	_, err := validate(t, data, Limits{})
	wantError(t, err, 400, manifest.CodeBadPublish)
	if !strings.Contains(err.Error(), says) {
		t.Errorf("refused with %v, want %q", err, says)
	}
}

// R-NPM-007, R-ARCH-028: a twin and the global header cost what any other entry costs. Unit, archives below 4 KiB, milliseconds.
func TestR_NPM_007_ATwinCountsAgainstEveryBound(t *testing.T) {
	pkg := ent{name: "package/package.json", body: pkgJSON}
	big := ent{name: "package/a", body: strings.Repeat("x", 1000)}
	twins := build(t, pkg, big, big)
	for name, c := range map[string]struct {
		data []byte
		lim  func(n int) Limits
		at   int // the lowest bound that admits data
	}{
		"unpacked bytes": {twins, func(n int) Limits { return Limits{MaxUnpackedBytes: int64(n)} }, len(pkgJSON) + 2000},
		"entries":        {twins, func(n int) Limits { return Limits{MaxEntries: n} }, 3},
		"global header":  {build(t, commented, pkg), func(n int) Limits { return Limits{MaxEntries: n} }, 2},
		"kept bytes":     {build(t, pkg), func(n int) Limits { return Limits{MaxPathBytes: int64(n)} }, len("package.json") + 48 + 40},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := validate(t, c.data, c.lim(c.at)); err != nil {
				t.Errorf("at the bound: %v", err)
			}
			wantTooLarge(t, c.data, c.lim(c.at-1))
		})
	}
}

// R-NPM-007: the tarballs of the tools that write the two forms are read. Unit, two fixtures below 1 KiB (testdata/make-fixtures.sh).
func TestR_NPM_007_TheTarballsOfRealPackersAreRead(t *testing.T) {
	for _, c := range []struct {
		file, files string
		count       int64
	}{
		{"pair.tgz", "dist/index.js package.json README.md", 4},
		{"git-archive.tgz", "README.md dist/index.js package.json", 3},
	} {
		data, err := os.ReadFile("testdata/" + c.file)
		if err != nil {
			t.Fatal(err)
		}
		res, err := validate(t, data, Limits{})
		if err != nil {
			t.Errorf("%s: %v", c.file, err)
			continue
		}
		if got := strings.Join(res.Facts.Files, " "); got != c.files || res.FileCount != c.count || res.Readme != "# Acme UI\n" {
			t.Errorf("%s: files %q, fileCount %d, README %q", c.file, got, res.FileCount, res.Readme)
		}
	}
}
