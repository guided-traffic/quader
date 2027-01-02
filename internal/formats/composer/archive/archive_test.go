package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

const doc = "{\n    \"name\": \"foo/bar\"\n}\n"

// build writes a zip of the named entries; a name ending in "/" is a directory, any other holds doc, or body when given.
func build(t testing.TB, body string, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, n := range names {
		f, err := w.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(n, "/") {
			content := doc
			if body != "" {
				content = body
			}
			if _, err := f.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func read(data []byte) ([]byte, string, error) {
	return ComposerJSON(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.Limits{})
}

func detail(err error) (string, string) {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code, e.Detail
	}
	return "", ""
}

const (
	noJSON   = "The archive is not one Quader reads: No composer.json found either at the top level or within the topmost directory."
	manyTops = "The archive is not one Quader reads: Archive has more than one top level entry, and no composer.json was found on the top " +
		"level, so it's an invalid archive. Top level paths found were: "
)

func twin(entry, of string) string {
	return "The archive is not one Quader reads: entry \"" + entry + "\" is another spelling of " + of + "."
}

// R-COMPOSER-010: composer.json is found where Composer finds it, by the cases of tests/Composer/Test/Util/ZipTest.php at Composer's
// tag 2.11.4, each fixture's entries (listed from its zip) rebuilt in the test, and Quader's own.
func TestR_COMPOSER_010_ComposerJSONIsFoundAsComposerFindsIt(t *testing.T) {
	for _, c := range []struct {
		name    string
		entries []string
		found   string // the entry read, or "" for a refusal with want
		want    string
	}{
		{"root.zip", []string{"composer.json"}, "composer.json", ""},
		{"folder.zip", []string{"foo/", "foo/composer.json"}, "foo/composer.json", ""},
		{"single-sub.zip", []string{"sub/", "sub/composer.json"}, "sub/composer.json", ""},
		{
			"metadata.zip",
			[]string{"folder/composer.json", "folder/src/A.php", "Thumbs.db", "._folder", "__MACOSX/folder/._composer.json"},
			"folder/composer.json", "",
		},
		{
			"multiple.zip",
			[]string{"folder1/", "folder1/.DS_Store", "folder1/composer.json", "folder2/", "folder2/composer.json"},
			"",
			manyTops + "folder1/,folder2/.",
		},
		{"nojson.zip", []string{"foo/"}, "", noJSON},
		{"subfolders.zip", []string{"sub/", "sub/folder/", "sub/folder/composer.json"}, "", noJSON},
		{"empty.zip", nil, "", noJSON},
		// Quader's: a root file wins beside other top-level entries; a top-level file beside the directory is a second top-level entry;
		// a directory without its own entry counts once; the other metadata names; a name with "\" is one top-level file.
		{"root beside others", []string{"a/", "a/composer.json", "b/x", "composer.json"}, "composer.json", ""},
		{"a file beside the directory", []string{"pkg/composer.json", "README.md"}, "", manyTops + "pkg/,README.md."},
		{"no directory entries", []string{"pkg/src/A.php", "pkg/composer.json", "pkg/tests/B.php"}, "pkg/composer.json", ""},
		{"metadata names", []string{".DS_Store", "desktop.INI", ".AppleDouble/x", "p/composer.json"}, "p/composer.json", ""},
		{"metadata names/2", []string{".fseventsd", ".Spotlight-V100", ".Trashes", "p/composer.json"}, "p/composer.json", ""},
		{"a backslash", []string{`pkg\composer.json`}, "", noJSON},
		{"a directory named composer.json", []string{"composer.json/", "composer.json/composer.json"}, "composer.json/composer.json", ""},
		// The file read has one spelling; another composer.json than the one Composer reads may be spelled as it likes. A top folder is a
		// name, not a pattern.
		{"root beside a test's", []string{"composer.json", "Tests/Composer.json"}, "composer.json", ""},
		{"a folder of pattern characters", []string{"a[b]*/composer.json", "a[b]*/x"}, "a[b]*/composer.json", ""},
		{"two cases at the root", []string{"composer.json", "Composer.json"}, "", twin("Composer.json", "composer.json")},
		{"two cases in the folder", []string{"pkg/composer.json", "pkg/Composer.json"}, "", twin("pkg/Composer.json", "pkg/composer.json")},
		{"two cases in such a folder", []string{"a[b]/composer.json", "a[b]/Composer.json"}, "", twin("a[b]/Composer.json", "a[b]/composer.json")},
	} {
		data := build(t, "", c.entries...)
		if len(data) >= 1024 {
			t.Fatalf("%s: the archive has %d bytes", c.name, len(data))
		}
		got, name, err := read(data)
		if c.found != "" {
			if err != nil || name != c.found || string(got) != doc {
				t.Errorf("%s: %q %q %v, want %s", c.name, name, got, err, c.found)
			}
			continue
		}
		if code, d := detail(err); code != errs.CodeComposerInvalidArchive || d != c.want {
			t.Errorf("%s: %v,\nwant %s", c.name, err, c.want)
		}
	}
}

// R-COMPOSER-010: composer.json is read to 1 MiB; what the untrusted reader refuses is refused as an invalid archive.
func TestR_COMPOSER_010_TheArchiveIsBoundedAndUntrusted(t *testing.T) {
	big := build(t, strings.Repeat(" ", MaxComposerJSON+1), "composer.json")
	if len(big) >= 1024*2 {
		t.Fatalf("the archive has %d bytes", len(big))
	}
	_, _, err := read(big)
	if code, d := detail(err); code != errs.CodeComposerInvalidArchive || !strings.Contains(d, `entry "composer.json" is larger than 1048576 bytes`) {
		t.Errorf("a composer.json of 1 MiB + 1 byte: %v", err)
	}
	if e := (*errs.Error)(nil); !errors.As(err, &e) || e.Status() != 422 {
		t.Errorf("a composer.json of 1 MiB + 1 byte: %v, want 422", err)
	}
	twice := build(t, "", "composer.json", "composer.json")
	for name, data := range map[string][]byte{"not a zip": []byte("PK\x03\x04 not a zip"), "a name twice": twice, "nothing": nil} {
		if code, _ := detail(func() error { _, _, err := read(data); return err }()); code != errs.CodeComposerInvalidArchive {
			t.Errorf("%s: %s", name, code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	data := build(t, "", "composer.json")
	if _, _, err := ComposerJSON(ctx, bytes.NewReader(data), int64(len(data)), untrusted.Limits{}); !errors.Is(err, context.Canceled) {
		t.Errorf("an ended context: %v", err)
	}
}

// R-COMPOSER-010, R-COMPOSER-025: an archive of more files than R-ARCH-028's 10,000 has its composer.json and its README read within the
// format's own bounds (Q-COMPOSER-15600). Unit, one zip of 10,001 entries built here, about 1 MB.
func TestR_COMPOSER_010_AnArchiveOfManyFilesIsRead(t *testing.T) {
	names := make([]string, 0, 10_001)
	for i := range 9_999 {
		names = append(names, fmt.Sprintf("pkg/d%d/", i))
	}
	data := build(t, "", append(names, "pkg/composer.json", "pkg/README.md")...)
	t.Logf("the archive is %d bytes", len(data))
	if got, name, err := read(data); err != nil || name != "pkg/composer.json" || string(got) != doc {
		t.Errorf("composer.json: %q of %q, %v", got, name, err)
	}
	r, found, err := ReadReadme(t.Context(), bytes.NewReader(data), int64(len(data)), untrusted.Limits{}, "")
	if err != nil || !found || r.File != "README.md" {
		t.Errorf("the README: %+v, %v, %v", r, found, err)
	}
}

// R-COMPOSER-010: an archive's directory has the format's own bounds of entries and names, which a caller does not raise; the other bounds
// are the caller's or the defaults. Unit: an end record alone, 98 bytes, that declares the entries; the reader refuses it before it reads any.
func TestR_COMPOSER_010_TheDirectoryHasTheFormatsOwnBounds(t *testing.T) {
	for entries, want := range map[uint64]string{
		200_000: "the central directory is smaller than its entries",
		200_001: "the archive holds more than 200000 entries",
	} {
		le := binary.LittleEndian
		end := append(le.AppendUint64([]byte("PK\x06\x06"), 44), make([]byte, 12)...)              // the zip64 record; its versions and its part
		end = append(le.AppendUint64(le.AppendUint64(end, entries), entries), make([]byte, 16)...) // no directory, at offset 0
		end = le.AppendUint32(append(append(end, "PK\x06\x07"...), make([]byte, 12)...), 1)        // its locator
		end = append(append(end, "PK\x05\x06\x00\x00\x00\x00"...), bytes.Repeat([]byte{0xff}, 12)...)
		end = append(end, 0, 0)
		_, _, err := ComposerJSON(t.Context(), bytes.NewReader(end), int64(len(end)), untrusted.Limits{Entries: 1_000_000})
		if code, d := detail(err); code != errs.CodeComposerInvalidArchive || !strings.Contains(d, want) {
			t.Errorf("%d entries: %v, want %q", entries, err, want)
		}
	}
	l, d := Limits(untrusted.Limits{NameBytes: 3, UncompressedBytes: 512 << 10}), untrusted.DefaultLimits()
	if l.Entries != 200_000 || l.NameBytes != 32<<20 || l.UncompressedBytes != 512<<10 || l.StreamBytes != d.StreamBytes || l.Ratio != d.Ratio {
		t.Errorf("the bounds of an archive are %+v; want its own of entries and names, and the caller's or the defaults of the rest", l)
	}
}

// R-COMPOSER-010: PHP's dirname, which tells a top-level entry.
func TestR_COMPOSER_010_DirnameAsPHP(t *testing.T) {
	for in, want := range map[string]string{
		"composer.json": ".", "foo/": ".", "foo//": ".", "foo/composer.json": "foo", "a/b/c": "a/b",
		"a//b": "a", "/x": "/", "//x": "/", "/": "/", "": "", `a\b`: ".",
	} {
		if got := dirname(in); got != want {
			t.Errorf("dirname(%q) = %q, want %q", in, got, want)
		}
	}
}

// R-COMPOSER-010: whatever the bytes, ComposerJSON answers composer.json of at most 1 MiB or composer_invalid_archive, and never panics.
func FuzzR_COMPOSER_010_ComposerJSON(f *testing.F) {
	f.Add(build(f, "", "composer.json"))
	f.Add(build(f, "", "foo/", "foo/composer.json"))
	f.Add(build(f, "", "folder1/composer.json", "folder2/composer.json"))
	f.Add(build(f, "", "__MACOSX/x", "p/composer.json"))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, name, err := read(data)
		if err != nil {
			if code, _ := detail(err); code != errs.CodeComposerInvalidArchive {
				t.Fatalf("%v", err)
			}
			return
		}
		if len(got) > MaxComposerJSON || !strings.HasSuffix(name, fileName) {
			t.Fatalf("%q of %d bytes", name, len(got))
		}
	})
}

// zipOf writes a zip of the files, by name.
func zipOf(t testing.TB, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, n := range slices.Sorted(maps.Keys(files)) {
		f, err := w.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(files[n])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestR_COMPOSER_025_TheReadmeIsReadBesideComposerJSON: the README is the file composer.json's readme names, relative to the directory
// composer.json is in, else README.md there in any case; a name that leaves the directory and a missing file are none; a README over
// 64 KiB is cut.
func TestR_COMPOSER_025_TheReadmeIsReadBesideComposerJSON(t *testing.T) {
	long := strings.Repeat("x", MaxReadme+10)
	for _, c := range []struct {
		name  string
		files map[string]string
		named string
		file  string
		text  string
		cut   bool
	}{
		{name: "README.md at the root", files: map[string]string{"composer.json": doc, "README.md": "# Hello"}, file: "README.md", text: "# Hello"},
		{
			name: "in a forge's top directory, in another case", files: map[string]string{"acme-1a2b/composer.json": doc, "acme-1a2b/Readme.MD": "hi"},
			file: "Readme.MD", text: "hi",
		},
		{
			name: "the file readme names", files: map[string]string{"composer.json": doc, "README.md": "md", "docs/README.rst": "rst"},
			named: "docs/README.rst", file: "docs/README.rst", text: "rst",
		},
		{name: "a named file that is not there", files: map[string]string{"composer.json": doc, "README.md": "md"}, named: "README.txt"},
		{name: "a name that leaves the package", files: map[string]string{"pkg/composer.json": doc, "README.md": "outside"}, named: "../README.md"},
		{name: "a README outside composer.json's directory", files: map[string]string{"pkg/composer.json": doc, "other/README.md": "no"}},
		{name: "no composer.json", files: map[string]string{"README.md": "no"}},
		{name: "cut at 64 KiB", files: map[string]string{"composer.json": doc, "README.md": long}, file: "README.md", text: long[:MaxReadme], cut: true},
	} {
		data := zipOf(t, c.files)
		r, found, err := ReadReadme(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.Limits{}, c.named)
		switch {
		case err != nil:
			t.Errorf("%s: %v", c.name, err)
		case found != (c.file != ""):
			t.Errorf("%s: found %v (%q)", c.name, found, r.File)
		case r.File != c.file || string(r.Text) != c.text || r.Cut != c.cut:
			t.Errorf("%s: %q, %d bytes, cut %v", c.name, r.File, len(r.Text), r.Cut)
		}
	}
	if _, found, err := ReadReadme(context.Background(), bytes.NewReader([]byte("not a zip")), 9, untrusted.Limits{}, ""); found || err != nil {
		t.Errorf("an archive the reader refuses: found %v, %v", found, err)
	}
}
