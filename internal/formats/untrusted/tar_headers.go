package untrusted

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

// solarisHeader is the type of the extension header Solaris wrote before PAX, which archive/tar does not know and hands out as an entry.
const solarisHeader = 'X'

// GuardedTar is archive/tar's reader behind a guard over the archive's header blocks (Q-ARCH-1600). archive/tar hands out an entry and
// hides which extension headers stood before it: of two it keeps the last, and another unpacker may name the file by the first. The guard
// admits before an entry no extension header, one PAX header (type "x"), or the GNU headers, at most one long name ("L") and one long link
// ("K") in either order. It refuses
//
//   - any other run of them, one at the archive's end or before a PAX global header, and one of type "X";
//   - a PAX header that names a record twice or holds an empty path, linkpath or size, and a GNU header that holds no name;
//   - a PAX header with a line break in a record, a size that is not the plain number of the entry's own header block, or a record that
//     changes how much of the entry is written (Q-ARCH-48930);
//   - an extension header whose size is not an octal number, and a sparse entry;
//   - a PAX global header, but the one of [GuardedTar.AdmitGlobalHeader], which it hands out.
//
// Every refusal is [Refused] and names the entry. [TarReader] reads through it; a format that walks a tar with archive/tar itself uses
// [NewGuardedTar] in the place of tar.NewReader.
type GuardedTar struct {
	tr      *tar.Reader
	blocks  headerBlocks
	globals bool   // AdmitGlobalHeader
	none    bool   // NoExtensionHeaders
	last    string // the name of the entry handed out last
	size    int64  // the length of its content in the archive
	err     error  // what ended the walk
}

// NewGuardedTar reads the tar archive in r, which it bounds in nothing: the bounds are the caller's.
func NewGuardedTar(r io.Reader) *GuardedTar {
	g := &GuardedTar{blocks: headerBlocks{r: r, name: -1}}
	g.tr = tar.NewReader(&g.blocks)
	return g
}

// AdmitGlobalHeader makes Next hand out the one PAX global header `git archive` writes, by the rule of [GlobalHeaders] (Q-ARCH-1599): a
// reader of a format's own passes over it and counts it as an entry. Every other global header stays refused.
func (g *GuardedTar) AdmitGlobalHeader() { g.globals = true }

// NoExtensionHeaders refuses every extension header: the rule of a format whose packages hold none (a gem's outer tar, formats/rubygems.md
// Q-GEMS-62; CRAN, Q-ARCH-48930).
func NoExtensionHeaders() TarOption { return func(t *TarReader) { t.noExt = true } }

// Next is tar.Reader's Next. A refusal ends the walk: every later call and Read answer it again. The name and the link name of the header
// are strings of their own, so a caller that keeps one holds its length alone.
func (g *GuardedTar) Next() (*tar.Header, error) {
	if g.err != nil {
		return nil, g.err
	}
	g.blocks.advance(g.size)
	g.size = 0
	h, err := g.tr.Next()
	if err == nil {
		err = g.check(h)
	} else if g.blocks.flaw != "" {
		err = Refused(g.entry(nil) + " " + g.blocks.flaw)
	} else if errors.Is(err, io.EOF) && g.blocks.seen != 0 {
		err = Refused("the archive ends in an extension header, without its entry")
	}
	if err != nil {
		g.err = err
		return nil, err
	}
	h.Name, h.Linkname = strings.Clone(h.Name), strings.Clone(h.Linkname)
	g.last = h.Name
	return h, nil
}

// Read is tar.Reader's Read.
func (g *GuardedTar) Read(p []byte) (int, error) {
	if g.err != nil {
		return 0, g.err
	}
	return g.tr.Read(p)
}

// check judges the entry archive/tar returned with what the guard saw before it.
func (g *GuardedTar) check(h *tar.Header) error {
	b := &g.blocks
	if h.Typeflag == tar.TypeXGlobalHeader {
		return g.global(h)
	}
	switch {
	case sparse(h):
		return Refused(g.entry(h) + " is a sparse file")
	case h.Typeflag == solarisHeader:
		return Refused(g.entry(h) + ` is an extension header of type "X"`)
	case b.flaw != "":
		return Refused(g.entry(h) + " " + b.flaw)
	case g.none && b.seen != 0:
		return Refused(g.entry(h) + " has " + b.seen.String() + ", and an archive of this format holds none")
	case b.off != b.entry:
		return Refused("the headers of " + g.entry(h) + " cannot be followed")
	}
	if b.seen == paxHeader {
		if flaw := b.recordsFlaw(h); flaw != "" {
			return Refused("the PAX header of " + g.entry(h) + " " + flaw)
		}
	}
	switch h.Typeflag {
	case tar.TypeLink, tar.TypeSymlink, tar.TypeChar, tar.TypeBlock, tar.TypeDir, tar.TypeFifo: // read without content, whatever their size
	default:
		g.size = h.Size
	}
	return nil
}

