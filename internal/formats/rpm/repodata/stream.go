package repodata

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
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
	// MaxEpochBytes bounds the epoch: rpm keeps it as a number of 32 bits, ten digits.
	MaxEpochBytes = 10
	// MaxVersionBytes bounds the version and the release, each.
	MaxVersionBytes  = 256
	MaxLocationBytes = 1024
)

// IsArch reports whether s is an architecture a package may have, uploaded (R-RPM-004) or described from a remote (R-RPM-026): letters,
// digits and underscores, 1 to [MaxArchBytes] of them.
func IsArch(s string) bool {
	return s != "" && len(s) <= MaxArchBytes && !strings.ContainsFunc(s, func(r rune) bool {
		return r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	})
}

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
// none, capped at max bytes. What a decoder holds is charged to the work memory of ctx.
func Decompress(ctx context.Context, r io.Reader, location string, max int64) (io.Reader, error) {
	switch {
	case strings.HasSuffix(location, ".zst"):
		return untrusted.NewZstdReaderMax(ctx, r, max)
	case strings.HasSuffix(location, ".zck"):
		zr, err := newZchunk(ctx, r, max)
		if err != nil && !untrusted.IsTooLarge(err) && !untrusted.NoRoom(err) {
			return nil, invalid(location, "not a zchunk file Quader reads: %v", err)
		}
		return zr, err
	case strings.HasSuffix(location, ".xz"):
		return untrusted.NewXZReaderMax(ctx, r, max)
	case strings.HasSuffix(location, ".gz"):
		zr, err := gzip.NewReader(r)
		if err != nil {
			return nil, invalid(location, "not a gzip stream")
		}
		return untrusted.Limit(zr, max), nil
	case strings.HasSuffix(location, ".bz2"):
		return untrusted.NewBzip2Reader(ctx, r, max)
	case strings.HasSuffix(location, ".xml"), strings.HasSuffix(location, ".yaml"):
		return untrusted.Limit(r, max), nil
	}
	return nil, invalid(location, "a compression Quader does not read")
}

// guard is the reader under the XML decoder: it counts the bytes the decoder took, keeps the bytes of the element being recorded,
// bounds every token (the run from one markup's '<' to the next, a comment, a CDATA section or a processing instruction as a whole)
// and refuses a document type declaration with an internal subset, so that no entity is ever defined. It is an io.ByteReader, so
// the decoder reads it byte by byte and its InputOffset counts what guard handed out.
//
// Where the reader may leave an entry out (cuts), a token past its bound inside one is cut and not refused: guard hands on no more of the
// text, the value or the comment and then its end, so that the decoder finds the end of the entry, which was then cut (Q-RPM-9710).
type guard struct {
	r     *bufio.Reader
	file  string
	lim   Limits
	off   int64
	run   int
	state int
	quote byte
	last  [2]byte
	// cuts says that a token past its bound is cut; cut that one was since the caller last cleared it, dropping that its rest is being
	// dropped. owed is the end of what was cut, still to be handed out.
	cuts, cut, dropping bool
	owed                string
	// lost says that bytes were dropped since the caller last cleared it, text counts those of the run that follow its markup: they are
	// handed out up to the bound though the markup passed it, so that the name of an entry left out reads.
	lost bool
	text int
	// tight says that an attribute followed another without white space since the caller last cleared it.
	tight bool
	// buf holds the bytes handed out from offset base on: the decoder's current token, or the element being read.
	base int64
	buf  []byte
}

// The states of guard's scan. stTag is a tag outside the quotes of its values, stValue inside them.
const (
	stText = iota
	stLt
	stTag
	stValue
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
	for g.owed == "" {
		c, err := g.r.ReadByte()
		if err != nil {
			return 0, err
		}
		was := g.state
		if err := g.scan(c); err != nil {
			return 0, err
		}
		if g.run <= g.lim.TokenBytes {
			return g.hand(c), nil
		}
		keep, err := g.past(c, was)
		if err != nil {
			return 0, err
		}
		if keep {
			return g.hand(c), nil
		}
	}
	c := g.owed[0]
	g.owed = g.owed[1:]
	return g.hand(c), nil
}

func (g *guard) hand(c byte) byte {
	g.off++
	g.buf = append(g.buf, c)
	return c
}

