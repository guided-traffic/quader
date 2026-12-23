package untrusted

import (
	"archive/zip"
	"bytes"
	"context"
	"math"
	"testing"
)

// zipEnd is the end of an archive as a test writes it: what stands behind the last central header of the archive before is replaced.
type zipEnd struct {
	afterCentral []byte // between the central directory and the zip64 record, or the end record when there is none
	zip64        bool   // a zip64 record and its locator
	extension    []byte // the zip64 record's extensible data sector
	afterRecord  []byte // between the zip64 record and its locator, not counted in the record's size
	ones         bool   // the end record's fields are all ones, as when the values need the zip64 record
	records64    uint64 // added to the number of entries in the zip64 record
	recordDisk   uint32 // the zip64 record's number of this disk
	locatorDisk  uint32 // the locator's number of the disk with the zip64 record
	moreDisks    uint32 // added to the locator's total number of disks
	comment      []byte
}

// withEnd is archive, one the standard library wrote, with the end e.
func withEnd(archive []byte, e zipEnd) []byte {
	old := archive[len(archive)-eocdLen:]
	n, size, off := le.Uint16(old[10:]), le.Uint32(old[12:]), le.Uint32(old[16:])
	b := append(bytes.Clone(archive[:len(archive)-eocdLen]), e.afterCentral...)
	if e.zip64 {
		at := uint64(len(b))
		b = le.AppendUint32(b, sigEOCD64)
		b = le.AppendUint64(b, uint64(eocd64Len-12+len(e.extension)))
		b = le.AppendUint32(b, 45<<16|45)
		b = le.AppendUint32(b, e.recordDisk)
		b = le.AppendUint32(b, 0)
		b = le.AppendUint64(b, uint64(n)+e.records64)
		b = le.AppendUint64(b, uint64(n)+e.records64)
		b = le.AppendUint64(b, uint64(size))
		b = le.AppendUint64(b, uint64(off))
		b = append(append(b, e.extension...), e.afterRecord...)
		b = le.AppendUint32(b, sigLocator)
		b = le.AppendUint32(b, e.locatorDisk)
		b = le.AppendUint64(b, at)
		b = le.AppendUint32(b, 1+e.moreDisks)
	}
	if e.ones {
		n, size, off = math.MaxUint16, math.MaxUint32, math.MaxUint32
	}
	return append(endRecordOf(b, n, size, off, len(e.comment)), e.comment...)
}

// endRecordOf appends an end record to b.
func endRecordOf(b []byte, n uint16, size, off uint32, comment int) []byte {
	b = le.AppendUint32(b, sigEOCD)
	b = le.AppendUint32(b, 0)
	b = le.AppendUint16(le.AppendUint16(b, n), n)
	b = le.AppendUint32(le.AppendUint32(b, size), off)
	return le.AppendUint16(b, uint16(comment))
}

// centralHeaders are n central headers of the first entry of an archive written from offset 0.
func centralHeaders(n int) []byte {
	h := make([]byte, centralLen, centralLen+1)
	le.PutUint32(h, sigCentral)
	le.PutUint16(h[28:], 1)
	return bytes.Repeat(append(h, 'x'), n)
}

// countingAt counts the reads of the source.
type countingAt struct {
	*bytes.Reader
	calls int
}

func (c *countingAt) ReadAt(p []byte, off int64) (int, error) {
	c.calls++
	return c.Reader.ReadAt(p, off)
}

