package repodata

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ErrInvalid is under every *Error: upstream metadata that Quader does not read.
var ErrInvalid = errors.New("not valid repository metadata")

// Error names the file and the rule upstream metadata break. A crossed bound is one too.
type Error struct {
	File string
	Rule string
	// Together says that no single file broke the rule: the members of a merge pass a bound of the merged document.
	Together bool
}

func (e *Error) Error() string { return "repodata: " + e.File + ": " + e.Rule }

// Is makes every Error ErrInvalid.
func (e *Error) Is(target error) bool { return target == ErrInvalid }

func invalid(file, format string, args ...any) *Error {
	return &Error{File: file, Rule: fmt.Sprintf(format, args...)}
}

// Limits bound the streaming read of one metadata file. What a local root may list follows from them (Limits.Root).
type Limits struct {
	// FileBytes is what the file may take as it is stored: a member's or an upstream's is read whole into memory.
	FileBytes int64
	// Bytes is what the file may decompress to.
	Bytes int64
	// Elements is how many child elements of the root (packages, updates, groups) the file may hold.
	Elements int
	// ElementBytes bounds one child element as it is kept for a merge. An entry Quader writes is held to less (EntryBytes).
	ElementBytes int
	// TokenBytes bounds one token of the XML: a tag with its attributes, a run of text, a comment. Render holds what it writes to the same.
	TokenBytes int
	// StringBytes bounds one value read: a name, a version, a location (R-RPM-003's string bound).
	StringBytes int
	// Depth bounds the nesting of elements.
	Depth int
	// LocationBytes bounds the location of a package in primary.
	LocationBytes int
	// KeptBytes bounds what the rows of one primary keep together (PackageRow.KeptBytes, Q-RPM-209).
	KeptBytes int64
	// ModuleBytes and ModuleIndicators bound one YAML document of a modules file: its text, and the bytes that may begin a node of its
	// tree (yamlscan.Indicators, Q-RPM-210).
	ModuleBytes, ModuleIndicators int
}

// The longest values of a package in primary (Q-RPM-209). An upload is held to them as well (R-RPM-004), so that the metadata Quader
// writes read back.
const (
	MaxArchBytes = 64
	// MaxVersionBytes bounds the epoch, the version and the release, each.
	MaxVersionBytes  = 256
	MaxLocationBytes = 1024
)

// DefaultLimits are the bounds of R-RPM-016 and R-RPM-020: a file of 256 MiB as stored (Fedora's Everything: 16 MB), 2,000,000 elements,
// 4 GiB decompressed, an element of 64 MiB, a token of 256 KiB, a value of 64 KiB, 64 levels; of primary a location of 1,024 bytes and 256 MiB of rows, some 640,000 packages at
// Fedora's lengths; of a modules file a document of 4 MiB and 100,000 indicators, where the largest of CentOS Stream 8 has 57 KB and
// 1,700 and of Fedora 38 57 KB and 1,816 [measured 2026-12-23].
func DefaultLimits() Limits {
	return Limits{
		FileBytes: 256 << 20, Bytes: 4 << 30, Elements: 2_000_000, ElementBytes: 64 << 20, TokenBytes: 256 << 10, StringBytes: 64 << 10, Depth: 64,
		LocationBytes: MaxLocationBytes, KeptBytes: 256 << 20, ModuleBytes: 4 << 20, ModuleIndicators: 100_000,
	}
}

// entryRoom is what Quader itself may add to an entry after it was rendered: a change of the folder depth writes a location of up to
// MaxLocationBytes in place of a shorter one, and a virtual repository puts members/<key>/ before it.
const entryRoom = 2 << 10

// EntryBytes bounds a package's entry as Render writes it, so that every reader of a root's files takes it (Q-RPM-2900).
func (l Limits) EntryBytes() int { return l.ElementBytes - entryRoom }

// Decompress returns the decompressed stream of a metadata file by the extension of its location: .zst, .zck, .xz, .gz, .bz2 or
// none, capped at max bytes.
func Decompress(r io.Reader, location string, max int64) (io.Reader, error) {
	switch {
	case strings.HasSuffix(location, ".zst"):
		return untrusted.NewZstdReaderMax(r, max)
	case strings.HasSuffix(location, ".zck"):
		zr, err := newZchunk(r, max)
		if err != nil && !untrusted.IsTooLarge(err) {
			return nil, invalid(location, "not a zchunk file Quader reads: %v", err)
		}
		return zr, err
	case strings.HasSuffix(location, ".xz"):
		return untrusted.NewXZReaderMax(r, max)
	case strings.HasSuffix(location, ".gz"):
		zr, err := gzip.NewReader(r)
		if err != nil {
			return nil, invalid(location, "not a gzip stream")
		}
		return untrusted.Limit(zr, max), nil
	case strings.HasSuffix(location, ".bz2"):
		return untrusted.Limit(bzip2.NewReader(r), max), nil
	case strings.HasSuffix(location, ".xml"), strings.HasSuffix(location, ".yaml"):
		return untrusted.Limit(r, max), nil
	}
	return nil, invalid(location, "a compression Quader does not read")
}

