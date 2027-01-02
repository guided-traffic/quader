package untrusted

import (
	"archive/zip"
	"bufio"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"iter"
	"math"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

const (
	sigLocal    = 0x04034b50
	sigCentral  = 0x02014b50
	sigEOCD     = 0x06054b50
	sigEOCD64   = 0x06064b50
	sigLocator  = 0x07064b50
	sigDescr    = 0x08074b50
	eocdLen     = 22
	locatorLen  = 20
	eocd64Len   = 56
	centralLen  = 46
	localLen    = 30
	descrLen    = 24 // the longest form of a data descriptor
	maxComment  = 1<<16 - 1
	methodStore = 0
	methodFlate = 8

	flagDescriptor = 0x8                 // the sizes stand behind the member's data
	flagsEncrypted = 0x1 | 0x40 | 0x2000 // encrypted, strongly encrypted, masked header values
)

// ZipEntry is an entry of a zip archive as its central directory declares it.
type ZipEntry struct {
	// Name is the name as the archive spells it.
	Name string
	// Size and CompressedSize are the declared sizes.
	Size, CompressedSize int64
	// Dir is true for a directory.
	Dir bool

	index   int
	local   int64  // where its local header begins
	unicode string // the name of its Info-ZIP Unicode Path field, "" where it has none or Name
}

// Names are the names a client may take for the entry, cleaned (path.Clean) and with a backslash read as a slash: that of its header,
// then that of its Info-ZIP Unicode Path field, which several readers prefer to the header's.
func (e ZipEntry) Names() []string {
	slashed := func(n string) string { return path.Clean(strings.ReplaceAll(n, `\`, "/")) }
	if e.unicode == "" {
		return []string{slashed(e.Name)}
	}
	return []string{slashed(e.Name), slashed(e.unicode)}
}

// ZipReader reads a zip archive within the limits of R-ARCH-028. NewZip has
// already refused what two readers could resolve differently: a central directory
// whose entry count or size is out of bounds or that does not end where the end
// record begins, a member whose name, method or sizes the central directory, the local
// header and the data descriptor state differently, a name used twice, links, encrypted
// entries and methods other than store and deflate. Nothing is extracted: an entry name is a label, not a
// file-system path.
type ZipReader struct {
	ctx     context.Context
	l       Limits
	zr      *zip.Reader   // nil for a reader over a kept directory
	kept    *ZipDirectory // the directory the reader was opened from (ZipDirectory.Open), nil where it read the archive's own
	src     *sourceAt
	entries []ZipEntry
	read    int64
	work    *workmem.Meter // charges the entries until Close; nil for a reader over a kept directory, whose keeper counts them
}

// Close gives back what the archive's entries are charged to the work memory of the context the reader was opened with. The source is the
// caller's to close. An entry that is still held is read no more.
func (z *ZipReader) Close() {
	if z.work != nil {
		z.work.Release()
	}
}

// What the entry of a zip is charged beside its names, its extra fields and its comment: zipScanBytes while the archive opens, for its
// place in the map of the names, its cdRecord and the time archive/zip reads of it, and zipEntryBytes until the reader is closed, for the
// standard library's entry and the ZipEntry. Measured once: an open archive of 58,000 to 115,000 names of six bytes holds 272 bytes an
// entry; the peak of an opening holds at most 224 more than zipEntryBytes, the time archive/zip reads of an entry included, over 10,000 to
// 200,000 entries, with short names, with 32 MiB of them and with 16 MiB of extra fields and comments besides.
const (
	zipScanBytes  = 240
	zipEntryBytes = 288
)

// errSourceBroke is a source that ended inside the size it was named, or broke off with an unexpected end: kept apart from io.EOF and
// io.ErrUnexpectedEOF, which the readers fold into a refusal of the archive.
var errSourceBroke = errors.New("the source broke off")

// sourceAt keeps the first failure of the store under the archive: an error other than io.EOF, or a read that ends inside the
// size the caller named. The checks fold whatever a read returns into a refusal; the reader answers this failure instead, so a
// store that breaks off is told from an archive that is damaged.
type sourceAt struct {
	ra   io.ReaderAt
	size int64
	err  error
}

func (s *sourceAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := s.ra.ReadAt(p, off)
	if err == nil {
		return n, nil
	}
	if errors.Is(err, io.EOF) && int64(n) >= min(int64(len(p)), s.size-off) {
		return n, err // a read up to or past the end, as io.ReaderAt allows
	}
	if s.err == nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			s.err = fmt.Errorf("read archive: %w: %d bytes, it ended at %d (%s)", errSourceBroke, s.size, off+int64(n), err.Error())
		} else {
			s.err = fmt.Errorf("read archive: %w", err)
		}
	}
	return n, s.err
}

// failure is the store's failure when there was one, else err.
func (s *sourceAt) failure(err error) error {
	if err != nil && s.err != nil {
		return s.err
	}
	return err
}

// NewZip opens the archive in ra, size bytes long. The central directory is read
// and checked before the standard library parses it, and it is the one the standard
// library then finds (Q-ARCH-1573), so an archive with millions of entries costs one
// bounded scan, not their memory. What the reader keeps of the entries is charged to
// the work memory of ctx before it is kept, until Close; a guard without room answers
// its own refusal (errs.Unavailable), which says nothing of the archive.
func NewZip(ctx context.Context, ra io.ReaderAt, size int64, l Limits) (*ZipReader, error) {
	return newZip(ctx, ra, size, effective(l))
}

// NewZipDeclared is NewZip for a pass outside Inspect that declares limits of its own (R-ARCH-028: a pass that is
// not a format's Inspect states its finite bounds), such as the advisory archive of the vulnerability scanning,
// which is far larger than a package. The limits are used as given, not tightened against the defaults, and every
// bound the reader checks (Entries, UncompressedBytes, Ratio, StreamBytes, ManifestEntryBytes) must be set: an
// unset one would be no limit, and is refused; an unset NameBytes is the default's.
func NewZipDeclared(ctx context.Context, ra io.ReaderAt, size int64, l Limits) (*ZipReader, error) {
	if l.Entries <= 0 || l.UncompressedBytes <= 0 || l.Ratio <= 0 || l.StreamBytes <= 0 || l.ManifestEntryBytes <= 0 {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "untrusted: a declared zip limit is not finite")
	}
	return newZip(ctx, ra, size, l)
}

func newZip(ctx context.Context, ra io.ReaderAt, size int64, l Limits) (*ZipReader, error) {
	src := &sourceAt{ra: ra, size: size}
	names := newNameBudget(ctx, cmp.Or(l.NameBytes, maxNameTotal))
	defer names.scan.Release() // the records and the extra fields are garbage once the archive is open
	z, err := openZip(ctx, src, size, l, names)
	if err != nil {
		names.kept.Release()
		if merr := cmp.Or(names.scan.Err(), names.kept.Err()); merr != nil {
			return nil, merr // the guard's refusal, or the end of the request that waited for it
		}
		err = src.failure(err)
		if cerr := EndedBy(ctx, err); cerr != nil {
			return nil, cerr
		}
		return nil, err
	}
	return z, nil
}

func openZip(ctx context.Context, src *sourceAt, size int64, l Limits, names *nameBudget) (*ZipReader, error) {
	recs, err := scanCentral(ctx, src, size, l, names)
	if err != nil {
		return nil, err
	}
	if err := checkLocal(ctx, src, size, recs, names); err != nil {
		return nil, err
	}
	for i := range recs {
		recs[i].name = "" // the standard library reads its own copy of every name
	}
	zr, err := zip.NewReader(src, size)
	if err != nil {
		return nil, Refused("the content is not a valid zip archive", errs.WithCause(err))
	}
	if !sameDirectory(recs, zr.File) {
		return nil, Refused("the central directory is read differently by two readers")
	}
	z := &ZipReader{ctx: ctx, l: l, zr: zr, src: src, work: names.kept, entries: make([]ZipEntry, 0, len(zr.File))}
	var declared int64
	for i, f := range zr.File {
		// Nothing reads these, and the charge of an open archive leaves them out: Extra holds the bytes of the whole record behind its
		// fixed part, the time may hold a zone of its own.
		f.Extra, f.Comment, f.Modified = nil, "", time.Time{}
		switch {
		case f.Method != methodStore && f.Method != methodFlate:
			return nil, Refused(fmt.Sprintf("entry %q uses a compression method other than store and deflate", shorten(f.Name)))
		case f.Mode()&os.ModeSymlink != 0:
			return nil, Refused(fmt.Sprintf("entry %q is a link", shorten(f.Name)))
		case f.UncompressedSize64 > uint64(1)<<62 || f.CompressedSize64 > uint64(1)<<62:
			return nil, Refused(fmt.Sprintf("entry %q declares an impossible size", shorten(f.Name)))
		}
		e := ZipEntry{
			Name: f.Name, Size: int64(f.UncompressedSize64), CompressedSize: int64(f.CompressedSize64),
			Dir: strings.HasSuffix(f.Name, "/"), index: i, local: recs[i].local, unicode: recs[i].unicode,
		}
		if !e.Dir {
			contribution := e.Size
			if l.DeclaredEntryCap > 0 && contribution > l.DeclaredEntryCap {
				contribution = 0
			}
			if declared += contribution; declared > l.StreamBytes {
				return nil, unpackedCrossed("the archive unpacks to more than %d bytes", l.StreamBytes, declared)
			}
		}
		z.entries = append(z.entries, e)
	}
	return z, nil
}

// sameDirectory reports whether the standard library's entries are the scan's records. After scanCentral they are; the comparison costs
// no read and holds should the standard library look for the directory another way one day.
func sameDirectory(recs []cdRecord, files []*zip.File) bool {
	return slices.EqualFunc(recs, files, func(r cdRecord, f *zip.File) bool {
		return r.sum == nameSum(f.Name) && r.flags == f.Flags && r.method == f.Method && r.crc == f.CRC32 && r.usize == f.UncompressedSize64 && r.csize == f.CompressedSize64
	})
}

// Entries lists the entries in the order of the central directory.
func (z *ZipReader) Entries() []ZipEntry { return z.entries }

// CheckNames refuses an archive in which a name of r has another spelling than its own (Reserved). A format calls it before it reads
// the members it finds by name.
func (z *ZipReader) CheckNames(r Reserved) error {
	seen := r.seen()
	for _, e := range z.entries {
		if err := seen.check(path.Clean(e.Name), e.Names()...); err != nil {
			return err
		}
	}
	return nil
}

// CheckEntry reports whether the declaration of e crosses a bound of the entry itself: its size above max
// (Limits.ManifestEntryBytes when max is not positive) or its compression ratio above Limits.Ratio. It reads nothing.
// It returns TooLarge for a crossed bound, Refused for an entry that is not one of this archive or is a directory, and nil
// otherwise. ReadEntry refuses everything CheckEntry refuses, so the two never disagree; a caller that can go on without
// the entry (a record of a large archive) tells these bounds from the one of the archive as a whole, which only ReadEntry meets.
func (z *ZipReader) CheckEntry(e ZipEntry, max int64) error {
	e, max, err := z.declared(e, max)
	if err != nil {
		return err
	}
	if err := checkSize(e, max); err != nil {
		return err
	}
	return z.checkRatio(e)
}

// declared resolves e against the archive's own declaration and the bound that applies to it.
func (z *ZipReader) declared(e ZipEntry, max int64) (ZipEntry, int64, error) {
	if e.index < 0 || e.index >= len(z.entries) || z.entries[e.index].Name != e.Name {
		return e, 0, Refused("the entry is not one of this archive")
	}
	e = z.entries[e.index] // the declaration of the archive, not the caller's copy
	if e.Dir {
		return e, 0, Refused("the entry has no content")
	}
	if max <= 0 {
		max = z.l.ManifestEntryBytes
	}
	return e, max, nil
}

// open opens the content of an entry of the archive.
func (z *ZipReader) open(e ZipEntry) (io.ReadCloser, error) {
	if z.kept != nil {
		return z.kept.open(z.src, e)
	}
	return z.zr.File[e.index].Open()
}

func checkSize(e ZipEntry, max int64) error {
	if e.Size > max {
		return entryCrossed(max, e.Size, e.Name)
	}
	return nil
}

// overRatio reports whether size bytes declared for an entry of compressed bytes cross ratio:1 plus the read-ahead allowance. The
// allowance is computed without overflow: a compressed size so large that ratio times it exceeds every int64 allows any size.
func overRatio(size, compressed int64, ratio int) bool {
	r := int64(ratio)
	if r > 0 && compressed > (math.MaxInt64-ratioSlack)/r {
		return false
	}
	return size > r*compressed+ratioSlack
}

func (z *ZipReader) checkRatio(e ZipEntry) error {
	if overRatio(e.Size, e.CompressedSize, z.l.Ratio) {
		return ratioCrossed(fmt.Sprintf("entry %q compresses by more than %d:1", shorten(e.Name), z.l.Ratio), z.l.Ratio, e.Size, e.CompressedSize, e.Name)
	}
	return nil
}

// ReadEntry reads one entry into memory. max is the bound for this entry,
// Limits.ManifestEntryBytes when it is not positive. A declared size above it, or
// above what remains of Limits.UncompressedBytes, or a declared compression ratio
// above Limits.Ratio, fails with TooLarge before a byte is inflated (the bounds of
// the entry are CheckEntry's); the inflater is cut at the declared size, and a
// stream that disagrees with its declaration is Refused.
func (z *ZipReader) ReadEntry(e ZipEntry, max int64) ([]byte, error) {
	e, max, err := z.declared(e, max)
	if err != nil {
		return nil, err
	}
	if err := checkSize(e, max); err != nil {
		return nil, err
	}
	if z.read+e.Size > z.l.UncompressedBytes {
		return nil, readCrossed(z.l.UncompressedBytes, z.read+e.Size, e.Name)
	}
	if err := z.checkRatio(e); err != nil {
		return nil, err
	}
	if err := Ended(z.ctx); err != nil {
		return nil, err
	}
	rc, err := z.open(e)
	if err != nil {
		return nil, z.src.failure(Refused("the entry cannot be opened", errs.WithCause(err)))
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(WithContext(z.ctx, rc), e.Size+1))
	if err != nil {
		if cerr := EndedBy(z.ctx, err); cerr != nil {
			return nil, cerr
		}
		return nil, z.src.failure(Refused(fmt.Sprintf("entry %q is damaged", shorten(e.Name)), errs.WithCause(err)))
	}
	if int64(len(data)) != e.Size {
		return nil, Refused(fmt.Sprintf("entry %q is not as large as its header says", shorten(e.Name)))
	}
	z.read += e.Size
	return data, nil
}

// StreamEntry copies one entry to dst and keeps none of it: a digest of a large member, such as the executable of a Terraform provider
// (formats/terraform.md R-TF-006). max is the bound for this entry, Limits.StreamBytes when it is not positive. The bounds of the
// declaration are CheckEntry's and are checked before a byte is inflated; the bytes do not count against Limits.UncompressedBytes,
// which bounds what is read into memory, because the archive's declared total was held to Limits.StreamBytes when it was opened. The
// inflater is cut at the declared size, and a stream that disagrees with its declaration is Refused. It returns the bytes copied.
func (z *ZipReader) StreamEntry(e ZipEntry, max int64, dst io.Writer) (int64, error) {
	if max <= 0 {
		max = z.l.StreamBytes
	}
	e, max, err := z.declared(e, max)
	if err != nil {
		return 0, err
	}
	if err := checkSize(e, max); err != nil {
		return 0, err
	}
	if err := z.checkRatio(e); err != nil {
		return 0, err
	}
	if err := Ended(z.ctx); err != nil {
		return 0, err
	}
	rc, err := z.open(e)
	if err != nil {
		return 0, z.src.failure(Refused("the entry cannot be opened", errs.WithCause(err)))
	}
	defer rc.Close()
	w := &writeErr{w: dst}
	n, err := io.Copy(w, io.LimitReader(WithContext(z.ctx, rc), e.Size+1))
	if w.err != nil {
		return n, w.err
	}
	if err != nil {
		if cerr := EndedBy(z.ctx, err); cerr != nil {
			return n, cerr
		}
		return n, z.src.failure(Refused(fmt.Sprintf("entry %q is damaged", shorten(e.Name)), errs.WithCause(err)))
	}
	if n != e.Size {
		return n, Refused(fmt.Sprintf("entry %q is not as large as its header says", shorten(e.Name)))
	}
	return n, nil
}

// OpenEntry opens one entry as a stream, for a reader that walks it and keeps little: a conda package's info member, a tar that is
// decompressed while it is read (formats/conda.md R-CONDA-004). max is the bound for this entry, Limits.StreamBytes when it is not
// positive. The bounds of the declaration are CheckEntry's and are checked before a byte is inflated; the bytes do not count against
// Limits.UncompressedBytes, as StreamEntry's. The stream ends at the declared size: a stream that disagrees with its declaration fails
// Refused, a broken store with its own error. The caller closes it.
func (z *ZipReader) OpenEntry(e ZipEntry, max int64) (io.ReadCloser, error) {
	if max <= 0 {
		max = z.l.StreamBytes
	}
	e, max, err := z.declared(e, max)
	if err != nil {
		return nil, err
	}
	if err := checkSize(e, max); err != nil {
		return nil, err
	}
	if err := z.checkRatio(e); err != nil {
		return nil, err
	}
	if err := Ended(z.ctx); err != nil {
		return nil, err
	}
	rc, err := z.open(e)
	if err != nil {
		return nil, z.src.failure(Refused("the entry cannot be opened", errs.WithCause(err)))
	}
	return &entryStream{z: z, e: e, rc: rc, r: io.LimitReader(WithContext(z.ctx, rc), e.Size+1)}, nil
}

// entryStream is an entry OpenEntry opened: it counts the bytes and holds them to the declared size.
type entryStream struct {
	z  *ZipReader
	e  ZipEntry
	rc io.ReadCloser
	r  io.Reader
	n  int64
}

func (s *entryStream) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	s.n += int64(n)
	if s.n > s.e.Size {
		return n, Refused(fmt.Sprintf("entry %q is not as large as its header says", shorten(s.e.Name)))
	}
	switch {
	case err == nil:
		return n, nil
	case errors.Is(err, io.EOF):
		if s.n != s.e.Size {
			return n, Refused(fmt.Sprintf("entry %q is not as large as its header says", shorten(s.e.Name)))
		}
		return n, io.EOF
	}
	if cerr := EndedBy(s.z.ctx, err); cerr != nil {
		return n, cerr
	}
	return n, s.z.src.failure(Refused(fmt.Sprintf("entry %q is damaged", shorten(s.e.Name)), errs.WithCause(err)))
}

func (s *entryStream) Close() error { return s.rc.Close() }

// writeErr keeps the error of the destination, so that StreamEntry tells it from a damaged entry.
type writeErr struct {
	w   io.Writer
	err error
}

func (w *writeErr) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	if err != nil && w.err == nil {
		w.err = err
	}
	return n, err
}

// nameSeed is the seed of a record's name sum, the process's own.
var nameSeed = maphash.MakeSeed()

func nameSum(name string) uint64 { return maphash.String(nameSeed, name) }

// cdRecord is what the scan of the central directory keeps of one entry.
type cdRecord struct {
	name          string // dropped once the local headers are read
	sum           uint64 // nameSum of name
	unicode       string // the name of the Unicode Path field of either header, "" for none or name
	flags, method uint16
	crc           uint32
	usize, csize  uint64
	local         int64
}

// directoryEnd is what the end of an archive says about its central directory: the number of entries, the directory's size and offset,
// and where the record that says so begins (the end record, or the zip64 record in front of it).
type directoryEnd struct{ total, size, off, at int64 }

var le = binary.LittleEndian

// scanCentral reads the central directory: at most Limits.Entries records, each
// within its bounds, with nothing left over.
//
// archive/zip ignores the directory's size and reads headers until something else stands there, and it moves every offset by the bytes
// between the directory and the end record. A directory that ends where its end record begins leaves it nothing more to read and nothing
// to move (Q-ARCH-1573).
func scanCentral(ctx context.Context, ra io.ReaderAt, size int64, l Limits, names *nameBudget) ([]cdRecord, error) {
	end, err := endRecord(ra, size)
	if err != nil {
		return nil, err
	}
	switch {
	case end.total > int64(l.Entries):
		return nil, entriesCrossed(l.Entries, end.total)
	case end.off > size || end.size > size || end.off > size-end.size:
		return nil, Refused("the central directory lies outside the archive")
	case end.size < end.total*centralLen:
		return nil, Refused("the central directory is smaller than its entries")
	case end.off+end.size != end.at:
		return nil, Refused("the central directory does not end where the end record of the archive begins")
	}
	if err := names.charge(zipScanBytes*end.total, zipEntryBytes*end.total); err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(io.NewSectionReader(ra, end.off, end.size), 32<<10)
	cr := &centralReader{br: br, size: size, names: make(map[string]struct{}, end.total), budget: names}
	recs := make([]cdRecord, 0, end.total)
	for range end.total {
		if err := Ended(ctx); err != nil {
			return nil, err
		}
		rec, err := cr.next()
		if err != nil {
			return nil, err
		}
		recs = append(recs, rec)
	}
	if cr.consumed != end.size {
		return nil, Refused("the central directory holds data its entries do not account for")
	}
	return recs, nil
}

// endRecord finds the end of central directory record and the zip64 record in front of it.
//
// The record is the one whose comment ends the archive. archive/zip takes the last signature with room for a record behind it, whatever
// its comment, so a signature after the chosen one is refused.
func endRecord(ra io.ReaderAt, size int64) (directoryEnd, error) {
	notZip := Refused("the content is not a zip archive")
	if size < eocdLen {
		return directoryEnd{}, notZip
	}
	tail := min(size, locatorLen+eocdLen+maxComment)
	buf := make([]byte, tail)
	if _, err := ra.ReadAt(buf, size-tail); err != nil && !errors.Is(err, io.EOF) {
		return directoryEnd{}, Refused("the content is not a zip archive", errs.WithCause(err))
	}
	at := -1
	for i := len(buf) - eocdLen; i >= 0; i-- {
		if le.Uint32(buf[i:]) == sigEOCD && i+eocdLen+int(le.Uint16(buf[i+20:])) == len(buf) {
			at = i
			break
		}
	}
	if at < 0 {
		return directoryEnd{}, notZip
	}
	for i := at + 1; i <= len(buf)-eocdLen; i++ {
		if le.Uint32(buf[i:]) == sigEOCD {
			return directoryEnd{}, Refused("the archive holds another end record after the one that ends it")
		}
	}
	eocd := buf[at : at+eocdLen]
	if le.Uint16(eocd[4:]) != 0 || le.Uint16(eocd[6:]) != 0 {
		return directoryEnd{}, errSeveralParts()
	}
	end := directoryEnd{
		total: int64(le.Uint16(eocd[10:])), size: int64(le.Uint32(eocd[12:])), off: int64(le.Uint32(eocd[16:])),
		at: size - tail + int64(at),
	}
	if at >= locatorLen && le.Uint32(buf[at-locatorLen:]) == sigLocator {
		return zip64End(ra, buf[at-locatorLen:at], end)
	}
	if end.total == math.MaxUint16 || end.size == math.MaxUint32 || end.off == math.MaxUint32 {
		return directoryEnd{}, notZip
	}
	return end, nil
}

func errSeveralParts() error { return Refused("a zip archive in several parts is not accepted") }

// zip64End follows the zip64 locator loc, which stands right in front of the end record plain, to the zip64 record.
//
// A locator counts also when no field of the end record is all ones: Python's zipfile writes the zip64 record as soon as the directory
// starts beyond 2 GiB and reads it whenever it is there, while archive/zip then keeps to the end record. So a field that is not all ones
// has to say what the zip64 record says. The record has to end where the locator begins, by its own size: it may carry an extensible data
// sector (Q-ARCH-1574).
func zip64End(ra io.ReaderAt, loc []byte, plain directoryEnd) (directoryEnd, error) {
	notZip := Refused("the content is not a zip archive")
	if le.Uint32(loc[4:]) != 0 || le.Uint32(loc[16:]) != 1 {
		return directoryEnd{}, errSeveralParts()
	}
	locAt := plain.at - locatorLen
	at, ok := fit(le.Uint64(loc[8:]))
	if !ok || at > locAt-eocd64Len {
		return directoryEnd{}, notZip
	}
	var rec [eocd64Len]byte
	if _, err := ra.ReadAt(rec[:], at); err != nil || le.Uint32(rec[:]) != sigEOCD64 {
		return directoryEnd{}, notZip
	}
	if le.Uint32(rec[16:]) != 0 || le.Uint32(rec[20:]) != 0 {
		return directoryEnd{}, errSeveralParts()
	}
	if n, ok := fit(le.Uint64(rec[4:])); !ok || n != locAt-at-12 { // the size leaves out the signature and itself
		return directoryEnd{}, Refused("the zip64 record of the archive does not end where its locator begins")
	}
	total, ok1 := fit(le.Uint64(rec[32:]))
	size, ok2 := fit(le.Uint64(rec[40:]))
	off, ok3 := fit(le.Uint64(rec[48:]))
	if !ok1 || !ok2 || !ok3 {
		return directoryEnd{}, Refused("the central directory lies outside the archive")
	}
	if (plain.total != math.MaxUint16 && plain.total != total) || (plain.size != math.MaxUint32 && plain.size != size) ||
		(plain.off != math.MaxUint32 && plain.off != off) {
		return directoryEnd{}, Refused("the two end records of the archive name different central directories")
	}
	return directoryEnd{total: total, size: size, off: off, at: at}, nil
}

// centralReader reads the records of the central directory one by one.
type centralReader struct {
	br       *bufio.Reader
	size     int64
	names    map[string]struct{}
	budget   *nameBudget
	consumed int64
}

// maxExtraTotal bounds the extra fields and the comments of a central directory together.
const maxExtraTotal = maxNameTotal

// nameBudget bounds the bytes a reader keeps of one archive's headers: the names, and on their own the extra fields and the comments of
// the central directory, which archive/zip keeps for every entry. It charges them to the meters: scan's part is garbage when the archive is
// open, kept's when it is closed.
type nameBudget struct {
	max, total, extras int64
	scan, kept         *workmem.Meter
}

func newNameBudget(ctx context.Context, max int64) *nameBudget {
	return &nameBudget{max: max, scan: workmem.NewMeter(ctx, workStep), kept: workmem.NewMeter(ctx, workStep)}
}

func (b *nameBudget) charge(scan, kept int64) error {
	return cmp.Or(b.scan.Add(scan), b.kept.Add(kept))
}

func (b *nameBudget) add(n int) error {
	if b.total += int64(n); b.total > b.max {
		return namesCrossed("the entry names", b.max, b.total)
	}
	return nil
}

func (b *nameBudget) addExtras(n int) error {
	if b.extras += int64(n); b.extras > maxExtraTotal {
		return namesCrossed("the extra fields and comments of the entries", maxExtraTotal, b.extras)
	}
	return nil
}

func (c *centralReader) next() (cdRecord, error) {
	damaged := Refused("the central directory is damaged")
	var h [centralLen]byte
	if _, err := io.ReadFull(c.br, h[:]); err != nil || le.Uint32(h[:]) != sigCentral {
		return cdRecord{}, damaged
	}
	nameLen, extraLen, commentLen := int(le.Uint16(h[28:])), int(le.Uint16(h[30:])), int(le.Uint16(h[32:]))
	if nameLen == 0 || nameLen > MaxNameBytes {
		return cdRecord{}, Refused("an entry name is empty or longer than " + fmt.Sprint(MaxNameBytes) + " bytes")
	}
	if err := c.budget.add(nameLen); err != nil { // as the archive holds it, which is how the name is kept
		return cdRecord{}, err
	}
	if err := c.budget.addExtras(extraLen + commentLen); err != nil {
		return cdRecord{}, err
	}
	// The scan holds the name and gives it up before archive/zip reads the record whole beside a copy of its name and its comment.
	if err := c.budget.charge(int64(nameLen+extraLen+2*commentLen), int64(nameLen)); err != nil {
		return cdRecord{}, err
	}
	raw, extra := make([]byte, nameLen), make([]byte, extraLen)
	if _, err := io.ReadFull(c.br, raw); err != nil {
		return cdRecord{}, damaged
	}
	if _, err := io.ReadFull(c.br, extra); err != nil {
		return cdRecord{}, damaged
	}
	if _, err := io.CopyN(io.Discard, c.br, int64(commentLen)); err != nil {
		return cdRecord{}, damaged
	}
	c.consumed += int64(centralLen + nameLen + extraLen + commentLen)
	usize, csize, off, err := zip64Fields(extra, uint64(le.Uint32(h[24:])), uint64(le.Uint32(h[20:])), uint64(le.Uint32(h[42:])))
	if err != nil {
		return cdRecord{}, err
	}
	local, ok := fit(off)
	if !ok || local >= c.size {
		return cdRecord{}, Refused("an entry starts outside the archive")
	}
	name := string(raw)
	key := path.Clean(strings.TrimSuffix(name, "/")) // of a clean name a part of it, no copy
	if _, dup := c.names[key]; dup {
		return cdRecord{}, Refused(fmt.Sprintf("the name %q is used by two entries", shorten(name)))
	}
	c.names[key] = struct{}{}
	rec := cdRecord{name: name, sum: nameSum(name), flags: le.Uint16(h[8:]), method: le.Uint16(h[10:]), crc: le.Uint32(h[16:]), usize: usize, csize: csize, local: local}
	return rec, rec.addUnicode(extra, c.budget)
}

// addUnicode keeps the name an Info-ZIP Unicode Path field of extra (0x7075: a version, the CRC-32 of the header's name, the name)
// gives the entry beside its own. A reader takes such a name only for a version and a checksum it knows; here every one counts. Two such
// names, in one header or in both, are two readings of the entry and refused.
func (r *cdRecord) addUnicode(extra []byte, budget *nameBudget) error {
	for id, body := range extraFields(extra) {
		if id != 0x7075 || len(body) < 6 {
			continue
		}
		name := string(body[5:])
		if len(name) > MaxNameBytes {
			return Refused("an entry name is empty or longer than " + fmt.Sprint(MaxNameBytes) + " bytes")
		}
		switch r.unicode {
		case name:
		case "":
			if name == r.name {
				continue
			}
			if err := budget.add(len(name)); err != nil {
				return err
			}
			if err := budget.charge(0, int64(len(name))); err != nil {
				return err
			}
			r.unicode = name
		default:
			return Refused(fmt.Sprintf("entry %q is given two names by its Unicode Path fields", shorten(r.name)))
		}
	}
	return nil
}

// extraFields are the fields of an extra field, up to the first that runs past its end.
func extraFields(extra []byte) iter.Seq2[uint16, []byte] {
	return func(yield func(uint16, []byte) bool) {
		for len(extra) >= 4 {
			id, n := le.Uint16(extra), int(le.Uint16(extra[2:]))
			if 4+n > len(extra) || !yield(id, extra[4:4+n]) {
				return
			}
			extra = extra[4+n:]
		}
	}
}

// fit converts a 64-bit field to the int64 offsets and sizes the readers use; a
// value above the range is no offset of any archive.
func fit(u uint64) (int64, bool) {
	if u > math.MaxInt64 {
		return 0, false
	}
	return int64(u), true
}

// zip64Fields resolves the sizes and the local header offset of a central header, and the sizes of a local one (offset 0): a field that is all ones stands in the zip64 extended
// information extra field, in the order uncompressed size, compressed size, offset. As archive/zip does, it takes an uncompressed size
// that is all ones as it stands when the entry has no such extra field and the other two need none.
//
// An entry that needs the extra field and carries it twice is refused: archive/zip reads every one of them, others the first.
func zip64Fields(extra []byte, usize, csize, off uint64) (u, c, o uint64, err error) {
	damaged := Refused("the central directory is damaged")
	if usize != math.MaxUint32 && csize != math.MaxUint32 && off != math.MaxUint32 {
		return usize, csize, off, nil
	}
	var body []byte
	found := false
	for id, field := range extraFields(extra) {
		if id != 0x0001 {
			continue
		}
		if found {
			return 0, 0, 0, damaged
		}
		body, found = field, true
	}
	if !found && csize != math.MaxUint32 && off != math.MaxUint32 {
		return usize, csize, off, nil
	}
	for _, v := range []*uint64{&usize, &csize, &off} {
		if *v != math.MaxUint32 {
			continue
		}
		if len(body) < 8 {
			return 0, 0, 0, damaged
		}
		*v, body = le.Uint64(body), body[8:]
	}
	return usize, csize, off, nil
}

// checkLocal compares the name, the method and the sizes of every local header, and the data descriptor where one follows the data, with
// the central directory record: a reader that walks the local headers and one that reads the central directory must see the same archive.
// A member either header marks as encrypted is refused. The name of the local header's Unicode Path field joins the record's.
func checkLocal(ctx context.Context, ra io.ReaderAt, size int64, recs []cdRecord, names *nameBudget) error {
	var h [localLen]byte
	for i := range recs {
		r := &recs[i]
		if err := Ended(ctx); err != nil {
			return err
		}
		if r.local+localLen > size {
			return Refused("an entry starts outside the archive")
		}
		if _, err := ra.ReadAt(h[:], r.local); err != nil || le.Uint32(h[:]) != sigLocal {
			return Refused("a local header is damaged")
		}
		if ZipEncrypted(r.flags | le.Uint16(h[6:])) {
			return Refused(fmt.Sprintf("entry %q is encrypted", shorten(r.name)))
		}
		n := int(le.Uint16(h[26:]))
		if n != len(r.name) || r.local+localLen+int64(n) > size {
			return Refused(fmt.Sprintf("entry %q is named differently in its local header", shorten(r.name)))
		}
		buf := make([]byte, n+int(le.Uint16(h[28:])))
		if _, err := ra.ReadAt(buf, r.local+localLen); err != nil {
			return Refused("a local header is damaged")
		}
		if string(buf[:n]) != r.name {
			return Refused(fmt.Sprintf("entry %q is named differently in its local header", shorten(r.name)))
		}
		if err := r.checkStored(ra, size, h[:], buf[n:]); err != nil {
			return err
		}
		if err := r.addUnicode(buf[n:], names); err != nil {
			return err
		}
	}
	return nil
}

// checkStored holds the member to its local header h with its extra field ([ZipMember.HeadersAgree]).
func (r *cdRecord) checkStored(ra io.ReaderAt, size int64, h, extra []byte) error {
	m := ZipMember{Name: r.name, Method: r.method, CRC: r.crc, Size: r.usize, CompressedSize: r.csize, Local: r.local}
	return m.HeadersAgree(ra, size, h, extra)
}

// ZipMember is a member of a zip as its central directory record states it, the zip64 field resolved. Local is where its local header
// begins. It is for a format whose reader of its package is its own: the rule on what the headers of a member state stands here once.
type ZipMember struct {
	Name                 string
	Method               uint16
	CRC                  uint32
	Size, CompressedSize uint64
	Local                int64
}

// ZipEncrypted reports whether the general purpose flags of a local header or of a directory record mark the member as encrypted, by any of
// the marks the format has.
func ZipEncrypted(flags uint16) bool { return flags&flagsEncrypted != 0 }

// HeadersAgree compares how the member is stored and how long it is: by the record, by the fixed part of its local header with its extra
// field, and by the data descriptor when the header announces one, which is one read more of ra, size bytes long. The caller has compared
// the names and refused a member that either header marks as encrypted.
func (m ZipMember) HeadersAgree(ra io.ReaderAt, size int64, local, extra []byte) error {
	if le.Uint16(local[8:]) != m.Method {
		return Refused(fmt.Sprintf("entry %q is stored another way in its local header", shorten(m.Name)))
	}
	if !m.sizedAs(local, extra) {
		return Refused(fmt.Sprintf("entry %q has another size in its local header", shorten(m.Name)))
	}
	if le.Uint16(local[6:])&flagDescriptor != 0 && !m.describedAt(ra, size, m.Local+localLen+int64(len(m.Name)+len(extra))) {
		return Refused(fmt.Sprintf("entry %q has another size or checksum in its data descriptor", shorten(m.Name)))
	}
	return nil
}

// describedAt reports whether the bytes directly behind the member's data, which begins at data, are a data descriptor that states the
// checksum and the sizes of the record, in one of its four forms: with or without its signature, the sizes in 32 or in 64 bits.
func (m ZipMember) describedAt(ra io.ReaderAt, size, data int64) bool {
	csize, ok := fit(m.CompressedSize)
	if !ok || csize > size-data {
		return false
	}
	b := make([]byte, min(descrLen, size-data-csize))
	if n, _ := ra.ReadAt(b, data+csize); n < len(b) { // a read up to the end may answer io.EOF beside its bytes
		return false
	}
	return m.describedBy(b) || len(b) >= 4 && le.Uint32(b) == sigDescr && m.describedBy(b[4:])
}

// describedBy reports whether b begins with the checksum and the sizes of the record.
func (m ZipMember) describedBy(b []byte) bool {
	if len(b) < 12 || le.Uint32(b) != m.CRC {
		return false
	}
	return uint64(le.Uint32(b[4:])) == m.CompressedSize && uint64(le.Uint32(b[8:])) == m.Size ||
		len(b) >= 20 && le.Uint64(b[4:]) == m.CompressedSize && le.Uint64(b[12:]) == m.Size
}

// sizedAs reports whether the local header h with its extra field states the sizes of the record. A header with a data descriptor (flag
// bit 3) was written before the sizes were known: a size of 0 states none there. Some writers fill in one of the two, which then counts.
func (m ZipMember) sizedAs(h, extra []byte) bool {
	usize, csize, _, err := zip64Fields(extra, uint64(le.Uint32(h[22:])), uint64(le.Uint32(h[18:])), 0)
	if err != nil {
		return false
	}
	later := le.Uint16(h[6:])&flagDescriptor != 0
	same := func(local, central uint64) bool { return local == central || later && local == 0 }
	return same(usize, m.Size) && same(csize, m.CompressedSize)
}
