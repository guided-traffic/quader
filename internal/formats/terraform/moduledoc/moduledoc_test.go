package moduledoc

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// file is one regular file of a crafted archive.
type file struct{ name, body string }

func tarGz(fs ...file) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range fs {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(f.body))}); err != nil {
			panic(err)
		}
		_, _ = tw.Write([]byte(f.body))
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

func zipOf(fs ...file) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range fs {
		w, err := zw.Create(f.name)
		if err != nil {
			panic(err)
		}
		_, _ = w.Write([]byte(f.body))
	}
	_ = zw.Close()
	return buf.Bytes()
}

// both reads the README of the same files as a tar.gz and as a zip archive and fails when the two differ.
func both(t *testing.T, fs ...file) rows.Readme {
	t.Helper()
	ctx := context.Background()
	fromTar, err := FromTarGz(ctx, bytes.NewReader(tarGz(fs...)), Limits)
	if err != nil {
		t.Fatalf("tar.gz: %v", err)
	}
	z := zipOf(fs...)
	fromZip, err := FromZip(ctx, bytes.NewReader(z), int64(len(z)), Limits)
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	if fromTar != fromZip {
		t.Fatalf("the tar.gz gives %+v, the zip %+v", fromTar, fromZip)
	}
	return fromTar
}

// TestR_TF_022_TheReadmeAtTheModulesRoot: the README of a module is the file at the archive's root, README.md first, then README.markdown
// and README.txt, then README, the case of the name ignored and whatever the order of the entries; a file of the same name below the root
// (a submodule's, an example's) is never taken. The archives that bsdtar and Info-ZIP made (with "./" names and without, the root's README
// after the submodules') give the root's file; an archive without one gives none. Unit, milliseconds, archives of under 2 KB.
func TestR_TF_022_TheReadmeAtTheModulesRoot(t *testing.T) {
	ctx := context.Background()
	// The root's README of module-nested: 410 bytes with a usage block and two tables; its submodule's and its example's come first.
	const nested = "# network\n\nThe network of an AWS account: one VPC with its subnets.\n"
	for _, c := range []struct {
		fixture, file, text string
		size                int
	}{
		{"module.tar.gz", "README.md", "# network", 48},
		{"module.zip", "README.md", "# network", 48},
		{"module-nested.tar.gz", "README.md", nested, 410},
		{"module-nested.zip", "README.md", nested, 410},
		{"module-v2.tar.gz", "", "", 0},
	} {
		b, err := os.ReadFile("../testdata/" + c.fixture)
		if err != nil {
			t.Fatal(err)
		}
		var got rows.Readme
		if strings.HasSuffix(c.fixture, ".zip") {
			got, err = FromZip(ctx, bytes.NewReader(b), int64(len(b)), Limits)
		} else {
			got, err = FromTarGz(ctx, bytes.NewReader(b), Limits)
		}
		if err != nil || got.File != c.file || !strings.HasPrefix(got.Text, c.text) || len(got.Text) != c.size {
			t.Errorf("%s: %+v, %v; want %s of %d bytes starting %q", c.fixture, got, err, c.file, c.size, c.text)
		}
	}

	for _, c := range []struct {
		name  string
		files []file
		want  rows.Readme
	}{
		{
			"README.md outranks the others in any order",
			[]file{{"README", "plain"}, {"README.txt", "text"}, {"Readme.MD", "md"}, {"README.markdown", "markdown"}},
			rows.Readme{File: "Readme.MD", Text: "md"},
		},
		{
			"README.markdown and README.txt rank alike: the first is kept",
			[]file{{"README", "plain"}, {"readme.txt", "text"}, {"README.markdown", "markdown"}},
			rows.Readme{File: "readme.txt", Text: "text"},
		},
		{"README alone", []file{{"main.tf", "x"}, {"README", "plain"}}, rows.Readme{File: "README", Text: "plain"}},
		{
			"a submodule's and an example's README are not the module's",
			[]file{{"main.tf", "x"}, {"modules/vpc/README.md", "vpc"}, {"examples/basic/README.md", "basic"}},
			rows.Readme{},
		},
		{
			"a README.md below the root does not outrank a README at the root",
			[]file{{"docs/README.md", "docs"}, {"README", "plain"}},
			rows.Readme{File: "README", Text: "plain"},
		},
		{"another file is no README", []file{{"README.rst", "rst"}, {"READMEmd", "x"}, {"CHANGELOG.md", "log"}}, rows.Readme{}},
		{"an empty README.md leaves a lower spelling", []file{{"README.md", " \n"}, {"README.txt", "text"}}, rows.Readme{File: "README.txt", Text: "text"}},
		{"no file at all", nil, rows.Readme{}},
	} {
		if got := both(t, c.files...); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestR_TF_022_TheReadmesBound: a README is cut at 64 KiB without splitting a rune, an invalid sequence becomes U+FFFD and the text
// stays within the bound, a NUL ends the text, a byte order mark is dropped, white space alone is none; the bytes past the bound still
// pass the bounded reader, so a README whose ratio crosses the bound refuses the archive. Unit, milliseconds, one README of 64 KiB.
func TestR_TF_022_TheReadmesBound(t *testing.T) {
	long := strings.Repeat("a", rows.MaxReadmeBytes-1) + "é and more"
	got := both(t, file{"README.md", long})
	if len(got.Text) != rows.MaxReadmeBytes-1 || !utf8.ValidString(got.Text) {
		t.Errorf("a README cut inside a rune: %d bytes, valid %v", len(got.Text), utf8.ValidString(got.Text))
	}
	for _, c := range []struct {
		name string
		in   []byte
		cut  bool
		want string
	}{
		{"valid UTF-8 as it is", []byte("# Netz\n\nÜber das Netz.\n"), false, "# Netz\n\nÜber das Netz.\n"},
		{"an invalid byte", []byte("a\xffb"), false, "a�b"},
		{"a NUL ends the text", []byte("text\x00binary"), false, "text"},
		{"a byte order mark", []byte("\xef\xbb\xbf# x"), false, "# x"},
		{"white space alone", []byte(" \n\t\n"), false, ""},
		{"a rune split by the cut", []byte("ab\xc3"), true, "ab"},
	} {
		if got := Text(c.in, c.cut); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := Text(bytes.Repeat([]byte{0xff}, rows.MaxReadmeBytes), true); len(got) > rows.MaxReadmeBytes || !utf8.ValidString(got) {
		t.Errorf("replacement characters past the bound: %d bytes", len(got))
	}
	// 4 MiB of one byte compress by far more than the format's ratio: the README is no way past the bound of the pass.
	bomb := tarGz(file{"README.md", strings.Repeat("x", 4<<20)})
	if _, err := FromTarGz(context.Background(), bytes.NewReader(bomb), Limits); !untrusted.IsTooLarge(err) {
		t.Errorf("a README past the ratio: %v, want 413", err)
	}
}
