package untrusted

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/workmem"
)

const (
	// ratioSlack is added to the allowance of an entry's ratio check and of the
	// zeros' after the archive's end: the inflater reads ahead, so a small entry may
	// have been paid for before its header. The archive's is Limits.RatioAllowance.
	ratioSlack = 128 << 10
	// maxGzipHeaderBytes bounds the optional name, comment and extra fields.
	maxGzipHeaderBytes = 64 << 10
	// entryOverhead is what the inflated-bytes cap allows per entry beyond its
	// content: header blocks, padding and extended headers.
	entryOverhead = 2048
	// tarBlock is the block of a tar archive: a header is one, content is padded to one.
	tarBlock = 512
	// MaxNameBytes bounds one entry name.
	MaxNameBytes = 4096
	// maxNameTotal bounds the bookkeeping of the names a reader keeps to find
	// duplicates.
	maxNameTotal = 16 << 20
	// maxTargetTotal bounds the targets of the links a reader hands out, which its caller may keep.
	maxTargetTotal = maxNameTotal

	// workStep is the step in which a reader charges what it keeps to the work memory of its context (Q-ARCH-1080).
	workStep = 64 << 10
	// What an entry of a tar is charged beside the bytes of its names: tarEntryBytes for its place in the map of the names and the Entry the
	// caller may keep, and what each option notes of it besides. Measured once as the heap in use after 58,000 to 115,000 names of six
	// bytes, where a map has just grown and where it is full: 138 bytes, then 162 more with EqualCopies, 74 with HardLinks, 76 for the places
	// of its files, and for a symbolic link 190 above what archiveLinks counts of it.
	tarEntryBytes  = 160
	tarCopyBytes   = 176
	tarHardBytes   = 80
	tarPlaceBytes  = 80
	tarLinkedBytes = 200
)

// Entry is an archive entry a reader hands out: a regular file, a directory, with [ContainedSymlinks] a symbolic link whose target stays
// inside the archive, or with [HardLinks] a hard link to an earlier file. Its names are strings of their own: a caller that keeps one
// holds its length alone.
type Entry struct {
	// Name is the name as the archive spells it.
	Name string
	// Size is the size the header declares.
	Size int64
	// Dir is true for a directory.
	Dir bool
	// Link is true for a symbolic link. A link has no content: Read, Stream and ReadEntry answer as for a directory, and the reader
	// never opens what it points at.
	Link bool
	// Hard is true for a hard link: a second name of the earlier regular file Target. Like a symbolic link it has no content.
	Hard bool
	// Target is the path a symbolic link points at, resolved against the link's own directory and cleaned: a relative path of the
	// archive ("." is its root). For a hard link it is the cleaned name of its file. Empty for any other entry.
	Target string
	// Linkname is the target as a symbolic link spells it, for a format that checks the steps of the resolution and not only its end.
	Linkname string
	// Mode is the permission and mode bits of the header, for a format that writes the entry again.
	Mode int64
}

// TarOption changes what a [TarReader] admits. The bounds are not options: they are the [Limits], tightened from the defaults, except
// the bounds of a pass that keeps nothing ([PassBounds]).
type TarOption func(*TarReader)

// PassBounds gives a pass that keeps nothing its format's own finite bounds of entries and of the bytes the archive inflates to, which
// may lie past the defaults: R-ARCH-028's streaming pass, whose bounds its format's page declares. A Conan archive's members are digested
// as they stream, and a package of Boost holds more than the defaults' 10,000 (formats/conan.md Q-CONAN-39). What the reader holds stays
// bound as before: what Read and ReadEntry hand out by Limits.UncompressedBytes, the names it keeps by their own bound. The ratio is not
// this option's: the archive's holds for every walk but that of [WithoutArchiveRatio]. A bound that is not positive leaves the Limits' own.
func PassBounds(entries int, inflated int64) TarOption {
	return func(t *TarReader) {
		if entries > 0 {
			t.l.Entries = entries
		}
		if inflated > 0 {
			t.l.StreamBytes = inflated
		}
	}
}

// WithoutArchiveRatio leaves out the ratio of the archive as a whole (Limits.RatioAllowance), for a walk whose real archives compress
// beyond it: that of a conda package's info/ (formats/conda.md Q-CONDA-86). Its bounds of entries, of inflated bytes and of time hold,
// and the ratio of an entry read into memory.
func WithoutArchiveRatio() TarOption { return func(t *TarReader) { t.unrated = true } }