func (g *guard) scan(c byte) error {
	g.run++
	was := g.state
	switch g.state {
	case stText:
		g.text++
		if c == '<' {
			g.state, g.run, g.dropping = stLt, 1, false
		}
	case stLt:
		switch c {
		case '!':
			g.state = stBang
		case '?':
			g.state = stPI
		default:
			g.state = stTag
		}
	case stTag:
		switch c {
		case '>':
			g.state = stText
		case '"', '\'':
			g.state, g.quote = stValue, c
		case ' ', '\t', '\r', '\n', '/':
		default:
			g.tight = g.tight || g.last[1] == g.quote
		}
	case stValue:
		if c == g.quote {
			g.state = stTag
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
	if was != stText {
		g.text = 0
	}
	return nil
}

// past decides about c, a byte of a token past its bound, read in the state was: whether it is handed out. The names and the marks of a
// tag are, since the decoder needs them, and a token of twice the bound refuses the file.
func (g *guard) past(c byte, was int) (keep bool, err error) {
	if !g.cuts || g.run > 2*g.lim.TokenBytes {
		return false, invalid(g.file, "a token is larger than %d bytes", g.lim.TokenBytes)
	}
	g.cut = true
	switch {
	case g.state != was:
		// c ends what was cut. The end of a comment, a section or an instruction has more than the one byte.
		if g.dropping {
			g.owed = map[int]string{stComment: "-->", stCDATA: "]]>", stPI: "?>"}[was]
			g.dropping = false
		}
		return g.owed == "", nil
	case was != stText && was != stValue && was != stComment && was != stCDATA && was != stPI:
		return true, nil
	case was == stText && !g.dropping && g.text <= g.lim.TokenBytes:
		g.run--
		return true, nil
	case !g.dropping && !g.mayCut(c, was):
		return true, nil
	}
	g.dropping, g.lost = true, true
	g.run--
	return false, nil
}

// maxReference is the longest reference (&#x10FFFF;) with room for leading zeros.
const maxReference = 32

// mayCut reports whether the token may end before c: not inside a character or a reference, which the decoder would refuse, nor after a
// '-' of a comment, whose end would then begin with it.
func (g *guard) mayCut(c byte, was int) bool {
	tail := g.buf[max(0, len(g.buf)-maxReference):]
	return c&0xc0 != 0x80 && bytes.LastIndexByte(tail, '&') <= bytes.LastIndexByte(tail, ';') && (was != stComment || tail[len(tail)-1] != '-')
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

// element is what a reader of one child element of the root gets: its tokens, then its bytes as a merge copies them. An unread error is
// the element's fault and costs it alone where the reader may leave one out; any other error ends the read.
type element interface {
	// token is called for every token inside the element, the element's own start and end at depth 1.
	token(depth int, tok xml.Token) error
	// done is called with the element's bytes when it ends.
	done(raw []byte) error
}

// watcher is an element reader that is shown every token of its entry before the entry is held to a rule, and the rest of one that is left
// out. cut says that bytes of the token are missing, which passed its bound.
type watcher interface {
	watch(depth int, tok xml.Token, cut bool)
}

// spanner is an element reader that is also told where each of its tokens lies in the element's bytes: from the token's first byte to
// the byte after it, counted from the element's start.
type spanner interface {
	span(depth int, tok xml.Token, from, to int)
}

// unread is the fault of a single entry (Q-RPM-9710): a value outside its rule or a bound of one entry.
type unread struct{ why *Error }

func (u unread) Error() string { return u.why.Error() }

func notRead(file, format string, args ...any) error { return unread{invalid(file, format, args...)} }

// Unread counts the entries of a file that a reader left out because they do not read, and keeps the first one's fault and their names.
type Unread struct {
	Count int
	First error
	names nameSet
}

// MaxLeftOutNames is how many names of entries left out a file's Unread keeps.
const MaxLeftOutNames = 1000

// Add counts an entry left out for why, which names itself so: none where no name of it reads, more than one where it says several.
func (u *Unread) Add(names []string, why error) {
	if u.Count == 0 {
		u.First = why
	}
	u.Count++
	for _, n := range names {
		u.names.add(n)
	}
}

// Names are the names of the entries left out, each once, in the file's order, at most [MaxLeftOutNames].
func (u *Unread) Names() []string { return u.names.list }

// More says that entries left out have names past [MaxLeftOutNames], which Names does not hold.
func (u *Unread) More() bool { return u.names.more }

// nameSet keeps package names, each once and at most MaxLeftOutNames; what is no name of a package it does not take.
type nameSet struct {
	list []string
	has  map[string]bool
	more bool // a name came that the bound kept out
}

func (s *nameSet) add(name string) {
	if s.has[name] || !rpmver.ValidName(name) {
		return
	}
	if len(s.list) >= MaxLeftOutNames {
		s.more = true
		return
	}
	if s.has == nil {
		s.has = map[string]bool{}
	}
	s.has[name] = true
	s.list = append(s.list, name)
}

func (s *nameSet) reset() {
	s.list, s.more = s.list[:0], false
	clear(s.has)
}

// rootSpec says what a file's root is: its namespace, its name, the prefixes a merged file of its kind declares beside it and the children
// of interest.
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
	// left is told of every child element of interest that does not read, at the element's end. Nil refuses the file for it.
	left func(e element, why error)
}

// stream reads a metadata file element by element within lim: the root as spec says, then each child the spec wants, with its bytes. The
// bytes mean the same below the root of a merged file: those of an entry under other prefixes are written anew (renamer). It returns the
// number of child elements.
//
//	an entry of interest ─▶ read, and handed over at its end
//	                    ─▶ a fault of its own: left out and counted where spec.left is set, else the file is refused
//	the document         ─▶ not well-formed, nested too deep, past a bound of the whole file, or none of its entries reads: refused
func stream(r io.Reader, spec rootSpec, lim Limits) (int, error) {
	g := newGuard(r, spec.file, lim)
	s := &streamer{spec: spec, lim: lim, g: g, dec: xml.NewDecoder(g)}
	s.dec.Strict = true
	for {
		if s.cur == nil {
			g.mark(s.dec.InputOffset())
		}
		g.cuts, g.cut, g.lost, g.tight = spec.left != nil && s.depth > 0, false, false, false
		off := s.dec.InputOffset()
		tok, err := s.dec.Token()
		if errors.Is(err, io.EOF) {
			return s.count, s.end()
		}
		if err != nil {
			var e *Error
			if errors.As(err, &e) || untrusted.IsTooLarge(err) || untrusted.NoRoom(err) {
				return s.count, err
			}
			return s.count, invalid(spec.file, "not well-formed XML: %v", err)
		}
		if err := s.next(tok, off); err != nil {
			return s.count, err
		}
	}
}

// streamer is the state of one stream.
type streamer struct {
	spec rootSpec
	lim  Limits
	g    *guard
	dec  *xml.Decoder
	// depth counts the open elements, count the child elements of the root, roots the elements at the top.
	depth, count, roots int
	// read says that an entry was handed over; left counts those left out, first is the fault of the first of them.
	read  bool
	left  int
	first *Error
	// cur reads the entry that began at start, nil outside one and once it is left out; out is then the entry, left out for why.
	cur   element
	start int64
	out   element
	why   *Error
	// renames says that the root names a namespace otherwise than a merged file; names writes the entry anew, nil while its bytes serve.
	renames bool
	names   *renamer
}

// end is the end of the document.
func (s *streamer) end() error {
	switch {
	case s.depth != 0:
		return invalid(s.spec.file, "the document ends inside an element")
	case s.spec.alone && s.roots == 0:
		return invalid(s.spec.file, "no root element")
	case s.left > 0 && !s.read:
		return invalid(s.spec.file, "none of its %d entries reads; the first: %s", s.left, s.first.Rule)
	}
	return nil
}

// next takes the token that starts at offset off.
func (s *streamer) next(tok xml.Token, off int64) error {
	if s.spec.alone && s.depth == 0 {
		if err := outsideRoot(s.spec.file, tok, off, &s.roots); err != nil {
			return err
		}
	}
	level := s.depth
	switch t := tok.(type) {
	case xml.StartElement:
		s.depth++
		level = s.depth
		if err := s.open(t, off); err != nil {
			return err
		}
	case xml.EndElement:
		s.depth--
	case xml.Directive:
		if s.depth > 0 {
			return invalid(s.spec.file, "a declaration inside the document")
		}
	}
	if s.g.cut && level < 2 {
		return invalid(s.spec.file, "a token is larger than %d bytes", s.lim.TokenBytes)
	}
	if s.cur != nil {
		s.watch(s.cur, level-1, tok)
		err := s.entry(level-1, tok, off)
		var u unread
		if !errors.As(err, &u) {
			return err
		}
		if s.spec.left == nil {
			return u.why
		}
		if s.left++; s.left == 1 {
			s.first = u.why
		}
		s.out, s.why, s.cur, s.names = s.cur, u.why, nil, nil
	} else if s.out != nil {
		s.watch(s.out, level-1, tok)
	}
	if _, last := tok.(xml.EndElement); last && s.depth == 1 && s.out != nil {
		s.spec.left(s.out, s.why)
		s.out = nil
	}
	return nil
}

// watch shows a token to the reader of an entry that may be left out.
func (s *streamer) watch(e element, depth int, tok xml.Token) {
	if w, ok := e.(watcher); ok && s.spec.left != nil {
		w.watch(depth, tok, s.g.lost)
	}
}

// open takes the start of an element.
func (s *streamer) open(t xml.StartElement, off int64) error {
	switch {
	case s.depth > s.lim.Depth:
		return invalid(s.spec.file, "elements nest deeper than %d", s.lim.Depth)
	case s.depth == 1:
		return s.root(t)
	case s.depth > 2:
		return nil
	}
	if s.count++; s.count > s.lim.Elements {
		return invalid(s.spec.file, "more than %d elements", s.lim.Elements)
	}
	if t.Name.Space != s.spec.childSpace {
		return nil
	}
	if s.cur, s.start = s.spec.child(t), off; s.cur != nil && s.renames {
		s.names = newRenamer(s.spec, nil)
	}
	return nil
}

// root holds the root to its name, whatever its prefix, and notes whether it names a namespace otherwise than a merged file does.
func (s *streamer) root(t xml.StartElement) error {
	if t.Name.Space != s.spec.space || t.Name.Local != s.spec.local {
		return invalid(s.spec.file, "the root element is not %s", s.spec.local)
	}
	for _, a := range t.Attr {
		prefix, declares := declared(a)
		if !declares {
			continue
		}
		want, known := s.spec.prefixes[prefix]
		if prefix == "" {
			want, known = s.spec.space, true
		} else if known && want != a.Value {
			return invalid(s.spec.file, "the root declares the prefix %q for %q", prefix, a.Value)
		}
		s.renames = s.renames || !known || want != a.Value
	}
	return nil
}

// entry hands a token of the current entry to its reader, and the entry's bytes with its last one. depth is the token's, the entry's own
// start and end at 1.
func (s *streamer) entry(depth int, tok xml.Token, off int64) error {
	end := s.dec.InputOffset()
	if s.g.cut {
		return notRead(s.spec.file, "a token is larger than %d bytes", s.lim.TokenBytes)
	}
	if end-s.start > int64(s.lim.ElementBytes) {
		return notRead(s.spec.file, "an element is larger than %d bytes", s.lim.ElementBytes)
	}
	if s.g.tight || !wellFormed(tok) {
		return notRead(s.spec.file, "a tag or an instruction is not well-formed")
	}
	raw, from := s.g.slice(s.start, end), int(off-s.start)
	if t, ok := tok.(xml.StartElement); ok && s.names == nil && s.spec.renames(t) {
		s.names = newRenamer(s.spec, raw[:from])
	}
	if s.names != nil {
		written := raw[from:]
		from = len(s.names.out)
		if err := s.names.add(tok, written, s.lim); err != nil {
			return err
		}
		raw = s.names.out
	}
	if err := s.cur.token(depth, xml.CopyToken(tok)); err != nil {
		return err
	}
	if sp, ok := s.cur.(spanner); ok {
		sp.span(depth, tok, from, len(raw))
	}
	if _, last := tok.(xml.EndElement); !last || s.depth != 1 {
		return nil
	}
	if err := s.cur.done(raw); err != nil {
		return err
	}
	s.read, s.cur, s.names = true, nil, nil
	return nil
}

// wellFormed holds a token to the rules of XML that its decoder does not: a tag names an attribute once, and the declaration <?xml …?>
// stands at the start of the document alone. Another reader would refuse the merged file for it.
func wellFormed(tok xml.Token) bool {
	switch t := tok.(type) {
	case xml.ProcInst:
		return !strings.EqualFold(t.Target, "xml")
	case xml.StartElement:
		if len(t.Attr) > 16 {
			names := make(map[xml.Name]bool, len(t.Attr))
			for _, a := range t.Attr {
				names[a.Name] = true
			}
			return len(names) == len(t.Attr)
		}
		for i, a := range t.Attr {
			for _, b := range t.Attr[:i] {
				if a.Name == b.Name {
					return false
				}
			}
		}
	}
	return true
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