// R-ARCH-028: the central directory NewZip scans and bounds is the one archive/zip then reads. An archive whose end leaves room for
// another one is refused from its end alone, before a central header is read.
func TestR_ARCH_028_AZipWhoseDirectoryCanBeReadInTwoWaysIsRefusedFromItsEnd(t *testing.T) {
	archive := smallZip(t)
	// The second end record names the same directory; its own comment does not end at the end of the file.
	old := archive[len(archive)-eocdLen:]
	second := append(endRecordOf(nil, le.Uint16(old[10:]), le.Uint32(old[12:]), le.Uint32(old[16:]), 0), 0, 0)
	for _, c := range []struct {
		name  string
		end   zipEnd
		reads int // the end, and the zip64 record where there is one
	}{
		{"more central headers behind the directory", zipEnd{afterCentral: centralHeaders(100)}, 1},
		{"a few bytes behind the directory", zipEnd{afterCentral: []byte("gap")}, 1},
		{"an end record after the one that ends the archive", zipEnd{comment: second}, 1},
		{"a truncated end record after the one that ends the archive", zipEnd{comment: append(endRecordOf(nil, 0, 0, 0, 9), 0)}, 1},
		{"zip64, more central headers behind the directory", zipEnd{zip64: true, ones: true, afterCentral: centralHeaders(100)}, 2},
		{"zip64 beside a filled end record, headers behind the directory", zipEnd{zip64: true, afterCentral: centralHeaders(100)}, 2},
		{"zip64, bytes behind the record", zipEnd{zip64: true, ones: true, afterRecord: []byte("gap")}, 2},
		{"zip64, another number of entries than the end record", zipEnd{zip64: true, records64: 1}, 2},
		{"zip64, the locator names another disk", zipEnd{zip64: true, ones: true, locatorDisk: 1}, 1},
		{"zip64, the locator counts two disks", zipEnd{zip64: true, ones: true, moreDisks: 1}, 1},
		{"zip64, the locator counts two disks beside a filled end record", zipEnd{zip64: true, moreDisks: 1}, 1},
		{"zip64, the record is another disk's", zipEnd{zip64: true, ones: true, recordDisk: 1}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := withEnd(archive, c.end)
			src := &countingAt{Reader: bytes.NewReader(data)}
			if _, err := NewZip(context.Background(), src, int64(len(data)), Limits{}); !IsRefused(err) {
				t.Fatalf("answered %v, want refused", err)
			}
			if src.calls != c.reads {
				t.Errorf("%d reads of the source, want %d", src.calls, c.reads)
			}
		})
	}
}

// R-ARCH-028: what packaging tools write stays readable. Python's zipfile writes the zip64 record as soon as the directory starts
// beyond 2 GiB and leaves the real values in the end record up to 4 GiB; a version 2 record carries an extensible data sector.
func TestR_ARCH_028_AZipWithOneReadingOfItsDirectoryIsRead(t *testing.T) {
	archive := smallZip(t)
	var none bytes.Buffer
	if err := zip.NewWriter(&none).Close(); err != nil {
		t.Fatal(err)
	}
	script := []byte("#!/bin/sh\nexec java -jar \"$0\"\n")
	var counted bytes.Buffer // an archive behind a script, its offsets counted from the start of the file
	counted.Write(script)
	zw := zip.NewWriter(&counted)
	zw.SetOffset(int64(len(script)))
	for _, name := range []string{"a.txt", "b.txt"} {
		if _, err := zw.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		data    []byte
		entries int
	}{
		{"as written", withEnd(archive, zipEnd{}), 2},
		{"a comment", withEnd(archive, zipEnd{comment: []byte("a comment")}), 2},
		{"a comment with the signature but no room for a record", withEnd(archive, zipEnd{comment: append([]byte("PK\x05\x06"), make([]byte, eocdLen-5)...)}), 2},
		{"a comment of the largest size", withEnd(archive, zipEnd{zip64: true, ones: true, comment: make([]byte, maxComment)}), 2},
		{"zip64", withEnd(archive, zipEnd{zip64: true, ones: true}), 2},
		{"zip64 beside a filled end record", withEnd(archive, zipEnd{zip64: true}), 2},
		{"zip64 with an extensible data sector", withEnd(archive, zipEnd{zip64: true, ones: true, extension: []byte("sector")}), 2},
		{"no entry", none.Bytes(), 0},
		{"no entry, zip64", withEnd(none.Bytes(), zipEnd{zip64: true}), 0},
		{"behind a prefix its offsets count", counted.Bytes(), 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			z, err := NewZip(context.Background(), bytes.NewReader(c.data), int64(len(c.data)), Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if len(z.Entries()) != c.entries {
				t.Fatalf("%d entries, want %d", len(z.Entries()), c.entries)
			}
			for _, e := range z.Entries() {
				if _, err := z.ReadEntry(e, 0); err != nil {
					t.Error(err)
				}
			}
		})
	}
	uncounted := append(bytes.Clone(script), archive...)
	if _, err := NewZip(context.Background(), bytes.NewReader(uncounted), int64(len(uncounted)), Limits{}); !IsRefused(err) {
		t.Errorf("behind a prefix its offsets do not count: %v, want refused", err)
	}
}
