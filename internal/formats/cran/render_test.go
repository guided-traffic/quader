package cran

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // R's MD5sum of a package file, not a protection
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// published is the commit time testdata/make.R writes as Published.
var published = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

// fileOf reads a package file as the upload reads it and makes the row the upload writes (fileRow), stored at published.
func fileOf(t *testing.T, id int64, dir string, name string, b []byte) rows.File {
	t.Helper()
	_, _, a, ok := splitExt(name)
	if !ok {
		t.Fatalf("%s: no package file name", name)
	}
	p, err := pkgfile.ReadTar(context.Background(), bytes.NewReader(b), a, untrusted.DefaultLimits())
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	r := rows.File{
		ItemID: id, Dir: dir, File: name, Name: p.Name, Version: p.Version.String(), Canon: canonical(p.Version), Size: int64(len(b)),
		Description: descriptionJSON(p), StoredAt: published, State: rows.StateLive,
	}
	r.MD5 = md5.Sum(b) //nolint:gosec // see the import
	r.SHA256 = sha256.Sum256(b)
	return r
}

// fixtureFiles are the package files of testdata/ in a directory, as the data port hands them: by name and item.
func fixtureFiles(t *testing.T, dir string, names ...string) []rows.File {
	t.Helper()
	var out []rows.File
	for i, n := range names {
		b, err := os.ReadFile(filepath.Join("testdata", n))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, fileOf(t, int64(i+1), dir, n, b))
	}
	return out
}

// listOf hands files to begin and file as the data port's Directory does.
func listOf(files []rows.File) func(begin func(rows.Revision) error, file func(*rows.File) error) error {
	return func(begin func(rows.Revision) error, file func(*rows.File) error) error {
		if err := begin(rows.Revision{Revision: 7, ChangedAt: published}); err != nil {
			return err
		}
		for i := range files {
			c := files[i]
			if err := file(&c); err != nil {
				return err
			}
		}
		return nil
	}
}