// ContainedSymlinks admits a symbolic link whose target, resolved against the link's own directory, is relative and stays inside the
// archive (Q-ANS-91, R-ARCH-028). It is the rule of a format whose own client writes such links and checks them so on extraction; a link
// with an absolute target or one that leaves the archive stays refused. The reader never reads through a link: it
// hands the entry out with its [Entry.Target], a link counts against Limits.Entries like any entry, and the targets of an archive's
// links count together against 16 MiB (R-ARCH-028).
//
// A target is also followed through the other links of the archive, whichever comes first, and the archive is refused at the entry with
// which one of its links leaves it so, or cannot be followed (Q-ARCH-56650). The target's last step is not followed: Entry.Target may name
// a link.
//
// An entry a client would write through an earlier link is refused with [ErrThroughLink] (Q-ARCH-1597): one below the link, and a file or
// a folder at its name in another spelling, names compared as [ReservedNames] folds them. A link that comes after the entries below its
// name is admitted; Ansible and Conan refuse it themselves. What is kept of the links counts against the 16 MiB of the names.
func ContainedSymlinks() TarOption { return func(t *TarReader) { t.symlinks = true } }

// GlobalHeaders passes over a PAX global header (type "g") in the one form `git archive` writes it, with which a forge's archive of a ref
// starts (Q-TF-65): the first header of the archive, its one record the comment, the records within one block. Any other is refused, since
// another unpacker applies its records to the entries after it, or a header that stands before it (Q-ARCH-1599). It counts against
// Limits.Entries like any entry and is never handed out. Without the option every global header is refused.
func GlobalHeaders() TarOption { return func(t *TarReader) { t.globals = true } }

// Uncompressed reads a plain tar instead of a gzip-compressed one, with every other rule and bound alike: the uncompressed database
// freshclam keeps (a ClamAV .cld, formats/clamav.md R-CLAMAV-003) is one.
func Uncompressed() TarOption { return func(t *TarReader) { t.plain = true } }

// StopBefore ends the walk at the first header whose name, as the archive spells it, stop answers true for: Next returns io.EOF
// instead of that entry, applies none of the entry rules to it and reads nothing after it, so the bytes after the archive's end are not
// checked either. It is the rule of a format that reads only a leading run of entries and must not be refused for an entry past the run
// that it never hands out (a conda .tar.bz2 read up to the end of its info/ entries, formats/conda.md Q-CONDA-26).
func StopBefore(stop func(name string) bool) TarOption { return func(t *TarReader) { t.stop = stop } }

// ReservedNames refuses an archive in which a name of r has another spelling than its own (Q-ARCH-1586), at the entry that spells it:
// Next returns the refusal instead of the entry, whichever of the two comes first. It is [ZipReader.CheckNames] for a tar, whose entries
// are not known before the walk; an entry the walk does not reach ([StopBefore]) is not seen. A format that reads members by name finds
// them by their cleaned name (path.Clean), as the guard does.
func ReservedNames(r Reserved) TarOption { return func(t *TarReader) { t.reserved = r.seen() } }

// LineBreakAtEnd admits one CR LF as the last two bytes of a plain archive ([Uncompressed]), after its zeros: gems of 2005 to 2007 end so
// (formats/rubygems.md Q-GEMS-67). Without the option, and for any other byte, what follows the zeros is refused.
func LineBreakAtEnd() TarOption { return func(t *TarReader) { t.lineEnd = true } }

// SourceSize names the length of the source, as its store recorded it: a source that ends before that many bytes broke off, and the
// reader answers that failure instead of a refusal of the archive. Without it only an error other than io.EOF counts as one.
func SourceSize(n int64) TarOption { return func(t *TarReader) { t.src.size = n } }

// maxLinkHops bounds the resolution of a chain of links by [ResolveLink], as an operating system bounds a chain of symbolic links.
const maxLinkHops = 40

// ResolveLink resolves name through the links of an archive (name to [Entry.Target]) to the name of an entry that is no link: the
// lookup a client's extraction makes, done on names and never by reading what a link points at. ok is false for a chain longer than
// 40 links or one that loops.
func ResolveLink(links map[string]string, name string) (string, bool) {
	for range maxLinkHops {
		target, isLink := links[name]
		if !isLink {
			return name, true
		}
		name = target
	}
	return "", false
}

