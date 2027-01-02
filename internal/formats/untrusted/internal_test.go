package untrusted

import (
	"archive/zip"
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestR_ARCH_028_DefaultBoundsAndTheirTightening: the bounds R-ARCH-028 leaves without a
// number have the defaults Q-ARCH-217 fixes, and a format can only tighten them.
func TestR_ARCH_028_DefaultBoundsAndTheirTightening(t *testing.T) {
	d := DefaultLimits()
	if d.JSONMembers != 2_000_000 || d.XMLDepth != 64 || d.StreamBytes != 2<<30 {
		t.Fatalf("defaults = %+v", d)
	}
	got := d.Tighten(Limits{JSONMembers: 10, XMLDepth: 8, StreamBytes: 1 << 20, Deadline: time.Second})
	if got.JSONMembers != 10 || got.XMLDepth != 8 || got.StreamBytes != 1<<20 {
		t.Fatalf("tightened = %+v", got)
	}
	if loose := d.Tighten(Limits{JSONMembers: 1 << 30, XMLDepth: 1000, StreamBytes: 1 << 50}); loose != d {
		t.Fatalf("loosened: %+v", loose)
	}
	if (Limits{DocumentBytes: 10, ManifestEntryBytes: 20}).Bound() != 10 || (Limits{ManifestEntryBytes: 20}).Bound() != 20 {
		t.Fatal("Bound")
	}
}

// TestR_ARCH_028_Zip64Fields: a size or a local header offset that is all ones stands in the zip64 extra field, in the order the format
// fixes, and is resolved as archive/zip resolves it; an entry that needs the field and carries it twice is refused.
func TestR_ARCH_028_Zip64Fields(t *testing.T) {
	const ones = math.MaxUint32
	extra := func(fields ...uint64) []byte {
		b := le.AppendUint16(nil, 0x0001)
		b = le.AppendUint16(b, uint16(8*len(fields)))
		for _, f := range fields {
			b = le.AppendUint64(b, f)
		}
		return b
	}
	other := le.AppendUint16(le.AppendUint16(nil, 0x5455), 5)
	other = append(other, 1, 2, 3, 4, 5)
	type fields struct{ usize, csize, off uint64 }
	cases := []struct {
		name  string
		extra []byte
		in    fields
		want  fields
		ok    bool
	}{
		{"nothing needs the field", extra(9), fields{1, 2, 3}, fields{1, 2, 3}, true},
		{"offset alone", extra(7 << 32), fields{1, 2, ones}, fields{1, 2, 7 << 32}, true},
		{"after the uncompressed size", extra(1, 7<<32), fields{ones, 2, ones}, fields{1, 2, 7 << 32}, true},
		{"after both sizes", extra(1, 2, 7<<32), fields{ones, ones, ones}, fields{1, 2, 7 << 32}, true},
		{"after another field", slices.Concat(other, extra(7<<32)), fields{1, 2, ones}, fields{1, 2, 7 << 32}, true},
		{"an uncompressed size of all ones without the field", other, fields{ones, 2, 3}, fields{ones, 2, 3}, true},
		{"too short", extra(1), fields{ones, 2, ones}, fields{}, false},
		{"empty", extra(), fields{ones, 2, 3}, fields{}, false},
		{"no zip64 field", other, fields{1, 2, ones}, fields{}, false},
		{"cut field", extra(1)[:6], fields{1, 2, ones}, fields{}, false},
		{"twice", slices.Concat(extra(ones), extra(5)), fields{1, 2, ones}, fields{}, false},
	}
	for _, c := range cases {
		var got fields
		var err error
		got.usize, got.csize, got.off, err = zip64Fields(c.extra, c.in.usize, c.in.csize, c.in.off)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
	}
}

// TestR_ARCH_028_TheScanAndTheStandardLibraryListTheSameEntries: the comparison behind the scan sees every field that decides what is
// read from an entry.
func TestR_ARCH_028_TheScanAndTheStandardLibraryListTheSameEntries(t *testing.T) {
	data := smallZip(t)
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	recs, err := scanCentral(t.Context(), bytes.NewReader(data), int64(len(data)), DefaultLimits(), newNameBudget(t.Context(), maxNameTotal))
	if err != nil {
		t.Fatal(err)
	}
	if !sameDirectory(recs, zr.File) {
		t.Fatal("one directory, read twice, differs")
	}
	if sameDirectory(recs[:1], zr.File) {
		t.Error("a record less is taken for the same directory")
	}
	for name, change := range map[string]func(*cdRecord){
		"name":            func(r *cdRecord) { r.sum = nameSum("c.txt") },
		"flags":           func(r *cdRecord) { r.flags ^= 1 },
		"method":          func(r *cdRecord) { r.method ^= 8 },
		"size":            func(r *cdRecord) { r.usize++ },
		"compressed size": func(r *cdRecord) { r.csize++ },
	} {
		other := slices.Clone(recs)
		change(&other[1])
		if sameDirectory(other, zr.File) {
			t.Errorf("another %s is taken for the same directory", name)
		}
	}
}

// TestR_ARCH_028_TheExtraFieldsAndCommentsOfAZipAreBounded: archive/zip keeps the extra field and the comment of every entry, so together
// they are held to 16 MiB before it reads the directory. An archive of two entries, below 400 bytes; the budget is spent up to the bytes
// the two need, then to one byte less.
func TestR_ARCH_028_TheExtraFieldsAndCommentsOfAZipAreBounded(t *testing.T) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, h := range []zip.FileHeader{{Name: "a", Comment: "the first"}, {Name: "b", Extra: []byte{0xFE, 0xCA, 2, 0, 1, 2}}} {
		if _, err := zw.CreateHeader(&h); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	const kept = int64(len("the first") + 6)
	scan := func(left int64) error {
		names := newNameBudget(t.Context(), maxNameTotal)
		names.extras = maxExtraTotal - left
		_, err := scanCentral(t.Context(), bytes.NewReader(b.Bytes()), int64(b.Len()), DefaultLimits(), names)
		return err
	}
	if err := scan(kept); err != nil {
		t.Fatalf("as many bytes as the bound: %v", err)
	}
	if err := scan(kept - 1); !IsTooLarge(err) || !strings.Contains(err.Error(), "the extra fields and comments of the entries are larger than 16777216 bytes") {
		t.Fatalf("one byte more than the bound: %v", err)
	}
}

// TestR_ARCH_028_AZipKeepsNoTimeOfAnEntry: the time archive/zip reads of an entry may carry a zone of its own, which the charge of an
// open archive leaves out; the reader drops it with the extra field and the comment. Unit, a zip of one empty entry.
func TestR_ARCH_028_AZipKeepsNoTimeOfAnEntry(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	at := time.Date(2027, 1, 2, 3, 4, 6, 0, time.FixedZone("", 5*3600+1800))
	if _, err := w.CreateHeader(&zip.FileHeader{Name: "a", Comment: "b", Modified: at}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := NewZip(t.Context(), bytes.NewReader(buf.Bytes()), int64(buf.Len()), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if f := z.zr.File[0]; f.Modified != (time.Time{}) || f.Extra != nil || f.Comment != "" {
		t.Errorf("the reader keeps the time %v, the extra field %q and the comment %q of an entry", f.Modified, f.Extra, f.Comment)
	}
}
