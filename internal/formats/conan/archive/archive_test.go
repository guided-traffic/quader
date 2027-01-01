package archive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // Conan's manifest
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func code(err error) (string, string) {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code, e.Detail
	}
	return "", fmt.Sprint(err)
}

func md5hex(b []byte) string {
	s := md5.Sum(b) //nolint:gosec // Conan's manifest
	return hex.EncodeToString(s[:])
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/acme-links/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func readFile(t *testing.T, name string, data []byte) (*Members, error) {
	t.Helper()
	f, ok := ParseName(name)
	if !ok {
		t.Fatalf("%s is no archive's name", name)
	}
	return Read(context.Background(), bytes.NewReader(data), f, untrusted.Limits{})
}

// R-CONAN-012, Q-CONAN-12: the recipe and the binary Conan 2.35.0 made and compressed with gzip, xz and Zstandard (testdata/README.md)
// match their manifests: the exported file and the exported sources under export_source/, a link to a file by the MD5 of its target,
// a link to a folder and an empty folder, which Conan does not list. Milliseconds; nine archives of 177 to 372 bytes.
func TestR_CONAN_012_TheClientsArchivesMatchTheirManifests(t *testing.T) {
	for _, c := range []string{"tgz", "txz", "tzst"} {
		m, err := manifest.Parse(fixture(t, "recipe/conanmanifest.txt"))
		if err != nil {
			t.Fatal(err)
		}
		recipe := NewRecipe(m)
		if err := recipe.Named("conanfile.py", md5hex(fixture(t, "recipe/conanfile.py"))); err != nil {
			t.Fatal(err)
		}
		for _, a := range []string{"conan_export." + c, "conan_sources." + c} {
			ms, err := readFile(t, a, fixture(t, "recipe/"+a))
			if err != nil {
				t.Fatalf("%s: %v", a, err)
			}
			if err := recipe.Archive(ms); err != nil {
				t.Fatalf("%s: %v", a, err)
			}
		}
		if err := recipe.Done(); err != nil {
			t.Fatalf("%s: %v", c, err)
		}

		m, err = manifest.Parse(fixture(t, "package/conanmanifest.txt"))
		if err != nil {
			t.Fatal(err)
		}
		pkg := NewPackage(m)
		if err := pkg.Named("conaninfo.txt", md5hex(fixture(t, "package/conaninfo.txt"))); err != nil {
			t.Fatal(err)
		}
		ms, err := readFile(t, "conan_package."+c, fixture(t, "package/conan_package."+c))
		if err != nil {
			t.Fatalf("%s: %v", c, err)
		}
		want := []Member{
			{Name: "inc", MD5: md5hex([]byte("include")), Link: true, ToFolder: true},
			{Name: "include/acme-link.h", MD5: md5hex([]byte("acme.h")), Link: true},
			{Name: "include/acme.h", MD5: "09dbedcf0fc167ef5017b8f8c6a6a467"},
			{Name: "include/alias.h", MD5: md5hex([]byte("acme.h")), Link: true},
			{Name: "share/empty", Folder: true},
		}
		if fmt.Sprint(ms.Members) != fmt.Sprint(want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c, ms.Members, want)
		}
		if err := pkg.Archive(ms); err != nil {
			t.Fatalf("%s: %v", c, err)
		}
		if err := pkg.Done(); err != nil {
			t.Fatalf("%s: %v", c, err)
		}
	}
}

// entry is one entry of an archive a test writes: a file of body, a folder, or a symbolic or hard link to link.
type entry struct {
	name, body, link string
	kind             byte
	size             int64 // a size the header declares in place of the body's
}

func file(name, body string) entry  { return entry{name: name, body: body, kind: tar.TypeReg} }
func dir(name string) entry         { return entry{name: name + "/", kind: tar.TypeDir} }
func symlink(name, to string) entry { return entry{name: name, link: to, kind: tar.TypeSymlink} }
func hard(name, to string) entry    { return entry{name: name, link: to, kind: tar.TypeLink} }