// TarReader reads a gzip-compressed tar archive (a plain one with [Uncompressed], a Zstandard, bzip2 or xz one with [ZstdCompressed],
// [Bzip2Compressed] or [XzCompressed]) within the limits of R-ARCH-028.
// It refuses what two readers could resolve differently: a name used twice (a
// directory's trailing slash does not make a second name, and [EqualCopies] and
// [EqualCopiesAndModes] pass over an equal copy of a file), a link (a contained
// symbolic link only when [ContainedSymlinks] admits it, a hard link to an earlier
// file only with [HardLinks]), an entry a client would
// write through such a link, a device, another spelling of a name the format
// reserves ([ReservedNames]), data after the archive's end but zero padding (and
// one CR LF with [LineBreakAtEnd]), and what
// [GuardedTar] refuses of the header blocks. It never writes anything: an entry name is a
// label, not a file-system path.
type TarReader struct {
	l   Limits
	src *source

	st  *state
	cr  *countReader
	inf *inflatedReader
	br  *bufio.Reader
	tr  *GuardedTar

	started  bool
	symlinks bool
	globals  bool
	noExt    bool // NoExtensionHeaders
	lineEnd  bool // LineBreakAtEnd
	unrated  bool // WithoutArchiveRatio
	plain    bool
	codec    *tarCodec
	stop     func(name string) bool
	entries  int
	names    map[string]struct{}
	linked   archiveLinks  // ContainedSymlinks: the links so far; a test lowers its work
	hard     *hardLinks    // HardLinks
	nameTot  int64         // the names so far, and what linked keeps of the links
	nameMax  int64         // maxNameTotal; a test lowers it
	reserved *reservedSeen // ReservedNames
	copies   *fileCopies   // EqualCopies, EqualCopiesAndModes

	targetTot int64 // the targets of the links so far, each by the longer of its two forms
	targetMax int64 // maxTargetTotal; a test lowers it

	work  *workmem.Meter // charges what the reader keeps of the entries, until the walk ends
	ended error          // what ended the walk before its end: every later Next answers it

	declared int64 // sum of the declared sizes of regular files
	read     int64 // bytes handed out by Read, all entries
	cur      *Entry
	curRead  int64
	curStart int64 // compressed bytes consumed when the current entry began
}

// NewTarGz reads the tar.gz archive in r. Nothing is read before the first Next.
// ctx carries the deadline (Limits.Context): once it has ended, the reader hands out
// no further decompressed byte, whatever the archive is compressed with, and answers
// its error.
//
// What the reader keeps of the entries, their names and what an option notes of them,
// and what its decoder allocates (Q-ARCH-219300) is charged to the work memory of ctx
// before it is kept or allocated, and given back at the walk's end, at its first error,
// or by Close for a walk its caller leaves before. A guard without room ends the walk
// with its own refusal (NoRoom), which says nothing of the archive.
func NewTarGz(ctx context.Context, r io.Reader, l Limits, opts ...TarOption) *TarReader {
	t := &TarReader{
		l: loweredBy(ctx, effective(l)), src: &source{r: r, size: -1}, st: &state{ctx: ctx}, names: map[string]struct{}{}, nameMax: maxNameTotal, targetMax: maxTargetTotal,
		work: workmem.NewMeter(ctx, workStep),
	}
	t.linked = archiveLinks{work: maxLinkWork, charge: t.work.Add}
	for _, o := range opts {
		o(t)
	}
	return t
}

// Next advances to the next entry. It returns io.EOF after the last one, once the
// bytes after the archive's end have been checked. An error ends the walk: a later
// Next returns it again.
func (t *TarReader) Next() (Entry, error) {
	if t.ended != nil {
		return Entry{}, t.ended
	}
	e, err := t.advance()
	if err != nil {
		t.end(err)
	}
	return e, err
}

// end ends the walk with err: what the reader kept is garbage.
func (t *TarReader) end(err error) {
	t.ended = err
	t.names, t.linked, t.hard, t.copies, t.reserved = nil, archiveLinks{}, nil, nil, nil
	t.work.Release()
}

// Close ends the walk where it stands and gives back what it charged. The source is the caller's to close.
func (t *TarReader) Close() {
	if t.ended == nil {
		t.end(errClosed)
	}
}

