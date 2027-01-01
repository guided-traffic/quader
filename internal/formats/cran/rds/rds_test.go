package rds

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The fixtures were written once by testdata/make.R with R 4.6.2; the values below are the ones that run printed. A new run
// changes MD5sum (the tarballs' times) and ctime, so the literals follow the committed fixtures.

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var packagesFields = []string{
	"Package", "Version", "Priority", "Depends", "Imports", "LinkingTo", "Suggests", "Enhances",
	"License", "License_is_FOSS", "License_restricts_use", "OS_type", "Archs", "MD5sum", "NeedsCompilation", "Title",
}

// packagesMatrix is the matrix tools::write_PACKAGES built in make.R: a continuation line, NA, a UTF-8 Title.
func packagesMatrix() Matrix {
	s := Str
	return matrixOf([]string{"acmehello", "tinystub"}, packagesFields, [][]String{
		{
			s("acmehello"), s("1.0.0"), NA, s("R (>= 4.1.0),\nutils"), NA, NA, NA, NA, s("MIT + file LICENSE"), NA, NA, NA, NA,
			s("84c76c5571fab3217f6e449b353a3b49"), s("no"), s("Grüße from Acme"),
		},
		{
			s("tinystub"), s("0.2.0"), NA, NA, s("acmehello (>= 1.0.0)"), NA, NA, NA, s("GPL-2"), NA, NA, NA, NA,
			s("e86b15d08e2a73dd1919457cda4f5bb4"), s("yes"), s("A Stub"),
		},
	})
}

// matrixOf is the matrix of the cells written row by row.
func matrixOf(rows, cols []string, cells [][]String) Matrix {
	m := Matrix{Rows: rows, Cols: cols}
	for c := range cols {
		for _, row := range cells {
			m.Cells = append(m.Cells, row[c])
		}
	}
	return m
}

const ctime = 1797809221.369576 // the time make.R ran; file.info's ctime cannot be set

// fixtureArchive is the archive make.R wrote from file.info of three files.
func fixtureArchive() Archive {
	return Archive{
		{Name: "acmehello", Files: []ArchivedFile{
			{Path: "acmehello/acmehello_0.9.0.tar.gz", Size: 22, Mode: 0o644, MTime: 1767323045, CTime: ctime, ATime: 1767323045},
			{Path: "acmehello/acmehello_0.9.1.tar.gz", Size: 22, Mode: 0o644, MTime: 1772600767, CTime: ctime, ATime: 1772600767},
		}},
		{Name: "tinystub", Files: []ArchivedFile{
			{Path: "tinystub/tinystub_0.1.0.tar.gz", Size: 21, Mode: 0o644, MTime: 1766599200, CTime: ctime, ATime: 1766599200},
		}},
	}
}

