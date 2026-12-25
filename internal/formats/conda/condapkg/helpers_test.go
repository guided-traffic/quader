package condapkg_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// source is a package file held in memory, as formats.Spooled holds a stored one.
type source []byte

func (s source) Size() int64                    { return int64(len(s)) }
func (s source) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(s)), nil }
func (s source) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(s), nil }
func fixture(t testing.TB, name string) source {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// entry is a tar entry of a built package; a body of zeros is written in chunks and never held whole.
type entry struct {
	name  string
	body  string
	zeros int64
	typ   byte
}

const indexHello = `{"build":"py_0","build_number":0,"depends":["python >=3.9"],"license":"MIT","name":"acme-hello",` +
	`"noarch":"python","subdir":"noarch","version":"1.0.0"}`

func infoOf(index string) []entry {
	return []entry{
		{name: "info/index.json", body: index},
		{name: "info/run_exports.json", body: `{"weak": ["acme-hello >=1.0.0"]}`},
		{name: "info/about.json", body: `{"summary":"Says hello."}`},
	}
}

func tarZst(t testing.TB, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, err := zstd.NewWriter(&buf, zstd.WithEncoderConcurrency(1), zstd.WithWindowSize(128<<20)) // the window of zstd -22
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		size := int64(len(e.body)) + e.zeros
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: size, Typeflag: typ}
		if typ != tar.TypeReg {
			h.Size, h.Linkname = 0, e.body
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if typ != tar.TypeReg {
			continue
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
		if e.zeros == 0 {
			continue
		}
		chunk := make([]byte, 1<<20)
		for left := e.zeros; left > 0; left -= int64(len(chunk)) {
			if _, err := tw.Write(chunk[:min(left, int64(len(chunk)))]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// member is a member of a built .conda.
type member struct {
	name    string
	body    []byte
	deflate bool
}

// condaOf builds a .conda of the stem: metadata.json, pkg-<stem>.tar.zst and info-<stem>.tar.zst of info, each stored, as
// conda-package-handling writes them, or the members given.
func condaOf(t testing.TB, stem string, info []entry, extra ...member) source {
	t.Helper()
	ms := []member{
		{name: "metadata.json", body: []byte(`{"conda_pkg_format_version": 2}`)},
		{name: "pkg-" + stem + ".tar.zst", body: tarZst(t, []entry{{name: "share/acme/hello.txt", body: "hello\n"}})},
		{name: "info-" + stem + ".tar.zst", body: tarZst(t, info)},
	}
	return zipOf(t, append(ms, extra...))
}

func zipOf(t testing.TB, ms []member) source {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, m := range ms {
		method := zip.Store
		if m.deflate {
			method = zip.Deflate
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: m.name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(m.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fileName(t testing.TB, s string) condapkg.FileName {
	t.Helper()
	f, err := condapkg.ParseFileName(s)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func read(t testing.TB, src source, file, subdir string) (condapkg.Package, error) {
	t.Helper()
	return condapkg.Read(context.Background(), src, fileName(t, file), subdir, untrusted.DefaultLimits())
}

// wantRefused checks that err is 400 conda_invalid_package and names what.
func wantRefused(t *testing.T, err error, what string) {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.Invalid || e.Code != errs.CodeCondaInvalidPackage {
		t.Fatalf("error = %v, want 400 conda_invalid_package", err)
	}
	if !strings.Contains(e.Detail, what) {
		t.Fatalf("detail %q does not name %q", e.Detail, what)
	}
}