// decoderWork charges what the archive's decoder allocates as what the reader keeps of the entries is charged, until the walk ends.
func (t *TarReader) decoderWork() *decoderWork {
	return &decoderWork{release: func() {}, charge: func(n int64) error {
		if err := t.work.Add(n); err != nil {
			return t.st.fail(err) // the reader's error whatever the tar reader above makes of it
		}
		return nil
	}}
}

// errClosed is a Next after Close.
var errClosed = errors.New("untrusted: the reader is closed")

func (t *TarReader) advance() (Entry, error) {
	if !t.started {
		if err := t.start(); err != nil {
			return Entry{}, err
		}
	}
	for {
		if e, err := t.next(); err != nil || !t.copies.again() {
			return e, err
		}
	}
}

// next is Next, but answers a second copy of a file too, whose content the following next judges.
func (t *TarReader) next() (Entry, error) {
	if err := t.copies.settle(t.tr); err != nil {
		return Entry{}, t.classify(err)
	}
	hdr, err := t.tr.Next()
	if err == nil && hdr.Typeflag == tar.TypeXGlobalHeader { // the one GlobalHeaders admits: the guard refuses any other
		if t.entries++; t.entries > t.l.Entries {
			return Entry{}, entriesCrossed(t.l.Entries, int64(t.entries))
		}
		hdr, err = t.tr.Next()
	}
	if err == nil && t.stop != nil && t.stop(hdr.Name) {
		return Entry{}, io.EOF
	}
	if errors.Is(err, io.EOF) {
		if err := t.finish(); err != nil {
			return Entry{}, t.classify(err)
		}
		return Entry{}, io.EOF
	}
	if err != nil {
		return Entry{}, t.classify(err)
	}
	e, err := t.admit(hdr)
	if err != nil {
		return Entry{}, err
	}
	t.cur, t.curRead, t.curStart = &e, 0, t.cr.n
	return e, nil
}

func (t *TarReader) start() error {
	t.started = true
	t.br = bufio.NewReaderSize(t.src, 32<<10)
	t.cr = &countReader{br: t.br, r: t.br, st: t.st, guard: maxGzipHeaderBytes}
	var r io.Reader = t.cr
	limit := t.l.StreamBytes + int64(t.l.Entries)*entryOverhead + 1<<20
	switch {
	case t.plain:
		t.cr.guard = 0
	case t.codec != nil:
		t.cr.guard = 0
		dr, err := t.codec.open(t.cr, t.l, limit)
		if err != nil {
			return t.classify(err)
		}
		r = dr
	default:
		zr, err := gzip.NewReader(t.cr)
		if err != nil {
			return t.classify(err)
		}
		t.cr.guard = 0
		zr.Multistream(false)
		r = zr
	}
	t.inf = &inflatedReader{r: r, st: t.st, limit: limit, over: t.overArchive}
	t.tr = NewGuardedTar(t.inf)
	t.tr.globals, t.tr.none = t.globals, t.noExt
	return nil
}