func encode(t *testing.T, v *Value) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := Encode(&b, v); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func gunzip(t *testing.T, b []byte) []byte {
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

func read(t *testing.T, b []byte) *Value {
	t.Helper()
	v, err := Read(t.Context(), bytes.NewReader(b), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// R-CRAN-005: the writer's PACKAGES.rds equals, before compression, what R 4.6.2's tools::write_PACKAGES wrote for the same
// matrix; Write gzips those bytes.
func TestR_CRAN_005_MatrixRDS(t *testing.T) {
	t.Run("R-CRAN-005 the matrix of two packages equals R's bytes, gzip-compressed by Write", func(t *testing.T) {
		v, err := packagesMatrix().Value()
		if err != nil {
			t.Fatal(err)
		}
		want := fixture(t, "packages.rds")
		if got := encode(t, v); !bytes.Equal(got, want) {
			t.Fatalf("encoded\n%x\nwant\n%x", got, want)
		}
		var gz bytes.Buffer
		if err := Write(&gz, v); err != nil {
			t.Fatal(err)
		}
		if got := gunzip(t, gz.Bytes()); !bytes.Equal(got, want) {
			t.Fatal("the gzip stream does not inflate to R's bytes")
		}
	})
	t.Run("R-CRAN-005 an index of no packages equals R's matrix of no rows", func(t *testing.T) {
		v, err := Matrix{Cols: []string{"Package", "Version"}, Cells: []String{}}.Value()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := encode(t, v), fixture(t, "packages-empty.rds"); !bytes.Equal(got, want) {
			t.Fatalf("encoded\n%x\nwant\n%x", got, want)
		}
	})
	t.Run("R-CRAN-005 a matrix of the wrong number of cells and a text that is not UTF-8 are refused", func(t *testing.T) {
		if _, err := (Matrix{Rows: []string{"a"}, Cols: []string{"Package", "Version"}, Cells: []String{Str("a")}}).Value(); err == nil {
			t.Error("a short row was written")
		}
		if _, err := (Matrix{Rows: []string{"a"}, Cols: []string{"Package"}}).Value(); err == nil {
			t.Error("a row name without cells was written")
		}
		if err := Encode(io.Discard, Strs("bad\xff")); err == nil {
			t.Error("invalid UTF-8 was written")
		}
		if err := Encode(io.Discard, &Value{Type: Type(3)}); err == nil {
			t.Error("a closure was written")
		}
	})
}

// R-CRAN-009: the writer's Meta/archive.rds equals, before compression, what R 4.6.2 wrote from file.info of the archived
// files.
func TestR_CRAN_009_ArchiveRDS(t *testing.T) {
	t.Run("R-CRAN-009 two packages' archived files equal R's bytes", func(t *testing.T) {
		v, err := fixtureArchive().Value()
		if err != nil {
			t.Fatal(err)
		}
		want := fixture(t, "archive.rds")
		if got := encode(t, v); !bytes.Equal(got, want) {
			t.Fatalf("encoded\n%x\nwant\n%x", got, want)
		}
		var gz bytes.Buffer
		if err := Write(&gz, v); err != nil {
			t.Fatal(err)
		}
		if got := gunzip(t, gz.Bytes()); !bytes.Equal(got, want) {
			t.Fatal("the gzip stream does not inflate to R's bytes")
		}
	})
	t.Run("R-CRAN-009 no archived package equals R's empty named list", func(t *testing.T) {
		v, err := Archive{}.Value()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := encode(t, v), fixture(t, "archive-empty.rds"); !bytes.Equal(got, want) {
			t.Fatalf("encoded\n%x\nwant\n%x", got, want)
		}
	})
	t.Run("R-CRAN-009 Seconds gives file.info's value of the times make.R set; Time gives them back", func(t *testing.T) {
		at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		if got := Seconds(at); got != 1767323045 {
			t.Errorf("Seconds = %v", got)
		}
		if got := Time(ctime); !got.Equal(time.Date(2026, 12, 20, 23, 27, 1, 369576000, time.UTC)) {
			t.Errorf("Time = %v", got)
		}
	})
	t.Run("R-CRAN-009 a package without a file is refused", func(t *testing.T) {
		if _, err := (Archive{{Name: "x"}}).Value(); err == nil {
			t.Error("an empty data frame was written")
		}
	})
}

// head is the header of a version 3 stream as R 4.6.2 writes it.
var head = []byte("X\n\x00\x00\x00\x03\x00\x04\x06\x02\x00\x03\x05\x00\x00\x00\x00\x05UTF-8")

// stream is a version 3 stream of the given XDR ints and byte strings.
func stream(parts ...any) []byte {
	b := append([]byte{}, head...)
	for _, p := range parts {
		switch p := p.(type) {
		case int:
			b = binary.BigEndian.AppendUint32(b, uint32(int32(p)))
		case string:
			b = append(b, p...)
		}
	}
	return b
}

// wantTooLarge also asks the bound's mark (errs.WithBound), which a remote's download names as Quader's refusal (R-CUR-034); a nil cause
// is the byte bound of the inflated stream.
func wantTooLarge(t *testing.T, err, cause error) {
	t.Helper()
	if !untrusted.IsTooLarge(err) || cause != nil && !errors.Is(err, cause) {
		t.Fatalf("err = %v, want TooLarge with %v", err, cause)
	}
	if b, ok := errs.BoundOf(err); !ok || b.Value <= b.Limit {
		t.Fatalf("err = %v carries no bound past its limit (%+v, %v)", err, b, ok)
	}
}

func wantType(t *testing.T, err error, typ int, class string) {
	t.Helper()
	var te *TypeError
	if !untrusted.IsRefused(err) || !errors.As(err, &te) || te.Type != typ || te.Class != class {
		t.Fatalf("err = %v, want the refusal of type %d %q", err, typ, class)
	}
}

func wantRefused(t *testing.T, err error) {
	t.Helper()
	if !untrusted.IsRefused(err) {
		t.Fatalf("err = %v, want a refusal", err)
	}
}

func readArchive(b []byte, lim Limits) (Archive, error) {
	return ReadArchive(context.Background(), bytes.NewReader(b), lim, nil)
}

func readBytes(b []byte, lim Limits) error {
	_, err := Read(context.Background(), bytes.NewReader(b), lim)
	return err
}

// R-CRAN-018: the strict reader reads R's streams of plain vectors and lists in every compression, refuses every other type,
// and checks its bounds against declared counts before it allocates.
func TestR_CRAN_018_StrictReader(t *testing.T) {
	t.Run("R-CRAN-018 R's archive.rds in versions 2 and 3, none, gzip, bzip2 and xz decodes to the archive written", func(t *testing.T) {
		for _, name := range []string{"archive.rds", "archive-v2-gzip.rds", "archive-bzip2.rds", "archive-xz.rds"} {
			a, err := readArchive(fixture(t, name), Limits{})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if !reflect.DeepEqual(a, fixtureArchive()) {
				t.Errorf("%s: %+v", name, a)
			}
		}
		if a, err := readArchive(fixture(t, "archive-empty.rds"), Limits{}); err != nil || len(a) != 0 {
			t.Errorf("the empty archive: %v %v", a, err)
		}
	})
	t.Run("R-CRAN-018 what the reader reads from R's streams is written back to R's bytes", func(t *testing.T) {
		for _, name := range []string{"archive.rds", "packages.rds", "packages-empty.rds", "archive-empty.rds"} {
			if got, want := encode(t, read(t, fixture(t, name))), fixture(t, name); !bytes.Equal(got, want) {
				t.Errorf("%s: the value read is written as\n%x", name, got)
			}
		}
		m := read(t, fixture(t, "packages.rds"))
		if m.Strings[30] != Str("Grüße from Acme") || m.Strings[4] != NA {
			t.Errorf("the cells read: %+v %+v", m.Strings[30], m.Strings[4])
		}
	})
	t.Run("R-CRAN-018 compact sequences and a wrapper are expanded into the vectors they stand for", func(t *testing.T) {
		v := read(t, fixture(t, "altrep.rds"))
		want := []*Value{
			{Type: Integer, Ints: []int32{1, 2, 3}},
			{Type: Integer, Ints: []int32{5, 4, 3}},
			{Type: Double, Doubles: []float64{1, 2}},
			{Type: Integer, Ints: []int32{1, 2, 3}},
		}
		if !reflect.DeepEqual(v.Elems, want) || !reflect.DeepEqual(v.Attr("names"), Strs("int", "down", "real", "sorted")) {
			t.Errorf("read %+v", v)
		}
	})
	t.Run("R-CRAN-018 R's closure, environment and the dots holding a promise are refused by their type", func(t *testing.T) {
		wantType(t, readBytes(fixture(t, "closure.rds"), Limits{}), 3, "")
		wantType(t, readBytes(fixture(t, "environment.rds"), Limits{}), 4, "")
		dots := fixture(t, "promise.rds")
		wantType(t, readBytes(dots, Limits{}), 17, "")
		// The promise alone: R's stream with the dots' flags cut out begins at the promise.
		promise := append(append([]byte{}, dots[:len(head)]...), dots[len(head)+4:]...)
		wantType(t, readBytes(promise, Limits{}), 5, "")
	})
	t.Run("R-CRAN-018 every other type is refused before it is read", func(t *testing.T) {
		for _, typ := range []int{2, 6, 7, 8, 9, 15, 20, 21, 22, 23, 24, 25, 241, 242, 244, 245, 246, 247, 248, 249, 250, 251, 252, 253} {
			wantType(t, readBytes(stream(typ, 0), Limits{}), typ, "")
		}
		wantType(t, readBytes(stream(0x10|maskS4<<levelShift, 0), Limits{}), 25, "") // a character vector marked S4
		// deferred_string, the ALTREP class of a coerced vector: (deferred_string, base, 16).
		deferred := stream(sxpAltrep, sxpPair, 1, 9|maskASCII<<levelShift, 15, "deferred_string",
			sxpPair, 1, 9|maskASCII<<levelShift, 4, "base", sxpPair, 13, 1, 16, sxpNil)
		wantType(t, readBytes(deferred, Limits{}), sxpAltrep, "base::deferred_string")
	})
	t.Run("R-CRAN-018 the bounds are checked against declared counts before anything is allocated", func(t *testing.T) {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		wantTooLarge(t, readBytes(stream(13, 1<<30), Limits{}), ErrBytes)       // 4 GiB of integers declared
		wantTooLarge(t, readBytes(stream(13, -1, 1, 0), Limits{}), ErrBytes)    // a long vector of 2^32
		wantTooLarge(t, readBytes(stream(16, 12_000_000), Limits{}), ErrNodes)  // 12,000,000 strings declared
		wantTooLarge(t, readBytes(stream(16, 1, 9, 1<<30), Limits{}), ErrBytes) // a string of 1 GiB declared
		compact := stream(sxpAltrep, sxpPair, 1, 9|maskASCII<<levelShift, 15, "compact_realseq", sxpPair, 1,
			9|maskASCII<<levelShift, 4, "base", sxpPair, 13, 1, 14, sxpNil, 14, 3,
			"\x42\x70\x00\x00\x00\x00\x00\x00", "\x3f\xf0\x00\x00\x00\x00\x00\x00", "\x3f\xf0\x00\x00\x00\x00\x00\x00") // 1:2^40 as doubles
		wantTooLarge(t, readBytes(compact, Limits{}), ErrBytes)
		runtime.ReadMemStats(&after)
		if grew := after.TotalAlloc - before.TotalAlloc; grew > 4<<20 {
			t.Errorf("the refusals allocated %d bytes", grew)
		}
		archive := fixture(t, "archive.rds")
		wantTooLarge(t, readBytes(archive, Limits{Nodes: 20}), ErrNodes)
		wantTooLarge(t, readBytes(archive, Limits{Depth: 3}), ErrDepth)
		wantTooLarge(t, readBytes(archive, Limits{Bytes: 200}), nil)
		nested := stream(19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1, 19, 1,
			19, 1, 19, 0) // 17 lists, each in the one before
		wantTooLarge(t, readBytes(nested, Limits{}), ErrDepth)
		if err := readBytes(nested[:len(nested)-16], Limits{}); err == nil {
			t.Error("a truncated stream was read")
		}
	})
	t.Run("R-CRAN-018 a stream that is not XDR, not of version 2 or 3, truncated or followed by bytes is refused", func(t *testing.T) {
		archive := fixture(t, "archive.rds")
		wantRefused(t, readBytes(append([]byte("A\n"), archive[2:]...), Limits{}))
		wantRefused(t, readBytes(append([]byte("X\n\x00\x00\x00\x04"), archive[6:]...), Limits{}))
		wantRefused(t, readBytes(archive[:len(archive)-1], Limits{}))
		wantRefused(t, readBytes(append(append([]byte{}, archive...), 0), Limits{}))
		wantRefused(t, readBytes(stream(sxpRef|7<<8), Limits{}))                              // a reference to nothing read
		wantRefused(t, readBytes(stream(16, 1, 9|maskUTF8<<levelShift, 1, "\xff"), Limits{})) // invalid UTF-8
		wantRefused(t, readBytes(stream(16, 1, 9|maskBytes<<levelShift, 1, "x"), Limits{}))
		wantRefused(t, readBytes(stream(0x210, 0, sxpPair|flagTag, 1, 9, 1, "a", sxpNil, sxpPair|flagTag, sxpRef|1<<8, sxpNil, sxpNil),
			Limits{})) // the attribute a given twice
		gz := fixture(t, "archive-v2-gzip.rds")
		bad := append([]byte{}, gz...)
		bad[len(bad)-5] ^= 0xff // the CRC
		wantRefused(t, readBytes(bad, Limits{}))
		if v := read(t, stream(16, 1, 9|maskLatin1<<levelShift, 3, "Gr\xfc")); v.Strings[0] != Str("Grü") {
			t.Errorf("latin1 read as %+v", v.Strings[0])
		}
	})
	t.Run("R-CRAN-018 a value that is not an archive of data frames with mtime is refused", func(t *testing.T) {
		notArchive := func(v *Value) error { _, err := readArchive(encode(t, v), Limits{}); return err }
		wantRefused(t, notArchive(Strs("x")))
		frame := read(t, fixture(t, "archive.rds"))
		frame.Elems[1].Attrs[0].Value = Strs("size", "isdir", "mode", "mtimes", "ctime", "atime")
		err := notArchive(frame)
		wantRefused(t, err)
		if !strings.Contains(err.Error(), "entry 2") || !strings.Contains(err.Error(), "tinystub/tinystub_0.1.0.tar.gz") {
			t.Errorf("the refusal does not name the entry: %v", err)
		}
	})
}

// FuzzR_CRAN_018_StrictReader: the strict reader never panics and never accepts what it cannot write back.
func FuzzR_CRAN_018_StrictReader(f *testing.F) {
	for _, name := range []string{
		"archive.rds", "archive-v2-gzip.rds", "archive-bzip2.rds", "archive-xz.rds", "archive-empty.rds",
		"packages.rds", "packages-empty.rds", "altrep.rds", "closure.rds", "environment.rds", "promise.rds",
	} {
		f.Add(fixture(f, name))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		lim := Limits{Bytes: 1 << 20, Nodes: 10_000}
		a, archErr := readArchive(b, lim)
		v, err := Read(t.Context(), bytes.NewReader(b), lim)
		if err != nil {
			if archErr == nil {
				t.Fatalf("an archive was read of a stream Read refuses: %v", err)
			}
			return
		}
		if err := Encode(io.Discard, v); err != nil {
			t.Fatalf("a value read is not written: %v", err)
		}
		if archErr == nil && len(a) != len(v.Elems) {
			t.Fatalf("an archive of %d packages read of a list of %d", len(a), len(v.Elems))
		}
	})
}
