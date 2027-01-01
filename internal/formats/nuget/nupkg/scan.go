package nupkg

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

const (
	sigLocal   = 0x04034b50
	sigCentral = 0x02014b50
	sigEOCD    = 0x06054b50
	sigEOCD64  = 0x06064b50
	sigLocator = 0x07064b50
	eocdLen    = 22
	locatorLen = 20
	eocd64Len  = 56
	centralLen = 46
	localLen   = 30
	maxComment = 1<<16 - 1
)

var le = binary.LittleEndian

// record is what the scan keeps of one central-directory entry.
type record struct {
	name          string
	flags, method uint16
	crc           uint32
	usize, csize  int64
	local         int64
	// data is where the entry's data starts, after the local header checkLocal read.
	data int64
}

// directory is the result of the scan: the records and where the central
// directory starts.
type directory struct {
	recs []record
	cdAt int64
}

// directoryEnd is what the end of an archive says about its central directory:
// the number of entries, the directory's size and offset, and where the record
// that says so begins (the end record, or the zip64 record in front of it).
type directoryEnd struct{ total, size, off, at int64 }

// scan reads the central directory with its own bounded pass before the
// standard library parses the archive, so that an archive that declares
// millions of entries costs one bounded scan and not their memory. The directory
// has to end where its end record begins: archive/zip ignores its size, reads
// headers until something else stands there, and moves every offset by the bytes
// between the two (Q-ARCH-1573, Q-NUGET-89). It refuses a split archive, an
// encrypted entry, entries outside the archive and overlapping entry data. Names
// are checked by the caller. What it and the standard library build of an entry is
// charged to work before it is built.
func scan(ctx context.Context, ra io.ReaderAt, size int64, lim Limits, work charges) (*directory, error) {
	end, err := endRecord(ra, size)
	if err != nil {
		return nil, err
	}
	switch {
	case end.total > int64(lim.MaxEntries):
		return nil, invalid(ErrLimit, fmt.Sprintf("the archive holds more than %d entries", lim.MaxEntries),
			errs.WithBound(errs.BoundArchiveEntries, int64(lim.MaxEntries), end.total, errs.RaisedBy(errs.RaisedByOperator, "nuget.archive.max_entries")))
	case end.size > maxCentralBytes:
		return nil, invalid(ErrLimit, fmt.Sprintf("the central directory is larger than %d bytes", int64(maxCentralBytes)),
			errs.WithBound(errs.BoundArchiveNameBytes, maxCentralBytes, end.size))
	case end.off > size || end.size > size || end.off > size-end.size:
		return nil, invalid(ErrNotZip, "the central directory lies outside the archive")
	case end.size < end.total*centralLen:
		return nil, invalid(ErrNotZip, "the central directory is smaller than its entries")
	case end.off+end.size != end.at:
		return nil, invalid(ErrLocalMismatch, "the central directory does not end where the end-of-central-directory record of the archive begins")
	}
	if err := work.entries(end.total); err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(io.NewSectionReader(ra, end.off, end.size), 32<<10)
	cr := &centralReader{br: br, size: size, work: work}
	recs := make([]record, 0, end.total)
	var declared int64
	for range end.total {
		if err := ended(ctx); err != nil {
			return nil, err
		}
		r, err := cr.next()
		if err != nil {
			return nil, err
		}
		if declared += r.usize; declared > lim.MaxUncompressedBytes || declared < 0 {
			return nil, invalid(ErrLimit, fmt.Sprintf("the archive unpacks to more than %d bytes", lim.MaxUncompressedBytes),
				errs.WithBound(errs.BoundArchiveUnpackedBytes, lim.MaxUncompressedBytes, max(declared, lim.MaxUncompressedBytes+1),
					errs.RaisedBy(errs.RaisedByOperator, "nuget.archive.max_uncompressed_bytes")))
		}
		recs = append(recs, r)
	}
	if cr.consumed != end.size {
		return nil, invalid(ErrNotZip, "the central directory holds data its entries do not account for")
	}
	if err := checkLocal(ctx, ra, size, end.off, recs); err != nil {
		return nil, err
	}
	return &directory{recs: recs, cdAt: end.off}, nil
}