// admit applies the entry rules to a header.
func (t *TarReader) admit(h *tar.Header) (Entry, error) {
	t.entries++
	if t.entries > t.l.Entries {
		return Entry{}, entriesCrossed(t.l.Entries, int64(t.entries))
	}
	var dir bool
	var target, file string // of a symbolic link, of a hard link
	switch h.Typeflag {
	case tar.TypeReg:
	case tar.TypeDir:
		dir = true
	case tar.TypeSymlink:
		if !t.symlinks {
			return Entry{}, Refused(fmt.Sprintf("entry %q is a link", shorten(h.Name)))
		}
		var err error
		if target, err = containedTarget(h.Name, h.Linkname); err != nil {
			return Entry{}, err
		}
		if t.targetTot += int64(max(len(target), len(h.Linkname))); t.targetTot > t.targetMax {
			return Entry{}, namesCrossed("the link targets", t.targetMax, t.targetTot)
		}
	case tar.TypeLink:
		var err error
		if file, err = t.hard.target(h, &t.linked); err != nil {
			return Entry{}, err
		}
	default:
		return Entry{}, Refused(fmt.Sprintf("entry %q has an unsupported type (%q)", shorten(h.Name), string(h.Typeflag)))
	}
	if h.Name == "" || len(h.Name) > MaxNameBytes {
		return Entry{}, Refused("an entry name is empty or longer than " + fmt.Sprint(MaxNameBytes) + " bytes")
	}
	key := path.Clean(strings.TrimSuffix(h.Name, "/"))
	if _, dup := t.names[key]; !dup {
		kept := int64(len(key)) + t.copies.keeps(key, h.Name)
		if t.nameTot += kept; t.nameTot > t.nameMax {
			return Entry{}, t.namesTooLarge()
		}
		if err := t.work.Add(kept + t.entryBytes() + int64(len(target))); err != nil {
			return Entry{}, err
		}
		if key != h.Name {
			key = strings.Clone(key)
		}
		t.names[key] = struct{}{}
	} else if !t.copies.holds(key, h) {
		return Entry{}, Refused(fmt.Sprintf("the name %q is used by two entries", shorten(h.Name)))
	}
	var linkname string
	if target != "" {
		linkname = h.Linkname
	}
	kept, err := t.linked.admit(h.Name, key, linkname, t.nameMax-t.nameTot)
	if err != nil {
		return Entry{}, err
	}
	if t.nameTot += kept; t.nameTot > t.nameMax {
		return Entry{}, t.namesTooLarge()
	}
	if t.reserved != nil {
		if err := t.reserved.check(key, path.Clean(strings.ReplaceAll(h.Name, `\`, "/"))); err != nil {
			return Entry{}, err
		}
	}
	if h.Size < 0 {
		return Entry{}, Refused(fmt.Sprintf("entry %q has a negative size", shorten(h.Name)))
	}
	if target != "" {
		return Entry{Name: h.Name, Link: true, Target: target, Linkname: h.Linkname, Mode: h.Mode}, nil
	}
	if file != "" {
		return Entry{Name: h.Name, Hard: true, Target: file, Mode: h.Mode}, t.admitFile(key, file, true)
	}
	if !dir {
		if err := t.admitFile(key, key, false); err != nil {
			return Entry{}, err
		}
		if t.declared += h.Size; t.declared > t.l.StreamBytes || t.declared < 0 {
			return Entry{}, unpackedCrossed("the archive unpacks to more than %d bytes", t.l.StreamBytes, t.declared)
		}
		t.copies.begin(key, h)
	}
	return Entry{Name: h.Name, Size: h.Size, Dir: dir, Mode: h.Mode}, nil
}

// entryBytes is what an entry with a name of its own is charged beside its names.
func (t *TarReader) entryBytes() int64 {
	n := int64(tarEntryBytes)
	if t.copies != nil {
		n += tarCopyBytes
	}
	if t.hard != nil {
		n += tarHardBytes
	}
	return n
}

// admitFile records a regular file or a hard link to file for [HardLinks].
func (t *TarReader) admitFile(key, file string, hard bool) error {
	kept, err := t.hard.admit(key, file, hard, t.reserved)
	if t.nameTot += kept; err == nil && t.nameTot > t.nameMax {
		return t.namesTooLarge()
	}
	return err
}

func (t *TarReader) namesTooLarge() error {
	return namesCrossed("the entry names", t.nameMax, t.nameTot)
}

// containedTarget resolves the target of a symbolic link against the link's own directory and refuses a target that is empty,
// or in one of its readings absolute, on a drive or outside the archive, naming the entry: the check ansible-core's extraction makes
// (_is_child_path with the link's name), over every form a client may read the target in.
func containedTarget(name, linkname string) (string, error) {
	if linkname == "" || len(linkname) > MaxNameBytes || strings.ContainsRune(linkname, 0) {
		return "", Refused(fmt.Sprintf("entry %q is a link without a usable target", shorten(name)))
	}
	dir := path.Dir(path.Clean(strings.TrimPrefix(strings.TrimSuffix(name, "/"), "./")))
	for _, to := range readings(linkname) {
		if StartsWithDrive(to) {
			return "", Refused(fmt.Sprintf("entry %q is a link to %q, which starts with a drive letter", shorten(name), shorten(linkname)))
		}
		if strings.HasPrefix(to, "/") {
			return "", Refused(fmt.Sprintf("entry %q is a link to the absolute path %q", shorten(name), shorten(linkname)))
		}
		if target := path.Join(dir, to); target == ".." || strings.HasPrefix(target, "../") || strings.HasPrefix(target, "/") {
			return "", Refused(fmt.Sprintf("entry %q is a link to %q, which leaves the archive", shorten(name), shorten(linkname)))
		}
	}
	return strings.Clone(path.Join(dir, linkname)), nil
}

// StartsWithDrive reports whether a path of an archive starts with a drive letter, as a client on Windows reads it.
func StartsWithDrive(p string) bool {
	return len(p) >= 2 && p[1] == ':' && p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z'
}

// content is whether the current entry is a regular file.
func (t *TarReader) content() bool { return t.cur != nil && !t.cur.Dir && !t.cur.Link && !t.cur.Hard }

// Read reads the content of the current entry. The bytes count against
// Limits.UncompressedBytes, and an entry that shows a compression ratio above
// Limits.Ratio fails with TooLarge: that is the entry's own ratio, beside the
// archive's.
func (t *TarReader) Read(p []byte) (int, error) {
	if !t.content() {
		return 0, io.EOF
	}
	n, err := t.tr.Read(p)
	t.copies.write(p[:n])
	t.read += int64(n)
	t.curRead += int64(n)
	if over := t.overRead(); over != nil {
		return n, over
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return n, t.classify(err)
	}
	return n, err
}

// overRead is the bound the bytes read into memory so far cross: Limits.UncompressedBytes in all, or Limits.Ratio for the current entry.
func (t *TarReader) overRead() error {
	switch {
	case t.read > t.l.UncompressedBytes:
		return readCrossed(t.l.UncompressedBytes, t.read, t.cur.Name)
	case t.curRead > int64(t.l.Ratio)*(t.cr.n-t.curStart)+ratioSlack:
		return ratioCrossed(fmt.Sprintf("entry %q compresses by more than %d:1", shorten(t.cur.Name), t.l.Ratio),
			t.l.Ratio, t.curRead, t.cr.n-t.curStart, t.cur.Name)
	}
	return nil
}

// overArchive is the refusal of an archive that inflated to more than Limits.Ratio times the compressed bytes consumed so far and
// Limits.RatioAllowance beside them, whatever the walk does with the bytes: reads, streams or passes over them (Q-ARCH-219290). A plain
// archive's bytes are the bytes consumed, so it never is one.
func (t *TarReader) overArchive() error {
	if t.unrated || t.inf.n <= int64(t.l.Ratio)*t.cr.n+t.l.RatioAllowance {
		return nil
	}
	detail, entry := fmt.Sprintf("the archive unpacks to more than %d times its packed bytes and %s", t.l.Ratio, errs.SizeText(t.l.RatioAllowance)), ""
	if t.cur != nil {
		entry = t.cur.Name
		detail += fmt.Sprintf(" at entry %q", shorten(entry))
	}
	return ratioCrossed(detail, t.l.Ratio, t.inf.n, t.cr.n, entry)
}

// Stream copies the content of the current entry to dst and keeps none of it: a digest of a member, a count. The bytes count
// against the inflated cap of Limits.StreamBytes, which is the bound of a pass that keeps nothing, and not against
// Limits.UncompressedBytes, which bounds what is read into memory. Of the ratios the archive's alone holds, not the entry's as in Read
// (Q-ARCH-1401, Q-ARCH-4300): one stream is compressed, so what an entry by itself compresses to only says where the decoder stood, and
// xz and Zstandard decode ahead in blocks. It returns the bytes copied.
func (t *TarReader) Stream(dst io.Writer) (int64, error) {
	if !t.content() {
		return 0, Refused("the current entry has no content")
	}
	buf := make([]byte, 32<<10)
	var total int64
	for {
		n, err := t.tr.Read(buf)
		if n > 0 {
			t.copies.write(buf[:n])
			total += int64(n)
			t.curRead += int64(n)
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return total, werr
			}
		}
		if errors.Is(err, io.EOF) {
			return total, nil
		}
		if err != nil {
			return total, t.classify(err)
		}
	}
}

// ReadEntry reads the whole current entry into memory. max is the bound for this
// entry, Limits.ManifestEntryBytes when it is not positive; a declared size above
// it, or above what remains of Limits.UncompressedBytes, fails before a byte is
// read.
func (t *TarReader) ReadEntry(max int64) ([]byte, error) {
	if !t.content() {
		return nil, Refused("the current entry has no content")
	}
	if max <= 0 {
		max = t.l.ManifestEntryBytes
	}
	if t.cur.Size > max {
		return nil, entryCrossed(max, t.cur.Size, t.cur.Name)
	}
	if t.read+t.cur.Size > t.l.UncompressedBytes {
		return nil, readCrossed(t.l.UncompressedBytes, t.read+t.cur.Size, t.cur.Name)
	}
	data := make([]byte, t.cur.Size)
	if _, err := io.ReadFull(t, data); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return nil, Refused("the archive ends inside an entry")
		}
		return nil, err
	}
	// io.ReadFull drops the error of a read that filled the buffer: a decompressor that hands out a whole entry at once (bzip2's
	// blocks) would pass the ratio unseen.
	if err := t.overRead(); err != nil {
		return nil, err
	}
	return data, nil
}

// Entries is the number of entries seen so far.
func (t *TarReader) Entries() int { return t.entries }

// Declared is the sum of the declared sizes of the regular files seen so far.
func (t *TarReader) Declared() int64 { return t.declared }

// zeroChunk is what finish and OnlyZeros compare the bytes after an archive's end with, a chunk at a time: one comparison of memory instead of a
// loop over every byte, which the race detector and the coverage counters slowed past the kit's bound (Q-ARCH-1395).
var zeroChunk [32 << 10]byte

// finish checks what follows the archive: zero padding only, held to the ratio of an entry (a writer pads to its record, GNU tar to
// 10 KiB, well within the read-ahead allowance; a stream of zeros past it is a bomb, Q-ARCH-1395), then the end of the gzip stream
// (its checksum is verified at that point), and after it zero padding only, up to the end of the source: no second member (Q-ARCH-1601).
// Those zeros are stored bytes, which the bound of the source holds. After a stream of another compression nothing may follow. A plain
// archive's zeros may end in one CR LF where [LineBreakAtEnd] says so.
func (t *TarReader) finish() error {
	buf := make([]byte, len(zeroChunk))
	start, zeros := t.cr.n, int64(0)
	for {
		n, err := t.inf.Read(buf)
		if !bytes.Equal(buf[:n], zeroChunk[:n]) {
			return t.finishLineBreak(bytes.TrimLeft(buf[:n], "\x00"))
		}
		if zeros += int64(n); zeros > int64(t.l.Ratio)*(t.cr.n-start)+ratioSlack {
			return ratioCrossed(fmt.Sprintf("the zeros after the archive's end compress by more than %d:1", t.l.Ratio), t.l.Ratio, zeros, t.cr.n-start, "")
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	if t.codec != nil {
		if _, err := t.br.Peek(1); err == nil {
			return Refused("the archive holds data after its " + t.codec.name + " stream")
		} else if !errors.Is(err, io.EOF) {
			return err
		}
		return nil
	}
	padding, err := OnlyZeros(t.cr) // through the count, which looks at the context
	if err == nil && !padding {
		err = Refused("the archive holds data after its gzip stream; only zero padding may follow it")
	}
	return err
}

// finishLineBreak refuses rest, what the source holds from the first byte after the archive's end that is not zero, unless it begins the
// CR LF that [LineBreakAtEnd] admits and the source ends with it.
func (t *TarReader) finishLineBreak(rest []byte) error {
	const lineBreak = "\r\n"
	if t.lineEnd && t.plain && len(rest) <= len(lineBreak) {
		more, err := io.ReadAll(io.LimitReader(t.inf, int64(len(lineBreak))))
		if err != nil {
			return err
		}
		if string(rest)+string(more) == lineBreak {
			return nil
		}
	}
	return Refused("the archive holds data after its end")
}

// OnlyZeros reads r to its end and answers whether every byte is zero; it stops at the first chunk that holds another. It is the padding
// after a gzip stream for a format that walks its archive with a reader of its own (Q-ARCH-1601).
func OnlyZeros(r io.Reader) (bool, error) {
	buf := make([]byte, len(zeroChunk))
	for {
		n, err := r.Read(buf)
		if !bytes.Equal(buf[:n], zeroChunk[:n]) {
			return false, nil
		}
		if errors.Is(err, io.EOF) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
}

// classify turns what the layers returned into the error of the reader: a bound or the deadline a layer met, else the source's own
// failure, else a refusal of the content. The stream has nothing more to read then, so the walk ends with it.
func (t *TarReader) classify(err error) error {
	err = t.failure(err)
	t.end(err)
	return err
}

func (t *TarReader) failure(err error) error {
	if t.st.err != nil {
		return t.st.err
	}
	if t.src.err != nil {
		return t.src.err
	}
	if _, ok := errs.As(err); ok {
		return err
	}
	if errors.Is(err, io.EOF) {
		// An empty source ends before the archive begins: a refusal, which a walk that asks errors.Is(err, io.EOF) must not take for
		// the end of the entries.
		err = io.ErrUnexpectedEOF
	}
	switch {
	case t.plain:
		return Refused("the content is not a valid tar archive", errs.WithCause(err))
	case t.codec != nil:
		return Refused("the content is not a valid "+t.codec.name+"-compressed tar archive", errs.WithCause(err))
	}
	return Refused("the content is not a valid gzip-compressed tar archive", errs.WithCause(err))
}

// source keeps the first failure of the stream under the archive: an error other than io.EOF, or an end before the size SourceSize
// named (size is -1 without it). The gzip and tar readers fold what they meet into their own errors; the reader answers this failure
// instead, so a store that breaks off is told from an archive that is damaged.
type source struct {
	r    io.Reader
	size int64
	n    int64
	err  error
}

func (s *source) Read(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	n, err := s.r.Read(p)
	s.n += int64(n)
	switch {
	case err == nil:
	case errors.Is(err, io.EOF) && (s.size < 0 || s.n >= s.size):
	case errors.Is(err, io.EOF):
		s.err = fmt.Errorf("read archive: the source of %d bytes ended after %d", s.size, s.n)
	case errors.Is(err, io.ErrUnexpectedEOF): // kept apart from the archive that ends inside an entry
		s.err = fmt.Errorf("read archive: %w after %d bytes (%s)", errSourceBroke, s.n, err.Error())
	default:
		s.err = fmt.Errorf("read archive: %w", err)
	}
	if s.err != nil {
		return n, s.err
	}
	return n, err
}

// shorten keeps an attacker-chosen name from filling an error message.
func shorten(s string) string {
	const max = 80
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

// state carries the first error one of the stream layers raised, so it survives
// being wrapped or swallowed by the gzip and tar readers above it.
type state struct {
	ctx context.Context
	err error
}

// ended fails with [Ended] once the context has ended.
func (s *state) ended() error {
	err := Ended(s.ctx)
	switch {
	case err == nil:
		return nil
	case IsTimeUp(err), NoRoom(err):
		return s.fail(err)
	}
	return s.fail(fmt.Errorf("read archive: %w", err))
}

func (s *state) fail(err error) error {
	if s.err == nil {
		s.err = err
	}
	return s.err
}

// countReader counts the compressed bytes the inflater consumed. It is an
// io.ByteReader, so the gzip reader adds no buffering of its own and the count
// stays exact. With a guard set it refuses to pass more than that many bytes.
type countReader struct {
	br    *bufio.Reader
	r     io.Reader // what Read reads: br, or what a codec reads br through
	st    *state
	n     int64
	guard int64
}

func (c *countReader) Read(p []byte) (int, error) {
	if err := c.st.ended(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.guard > 0 && c.n > c.guard {
		return 0, c.st.fail(Refused("the gzip header is too large"))
	}
	return n, err
}

func (c *countReader) ReadByte() (byte, error) {
	b, err := c.br.ReadByte()
	if err == nil {
		c.n++
		if c.guard > 0 && c.n > c.guard {
			return 0, c.st.fail(Refused("the gzip header is too large"))
		}
	}
	return b, err
}

// inflatedReader caps the inflated bytes and holds them to the archive's ratio: a
// stream that expands beyond either ends in 413 however it is built. Every read of
// decompressed bytes passes it, so it is where the context is asked for every
// compression alike (Q-ARCH-41240).
type inflatedReader struct {
	r     io.Reader
	st    *state
	n     int64
	limit int64
	over  func() error // the refusal once n crosses the archive's ratio (TarReader.overArchive)
}

func (i *inflatedReader) Read(p []byte) (int, error) {
	if i.st.err != nil {
		return 0, i.st.err
	}
	if err := i.st.ended(); err != nil {
		return 0, err
	}
	if left := i.limit - i.n; left < int64(len(p)) {
		p = p[:max(left, 0)+1]
	}
	n, err := i.r.Read(p)
	i.n += int64(n)
	if i.n > i.limit {
		return 0, i.st.fail(unpackedCrossed("the archive expands beyond %d bytes", i.limit, i.n))
	}
	if over := i.over(); over != nil {
		return 0, i.st.fail(over)
	}
	return n, err
}