// build writes a tar of the entries compressed as the extension says.
func build(t *testing.T, ext string, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	var w io.WriteCloser
	var err error
	switch ext {
	case "tgz":
		w = gzip.NewWriter(&b)
	case "txz":
		w, err = xz.WriterConfig{DictCap: 1 << 16}.NewWriter(&b)
	case "tzst":
		w, err = zstd.NewWriter(&b)
	}
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(w)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Linkname: e.link, Typeflag: e.kind, Mode: 0o644, Format: tar.FormatPAX}
		if e.kind == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if e.size > 0 {
			h.Size = e.size
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.size > 0 { // a header that declares more than follows: the reader refuses it before its data
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			return b.Bytes()
		}
		if _, err := io.WriteString(tw, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// manifestOf is the manifest of the paths and MD5s given as pairs.
func manifestOf(t *testing.T, pairs ...string) *manifest.Manifest {
	t.Helper()
	var b strings.Builder
	b.WriteString("1765284693\n")
	lines := []string{}
	for i := 0; i < len(pairs); i += 2 {
		lines = append(lines, pairs[i]+": "+pairs[i+1])
	}
	sort.Strings(lines)
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	m, err := manifest.Parse([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// R-CONAN-012, Q-CONAN-40: a revision is held to its manifest: every member a line with its MD5, a link by its target's, a link to a
// folder and a folder free of a line, every line held by one file; and each refusal names the file. Milliseconds; archives under 1 KiB.
func TestR_CONAN_012_ARevisionIsHeldToItsManifest(t *testing.T) {
	const recipe = "from conan import ConanFile\n"
	a, b := md5hex([]byte("a\n")), md5hex([]byte("b\n"))
	type archive struct {
		name    string
		entries []entry
	}
	for name, c := range map[string]struct {
		pkg      bool
		lines    []string // the manifest's paths and MD5s
		named    string   // the MD5 of the named file
		archives []archive
		want     string // "" when the revision is held
	}{
		"a recipe with its export and sources": {false, []string{
			"conanfile.py", md5hex([]byte(recipe)), "conandata.yml", a,
			"export_source/src/b.c", b,
		}, "", []archive{
			{"conan_export.tgz", []entry{file("conandata.yml", "a\n")}},
			{"conan_sources.tzst", []entry{dir("src"), file("src/b.c", "b\n")}},
		}, ""},
		"a recipe of conanfile.py alone": {false, []string{"conanfile.py", md5hex([]byte(recipe))}, "", nil, ""},
		"links to a file, to a folder through a link, and to the root": {true, []string{
			"conaninfo.txt", a, "lib/a.so.1", a,
			"lib/a.so", md5hex([]byte("a.so.1")),
		}, a, []archive{{"conan_package.txz", []entry{
			file("lib/a.so.1", "a\n"), symlink("lib/a.so", "a.so.1"), symlink("libs", "lib"), symlink("l2", "libs/."),
			symlink("top", "."), dir("share/empty"),
		}}}, ""},
		"a file under three names": {true, []string{"conaninfo.txt", a, "lib/a.a", a, "lib/b.a", a, "lib/c.a", a}, a, []archive{
			{"conan_package.tgz", []entry{file("lib/a.a", "a\n"), hard("lib/b.a", "lib/a.a"), hard("lib/c.a", "lib/a.a")}},
		}, ""},
		"a second name listed with another MD5": {
			true,
			[]string{"conaninfo.txt", a, "lib/a.a", a, "lib/b.a", b},
			a,
			[]archive{{"conan_package.tgz", []entry{file("lib/a.a", "a\n"), hard("lib/b.a", "lib/a.a")}}},
			"The archive conan_package.tgz holds lib/b.a, which the manifest does not name with that MD5.",
		},
		"a broken link listed": {
			true,
			[]string{"conaninfo.txt", a, "lib/gone", md5hex([]byte("nowhere"))},
			a,
			[]archive{{"conan_package.tgz", []entry{symlink("lib/gone", "nowhere")}}},
			"",
		},
		"a member the manifest misses": {
			true,
			[]string{"conaninfo.txt", a},
			a,
			[]archive{{"conan_package.tgz", []entry{file("lib/extra", "a\n")}}},
			"The archive conan_package.tgz holds lib/extra, which the manifest does not name with that MD5.",
		},
		"a member of another MD5": {
			true,
			[]string{"conaninfo.txt", a, "lib/x", a},
			a,
			[]archive{{"conan_package.tgz", []entry{file("lib/x", "b\n")}}},
			"The archive conan_package.tgz holds lib/x, which the manifest does not name with that MD5.",
		},
		"a source without its export_source line": {
			false,
			[]string{"conanfile.py", md5hex([]byte(recipe)), "src/b.c", b},
			"",
			[]archive{{"conan_sources.tgz", []entry{file("src/b.c", "b\n")}}},
			"The archive conan_sources.tgz holds src/b.c, which the manifest does not name with that MD5.",
		},
		"a link to a file unlisted": {
			true,
			[]string{"conaninfo.txt", a, "lib/a.so.1", a},
			a,
			[]archive{{"conan_package.tgz", []entry{file("lib/a.so.1", "a\n"), symlink("lib/a.so", "a.so.1")}}},
			"The archive conan_package.tgz holds lib/a.so, which the manifest does not name with that MD5.",
		},
		"a link listed with another target": {
			true,
			[]string{"conaninfo.txt", a, "lib/a.so.1", a, "lib/a.so", md5hex([]byte("a.so.2"))},
			a,
			[]archive{{"conan_package.tgz", []entry{file("lib/a.so.1", "a\n"), symlink("lib/a.so", "a.so.1")}}},
			"The archive conan_package.tgz holds lib/a.so, which the manifest does not name with that MD5.",
		},
		"a loop of links unlisted": {
			true,
			[]string{"conaninfo.txt", a},
			a,
			[]archive{{"conan_package.tgz", []entry{symlink("x", "y"), symlink("y", "x")}}},
			"The archive conan_package.tgz holds x, which the manifest does not name with that MD5.",
		},
		"a line nothing holds": {
			true,
			[]string{"conaninfo.txt", a, "lib/gone", a},
			a,
			[]archive{{"conan_package.tgz", nil}},
			"The manifest names lib/gone, which no file of the revision holds.",
		},
		"the named file of another MD5": {
			false,
			[]string{"conanfile.py", a},
			"", nil,
			"The manifest names conanfile.py with another MD5.",
		},
		"the named file unlisted": {
			true,
			[]string{"lib/x", a},
			a,
			[]archive{{"conan_package.tgz", []entry{file("lib/x", "a\n")}}},
			"The manifest does not name conaninfo.txt.",
		},
		"conanfile.py in the export too": {
			false,
			[]string{"conanfile.py", md5hex([]byte(recipe))},
			"",
			[]archive{{"conan_export.tgz", []entry{file("conanfile.py", recipe)}}},
			"Two files of the revision hold conanfile.py: conanfile.py and conan_export.tgz.",
		},
		"two archives of one kind": {
			false,
			[]string{"conanfile.py", md5hex([]byte(recipe))},
			"",
			[]archive{{"conan_export.tgz", nil}, {"conan_export.txz", nil}},
			"The revision holds two archives of one kind: conan_export.tgz and conan_export.txz.",
		},
		"a binary's archive in a recipe": {
			false,
			[]string{"conanfile.py", md5hex([]byte(recipe))},
			"",
			[]archive{{"conan_package.tgz", nil}},
			"Conan does not upload the file conan_package.tgz to a recipe revision.",
		},
		"a recipe's archive in a binary": {
			true,
			[]string{"conaninfo.txt", a},
			a,
			[]archive{{"conan_sources.tgz", nil}},
			"Conan does not upload the file conan_sources.tgz to a package revision.",
		},
		"a binary without its archive": {
			true,
			[]string{"conaninfo.txt", a},
			a, nil,
			"The package revision has no conan_package archive.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := manifestOf(t, c.lines...)
			r, named := NewRecipe(m), "conanfile.py"
			if c.pkg {
				r, named = NewPackage(m), "conaninfo.txt"
			}
			sum := c.named
			if sum == "" {
				sum = md5hex([]byte(recipe))
			}
			err := r.Named(named, sum)
			for _, a := range c.archives {
				if err != nil {
					break
				}
				var ms *Members
				if ms, err = readFile(t, a.name, build(t, a.name[strings.LastIndexByte(a.name, '.')+1:], a.entries...)); err == nil {
					err = r.Archive(ms)
				}
			}
			if err == nil {
				err = r.Done()
			}
			got, detail := code(err)
			switch {
			case c.want == "" && err != nil:
				t.Fatal(err)
			case c.want != "" && (got != errs.CodeConanRevisionMismatch || detail != c.want):
				t.Fatalf("%v, want %q", err, c.want)
			}
		})
	}
}

// R-CONAN-012, R-ARCH-028, Q-CONAN-39: an archive Conan cannot have written, or whose extraction would write elsewhere than it says, is
// refused at the read and named: a path through "..", a link out of the archive, a hard link to no file of it, a member beneath a link, a path twice,
// a damaged stream in each compression, a member compressed past 100:1 (a gzip of 4 MiB of zeros, 4 KiB), a header that declares more
// than the pass's bound of inflated bytes, more members than its bound (lowered to 3). Milliseconds; archives under 5 KiB.
func TestR_CONAN_012_AnArchiveConanDoesNotWriteIsRefused(t *testing.T) {
	good := build(t, "tgz", file("a", "a\n"))
	for name, c := range map[string]struct {
		file string
		data []byte
		want string
	}{
		"a path through ..": {"conan_package.tgz", build(t, "tgz", file("lib/../../x", "x")), `the path "lib/../../x" is not one Conan writes`},
		"a path of .":       {"conan_package.tgz", build(t, "tgz", file("./x", "x")), `the path "./x" is not one Conan writes`},
		"an absolute path":  {"conan_package.tgz", build(t, "tgz", file("/etc/x", "x")), `the path "/etc/x" is not one Conan writes`},
		"a backslash":       {"conan_package.tgz", build(t, "tgz", file(`lib\x`, "x")), `is not one Conan writes`},
		"a link out":        {"conan_package.tgz", build(t, "tgz", symlink("lib/x", "../../y")), `which leaves the archive`},
		"an absolute link":  {"conan_package.tgz", build(t, "tgz", symlink("lib/x", "/usr/lib/x")), `is a link to the absolute path`},
		"a hard link out":   {"conan_package.tgz", build(t, "tgz", file("a", "x"), hard("b", "../a")), "which is no earlier file of the archive"},
		"a member beneath a link": {
			"conan_package.tgz", build(t, "tgz", symlink("inc", "include"), file("inc/x.h", "x")),
			`entry "inc/x.h" lies below the link "inc"`,
		},
		"a member beneath a later link": {
			"conan_package.tgz", build(t, "tgz", file("inc/x.h", "x"), symlink("inc", "include")),
			`the member "inc/x.h" lies beneath the link "inc"`,
		},
		"a path twice":       {"conan_package.tgz", build(t, "tgz", file("a", "x"), file("a", "y")), `the name "a" is used by two entries`},
		"a damaged gzip":     {"conan_package.tgz", good[:len(good)/2], "not a valid gzip-compressed tar"},
		"a damaged xz":       {"conan_package.txz", build(t, "txz", file("a", "a\n"))[:60], "not a valid xz-compressed tar"},
		"a damaged zstd":     {"conan_package.tzst", build(t, "tzst", file("a", "a\n"))[:20], "not a valid Zstandard-compressed tar"},
		"gzip read as xz":    {"conan_package.txz", good, "not a valid xz-compressed tar"},
		"a declared 2 GiB+1": {"conan_package.tgz", build(t, "tgz", entry{name: "big", kind: tar.TypeReg, size: MaxInflated + 1}), "unpacks to more than 2147483648 bytes"},
	} {
		_, err := readFile(t, c.file, c.data)
		got, detail := code(err)
		if got != errs.CodeConanInvalidArchive || !strings.HasPrefix(detail, "The archive "+c.file+" is not one Quader reads: ") ||
			!strings.Contains(detail, c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}

	tgz, _ := ParseName("conan_package.tgz")
	_, err := Read(t.Context(), bytes.NewReader(build(t, "tgz", file("zeros", strings.Repeat("\x00", 1<<20)))), tgz, untrusted.Limits{RatioAllowance: 64 << 10})
	if got, detail := code(err); got != errs.CodeConanInvalidArchive || !strings.Contains(detail, `the archive unpacks to more than 100 times its packed bytes and 64 KiB at entry "zeros"`) {
		t.Errorf("past the ratio: %v", err)
	}

	bounds.members = 3
	defer func() { bounds.members = MaxMembers }()
	if _, err := readFile(t, "conan_package.tgz", build(t, "tgz", file("a", "x"), file("b", "x"), file("c", "x"))); err != nil {
		t.Errorf("three members: %v", err)
	}
	_, err = readFile(t, "conan_package.tgz", build(t, "tgz", file("a", "x"), file("b", "x"), file("c", "x"), file("d", "x")))
	if got, detail := code(err); got != errs.CodeConanInvalidArchive || !strings.Contains(detail, "more than 3 entries") {
		t.Errorf("four members past three: %v", err)
	}
}

// R-CONAN-012, Q-CONAN-80: links that lead through a chain of 40 are resolved, each link to a folder marked and the one whose chain is
// too long not; the same archive past the bound of the work its links take is refused as a bound crossed, which a remote stores marked;
// and the end of the context ends the resolving. Milliseconds; 243 links, an archive of a few KiB.
func TestR_CONAN_012_TheLinksOfAnArchiveAreResolvedWithinABound(t *testing.T) {
	link := func(i int) string { return fmt.Sprintf("c%02d", i) + strings.Repeat("/a", 20) }
	up := strings.Repeat("../", 20) // from a link of the chain to the archive's root
	entries := []entry{dir("lib"), dir("lib/sub"), symlink("root", "."), symlink("viaroot", "root/lib"), symlink("inner", "viaroot/sub")}
	for i := range 39 {
		entries = append(entries, symlink(link(i), up+link(i+1)))
	}
	entries = append(entries, symlink(link(39), up+"lib"))
	for i := range 100 {
		entries = append(entries, symlink(fmt.Sprintf("long%d", i), link(0)), symlink(fmt.Sprintf("short%d", i), link(1)))
	}
	data := build(t, "tgz", entries...)

	ms, err := readFile(t, "conan_package.tgz", data)
	if err != nil {
		t.Fatal(err)
	}
	links := map[string]string{}
	for _, m := range ms.Members {
		if want := m.Link && !strings.HasPrefix(m.Name, "long"); m.ToFolder != want {
			t.Errorf("%s leads to a folder: %v, want %v", m.Name, m.ToFolder, want)
		}
		if m.Link {
			links[m.Name] = link(1)
		}
	}

	bounds.linkWork = 1 << 20
	defer func() { bounds.linkWork = MaxLinkWork }()
	_, err = readFile(t, "conan_package.tgz", data)
	if got, detail := code(err); got != errs.CodeConanInvalidArchive || !strings.Contains(detail, "its links take more work to resolve") ||
		!untrusted.IsTooLarge(errors.Unwrap(err)) {
		t.Errorf("links past the bound of their work: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ms.linked(ctx, links); !errors.Is(err, context.Canceled) {
		t.Errorf("the links after the context's end: %v", err)
	}
}

// R-CONAN-012: an archive's name is read as Conan writes it, and nothing else names an archive. Microseconds.
func TestR_CONAN_012_AnArchiveIsNamedAsConanNamesIt(t *testing.T) {
	for name, want := range map[string]File{
		"conan_export.tgz":   {"conan_export.tgz", Export, Gzip},
		"conan_sources.txz":  {"conan_sources.txz", Sources, Xz},
		"conan_package.tzst": {"conan_package.tzst", Package, Zstd},
	} {
		if f, ok := ParseName(name); !ok || f != want {
			t.Errorf("%s: %+v", name, f)
		}
	}
	for _, name := range []string{"conan_package.tar.gz", "conan_package.tbz2", "conan_package", "conan_packages.tgz", "x/conan_package.tgz", "conanfile.py"} {
		if f, ok := ParseName(name); ok {
			t.Errorf("%s: %+v", name, f)
		}
	}
	if f, _ := ParseName("conan_sources.tgz"); f.Key("src/a.c") != "export_source/src/a.c" {
		t.Error(f.Key("src/a.c"))
	}
}

// TestR_CONAN_015_WhatARevisionLacks: the file a manifest names members of and the names do not have, in any of the three compressions; a
// recipe without exports needs none. Microseconds.
func TestR_CONAN_015_WhatARevisionLacks(t *testing.T) {
	parse := func(paths ...string) *manifest.Manifest {
		var b strings.Builder
		b.WriteString("1765540800")
		for _, p := range paths {
			b.WriteString("\n" + p + ": " + md5hex([]byte(p)))
		}
		m, err := manifest.Parse([]byte(b.String()))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	plain, full := parse("conanfile.py"), parse("conandata.yml", "conanfile.py", "export_source/a.c")
	for _, c := range []struct {
		m      *manifest.Manifest
		recipe bool
		names  string
		want   string
	}{
		{plain, true, "conanfile.py", ""},
		{plain, true, "conanmanifest.txt", "conanfile.py"},
		{full, true, "conanfile.py", "conan_export.tgz"},
		{full, true, "conanfile.py conan_export.txz", "conan_sources.tgz"},
		{full, true, "conanfile.py conan_export.tgz conan_sources.tzst", ""},
		{parse("conaninfo.txt"), false, "conaninfo.txt", "conan_package.tgz"},
		{parse("conaninfo.txt", "lib/a"), false, "conan_package.tgz", "conaninfo.txt"},
		{parse("conaninfo.txt", "lib/a"), false, "conaninfo.txt conan_package.tgz", ""},
	} {
		if got := Missing(c.m, c.recipe, strings.Fields(c.names)); got != c.want {
			t.Errorf("%v with %s lacks %q, want %q", c.m.Paths(), c.names, got, c.want)
		}
	}
}