func inflate(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// forms renders the three files of an index.
func forms(t *testing.T, x *index) (plain, gz, rdsBytes []byte) {
	t.Helper()
	var err error
	if plain, err = x.form(t.Context(), FilePackages); err != nil {
		t.Fatal(err)
	}
	if gz, err = x.form(t.Context(), FilePackagesGz); err != nil {
		t.Fatal(err)
	}
	if rdsBytes, err = x.form(t.Context(), FilePackagesRDS); err != nil {
		t.Fatal(err)
	}
	return plain, gz, rdsBytes
}

// readBack reads PACKAGES as R reads an index, every field folded, and holds every record to the matrix's row: the same fields in the
// same order, NA left out.
func readBack(t *testing.T, plain, rdsBytes []byte, x *index) {
	t.Helper()
	v, err := rds.Read(t.Context(), bytes.NewReader(rdsBytes), rds.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	cells := v.Strings
	var cols []string
	for _, c := range v.Attr("dimnames").Elems[1].Strings {
		cols = append(cols, c.Text)
	}
	r := dcf.NewReader(bytes.NewReader(plain), dcf.Options{})
	for i := 0; ; i++ {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			if i != len(x.names) {
				t.Fatalf("PACKAGES holds %d records, the matrix %d rows", i, len(x.names))
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		var want []dcf.Field
		for c, col := range cols {
			if cell := cells[c*len(x.names)+i]; !cell.NA {
				want = append(want, dcf.Field{Name: col, Value: cell.Text})
			}
		}
		if !slices.Equal(rec.Fields, want) {
			t.Fatalf("record %d reads back as\n%q\nwant\n%q", i, rec.Fields, want)
		}
	}
}

// TestR_CRAN_005_ThreeForms: an index rendered from rows in its three forms (R-CRAN-005, Q-CRAN-6): PACKAGES.rds equal byte for byte,
// before compression, to the matrix R 4.6.2's tools::write_PACKAGES wrote for the same package files with the fields Quader adds
// (testdata/make.R): the sources with an older version left out (Q-CRAN-8), a continuation line, an empty field and missing ones as NA;
// a macOS directory with Built and File; the empty index (Q-CRAN-10). PACKAGES reads back field for field, PACKAGES.gz inflates to it. A
// latin1 DESCRIPTION reaches every form as UTF-8, an entry the leaf's renderer refuses is in no form (Q-CRAN-59), and a name the caller
// may not see is absent. Unit, about 0.1 s; files of 200 to 300
// bytes and RDS fixtures under 1.2 KB.
func TestR_CRAN_005_ThreeForms(t *testing.T) {
	cases := []struct {
		name, fixture string
		dir           contribDir
		files         []string
	}{
		{"sources", "index-source.rds", contribDir{kind: dirSource}, []string{"acmehello_0.9.0.tar.gz", "acmehello_1.0.0.tar.gz", "tinystub_0.2.0.tar.gz"}},
		{"macOS binaries", "index-macos.rds", contribDir{kind: dirMacOS, build: "big-sur-arm64", minor: "4.6"}, []string{"acmehello_1.0.0.tgz", "tinystub_0.2.0.tgz"}},
		{"no file", "index-empty.rds", contribDir{kind: dirSource}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			x, rev, err := renderIndex(c.dir, listOf(fixtureFiles(t, c.dir.String(), c.files...)), nil)
			if err != nil {
				t.Fatal(err)
			}
			if rev.Revision != 7 || x.skipped != 0 {
				t.Fatalf("revision %d, %d entries left out", rev.Revision, x.skipped)
			}
			plain, gz, rdsBytes := forms(t, x)
			want, err := os.ReadFile(filepath.Join("testdata", c.fixture))
			if err != nil {
				t.Fatal(err)
			}
			if got := inflate(t, rdsBytes); !bytes.Equal(got, want) {
				t.Fatalf("PACKAGES.rds differs from R's matrix:\n got %q\nwant %q", got, want)
			}
			if !bytes.Equal(inflate(t, gz), plain) {
				t.Fatal("PACKAGES.gz does not inflate to PACKAGES")
			}
			readBack(t, plain, rdsBytes, x)
		})
	}

	t.Run("a latin1 DESCRIPTION reaches every form as UTF-8", func(t *testing.T) {
		desc := "Package: acmelatin\nVersion: 1.0\nTitle: Gr\xfc\xdfe\nLicense: Lizenz f\xfcr Acme\nEncoding: latin1\n"
		f := fileOf(t, 1, dirSources, "acmelatin_1.0.tar.gz", tarGz(t, "acmelatin", desc))
		x, _, err := renderIndex(contribDir{kind: dirSource}, listOf([]rows.File{f}), nil)
		if err != nil {
			t.Fatal(err)
		}
		plain, _, rdsBytes := forms(t, x)
		if !bytes.Contains(plain, []byte("License: Lizenz für Acme\n")) || bytes.Contains(plain, []byte("Title")) {
			t.Fatalf("PACKAGES:\n%s", plain)
		}
		v, err := rds.Read(t.Context(), bytes.NewReader(rdsBytes), rds.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(v.Strings, rds.Str("Lizenz für Acme")) {
			t.Fatalf("PACKAGES.rds holds %v", v.Strings)
		}
	})

	t.Run("an entry whose value would not read back is left out of every form", func(t *testing.T) {
		files := fixtureFiles(t, dirSources, "tinystub_0.2.0.tar.gz")
		bad := rows.File{
			ItemID: 9, Dir: dirSources, File: "acmebad_1.0.tar.gz", Name: "acmebad", Version: "1.0", StoredAt: published, State: rows.StateLive,
			Description: []byte(`[["Package","acmebad"],["Version","1.0"],["Depends","R\n"]]`),
		}
		files = append(files, bad)
		x, _, err := renderIndex(contribDir{kind: dirSource}, listOf(files), nil)
		if err != nil {
			t.Fatal(err)
		}
		plain, _, _ := forms(t, x)
		if x.skipped != 1 || !slices.Equal(x.names, []string{"tinystub"}) || bytes.Contains(plain, []byte("acmebad")) {
			t.Fatalf("%d left out, the index lists %q:\n%s", x.skipped, x.names, plain)
		}
	})

	t.Run("a name the caller may not see is absent", func(t *testing.T) {
		files := fixtureFiles(t, dirSources, "acmehello_0.9.0.tar.gz", "acmehello_1.0.0.tar.gz", "tinystub_0.2.0.tar.gz")
		x, _, err := renderIndex(contribDir{kind: dirSource}, listOf(files), func(name string) bool { return name != "tinystub" })
		if err != nil {
			t.Fatal(err)
		}
		plain, _, _ := forms(t, x)
		if !slices.Equal(x.names, []string{"acmehello"}) || bytes.Contains(plain, []byte("Package: tinystub")) {
			t.Fatalf("the filtered index lists %q:\n%s", x.names, plain)
		}
	})
}

// TestR_CRAN_009_ArchiveFromRows: Meta/archive.rds of src/contrib lists per name every version but the newest as R orders it, oldest
// upload first, with the upload's time and size, and leaves out a name of one version and a name the caller may not see (R-CRAN-009,
// Q-CRAN-8, Q-CRAN-9). The writer's bytes are held to R's by TestR_CRAN_009_ArchiveRDS. Unit, milliseconds.
func TestR_CRAN_009_ArchiveFromRows(t *testing.T) {
	at := func(m int) time.Time { return published.Add(time.Duration(m) * time.Minute) }
	files := []rows.File{
		{ItemID: 1, Name: "acmehello", File: "acmehello_1.0.10.tar.gz", Version: "1.0.10", Size: 300, StoredAt: at(3)},
		{ItemID: 2, Name: "acmehello", File: "acmehello_1.0.2.tar.gz", Version: "1.0.2", Size: 200, StoredAt: at(2)},
		{ItemID: 3, Name: "acmehello", File: "acmehello_0.9.tar.gz", Version: "0.9", Size: 100, StoredAt: at(5)},
		{ItemID: 4, Name: "hidden", File: "hidden_1.0.tar.gz", Version: "1.0", Size: 1, StoredAt: at(1)},
		{ItemID: 5, Name: "hidden", File: "hidden_0.1.tar.gz", Version: "0.1", Size: 1, StoredAt: at(0)},
		{ItemID: 6, Name: "tinystub", File: "tinystub_0.2.0.tar.gz", Version: "0.2.0", Size: 50, StoredAt: at(4)},
	}
	a, rev, err := renderArchive(listOf(files), func(name string) bool { return name != "hidden" })
	if err != nil {
		t.Fatal(err)
	}
	t2, t5 := rds.Seconds(at(2)), rds.Seconds(at(5))
	want := rds.Archive{{Name: "acmehello", Files: []rds.ArchivedFile{
		{Path: "acmehello/acmehello_1.0.2.tar.gz", Size: 200, Mode: 0o644, MTime: t2, CTime: t2, ATime: t2},
		{Path: "acmehello/acmehello_0.9.tar.gz", Size: 100, Mode: 0o644, MTime: t5, CTime: t5, ATime: t5},
	}}}
	if rev.Revision != 7 || len(a) != 1 || a[0].Name != want[0].Name || !slices.Equal(a[0].Files, want[0].Files) {
		t.Fatalf("archive %+v at %d, want %+v", a, rev.Revision, want)
	}
	empty, _, err := renderArchive(listOf(files[5:]), nil)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := empty.Value(); err != nil || len(v.Elems) != 0 {
		t.Fatalf("the archive of a directory without an older version: %v %v", v, err)
	}
}

// tarGz is a source package holding <name>/DESCRIPTION alone, its bytes as given.
func tarGz(t *testing.T, name, desc string) []byte {
	t.Helper()
	var tb bytes.Buffer
	tw := tar.NewWriter(&tb)
	if err := tw.WriteHeader(&tar.Header{Name: name + "/DESCRIPTION", Mode: 0o644, Size: int64(len(desc)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(desc)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	gz, err := gzipped(tb.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return gz
}