// endRecord finds the end of central directory record and follows the zip64
// locator when one stands in front of it.
func endRecord(ra io.ReaderAt, size int64) (directoryEnd, error) {
	if size < eocdLen {
		return directoryEnd{}, errNotZip()
	}
	tail := min(size, locatorLen+eocdLen+maxComment)
	buf := make([]byte, tail)
	if _, err := ra.ReadAt(buf, size-tail); err != nil && !errors.Is(err, io.EOF) {
		return directoryEnd{}, err
	}
	at := -1
	for i := len(buf) - eocdLen; i >= 0; i-- {
		if le.Uint32(buf[i:]) == sigEOCD && i+eocdLen+int(le.Uint16(buf[i+20:])) == len(buf) {
			at = i
			break
		}
	}
	if at < 0 {
		return directoryEnd{}, errNotZip()
	}
	// archive/zip takes the last end-record signature whose record fits before the end, also
	// when bytes follow its comment, and would read the directory that one names. The two
	// readers agree only when no signature follows the record chosen here (F-26, Q-NUGET-89).
	for j := at + 1; j <= len(buf)-eocdLen; j++ {
		if le.Uint32(buf[j:]) == sigEOCD {
			return directoryEnd{}, invalid(ErrLocalMismatch, "the archive holds another end-of-central-directory record after the one that ends it")
		}
	}
	eocd := buf[at:]
	if le.Uint16(eocd[4:]) != 0 || le.Uint16(eocd[6:]) != 0 || le.Uint16(eocd[8:]) != le.Uint16(eocd[10:]) {
		return directoryEnd{}, errMultiDisk()
	}
	end := directoryEnd{
		total: int64(le.Uint16(eocd[10:])), size: int64(le.Uint32(eocd[12:])), off: int64(le.Uint32(eocd[16:])),
		at: size - tail + int64(at),
	}
	if at < locatorLen || le.Uint32(buf[at-locatorLen:]) != sigLocator {
		return end, nil // also with a field that is all ones: archive/zip takes it as it stands then
	}
	return zip64End(ra, buf[at-locatorLen:at], end)
}

func errNotZip() error { return invalid(ErrNotZip, "the content is not a ZIP archive") }

func errMultiDisk() error {
	return invalid(ErrMultiDisk, "a ZIP archive in several parts is not accepted")
}

// zip64End follows the zip64 locator loc, which stands right in front of the end
// record plain, to the zip64 record. Some readers use that record whenever it is
// there, archive/zip only when a field of the end record is all ones, so every
// other field has to say what the zip64 record says. The record ends, by its own
// size, where the locator begins (Q-ARCH-1574).
func zip64End(ra io.ReaderAt, loc []byte, plain directoryEnd) (directoryEnd, error) {
	if le.Uint32(loc[4:]) != 0 || le.Uint32(loc[16:]) != 1 {
		return directoryEnd{}, errMultiDisk()
	}
	locAt := plain.at - locatorLen
	at, ok := fit(le.Uint64(loc[8:]))
	if !ok || at > locAt-eocd64Len {
		return directoryEnd{}, errNotZip()
	}
	var rec [eocd64Len]byte
	if _, err := ra.ReadAt(rec[:], at); err != nil || le.Uint32(rec[:]) != sigEOCD64 {
		return directoryEnd{}, errNotZip()
	}
	if le.Uint32(rec[16:]) != 0 || le.Uint32(rec[20:]) != 0 || le.Uint64(rec[24:]) != le.Uint64(rec[32:]) {
		return directoryEnd{}, errMultiDisk()
	}
	if n, ok := fit(le.Uint64(rec[4:])); !ok || n != locAt-at-12 { // the size leaves out the signature and itself
		return directoryEnd{}, invalid(ErrLocalMismatch, "the zip64 record of the archive does not end where its locator begins")
	}
	total, ok1 := fit(le.Uint64(rec[32:]))
	size, ok2 := fit(le.Uint64(rec[40:]))
	off, ok3 := fit(le.Uint64(rec[48:]))
	if !ok1 || !ok2 || !ok3 {
		return directoryEnd{}, invalid(ErrNotZip, "the central directory lies outside the archive")
	}
	if (plain.total != math.MaxUint16 && plain.total != total) || (plain.size != math.MaxUint32 && plain.size != size) ||
		(plain.off != math.MaxUint32 && plain.off != off) {
		return directoryEnd{}, invalid(ErrLocalMismatch, "the two end records of the archive name different central directories")
	}
	return directoryEnd{total: total, size: size, off: off, at: at}, nil
}