// guard is the reader under the XML decoder: it counts the bytes the decoder took, keeps the bytes of the element being recorded,
// bounds every token (the run from one markup's '<' to the next, a comment, a CDATA section or a processing instruction as a whole)
// and refuses a document type declaration with an internal subset, so that no entity is ever defined. It is an io.ByteReader, so
// the decoder reads it byte by byte and its InputOffset counts what guard handed out.
type guard struct {
	r     *bufio.Reader
	file  string
	lim   Limits
	off   int64
	run   int
	state int
	last  [2]byte
	// buf holds the bytes handed out from offset base on: the decoder's current token, or the element being read.
	base int64
	buf  []byte
}

// The states of guard's scan.
const (
	stText = iota
	stLt
	stBang
	stComment
	stCDATA
	stPI
	stDirective
)

func newGuard(r io.Reader, file string, lim Limits) *guard {
	return &guard{r: bufio.NewReaderSize(r, 64<<10), file: file, lim: lim}
}

func (g *guard) Read(p []byte) (int, error) {
	for i := range p {
		c, err := g.ReadByte()
		if err != nil {
			return i, err
		}
		p[i] = c
	}
	return len(p), nil
}

func (g *guard) ReadByte() (byte, error) {
	c, err := g.r.ReadByte()
	if err != nil {
		return 0, err
	}
	if err := g.scan(c); err != nil {
		return 0, err
	}
	g.off++
	if len(g.buf) >= g.lim.ElementBytes+g.lim.TokenBytes {
		return 0, invalid(g.file, "an element is larger than %d bytes", g.lim.ElementBytes)
	}
	g.buf = append(g.buf, c)
	return c, nil
}

func (g *guard) scan(c byte) error {
	g.run++
	switch g.state {
	case stText:
		if c == '<' {
			g.state, g.run = stLt, 1
		}
	case stLt:
		switch c {
		case '!':
			g.state = stBang
		case '?':
			g.state = stPI
		default:
			g.state = stText
		}
	case stBang:
		switch c {
		case '-':
			g.state = stComment
		case '[':
			g.state = stCDATA
		default:
			g.state = stDirective
		}
	case stComment:
		if c == '>' && g.last == [2]byte{'-', '-'} {
			g.state = stText
		}
	case stCDATA:
		if c == '>' && g.last == [2]byte{']', ']'} {
			g.state = stText
		}
	case stPI:
		if c == '>' && g.last[1] == '?' {
			g.state = stText
		}
	case stDirective:
		switch c {
		case '[', '<':
			return invalid(g.file, "a document type declaration with an internal subset")
		case '>':
			g.state = stText
		}
	}
	g.last = [2]byte{g.last[1], c}
	if g.run > g.lim.TokenBytes {
		return invalid(g.file, "a token is larger than %d bytes", g.lim.TokenBytes)
	}
	return nil
}

// mark drops the bytes before offset at, which the caller no longer needs.
func (g *guard) mark(at int64) {
	if k := at - g.base; k > 0 && k <= int64(len(g.buf)) {
		g.buf = append(g.buf[:0], g.buf[k:]...)
		g.base = at
	}
}

// slice returns the bytes from offset from to offset to, which must not lie before the last mark.
func (g *guard) slice(from, to int64) []byte {
	if from < g.base || to < from || to-g.base > int64(len(g.buf)) {
		return nil
	}
	return g.buf[from-g.base : to-g.base]
}

// element is what a reader of one child element of the root gets: its tokens, then its bytes as the file holds them.
type element interface {
	// token is called for every token inside the element, the element's own start and end at depth 1.
	token(depth int, tok xml.Token) error
	// done is called with the element's bytes when it ends.
	done(raw []byte) error
}

// spanner is an element reader that is also told where each of its tokens lies in the element's bytes: from the token's first byte to
// the byte after it, counted from the element's start.
type spanner interface {
	span(depth int, tok xml.Token, from, to int64)
}