// Type is the type of the entry Next handed out last as its header block states it, where archive/tar makes a regular file or a folder of
// the old type, a zero byte. The block stays the one read last until the next Next.
func (g *GuardedTar) Type() byte { return g.blocks.block[156] }

// recordsFlaw says what is wrong with the records of the PAX header before h, "" for nothing: the forms and the keys that not every reader
// of a tar reads alike (Q-ARCH-1600, Q-ARCH-48930).
func (b *headerBlocks) recordsFlaw(h *tar.Header) string {
	for _, k := range []string{"path", "linkpath", "size"} {
		if v, ok := h.PAXRecords[k]; ok && v == "" {
			return fmt.Sprintf("holds an empty %q", k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(h.PAXRecords)) {
		switch {
		case strings.Contains(k, "\n"), strings.Contains(h.PAXRecords[k], "\n"):
			return fmt.Sprintf("holds a line break in the record %q", shorten(k))
		case k == "SCHILY.realsize", k == "SUN.holesdata":
			return fmt.Sprintf("holds the record %q, which changes how much of an entry is written", k)
		}
	}
	if v, ok := h.PAXRecords["size"]; ok {
		own, plain := octal(b.block[124:136])
		if n, err := strconv.ParseUint(v, 10, 62); err != nil || !plain || int64(n) != own { //nolint:gosec // 62 bits
			return "holds a size other than the plain number in the entry's own header"
		}
	}
	if recordsSize(h) != b.records {
		return "names a record twice or pads its length"
	}
	return ""
}

// sparse tells a sparse file of either form, which no package holds.
func sparse(h *tar.Header) bool {
	for k := range h.PAXRecords {
		if strings.HasPrefix(k, "GNU.sparse.") {
			return true
		}
	}
	return h.Typeflag == tar.TypeGNUSparse
}

// global refuses a PAX global header that is not the one `git archive` writes (Q-ARCH-1599).
func (g *GuardedTar) global(h *tar.Header) error {
	if !g.globals {
		return Refused("the archive holds a PAX global header")
	}
	for _, k := range slices.Sorted(maps.Keys(h.PAXRecords)) {
		if k != "comment" {
			return Refused(fmt.Sprintf("the PAX global header holds the record %q; only the comment of git archive is admitted", shorten(k)))
		}
	}
	switch b := &g.blocks; {
	case len(h.PAXRecords) == 0:
		return Refused("the PAX global header holds no record; only the comment of git archive is admitted")
	case b.records > tarBlock:
		return Refused(fmt.Sprintf("the records of the PAX global header are larger than %d bytes", tarBlock))
	case b.headers != 1:
		return Refused("a PAX global header is not the first header of the archive")
	case b.flaw != "":
		return Refused("the size of the PAX global header is not an octal number")
	case recordsSize(h) != b.records:
		return Refused("the PAX global header names a record twice or pads its length")
	case strings.Contains(h.PAXRecords["comment"], "\n"):
		return Refused("the PAX global header holds a line break in its comment")
	}
	return nil
}

// entry names the entry of h, or without one the place where the walk ended.
func (g *GuardedTar) entry(h *tar.Header) string {
	switch {
	case h != nil:
		return fmt.Sprintf("entry %q", shorten(h.Name))
	case g.last != "":
		return fmt.Sprintf("the entry after %q", shorten(g.last))
	}
	return "the first entry"
}

// recordsSize is the length of the records of h as PAX writes them, "<length> <key>=<value>\n" each, the length counting its own digits.
// Beside the size of the header it shows a record that is missing in h because a later one of the same key took its place.
func recordsSize(h *tar.Header) (n int64) {
	for k, v := range h.PAXRecords {
		size := len(k) + len(v) + 3
		digits := len(strconv.Itoa(size))
		if len(strconv.Itoa(size+digits)) > digits {
			digits++
		}
		n += int64(size + digits)
	}
	return n
}

// extension is a set of the extension headers that stand before one entry.
type extension uint8

const (
	paxHeader extension = 1 << iota
	gnuName
	gnuLink
)

func (e extension) String() string {
	switch {
	case e&paxHeader != 0 && e != paxHeader:
		return "a PAX header and " + (e &^ paxHeader).String()
	case e == paxHeader:
		return "a PAX header"
	case e == gnuName:
		return "a GNU long name"
	case e == gnuLink:
		return "a GNU long link"
	}
	return "a GNU long name and a GNU long link"
}

// headerBlocks passes the bytes of a tar archive on to archive/tar and looks at its header blocks. It keeps in step by the size of an
// extension header, which it reads itself, and by the length of an entry's content, which [GuardedTar] tells it ([headerBlocks.advance]).
type headerBlocks struct {
	r     io.Reader
	off   int64 // the bytes passed on
	next  int64 // where the next header block begins; untold while archive/tar is in an entry
	entry int64 // the end of the entry's header block, 0 before one
	name  int64 // where the content of a GNU header begins, else -1
	block [tarBlock]byte

	headers int       // the header blocks so far
	seen    extension // the extension headers since the last entry
	records int64     // the size of the PAX header's records
	flaw    string    // what is wrong with them: the rest of a sentence that begins with the entry
	ended   bool      // one more extension header came after the flaw
}

const untold = math.MaxInt64

var errFlaw = errors.New("untrusted: the extension headers of an entry are refused")

func (b *headerBlocks) Read(p []byte) (int, error) {
	if b.ended {
		return 0, errFlaw
	}
	n, err := b.r.Read(p)
	for p = p[:n]; len(p) > 0; {
		var k int
		if b.off < b.next {
			if b.off == b.name && p[0] == 0 {
				b.fail("has a GNU long header that holds no name")
			}
			k = int(min(int64(len(p)), b.next-b.off))
			b.off += int64(k)
		} else {
			k = copy(b.block[b.off-b.next:], p)
			if b.off += int64(k); b.off == b.next+tarBlock {
				b.header()
			}
		}
		p = p[k:]
	}
	return n, err
}

// advance tells the length of the content of the entry read last; the next header block follows its padding.
func (b *headerBlocks) advance(size int64) {
	if b.entry == 0 {
		return
	}
	b.next = b.entry + padded(size)
	b.entry, b.seen, b.records = 0, 0, 0
}

// header reads the block that ends at b.off.
func (b *headerBlocks) header() {
	b.next = untold
	if b.block == [tarBlock]byte{} {
		return // the archive's end
	}
	b.headers++
	var kind extension
	switch b.block[156] {
	case tar.TypeXHeader:
		kind = paxHeader
	case tar.TypeGNULongName:
		kind = gnuName
	case tar.TypeGNULongLink:
		kind = gnuLink
	case tar.TypeXGlobalHeader:
	default:
		b.entry = b.off
		return
	}
	b.ended = b.flaw != ""
	switch {
	case b.seen&kind != 0:
		b.fail("has two " + strings.TrimPrefix(kind.String(), "a ") + "s")
	case kind != 0 && (b.seen|kind)&paxHeader != 0 && b.seen != 0:
		b.fail("has " + (b.seen | kind).String())
	}
	b.seen |= kind
	size, ok := octal(b.block[124:136])
	if !ok {
		b.fail("has an extension header whose size is not an octal number")
		return
	}
	switch {
	case kind&(gnuName|gnuLink) == 0:
		b.records = size
	case size == 0:
		b.fail("has a GNU long header that holds no name")
	default:
		b.name = b.off
	}
	b.next = b.off + padded(size)
}

// fail keeps the first flaw.
func (b *headerBlocks) fail(flaw string) {
	if b.flaw == "" {
		b.flaw = flaw
	}
}

func padded(size int64) int64 { return (size + tarBlock - 1) &^ (tarBlock - 1) }

// octal reads the number of a header field that holds octal digits between spaces and zero bytes, and nothing where it is empty.
func octal(field []byte) (int64, bool) {
	digits := strings.Trim(string(field), " \x00")
	if digits == "" {
		return 0, true
	}
	n, err := strconv.ParseUint(digits, 8, 62)
	return int64(n), err == nil //nolint:gosec // 62 bits
}