// fit converts a 64-bit field to the int64 the readers use; a value above the
// range is no size or offset of any archive.
func fit(u uint64) (int64, bool) {
	if u > math.MaxInt64 {
		return 0, false
	}
	return int64(u), true
}

// centralReader reads the records of the central directory one by one.
type centralReader struct {
	br       *bufio.Reader
	size     int64
	nameTot  int64
	consumed int64
	work     charges
}

func (c *centralReader) next() (record, error) {
	damaged := invalid(ErrNotZip, "the central directory is damaged")
	var h [centralLen]byte
	if _, err := io.ReadFull(c.br, h[:]); err != nil || le.Uint32(h[:]) != sigCentral {
		return record{}, damaged
	}
	nameLen, extraLen, commentLen := int(le.Uint16(h[28:])), int(le.Uint16(h[30:])), int(le.Uint16(h[32:]))
	if nameLen == 0 || nameLen > MaxNameBytes {
		return record{}, invalidName(fmt.Sprintf("an entry name is empty or longer than %d bytes", MaxNameBytes))
	}
	if err := c.work.record(nameLen, extraLen, commentLen); err != nil {
		return record{}, err
	}
	name, extra := make([]byte, nameLen), make([]byte, extraLen)
	if _, err := io.ReadFull(c.br, name); err != nil {
		return record{}, damaged
	}
	if _, err := io.ReadFull(c.br, extra); err != nil {
		return record{}, damaged
	}
	if _, err := io.CopyN(io.Discard, c.br, int64(commentLen)); err != nil {
		return record{}, damaged
	}
	c.consumed += int64(centralLen + nameLen + extraLen + commentLen)
	if c.nameTot += int64(nameLen); c.nameTot > maxNameTotal {
		return record{}, invalid(ErrLimit, fmt.Sprintf("the entry names are larger than %d bytes", int64(maxNameTotal)),
			errs.WithBound(errs.BoundArchiveNameBytes, maxNameTotal, c.nameTot))
	}
	r := record{name: string(name), flags: le.Uint16(h[8:]), method: le.Uint16(h[10:]), crc: le.Uint32(h[16:])}
	if untrusted.ZipEncrypted(r.flags) {
		return record{}, encrypted(r.name)
	}
	if le.Uint16(h[34:]) != 0 {
		return record{}, invalid(ErrMultiDisk, "a ZIP archive in several parts is not accepted")
	}
	usize, csize, local := uint64(le.Uint32(h[24:])), uint64(le.Uint32(h[20:])), uint64(le.Uint32(h[42:]))
	needU, needC, needO := usize == 0xFFFFFFFF, csize == 0xFFFFFFFF, local == 0xFFFFFFFF
	if needU || needC || needO {
		var err error
		if usize, csize, local, err = zip64Fields(extra, needU, needC, needO, usize, csize, local); err != nil {
			return record{}, err
		}
	}
	var ok1, ok2, ok3 bool
	r.usize, ok1 = fit(usize)
	r.csize, ok2 = fit(csize)
	r.local, ok3 = fit(local)
	if !ok1 || !ok2 || !ok3 || r.local >= c.size {
		return record{}, invalid(ErrNotZip, fmt.Sprintf("entry %q declares sizes or an offset outside the archive", shorten(r.name)))
	}
	return r, nil
}