// rootSpec says what a file's root is: its namespace, its name, the namespace prefixes it may declare and the children of interest.
type rootSpec struct {
	file       string
	space      string
	local      string
	prefixes   map[string]string
	childSpace string
	// alone holds the document to one root element with nothing but white space, comments and declarations around it.
	alone bool
	// child returns the reader of a child element of interest, or nil to skip the element.
	child func(xml.StartElement) element
}

// stream reads a metadata file element by element within lim: the root as spec says, then each child the spec wants, with its
// bytes. An element may declare no namespace of its own, so that its bytes mean the same below any root of its kind (Q-RPM-38).
func stream(r io.Reader, spec rootSpec, lim Limits) (int, error) {
	g := newGuard(r, spec.file, lim)
	dec := xml.NewDecoder(g)
	dec.Strict = true
	depth, count, roots := 0, 0, 0
	var cur element
	var start int64
	for {
		if cur == nil {
			g.mark(dec.InputOffset())
		}
		off := dec.InputOffset()
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			if depth != 0 {
				return count, invalid(spec.file, "the document ends inside an element")
			}
			if spec.alone && roots == 0 {
				return count, invalid(spec.file, "no root element")
			}
			return count, nil
		}
		if err != nil {
			var e *Error
			if errors.As(err, &e) || untrusted.IsTooLarge(err) {
				return count, err
			}
			return count, invalid(spec.file, "not well-formed XML: %v", err)
		}
		if spec.alone && depth == 0 {
			if err := outsideRoot(spec.file, tok, off, &roots); err != nil {
				return count, err
			}
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > lim.Depth {
				return count, invalid(spec.file, "elements nest deeper than %d", lim.Depth)
			}
			if err := checkNamespaces(spec, t, depth); err != nil {
				return count, err
			}
			if depth == 2 {
				count++
				if count > lim.Elements {
					return count, invalid(spec.file, "more than %d elements", lim.Elements)
				}
				if t.Name.Space == spec.childSpace {
					cur = spec.child(t)
				}
				start = off
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			if depth > 0 {
				return count, invalid(spec.file, "a declaration inside the document")
			}
		}
		if cur != nil && depth >= 1 {
			d := depth - 1
			if _, end := tok.(xml.EndElement); end {
				d = depth
			}
			if err := cur.token(d, xml.CopyToken(tok)); err != nil {
				return count, err
			}
			if sp, ok := cur.(spanner); ok {
				sp.span(d, tok, off-start, dec.InputOffset()-start)
			}
			if _, end := tok.(xml.EndElement); end && depth == 1 {
				raw := g.slice(start, dec.InputOffset())
				if len(raw) > lim.ElementBytes {
					return count, invalid(spec.file, "an element is larger than %d bytes", lim.ElementBytes)
				}
				if err := cur.done(raw); err != nil {
					return count, err
				}
				cur = nil
			}
		}
	}
}

// outsideRoot holds a token at the top of a document to rootSpec.alone, which the XML decoder does not: roots counts the root elements,
// off is where the token starts. A byte order mark may begin the document.
func outsideRoot(file string, tok xml.Token, off int64, roots *int) error {
	switch t := tok.(type) {
	case xml.StartElement:
		if *roots++; *roots > 1 {
			return invalid(file, "more than one root element")
		}
	case xml.CharData:
		text := []byte(t)
		if off == 0 {
			text = bytes.TrimPrefix(text, []byte("\ufeff"))
		}
		if len(bytes.Trim(text, " \t\r\n")) > 0 {
			return invalid(file, "text outside the root element")
		}
	}
	return nil
}

// checkNamespaces holds the root to its name and declared prefixes, and every element below it to declaring none.
func checkNamespaces(spec rootSpec, t xml.StartElement, depth int) error {
	if depth == 1 && (t.Name.Space != spec.space || t.Name.Local != spec.local) {
		return invalid(spec.file, "the root element is not %s", spec.local)
	}
	for _, a := range t.Attr {
		isDecl := a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns"
		if !isDecl {
			continue
		}
		if depth > 1 {
			return invalid(spec.file, "an element below the root declares a namespace")
		}
		if a.Name.Space == "xmlns" {
			if want, ok := spec.prefixes[a.Name.Local]; !ok || want != a.Value {
				return invalid(spec.file, "the root declares the prefix %q for %q", a.Name.Local, a.Value)
			}
		}
	}
	return nil
}
