package dist

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// source serves bytes as the spool of an upload.
type source []byte

func (s source) Size() int64                    { return int64(len(s)) }
func (s source) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(s)), nil }
func (s source) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(s), nil }
func entry(name, body string) [2]string         { return [2]string{name, body} }
func metadata(name, version string) string {
	return "Metadata-Version: 2.4\nName: " + name + "\nVersion: " + version + "\n"
}

// zipOf builds a zip of the entries, a few hundred bytes.
func zipOf(t *testing.T, entries ...[2]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, e := range entries {
		w, err := zw.Create(e[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// tarGzOf builds a tar.gz of the entries; "global header <key>" is a PAX global header with that record, "program <name>" an executable
// file, "link <name>" a symbolic link to the body.
func tarGzOf(t *testing.T, entries ...[2]string) []byte {
	t.Helper()
	var b bytes.Buffer
	gw := gzip.NewWriter(&b)
	tw := tar.NewWriter(gw)
	for _, e := range entries {
		if key, ok := strings.CutPrefix(e[0], "global header "); ok {
			h := tar.Header{Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{key: e[1]}, Format: tar.FormatPAX}
			if err := tw.WriteHeader(&h); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if name, ok := strings.CutPrefix(e[0], "link "); ok {
			if err := tw.WriteHeader(&tar.Header{Name: name, Linkname: e[1], Mode: 0o777, Typeflag: tar.TypeSymlink}); err != nil {
				t.Fatal(err)
			}
			continue
		}
		name, program := strings.CutPrefix(e[0], "program ")
		mode := int64(0o644)
		if program {
			mode = 0o755
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(e[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, e[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Code != code || e.Kind != errs.Invalid {
		t.Fatalf("got %v, want 400 %s", err, code)
	}
}

// TestR_PYPI_005_TheMetadataIsReadFromTheDistribution: a wheel's METADATA and a source distribution's PKG-INFO, of a tar.gz and of a
// zip, are read with their fields; a wheel's is kept byte for byte for its companion (R-PYPI-008). Archives of a few hundred bytes.
func TestR_PYPI_005_TheMetadataIsReadFromTheDistribution(t *testing.T) {
	const meta = "Metadata-Version: 2.4\r\nName: Foo.Bar\r\nVersion: 1.0\r\nSummary: A foo\r\nRequires-Python: >=3.9\r\n" +
		"Requires-Dist: six>=1.0\r\nRequires-Dist: attrs; extra == \"x\"\r\nProvides-Extra: x\r\nClassifier: License :: OSI Approved :: MIT License\r\n" +
		"Project-URL: Source, https://example.org/foo\r\nKeywords: foo,bar\r\nAuthor: Ann\r\nMaintainer: Bob\r\nHome-page: https://example.org\r\n" +
		"Description-Content-Type: text/markdown\r\n\r\n# Foo\r\n\r\nThe description.\r\n"
	ctx := context.Background()
	cases := map[string]struct {
		file string
		body []byte
	}{
		"wheel":                {"foo_bar-1.0-py3-none-any.whl", zipOf(t, entry("foo_bar/__init__.py", ""), entry("foo_bar-1.0.dist-info/METADATA", meta), entry("foo_bar-1.0.dist-info/RECORD", ""))},
		"sdist":                {"foo_bar-1.0.tar.gz", tarGzOf(t, entry("foo_bar-1.0/setup.py", ""), entry("foo_bar-1.0/PKG-INFO", meta), entry("foo_bar-1.0/src/foo_bar.egg-info/PKG-INFO", meta))},
		"sdist zip":            {"Foo.Bar-1.0.zip", zipOf(t, entry("Foo.Bar-1.0/PKG-INFO", meta))},
		"sdist ./":             {"foo_bar-1.0.tar.gz", tarGzOf(t, entry("./foo_bar-1.0/PKG-INFO", meta))},
		"sdist of git archive": {"foo_bar-1.0.tar.gz", tarGzOf(t, entry("global header comment", "0a0a0a0a"), entry("foo_bar-1.0/PKG-INFO", meta))},
		"1.0.0 file":           {"foo_bar-1.0.0-py3-none-any.whl", zipOf(t, entry("foo_bar-1.0.0.dist-info/METADATA", meta))},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m, err := Read(ctx, source(c.body), mustParse(t, c.file), untrusted.DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			if m.Name != "Foo.Bar" || m.Version.String() != "1.0" || m.Summary != "A foo" || m.RequiresPython != ">=3.9" ||
				len(m.RequiresDist) != 2 || m.ProvidesExtra[0] != "x" || m.License != "OSI Approved :: MIT License" ||
				m.ProjectURLs[0] != "Source, https://example.org/foo" || m.Keywords != "foo,bar" || m.Author != "Ann" || m.Maintainer != "Bob" ||
				m.HomePage != "https://example.org" || m.DescriptionContentType != "text/markdown" || m.Description != "# Foo\r\n\r\nThe description." {
				t.Fatalf("read %+v", m)
			}
			if string(m.Raw) != meta {
				t.Fatal("the raw metadata is not the file's bytes")
			}
		})
	}
}

// TestR_PYPI_005_TheFieldsOfTheMetadata: continuation lines, the license's order of precedence, and the three required fields.
func TestR_PYPI_005_TheFieldsOfTheMetadata(t *testing.T) {
	m, err := ParseMetadata([]byte(metadata("six", "1.17") + "License: MIT\n  and more\nClassifier: License :: X\nDescription: old\n        |style\n"))
	if err != nil {
		t.Fatal(err)
	}
	if m.License != "MIT\nand more" || m.Description != "old\n|style" || m.Version.Canonical() != "1.17" {
		t.Fatalf("read %+v", m)
	}
	m, _ = ParseMetadata([]byte(metadata("six", "1.0") + "License-Expression: MIT OR Apache-2.0\nLicense: other\n"))
	if m.License != "MIT OR Apache-2.0" {
		t.Fatalf("the license expression comes first, read %q", m.License)
	}
	for name, c := range map[string]struct{ raw, code string }{
		"no Metadata-Version":  {"Name: six\nVersion: 1.0\n", errs.CodeInvalidDistribution},
		"no Name":              {"Metadata-Version: 2.1\nVersion: 1.0\n", errs.CodeInvalidDistribution},
		"no Version":           {"Metadata-Version: 2.1\nName: six\n", errs.CodeInvalidDistribution},
		"a name refused":       {metadata("six.", "1.0"), errs.CodeInvalidName},
		"a version refused":    {metadata("six", "one"), errs.CodeInvalidVersion},
		"a line of no field":   {metadata("six", "1.0") + "nothing\n", errs.CodeInvalidDistribution},
		"a continuation first": {" Name: six\n", errs.CodeInvalidDistribution},
		"a line beyond 64 KiB": {metadata("six", "1.0") + "Summary: " + strings.Repeat("x", MaxLineBytes) + "\n", errs.CodeInvalidDistribution},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseMetadata([]byte(c.raw))
			wantCode(t, err, c.code)
		})
	}
}

// TestR_PYPI_005_ARequiresPythonIsBounded: a Requires-Python of 4,096 characters, of several bytes each, is read whole, one of 4,097 is
// refused by its name and not cut: a cut condition is another one. Two texts of 8 KB, microseconds.
func TestR_PYPI_005_ARequiresPythonIsBounded(t *testing.T) {
	longest := strings.Repeat("ü", 4096)
	m, err := ParseMetadata([]byte(metadata("six", "1.0") + "Requires-Python: " + longest + "\n"))
	if err != nil || m.RequiresPython != longest {
		t.Fatalf("4,096 characters: %d bytes read, %v", len(m.RequiresPython), err)
	}
	_, err = ParseMetadata([]byte(metadata("six", "1.0") + "Requires-Python: " + longest + "x\n"))
	wantCode(t, err, errs.CodeInvalidDistribution)
	if e, _ := errs.As(err); e.Detail != "The metadata's Requires-Python is longer than 4,096 characters." {
		t.Errorf("the refusal says %q", e.Detail)
	}
}

// TestR_PYPI_005_AMetadataThatDisagreesWithTheFileNameIsRefused: the file name, the metadata and the wheel's .dist-info directory are
// one project and one version (Q-PYPI-7); a disagreement of the metadata is invalid_filename, of the directory invalid_distribution.
func TestR_PYPI_005_AMetadataThatDisagreesWithTheFileNameIsRefused(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		file string
		body []byte
		code string
	}{
		"a wheel of 1.0 whose metadata says 1.1":       {"six-1.0-py3-none-any.whl", zipOf(t, entry("six-1.0.dist-info/METADATA", metadata("six", "1.1"))), errs.CodeInvalidFilename},
		"a wheel whose metadata names another project": {"six-1.0-py3-none-any.whl", zipOf(t, entry("six-1.0.dist-info/METADATA", metadata("seven", "1.0"))), errs.CodeInvalidFilename},
		"an sdist whose metadata says 2.0":             {"six-1.0.tar.gz", tarGzOf(t, entry("six-1.0/PKG-INFO", metadata("six", "2.0"))), errs.CodeInvalidFilename},
		"a .dist-info of another version":              {"six-1.0-py3-none-any.whl", zipOf(t, entry("six-1.1.dist-info/METADATA", metadata("six", "1.0"))), errs.CodeInvalidDistribution},
		"a .dist-info of another project":              {"six-1.0-py3-none-any.whl", zipOf(t, entry("seven-1.0.dist-info/METADATA", metadata("six", "1.0"))), errs.CodeInvalidDistribution},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Read(ctx, source(c.body), mustParse(t, c.file), untrusted.DefaultLimits())
			wantCode(t, err, c.code)
		})
	}
	if err := Agree(mustParse(t, "Foo.Bar-1.0.0.tar.gz"), "foo_bar", "1", "the form"); err != nil {
		t.Fatalf("foo_bar 1 is Foo.Bar 1.0.0: %v", err)
	}
}

// TestR_PYPI_005_ArchivesTheReaderRefuses: the archives of R-ARCH-028 that are not a distribution Quader reads are refused with
// invalid_distribution and nothing else: no metadata, two, an entry outside the archive, a damaged archive, a metadata entry beyond its
// bound. The kit's check 6 adds the archives of millions of entries and of gigabytes.
func TestR_PYPI_005_ArchivesTheReaderRefuses(t *testing.T) {
	ctx := context.Background()
	meta := metadata("six", "1.0")
	wheel := "six-1.0-py3-none-any.whl"
	for name, c := range map[string]struct {
		file string
		body []byte
	}{
		"a wheel without METADATA":          {wheel, zipOf(t, entry("six.py", ""))},
		"a METADATA below the top":          {wheel, zipOf(t, entry("x/six-1.0.dist-info/METADATA", meta))},
		"two .dist-info directories":        {wheel, zipOf(t, entry("six-1.0.dist-info/METADATA", meta), entry("Six-1.0.dist-info/METADATA", meta))},
		"an entry outside the archive":      {wheel, zipOf(t, entry("six-1.0.dist-info/METADATA", meta), entry("../evil.py", ""))},
		"an absolute entry":                 {"six-1.0.tar.gz", tarGzOf(t, entry("six-1.0/PKG-INFO", meta), entry("/etc/evil", ""))},
		"a backslash":                       {wheel, zipOf(t, entry("six-1.0.dist-info/METADATA", meta), entry("..\\evil.py", ""))},
		"an sdist without PKG-INFO":         {"six-1.0.tar.gz", tarGzOf(t, entry("six-1.0/setup.py", ""))},
		"an sdist with two PKG-INFO":        {"six-1.0.tar.gz", tarGzOf(t, entry("six-1.0/PKG-INFO", meta), entry("other/PKG-INFO", meta))},
		"a METADATA in two letter cases":    {wheel, zipOf(t, entry("six-1.0.dist-info/METADATA", meta), entry("six-1.0.dist-info/Metadata", meta))},
		"a PKG-INFO in two letter cases":    {"six-1.0.tar.gz", tarGzOf(t, entry("six-1.0/PKG-INFO", meta), entry("six-1.0/pkg-info", meta))},
		"a PKG-INFO twice in a zip sdist":   {"six-1.0.zip", zipOf(t, entry("six-1.0/PKG-INFO", meta), entry("Six-1.0/Pkg-Info", meta))},
		"a second PKG-INFO behind //":       {"six-1.0.tar.gz", tarGzOf(t, entry("six-1.0/PKG-INFO", meta), entry("other//PKG-INFO", meta))},
		"a global header with a path":       {"six-1.0.tar.gz", tarGzOf(t, entry("global header path", "six-1.0/x"), entry("six-1.0/PKG-INFO", meta))},
		"a wheel that is no zip":            {wheel, []byte("not a zip at all")},
		"an sdist that is no gzip":          {"six-1.0.tar.gz", []byte("not a gzip at all")},
		"a metadata file larger than 4 MiB": {wheel, zipOf(t, entry("six-1.0.dist-info/METADATA", meta+strings.Repeat("Classifier: x\n", MaxMetadataBytes/14+1)))},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Read(ctx, source(c.body), mustParse(t, c.file), untrusted.DefaultLimits())
			wantCode(t, err, errs.CodeInvalidDistribution)
		})
	}
}

// TestR_PYPI_005_AnEqualSecondCopyOfAnSdistsFileCountsOnce: a source distribution that holds a file twice alike, as pyarrow's does with
// its license, is read, its metadata from the one PKG-INFO its copies are; a second entry of the name that differs in its bytes, its
// type, its target or in whether it is executable refuses the file, and so does any second entry of a zip. Archives below 1 KiB.
func TestR_PYPI_005_AnEqualSecondCopyOfAnSdistsFileCountsOnce(t *testing.T) {
	const sdist, wheel = "six-1.0.tar.gz", "six-1.0-py3-none-any.whl"
	const twice, differ = "is used by two entries.", "twice, and the two copies differ."
	meta := metadata("six", "1.0")
	info, license := entry("six-1.0/PKG-INFO", meta), entry("six-1.0/LICENSE.txt", "MIT")
	for name, c := range map[string]struct {
		file, want string // want is the end of the refusal, "" for a file that is read
		body       []byte
	}{
		"a license twice":                {sdist, "", tarGzOf(t, license, info, license)},
		"a program twice":                {sdist, "", tarGzOf(t, info, entry("program six-1.0/configure", "#!"), entry("program six-1.0/configure", "#!"))},
		"the PKG-INFO twice":             {sdist, "", tarGzOf(t, info, license, info)},
		"a license of other bytes":       {sdist, `"six-1.0/LICENSE.txt" ` + differ, tarGzOf(t, license, info, entry("six-1.0/LICENSE.txt", "BSD"))},
		"a PKG-INFO of other bytes":      {sdist, `"six-1.0/PKG-INFO" ` + differ, tarGzOf(t, info, entry("six-1.0/PKG-INFO", meta+"Summary: x\n"))},
		"a program that was none":        {sdist, twice, tarGzOf(t, info, entry("six-1.0/configure", "#!"), entry("program six-1.0/configure", "#!"))},
		"a program that is none after":   {sdist, twice, tarGzOf(t, info, entry("program six-1.0/configure", "#!"), entry("six-1.0/configure", "#!"))},
		"a link of the license's name":   {sdist, twice, tarGzOf(t, info, license, entry("link six-1.0/LICENSE.txt", "PKG-INFO"))},
		"a link twice":                   {sdist, twice, tarGzOf(t, info, entry("link six-1.0/L", "PKG-INFO"), entry("link six-1.0/L", "PKG-INFO"))},
		"a wheel's file twice alike":     {wheel, twice, zipOf(t, entry("six-1.0.dist-info/METADATA", meta), entry("six.py", ""), entry("six.py", ""))},
		"a zip sdist's file twice alike": {"six-1.0.zip", twice, zipOf(t, info, license, license)},
	} {
		t.Run(name, func(t *testing.T) {
			m, err := Read(context.Background(), source(c.body), mustParse(t, c.file), untrusted.DefaultLimits())
			if c.want == "" {
				if err != nil || string(m.Raw) != meta {
					t.Fatalf("read %q, %v", m.Raw, err)
				}
				return
			}
			wantCode(t, err, errs.CodeInvalidDistribution)
			if e, _ := errs.As(err); !strings.HasSuffix(e.Detail, c.want) {
				t.Errorf("%q, want %q at its end", e.Detail, c.want)
			}
		})
	}
}

// TestR_PYPI_005_ADistributionOfManyFilesIsRead: a distribution of more entries than the 10,000 of R-ARCH-028 is read up to the format's
// own bound of 150,000, whatever the caller's limits say of them (Django's source distribution holds 10,315); one above it is refused
// with the bound in the sentence. A tar.gz of 10,002 empty files (60 KB), a wheel of 4 entries under a caller's bound of 2, and for the
// refusals the end of a zip that declares 150,001 entries (98 bytes) and a tar.gz of 4 entries with the bound lowered to 3.
func TestR_PYPI_005_ADistributionOfManyFilesIsRead(t *testing.T) {
	const sdist, wheel = "six-1.0.tar.gz", "six-1.0-py3-none-any.whl"
	meta := metadata("six", "1.0")
	many := [][2]string{entry("six-1.0/PKG-INFO", meta)}
	for i := range untrusted.DefaultLimits().Entries + 1 {
		many = append(many, entry("six-1.0/tests/"+strconv.Itoa(i), ""))
	}
	four := func(folder, file string) [][2]string {
		return [][2]string{entry("a.py", ""), entry("b.py", ""), entry("c.py", ""), entry(folder+"/"+file, meta)}
	}
	two := untrusted.DefaultLimits()
	two.Entries = 2
	for name, c := range map[string]struct {
		file string
		body []byte
		lim  untrusted.Limits
	}{
		"an sdist of 10,002 entries":      {sdist, tarGzOf(t, many...), untrusted.DefaultLimits()},
		"a wheel past the caller's bound": {wheel, zipOf(t, four("six-1.0.dist-info", "METADATA")...), two},
		"limits the caller left unset":    {wheel, zipOf(t, four("six-1.0.dist-info", "METADATA")...), untrusted.Limits{}},
	} {
		if m, err := Read(t.Context(), source(c.body), mustParse(t, c.file), c.lim); err != nil || m.Name != "six" {
			t.Errorf("%s (%d bytes): read %q, %v", name, len(c.body), m.Name, err)
		}
	}

	refused := func(file string, body []byte, want string) {
		t.Helper()
		_, err := Read(t.Context(), source(body), mustParse(t, file), untrusted.DefaultLimits())
		wantCode(t, err, errs.CodeInvalidDistribution)
		if e, _ := errs.As(err); e.Detail != want {
			t.Errorf("%s: %q, want %q", file, e.Detail, want)
		}
	}
	refused(wheel, zipEndOf(150_001), "The archive holds more than 150000 entries.")
	defer func(n int) { maxEntries = n }(maxEntries)
	maxEntries = 3
	refused(sdist, tarGzOf(t, four("six-1.0", "PKG-INFO")...), "The archive holds more than 3 entries.")
}

// zipEndOf is the end of a zip that declares n entries, in a zip64 record, and holds none: a reader refuses the number before it looks
// for one of them.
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