// zip64Fields reads the extended information extra field: the fields it holds
// are, in this order, those of the uncompressed size, the compressed size and
// the local header offset whose 32-bit field is all ones. An entry that carries
// the extra field twice is refused: archive/zip reads every one of them.
func zip64Fields(extra []byte, needU, needC, needO bool, usize, csize, local uint64) (u, c, o uint64, err error) {
	damaged := invalid(ErrNotZip, "the central directory is damaged")
	var body []byte
	found := false
	for len(extra) >= 4 {
		id, n := le.Uint16(extra), int(le.Uint16(extra[2:]))
		if 4+n > len(extra) {
			break
		}
		if id == 0x0001 {
			if found {
				return 0, 0, 0, damaged
			}
			body, found = extra[4:4+n], true
		}
		extra = extra[4+n:]
	}
	for _, f := range []struct {
		need bool
		v    *uint64
	}{{needU, &usize}, {needC, &csize}, {needO, &local}} {
		if !f.need {
			continue
		}
		if len(body) < 8 {
			return 0, 0, 0, damaged
		}
		*f.v, body = le.Uint64(body), body[8:]
	}
	return usize, csize, local, nil
}

// checkLocal compares every local header, and the data descriptor where one
// follows the data, with the central-directory record: the name here, the method
// and the sizes by the rule of the shared zip reader (Q-NUGET-66200). A reader
// that walks the local headers and one that reads the central directory so see
// the same archive. It refuses an entry its local header marks as encrypted and
// entries whose data overlaps another's or runs into the central directory, and
// records where the data of each entry starts.
func checkLocal(ctx context.Context, ra io.ReaderAt, size, cdAt int64, recs []record) error {
	type span struct{ from, to int64 }
	spans := make([]span, 0, len(recs))
	var h [localLen]byte
	for i, r := range recs {
		if err := ended(ctx); err != nil {
			return err
		}
		if r.local+localLen > size {
			return invalid(ErrNotZip, "an entry starts outside the archive")
		}
		if _, err := ra.ReadAt(h[:], r.local); err != nil || le.Uint32(h[:]) != sigLocal {
			return invalid(ErrNotZip, "a local header is damaged")
		}
		if untrusted.ZipEncrypted(le.Uint16(h[6:])) {
			return encrypted(r.name)
		}
		n, extra := int(le.Uint16(h[26:])), int(le.Uint16(h[28:]))
		if n != len(r.name) || r.local+localLen+int64(n) > size {
			return invalid(ErrLocalMismatch, fmt.Sprintf("entry %q is named differently in its local header", shorten(r.name)))
		}
		buf := make([]byte, n+extra)
		if _, err := ra.ReadAt(buf, r.local+localLen); err != nil {
			return invalid(ErrNotZip, "a local header is damaged")
		}
		if string(buf[:n]) != r.name {
			return invalid(ErrLocalMismatch, fmt.Sprintf("entry %q is named differently in its local header", shorten(r.name)))
		}
		data := r.local + localLen + int64(n) + int64(extra)
		end := data + r.csize
		if end > cdAt || end < r.local {
			return invalid(ErrNotZip, fmt.Sprintf("the data of entry %q runs beyond the archive", shorten(r.name)))
		}
		if err := headersAgree(ra, size, r, h[:], buf[n:]); err != nil {
			return err
		}
		recs[i].data = data
		spans = append(spans, span{r.local, end})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].from < spans[j].from })
	for i := 1; i < len(spans); i++ {
		if spans[i].from < spans[i-1].to {
			return invalid(ErrOverlap, "the data of two entries overlaps")
		}
	}
	return nil
}

// headersAgree is [untrusted.ZipMember.HeadersAgree] as a refusal of this package.
func headersAgree(ra io.ReaderAt, size int64, r record, local, extra []byte) error {
	m := untrusted.ZipMember{Name: r.name, Method: r.method, CRC: r.crc, Local: r.local}
	m.Size, m.CompressedSize = uint64(r.usize), uint64(r.csize) //nolint:gosec // G115: fit gave both, neither is negative
	err := m.HeadersAgree(ra, size, local, extra)
	if e, ok := errs.As(err); ok {
		return invalid(ErrLocalMismatch, e.Detail)
	}
	return err
}

func encrypted(name string) *errs.Error {
	return invalid(ErrEncrypted, fmt.Sprintf("entry %q is encrypted", shorten(name)))
}
