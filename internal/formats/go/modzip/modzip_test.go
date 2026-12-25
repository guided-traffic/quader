package modzip

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"maps"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb/dirhash"
	modzip "golang.org/x/mod/zip"

	"github.com/guided-traffic/quader/internal/formats/go/gomodfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The module of the tests and the tree a version of it is zipped from, a few hundred bytes.
const (
	testPath    = "example.com/lib"
	testVersion = "v1.4.0"
	testPrefix  = testPath + "@" + testVersion + "/"
)

type tree map[string]string

func baseTree(goLine string) tree {
	return tree{
		"go.mod":        "module example.com/lib\n\ngo " + goLine + "\n",
		"lib.go":        "package lib\n\nfunc Answer() int { return 42 }\n",
		"internal/x.go": "package internal\n",
		"README.md":     "# lib\n\nThe answer.\n",
		"LICENSE":       "Permission is granted.\n",
	}
}

// gitArchive is the zip `git archive --format=zip --prefix=<module>@<version>/` writes of a tree: an entry for the prefix and for every
// folder before its files, the commit as the archive's comment.
func gitArchive(t *testing.T, modPath, v string, files tree) []byte {
	t.Helper()
	prefix := modPath + "@" + v + "/"
	folders := map[string]bool{"": true}
	for name := range files {
		for d := path.Dir(name); d != "."; d = path.Dir(d) {
			folders[d+"/"] = true
		}
	}
	var names []string
	for d := range folders {
		names = append(names, d)
	}
	names = append(names, slices.Collect(maps.Keys(files))...)
	slices.Sort(names)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		if strings.HasSuffix(n, "/") || n == "" {
			if _, err := zw.CreateHeader(&zip.FileHeader{Name: prefix + n, Method: zip.Store}); err != nil {
				t.Fatal(err)
			}
			continue
		}
		w, err := zw.Create(prefix + n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[n]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.SetComment("6fe3fd25390e056918b59500a41eea4c876bc672"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// goZip is the zip the go command writes of the same tree: golang.org/x/mod/zip.CreateFromDir over the tree written to a folder.
func goZip(t *testing.T, modPath, v string, files tree) ([]byte, error) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	err := modzip.CreateFromDir(&buf, module.Version{Path: modPath, Version: v}, dir)
	return buf.Bytes(), err
}

// onDisk writes a zip to a file of the test, for the functions of golang.org/x/mod that read a zip by its name.
func onDisk(t *testing.T, data []byte) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "m.zip")
	if err := os.WriteFile(f, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func hashZip(t *testing.T, data []byte) string {
	t.Helper()
	h, err := dirhash.HashZip(onDisk(t, data), dirhash.Hash1)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func checkZip(t *testing.T, data []byte, modPath, v string) error {
	t.Helper()
	_, err := modzip.CheckZip(module.Version{Path: modPath, Version: v}, onDisk(t, data))
	return err
}

func read(data []byte, modPath, v string) (*Module, error) {
	return Read(context.Background(), bytes.NewReader(data), int64(len(data)), modPath, v, untrusted.Limits{})
}

func readServed(data []byte, modPath, v string) (*Module, error) {
	return ReadServed(context.Background(), bytes.NewReader(data), int64(len(data)), modPath, v, untrusted.Limits{})
}

// names lists the names of a zip's entries below prefix.
func names(t *testing.T, data []byte, prefix string) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range zr.File {
		out = append(out, strings.TrimPrefix(f.Name, prefix))
	}
	slices.Sort(out)
	return out
}

func fileNames(m *Module) []string {
	var out []string
	for _, f := range m.Files {
		out = append(out, f.Name)
	}
	return out
}

func rewrite(t *testing.T, m *Module) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := m.WriteZip(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestR_GO_005_AZipIsReadAsTheGoCommandZipsTheSameTree: the zip `git archive` writes of a tree is read to the files, the h1: hash and
// the zip the go command writes of it (zip.CreateFromDir, dirhash.HashZip); the go command's own zip is read as it is, its hash
// dirhash.HashZip's of the same file.
func TestR_GO_005_AZipIsReadAsTheGoCommandZipsTheSameTree(t *testing.T) {
	if MaxZipBytes != modzip.MaxZipFile || MaxGoModBytes != modzip.MaxGoMod || MaxLicenseBytes != modzip.MaxLICENSE {
		t.Fatal("the bounds differ from golang.org/x/mod/zip's")
	}
	files := baseTree("1.24")
	ref, err := goZip(t, testPath, testVersion, files)
	if err != nil {
		t.Fatal(err)
	}
	want := hashZip(t, ref)

	archived := gitArchive(t, testPath, testVersion, files)
	m, err := read(archived, testPath, testVersion)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileNames(m); !slices.Equal(got, names(t, ref, testPrefix)) {
		t.Errorf("the files %v, the go command's %v", got, names(t, ref, testPrefix))
	}
	if m.ZipHash != want || !m.Rewritten() || m.Folders != 2 || m.LeftOut() != nil {
		t.Errorf("hash %s want %s, rewritten %v, folders %d, left out %v", m.ZipHash, want, m.Rewritten(), m.Folders, m.LeftOut())
	}
	written := rewrite(t, m)
	if err := checkZip(t, written, testPath, testVersion); err != nil {
		t.Errorf("zip.CheckZip of the zip written anew: %v", err)
	}
	if got := hashZip(t, written); got != want {
		t.Errorf("dirhash.HashZip of the zip written anew %s, want %s", got, want)
	}
	if string(m.Mod) != files["go.mod"] || m.GoMod == nil || m.GoMod.Module != testPath || m.GoMod.Go != "1.24" {
		t.Errorf("the go.mod: %q, %+v", m.Mod, m.GoMod)
	}
	if h, _ := gomodfile.Hash([]byte(files["go.mod"])); m.ModHash != h {
		t.Errorf("ModHash %s, want %s", m.ModHash, h)
	}
	if m.README.Name != "README.md" || string(m.README.Text) != files["README.md"] || m.README.Cut {
		t.Errorf("README %+v", m.README)
	}

	own, err := read(ref, testPath, testVersion)
	if err != nil {
		t.Fatal(err)
	}
	if own.Rewritten() || own.ZipHash != want {
		t.Errorf("the go command's zip: rewritten %v, hash %s want %s", own.Rewritten(), own.ZipHash, want)
	}
}

// TestR_GO_005_TheGoCommandsOmissionsAreLeftOut: a folder with a go.mod of its own and the files of vendored packages are left out by
// the rule of the go line, with the files and the hash of zip.CreateFromDir; the folders left out are named.
func TestR_GO_005_TheGoCommandsOmissionsAreLeftOut(t *testing.T) {
	for _, c := range []struct {
		goLine  string
		leftOut []string
	}{
		// Go 1.24 left out vendor/modules.txt and stopped reading pkg/vendor/vendor.go as vendored (x/mod's isVendoredPackage).
		{"1.24", []string{"tools", "tools/inner", "vendor/example.org/dep", "vendor/modules.txt"}},
		{"1.23", []string{"pkg/vendor", "tools", "tools/inner", "vendor/example.org/dep"}},
	} {
		files := baseTree(c.goLine)
		maps.Copy(files, tree{
			"tools/go.mod":                  "module example.com/lib/tools\n",
			"tools/tools.go":                "package tools\n",
			"tools/inner/go.mod":            "module example.com/lib/tools/inner\n",
			"tools/inner/i.go":              "package inner\n",
			"vendor/modules.txt":            "# example.org/dep v1.0.0\n",
			"vendor/example.org/dep/dep.go": "package dep\n",
			"pkg/vendor/vendor.go":          "package vendor\n",
			"vendorless/v.go":               "package vendorless\n",
		})
		ref, err := goZip(t, testPath, testVersion, files)
		if err != nil {
			t.Fatal(err)
		}
		m, err := read(gitArchive(t, testPath, testVersion, files), testPath, testVersion)
		if err != nil {
			t.Fatalf("go %s: %v", c.goLine, err)
		}
		if got, want := fileNames(m), names(t, ref, testPrefix); !slices.Equal(got, want) {
			t.Errorf("go %s: the files %v, the go command's %v", c.goLine, got, want)
		}
		if got := m.LeftOut(); !slices.Equal(got, c.leftOut) {
			t.Errorf("go %s: left out %v, want %v", c.goLine, got, c.leftOut)
		}
		if want := hashZip(t, ref); m.ZipHash != want || hashZip(t, rewrite(t, m)) != want {
			t.Errorf("go %s: hash %s, want %s", c.goLine, m.ZipHash, want)
		}
	}
}

// TestR_GO_010_AServedZipIsReadAsTheGoCommandChecksIt: a zip a module proxy serves is read whole, with the h1: hash the go command
// computes of it (dirhash.HashZip), wherever zip.CheckZip takes it: with vendored packages, as the zips of golang.org/toolchain hold them,
// with folder entries, hg's archival file, the go.mod of the module it is a fork of, a go.mod that does not parse and a go.mod under
// `+incompatible`. What a publish leaves out is in neither its files nor its hash. Zips of a few hundred bytes.
func TestR_GO_010_AServedZipIsReadAsTheGoCommandChecksIt(t *testing.T) {
	const incompatible = "v3.1.0+incompatible"
	with := func(more tree) tree {
		files := baseTree("1.24")
		maps.Copy(files, more)
		return files
	}
	for name, c := range map[string]struct {
		version string
		files   tree
		folders bool
		goMod   string // the module the go.mod read names, "" for none read
	}{
		"vendored packages": {testVersion, with(tree{"src/vendor/modules.txt": "# x\n", "src/cmd/vendor/example.org/dep/dep.go": "package dep\n"}), false, testPath},
		"folder entries":    {testVersion, with(nil), true, testPath},
		"hg's archival":     {testVersion, with(tree{".hg_archival.txt": "repo: 0\n"}), false, testPath},
		"a fork's go.mod":   {testVersion, with(tree{"go.mod": "module example.com/original\n"}), false, "example.com/original"},
		"a broken go.mod":   {testVersion, with(tree{"go.mod": "module example.com/lib\nrequire (\n"}), false, ""},
		"+incompatible":     {incompatible, with(nil), false, testPath},
		"no go.mod":         {testVersion, tree{"lib.go": "package lib\n"}, false, ""},
	} {
		z := gitArchive(t, testPath, c.version, c.files)
		if !c.folders {
			var es []entry
			for _, n := range slices.Sorted(maps.Keys(c.files)) {
				es = append(es, entry{name: testPath + "@" + c.version + "/" + n, content: c.files[n]})
			}
			z = craft(t, es...)
		}
		if err := checkZip(t, z, testPath, c.version); err != nil {
			t.Fatalf("%s: the go command refuses the zip: %v", name, err)
		}
		m, err := readServed(z, testPath, c.version)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if want := slices.Sorted(maps.Keys(c.files)); !slices.Equal(fileNames(m), want) || m.Rewritten() {
			t.Errorf("%s: the files %v, rewritten %v; want %v as they are", name, fileNames(m), m.Rewritten(), want)
		}
		if want := hashZip(t, z); m.ZipHash != want {
			t.Errorf("%s: %s, the go command's %s", name, m.ZipHash, want)
		}
		mod, held := c.files["go.mod"]
		if !held {
			mod = "module " + testPath + "\n"
		}
		read := ""
		if m.GoMod != nil {
			read = m.GoMod.Module
		}
		if want, _ := gomodfile.Hash([]byte(mod)); string(m.Mod) != mod || m.ModHash != want || read != c.goMod {
			t.Errorf("%s: the .mod %q, %s, read as of %q; want %q, %s, %q", name, m.Mod, m.ModHash, read, mod, want, c.goMod)
		}
	}
}

// TestR_GO_010_AServedZipIsRefusedWhereAPublishLeavesOut: what a publish drops and writes anew without, a proxy's zip is refused for where
// the go command refuses it: a go.mod below the root, a folder entry whose path is not clean, collides with a file or declares content.
// Zips of a few hundred bytes.
func TestR_GO_010_AServedZipIsRefusedWhereAPublishLeavesOut(t *testing.T) {
	gomod := entry{name: testPrefix + "go.mod", content: "module example.com/lib\n"}
	for name, z := range map[string][]byte{
		"a go.mod of another module":        craft(t, gomod, entry{name: testPrefix + "tools/go.mod", content: "module example.com/lib/tools\n"}),
		"a GO.MOD below the root":           craft(t, gomod, entry{name: testPrefix + "vendor/a/GO.MOD", content: "module a\n"}),
		"a folder's path that is not clean": craft(t, gomod, entry{name: testPrefix + "a/../b/"}),
		"a folder's name Windows reserves":  craft(t, gomod, entry{name: testPrefix + "con/"}),
		"a folder and a file of one name":   craft(t, gomod, entry{name: testPrefix + "a", content: "a"}, entry{name: testPrefix + "A/"}),
	} {
		if _, err := read(z, testPath, testVersion); err != nil {
			t.Errorf("%s: a publish refuses it: %v", name, err)
		}
		if !goRefuses(t, z, testVersion) {
			t.Errorf("%s: the go command takes it", name)
		}
		if _, err := readServed(z, testPath, testVersion); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	full := bytes.ReplaceAll(craft(t, gomod, entry{name: testPrefix + "a_", content: "a"}), []byte(testPrefix+"a_"), []byte(testPrefix+"a/"))
	if _, err := dirhash.HashZip(onDisk(t, full), dirhash.Hash1); err == nil {
		t.Error("the go command hashes a folder entry with content")
	}
	if _, err := readServed(full, testPath, testVersion); !errors.Is(err, ErrInvalid) {
		t.Errorf("a folder entry with content: %v, want ErrInvalid", err)
	}
}

// TestR_GO_005_AZipWithoutGoModHasTheSynthesizedMod: the `.mod` of a zip without go.mod is the one the go command synthesizes; only such
// a zip carries a version `+incompatible` (Q-GO-7).
func TestR_GO_005_AZipWithoutGoModHasTheSynthesizedMod(t *testing.T) {
	files := baseTree("1.24")
	delete(files, "go.mod")
	m, err := read(gitArchive(t, testPath, "v3.1.0+incompatible", files), testPath, "v3.1.0+incompatible")
	if err != nil {
		t.Fatal(err)
	}
	if string(m.Mod) != "module example.com/lib\n" || m.GoMod != nil {
		t.Errorf("Mod %q, GoMod %+v", m.Mod, m.GoMod)
	}
	if _, err := read(gitArchive(t, testPath, "v3.1.0+incompatible", baseTree("1.24")), testPath, "v3.1.0+incompatible"); !errors.Is(err, ErrInvalid) {
		t.Errorf("+incompatible with a go.mod: %v", err)
	}
}

// TestR_GO_005_TheREADMEIsCut: a README longer than 64 KiB is kept up to 64 KiB and marked.
func TestR_GO_005_TheREADMEIsCut(t *testing.T) {
	files := baseTree("1.24")
	delete(files, "README.md")
	files["README"] = strings.Repeat("a", MaxReadmeBytes+10)
	m, err := read(gitArchive(t, testPath, testVersion, files), testPath, testVersion)
	if err != nil {
		t.Fatal(err)
	}
	if m.README.Name != "README" || len(m.README.Text) != MaxReadmeBytes || !m.README.Cut {
		t.Errorf("README %s, %d bytes, cut %v", m.README.Name, len(m.README.Text), m.README.Cut)
	}
}

// entry is one entry of a zip built for a case: its content, or a declared size with a few bytes of deflated content, or a mode.
type entry struct {
	name     string
	content  string
	declared uint64
	mode     os.FileMode
}

func craft(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		if e.declared == 0 {
			h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
			if e.mode != 0 {
				h.SetMode(e.mode)
			}
			w, err := zw.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(w, e.content); err != nil {
				t.Fatal(err)
			}
			continue
		}
		var raw bytes.Buffer
		fw, _ := flate.NewWriter(&raw, flate.BestCompression)
		_, _ = io.WriteString(fw, e.content)
		_ = fw.Close()
		h := &zip.FileHeader{
			Name: e.name, Method: zip.Deflate, CRC32: crc32.ChecksumIEEE([]byte(e.content)),
			CompressedSize64: uint64(raw.Len()), UncompressedSize64: e.declared,
		}
		w, err := zw.CreateRaw(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(raw.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestR_GO_005_HostileZipsAreRefused: every zip the go command refuses is refused (zip.CheckZip, or zip.Unzip for content that
// inflates past its declared size), a file declared past the format's ratio of 1,032:1 among them, before a byte is inflated; Quader
// refuses besides a link (the go command leaves one out of the zip it writes), a go.mod of another module and `+incompatible` with a
// go.mod.
func TestR_GO_005_HostileZipsAreRefused(t *testing.T) {
	gomod := entry{name: testPrefix + "go.mod", content: "module example.com/lib\n"}
	for _, c := range []struct {
		name    string
		zip     []byte
		version string
		// goRefuses is whether the go command refuses the zip; false where the rule is Quader's alone.
		goRefuses bool
	}{
		{"a path outside the prefix", craft(t, gomod, entry{name: "example.com/other@v1.4.0/a.go", content: "package a\n"}), "", true},
		{"a path outside the prefix's version", craft(t, entry{name: "example.com/lib@v1.4.1/a.go", content: "package a\n"}), "", true},
		{"a path that is not clean", craft(t, entry{name: testPrefix + "a/./b.go", content: "package b\n"}), "", true},
		{"a file name the go command refuses", craft(t, entry{name: testPrefix + "a:b.go", content: "package b\n"}), "", true},
		{"a case collision", craft(t, entry{name: testPrefix + "a.go", content: "package a\n"}, entry{name: testPrefix + "A.go", content: "package a\n"}), "", true},
		{"a case collision of folders", craft(t, entry{name: testPrefix + "x/a.go", content: "package x\n"}, entry{name: testPrefix + "X/b.go", content: "package x\n"}), "", true},
		{"a go.mod not spelt so", craft(t, entry{name: testPrefix + "GO.MOD", content: "module example.com/lib\n"}), "", true},
		{"a go.mod above 16 MiB declared", craft(t, entry{name: testPrefix + "go.mod", content: "module example.com/lib\n", declared: MaxGoModBytes + 1}), "", true},
		{"a LICENSE above 16 MiB declared", craft(t, gomod, entry{name: testPrefix + "LICENSE", content: "x", declared: MaxLicenseBytes + 1}), "", true},
		{"files above 500 MiB declared", craft(t, gomod,
			entry{name: testPrefix + "a.bin", content: "x", declared: 300 << 20}, entry{name: testPrefix + "b.bin", content: "x", declared: 300 << 20}), "", true},
		{"a file that inflates past its declared size", craft(t, gomod, entry{name: testPrefix + "a.go", content: strings.Repeat("a", 1000), declared: 10}), "", true},
		{"a version that is not canonical", craft(t, entry{name: "example.com/lib@v1.4/a.go", content: "package a\n"}), "v1.4", true},
		{"a major version the path does not carry", craft(t, entry{name: "example.com/lib@v2.0.0/a.go", content: "package a\n"}), "v2.0.0", true},
		{"a link", craft(t, gomod, entry{name: testPrefix + "link", content: "lib.go", mode: os.ModeSymlink | 0o777}), "", false},
		// A few bytes deflated, declared past 1,032:1 and the reader's allowance of 128 KiB: refused before a byte is inflated (Q-GO-24).
		{"a file past the format's ratio", craft(t, gomod, entry{name: testPrefix + "zeros.bin", content: "\x00", declared: MaxRatio*16 + 128<<10 + 1}), "", true},
		{"a go.mod of another module", craft(t, entry{name: testPrefix + "go.mod", content: "module example.com/other\n"}), "", false},
		{"a go.mod that does not parse", craft(t, entry{name: testPrefix + "go.mod", content: "module example.com/lib\nrequire (\n"}), "", false},
		{"+incompatible with a go.mod", craft(t, entry{name: "example.com/lib@v3.1.0+incompatible/go.mod", content: "module example.com/lib\n"}), "v3.1.0+incompatible", false},
	} {
		v := testVersion
		if c.version != "" {
			v = c.version
		}
		m, err := read(c.zip, testPath, v)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: read %+v, %v; want ErrInvalid", c.name, m, err)
			continue
		}
		var e *Error
		if !errors.As(err, &e) || e.Rule == "" {
			t.Errorf("%s: %v names no rule", c.name, err)
		}
		if got := goRefuses(t, c.zip, v); got != c.goRefuses {
			t.Errorf("%s: the go command refuses %v, want %v", c.name, got, c.goRefuses)
		}
		// A zip a proxy serves is refused where the go command refuses it, and for a link besides, which the reader takes from nobody.
		if _, err := readServed(c.zip, testPath, v); (err != nil) != (c.goRefuses || c.name == "a link") || (err != nil && !errors.Is(err, ErrInvalid)) {
			t.Errorf("%s, served by a proxy: %v; the go command refuses it: %v", c.name, err, c.goRefuses)
		}
	}
}

// goRefuses reports whether the go command refuses a zip: zip.CheckZip, then zip.Unzip, which inflates every file to its declared size.
func goRefuses(t *testing.T, data []byte, v string) bool {
	t.Helper()
	m := module.Version{Path: testPath, Version: v}
	file := onDisk(t, data)
	if _, err := modzip.CheckZip(m, file); err != nil {
		return true
	}
	return modzip.Unzip(filepath.Join(t.TempDir(), "out"), m, file) != nil
}

// TestR_GO_005_TheGoCommandLeavesALinkOut: of a tree with a link the go command zips the files without it, so the go command's zip of
// a module never holds the link Quader refuses.
func TestR_GO_005_TheGoCommandLeavesALinkOut(t *testing.T) {
	dir := t.TempDir()
	for name, content := range baseTree("1.24") {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("lib.go", filepath.Join(dir, "link.go")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	var buf bytes.Buffer
	if err := modzip.CreateFromDir(&buf, module.Version{Path: testPath, Version: testVersion}, dir); err != nil {
		t.Fatal(err)
	}
	if got := names(t, buf.Bytes(), testPrefix); slices.Contains(got, "link.go") {
		t.Errorf("the go command's zip holds the link: %v", got)
	}
	if _, err := read(buf.Bytes(), testPath, testVersion); err != nil {
		t.Errorf("the go command's zip of the tree: %v", err)
	}
}

// TestR_GO_005_AFileOfAPopularModulesRatioIsTaken: a file that deflates by about 120:1, as klauspost/compress v1.20.2's
// xpress/xpress_data_test.go does (121.9:1, Q-GO-24), past the 100:1 of R-ARCH-028's defaults and within the format's 1,032:1, is read
// and hashed as the go command hashes it. 1.4 MiB inflated in the test from about 12 KiB.
func TestR_GO_005_AFileOfAPopularModulesRatioIsTaken(t *testing.T) {
	data := make([]byte, 1<<20+384<<10)
	const hexDigits = "0123456789abcdef"
	x := uint32(1)
	for i := 0; i < 1<<20; i += 2000 {
		x = x*1664525 + 1013904223
		for j := range 8 {
			data[i+j] = hexDigits[x>>(28-4*j)&0xf]
		}
	}
	z := craft(t, entry{name: testPrefix + "go.mod", content: "module example.com/lib\n"}, entry{name: testPrefix + "data_test.go", content: string(data)})
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	c := int64(zr.File[1].CompressedSize64)
	if n := int64(len(data)); n <= 100*c+128<<10 || n > MaxRatio*c {
		t.Fatalf("the fixture deflates %d bytes to %d: not past 100:1 and the allowance, or past %d:1", n, c, MaxRatio)
	}
	m, err := read(z, testPath, testVersion)
	if err != nil {
		t.Fatal(err)
	}
	if want := hashZip(t, z); m.ZipHash != want {
		t.Errorf("h1: %s, the go command's %s", m.ZipHash, want)
	}
	if err := checkZip(t, z, testPath, testVersion); err != nil {
		t.Errorf("the go command refuses the zip: %v", err)
	}
}

// TestR_GO_005_NothingDeflatePacksIsPastTheRatio: deflate packs at most 258 bytes into two bits, 1,032:1, the format's bound (Q-GO-780), so
// a file of zeros, which the go command takes, is read; 1,000:1 refused one of 20 MiB. 20 MiB of zeros in a zip of 21 KiB.
func TestR_GO_005_NothingDeflatePacksIsPastTheRatio(t *testing.T) {
	z := craft(t, entry{name: testPrefix + "go.mod", content: "module example.com/lib\n"}, entry{name: testPrefix + "zeros.bin", content: strings.Repeat("\x00", 20<<20)})
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	if c := zr.File[1].CompressedSize64; 1_000*c+128<<10 >= 20<<20 {
		t.Fatalf("the zeros deflate to %d bytes: the fixture is within 1,000:1", c)
	}
	if _, err := read(z, testPath, testVersion); err != nil {
		t.Errorf("a publish: %v", err)
	}
	if m, err := readServed(z, testPath, testVersion); err != nil || m.ZipHash != hashZip(t, z) {
		t.Errorf("a proxy's: %v", err)
	}
}

// TestR_GO_005_AModuleOfManyFilesIsRead: a zip of more entries than the 10,000 of R-ARCH-028 is read as the go command reads it, up to
// the format's own bound whatever the caller's limits say of the entries (alibaba-cloud-sdk-go v1.63.107 holds 36,180); one above it is
// refused with the bound in the sentence, before a record is read. A zip of 10,002 empty files, 1.2 MB, and the 98 bytes that end a zip
// which declares one entry more than the bound.
func TestR_GO_005_AModuleOfManyFilesIsRead(t *testing.T) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create(testPrefix + "go.mod")
	if err == nil {
		_, err = w.Write([]byte("module example.com/lib\n"))
	}
	files := untrusted.DefaultLimits().Entries + 1
	for i := 0; i < files && err == nil; i++ {
		_, err = zw.CreateRaw(&zip.FileHeader{Name: testPrefix + "testdata/" + strconv.Itoa(i)})
	}
	if err = errors.Join(err, zw.Close()); err != nil {
		t.Fatal(err)
	}
	m, err := read(b.Bytes(), testPath, testVersion)
	if err != nil {
		t.Fatal(err)
	}
	if want := hashZip(t, b.Bytes()); len(m.Files) != files+1 || m.Rewritten() || m.ZipHash != want {
		t.Errorf("read %d files, rewritten %v, %s; want %d as they are, %s", len(m.Files), m.Rewritten(), m.ZipHash, files+1, want)
	}

	want := fmt.Sprintf("the archive holds more than %d entries", MaxEntries)
	if _, err := read(zipEndOf(MaxEntries+1), testPath, testVersion); !errors.Is(err, ErrInvalid) || !untrusted.IsTooLarge(err) || err.Error() != want {
		t.Errorf("one entry above the bound: %v, want %q", err, want)
	}
	if _, err := read(zipEndOf(MaxEntries), testPath, testVersion); !errors.Is(err, ErrInvalid) || untrusted.IsTooLarge(err) {
		t.Errorf("as many entries as the bound: %v, want another refusal than the bound's", err)
	}
}

// TestR_GO_005_TheNamesOfAModuleHaveABoundOfTheirOwn: the names of a module's files are held to the format's bound whatever the caller's
// limits say of them, above the 22,983,285 bytes of the largest module measured (Q-GO-781). No zip: the reader's own test crosses a
// declared bound (TestR_ARCH_028_ZipDeclaredLimits).
func TestR_GO_005_TheNamesOfAModuleHaveABoundOfTheirOwn(t *testing.T) {
	const largest = 22_983_285
	for _, l := range []untrusted.Limits{{}, untrusted.DefaultLimits(), {NameBytes: 1}} {
		if got := Limits(l).NameBytes; got != MaxNameBytes || got < largest*5/4 {
			t.Errorf("the names may hold %d bytes, want %d, a quarter above %d", got, MaxNameBytes, largest)
		}
	}
}

// zipEndOf is the end of a zip that declares n entries, in a zip64 record, and holds none.
func zipEndOf(n uint64) []byte {
	le := binary.LittleEndian
	b := le.AppendUint64([]byte("PK\x06\x06"), 44) // the zip64 record, its size without the first 12 bytes
	b = le.AppendUint32(b, 45<<16|45)              // the versions
	b = le.AppendUint64(b, 0)                      // two disk numbers
	b = le.AppendUint64(le.AppendUint64(b, n), n)
	b = le.AppendUint64(le.AppendUint64(b, 0), 0) // the directory's size and offset
	b = append(b, "PK\x06\x07"...)                // its locator
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(le.AppendUint64(b, 0), 1)
	b = append(b, "PK\x05\x06"...) // the end record, every field of it all ones
	b = le.AppendUint32(b, 0)
	b = le.AppendUint64(le.AppendUint32(b, 1<<32-1), 1<<64-1)
	return le.AppendUint16(b, 0)
}

// treeFile is a file of a tree of names alone, for golang.org/x/mod/zip's CheckFiles.
type treeFile string

func (f treeFile) Path() string                 { return string(f) }
func (f treeFile) Lstat() (os.FileInfo, error)  { return treeInfo(f), nil }
func (f treeFile) Open() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("")), nil }

type treeInfo string

func (i treeInfo) Name() string     { return path.Base(string(i)) }
func (treeInfo) Size() int64        { return 0 }
func (treeInfo) Mode() os.FileMode  { return 0o644 }
func (treeInfo) ModTime() time.Time { return time.Time{} }
func (treeInfo) IsDir() bool        { return false }
func (treeInfo) Sys() any           { return nil }

// TestR_GO_005_NamesCollideAsTheGoCommandSaysTheyDo: a tree whose names differ only by case, in the file or in a folder, or that holds a
// path as a file and as a folder is refused exactly where golang.org/x/mod/zip.CheckFiles refuses it, letters whose case folds to more
// than two (k and the Kelvin sign, s and the long s) among them. 20,000 trees of two to four names, from a fixed seed.
func TestR_GO_005_NamesCollideAsTheGoCommandSaysTheyDo(t *testing.T) {
	parts := []string{"a", "A", "a-b", "a.b", "k", "K", "\u212a", "s", "\u017f", "é", "É"}
	rnd := rand.New(rand.NewPCG(1, 2))
	refused := 0
	for range 20_000 {
		seen := map[string]bool{}
		var ours []File
		var theirs []modzip.File
		for range 2 + rnd.IntN(3) {
			segs := make([]string, 1+rnd.IntN(3))
			for i := range segs {
				segs[i] = parts[rnd.IntN(len(parts))]
			}
			if n := strings.Join(segs, "/"); !seen[n] {
				seen[n] = true
				ours, theirs = append(ours, File{Name: n}), append(theirs, treeFile(n))
			}
		}
		err := collisions(ours)
		_, want := modzip.CheckFiles(theirs)
		if (err != nil) != (want != nil) {
			t.Fatalf("%q: %v, the go command: %v", theirs, err, want)
		}
		if err != nil {
			refused++
		}
	}
	if refused < 1_000 || refused > 19_000 {
		t.Errorf("%d of 20,000 trees are refused: the names are no test of both answers", refused)
	}
}

// TestR_GO_005_TheCheckOfTheNamesKeepsNothingPerFolder: the check for names equal under case folding takes no memory of its own, however
// many folders a path has. 64 names of 1,000 folders, 128 KB.
func TestR_GO_005_TheCheckOfTheNamesKeepsNothingPerFolder(t *testing.T) {
	files := make([]File, 64)
	for i := range files {
		files[i].Name = "f" + strconv.Itoa(i) + strings.Repeat("/A", 1_000)
	}
	var err error
	if n := testing.AllocsPerRun(5, func() { err = collisions(files) }); n != 0 || err != nil {
		t.Errorf("%v allocations, %v; want none", n, err)
	}
}
