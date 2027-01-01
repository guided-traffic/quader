package repodata

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The addresses a metadata file sends its clients to (R-RPM-016, Q-RPM-212, Q-RPM-213). dnf takes a package, a delta or a metadata file
// from another server when its location has an xml:base or its href holds "://", in whichever file the element stands, and a delta also when
// its filename holds "://" (run with dnf 4 and dnf 5 on 2026-12-24; zypper reads both as a path of the repository). Such a download passes
// Quader by, and a remote passes a file on byte for byte, so it refuses the file.
//
//	the file ─▶ decompressed ─▶ tag by tag ─▶ location: its base and its href
//	                                      └─▶ filename of a delta: its text
//
// The scan is a reader beside the client's own, so it reads at least as widely: an element and an attribute count by their local name,
// whatever their prefix, and what would let the two read different text is refused (an encoding other than UTF-8, an internal subset, an
// undefined entity, an attribute named twice). It has none of the limits of stream: a remote passes on files Quader itself does
// not read, whole or in an entry (Q-RPM-9710).

// ForeignAddress is the refusal of a file that sends its clients to another server.
type ForeignAddress struct {
	File string
	// Address is the base or the address the file names, as a client reads it.
	Address string
}

func (e *ForeignAddress) Error() string {
	return "repodata: " + e.File + ": names " + strconv.Quote(e.Address) + " in place of a path below its root"
}

// Is makes every ForeignAddress ErrInvalid.
func (e *ForeignAddress) Is(target error) bool { return target == ErrInvalid }

const (
	// scanBuffer is what the scan holds of the file at a time.
	scanBuffer = 64 << 10
	// maxScanned bounds what the scan keeps of one element: a location's tag, a delta's filename, an XML declaration.
	maxScanned = 64 << 10
)

// CheckAddresses scans a metadata file as an upstream serves it, compressed as its location's extension says and decompressed to at most
// max bytes; a file that names another server is a *ForeignAddress. named is what repomd.xml says of it: a list of packages must be XML,
// and a form of primary beside the other is refused when its text is another one (Q-RPM-216), which the same pass finds. Any other file
// passes when its content is no XML (modules.yaml, a product's certificate, the SQLite form of a list: Q-RPM-217, H-5022). A file in a
// compression a client reads and Quader does not is refused, whatever it is named as (Q-RPM-215).
func CheckAddresses(ctx context.Context, r io.Reader, location string, named Named, max int64) error {
	if named.Unstated {
		return invalid(location, "its repomd.xml names primary beside it and no open-checksum of SHA-1 or SHA-2 for either, so nothing says that the two are one list")
	}
	src := &source{r: r}
	br := bufio.NewReader(src)
	plain := untrusted.Limit(br, max)
	if named.List || compressed(br, location) {
		var err error
		if plain, err = Decompress(ctx, br, location, max); err != nil {
			return src.or(err)
		}
	}
	if named.Text == "" {
		return src.or(scanAddresses(plain, location, named.List))
	}
	// A list is XML, which the scan reads to its end, so the hash has the whole text.
	h := NewHash(named.TextType)
	err := scanAddresses(io.TeeReader(plain, h), location, named.List)
	if err == nil && hex.EncodeToString(h.Sum(nil)) != named.Text {
		err = invalid(location, "its text is not the list its repomd.xml names; the two forms of primary have to be one text")
	}
	return src.or(err)
}

// compressed reports whether a client decompresses a file that repomd.xml names: libsolv goes by the extension alone, and its gzip reader
// passes on what does not begin as gzip does.
func compressed(br *bufio.Reader, location string) bool {
	switch path.Ext(location) {
	case ".zst", ".zck", ".xz", ".bz2", ".lzma":
		return true
	case ".gz":
		magic, _ := br.Peek(2) //nolint:errcheck // a shorter file is no gzip stream
		return bytes.Equal(magic, []byte{0x1f, 0x8b})
	}
	return false
}

// source remembers the error of the file's own reader, which says nothing about the file.
type source struct {
	r   io.Reader
	err error
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return n, err
}

func (s *source) or(err error) error {
	if s.err != nil {
		return s.err
	}
	return err
}

// scanAddresses scans the decompressed text of a file.
func scanAddresses(r io.Reader, file string, listed bool) error {
	s := &addressScan{br: bufio.NewReaderSize(r, scanBuffer), file: file}
	xml, err := s.begin()
	switch {
	case err != nil:
		return err
	case xml:
		return s.run()
	case listed:
		return invalid(file, "its content is no XML")
	}
	return nil
}

// scanRepoMD scans a repomd.xml: its locations as any file's, and no data element or location may name an attribute twice, whatever the
// prefix, so that the type and the path Quader reads are the client's.
func scanRepoMD(doc []byte, file string) error {
	s := &addressScan{br: bufio.NewReaderSize(bytes.NewReader(doc), min(len(doc)+16, scanBuffer)), file: file, repoMD: true}
	if xml, err := s.begin(); err != nil || !xml {
		return err
	}
	return s.run()
}

type addressScan struct {
	br     *bufio.Reader
	file   string
	repoMD bool
	// kept is the text of the markup being read, where the scan looks at it.
	kept []byte
	// delta counts the open delta elements; name says that the text of a delta's filename is read into text.
	delta int
	name  bool
	text  []byte
}

// begin reads up to the first '<' and reports whether the file is XML. An encoding in which the bytes of the markup are not ASCII's is
// refused: libxml2 recognises it by a byte order mark or by the first '<'. So is a file that does not decompress.
func (s *addressScan) begin() (xml bool, err error) {
	head, err := s.br.Peek(4)
	switch {
	case err != nil && !errors.Is(err, io.EOF):
		return false, s.failed(err)
	case bytes.HasPrefix(head, []byte{0xff, 0xfe}), bytes.HasPrefix(head, []byte{0xfe, 0xff}), bytes.Equal(head, []byte{0, 0, 0xfe, 0xff}),
		bytes.Equal(head, []byte{0x4c, 0x6f, 0xa7, 0x94}), bytes.IndexByte(head, 0) >= 0 && bytes.IndexByte(head, '<') >= 0:
		return false, s.encoding("one that is no ASCII")
	case bytes.HasPrefix(head, []byte{0xef, 0xbb, 0xbf}):
		_, _ = s.br.Discard(3) //nolint:errcheck // peeked
	}
	for {
		switch c, err := s.br.ReadByte(); {
		case errors.Is(err, io.EOF):
			return false, nil
		case err != nil:
			return false, s.failed(err)
		case c == '<':
			return true, s.br.UnreadByte()
		case !space(c):
			return false, nil
		}
	}
}

func (s *addressScan) encoding(name string) error {
	return invalid(s.file, "its encoding is %s, not UTF-8", name)
}

// run scans the markup from the first '<' to the end.
func (s *addressScan) run() error {
	for {
		text, err := s.br.ReadSlice('<')
		if s.name {
			if err := s.keepText(bytes.TrimSuffix(text, []byte("<")), true); err != nil {
				return err
			}
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return s.failed(err)
		}
		if err := s.markup(); err != nil {
			return err
		}
	}
}

// failed is the refusal of a file whose text ends inside its markup or does not decompress to its end.
func (s *addressScan) failed(err error) error {
	if errors.Is(err, io.EOF) {
		return invalid(s.file, "the document ends inside its markup")
	}
	if untrusted.IsTooLarge(err) || untrusted.NoRoom(err) {
		return err
	}
	return invalid(s.file, "it does not decompress to its end: %v", err)
}

// markup reads what follows a '<'.
func (s *addressScan) markup() error {
	c, err := s.br.ReadByte()
	if err != nil {
		return s.failed(err)
	}
	switch c {
	case '!':
		return s.declaration()
	case '?':
		return s.instruction()
	case '/':
		return s.end()
	}
	if err := s.br.UnreadByte(); err != nil {
		return s.failed(err)
	}
	return s.start()
}

// declaration reads what follows "<!": a comment, a CDATA section, or a document type declaration without an internal subset, as comps
// files have one.
func (s *addressScan) declaration() error {
	if s.next("--") {
		return s.until("-->", nil)
	}
	if s.next("[CDATA[") {
		if !s.name {
			return s.until("]]>", nil)
		}
		s.kept = s.kept[:0]
		if err := s.until("]]>", &s.kept); err != nil {
			return err
		}
		return s.keepText(bytes.TrimSuffix(s.kept, []byte("]]>")), false)
	}
	quote := byte(0)
	for {
		c, err := s.br.ReadByte()
		switch {
		case err != nil:
			return s.failed(err)
		case c == '[':
			return invalid(s.file, "a document type declaration with an internal subset")
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return nil
		}
	}
}

// next takes text when it follows.
func (s *addressScan) next(text string) bool {
	b, _ := s.br.Peek(len(text)) //nolint:errcheck // a shorter rest is not the text
	if string(b) != text {
		return false
	}
	_, _ = s.br.Discard(len(text)) //nolint:errcheck // peeked
	return true
}

// until reads to the end of a comment, a section or an instruction, whose last byte is '>', and keeps what it read in keep where that is
// not nil.
func (s *addressScan) until(end string, keep *[]byte) error {
	var tail []byte
	for {
		part, err := s.br.ReadSlice('>')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return s.failed(err)
		}
		if keep != nil {
			if *keep = append(*keep, part...); len(*keep) > maxScanned {
				return s.tooLong()
			}
		}
		tail = append(tail, part[max(0, len(part)-len(end)):]...)
		tail = tail[max(0, len(tail)-len(end)):]
		if string(tail) == end {
			return nil
		}
	}
}

func (s *addressScan) tooLong() error {
	return invalid(s.file, "an element that names a file is longer than %d bytes", maxScanned)
}

// instruction reads a processing instruction; the XML declaration names the encoding.
func (s *addressScan) instruction() error {
	if b, _ := s.br.Peek(4); len(b) < 4 || !strings.EqualFold(string(b[:3]), "xml") || !space(b[3]) { //nolint:errcheck // a shorter rest is none
		return s.until("?>", nil)
	}
	s.kept = s.kept[:0]
	if err := s.until("?>", &s.kept); err != nil {
		return err
	}
	attrs, err := s.attributes(bytes.TrimSuffix(s.kept, []byte("?>"))[3:])
	if err != nil {
		return err
	}
	for _, a := range attrs {
		if e := string(a.value); a.name == "encoding" && !slices.ContainsFunc([]string{"utf-8", "utf8", "us-ascii", "ascii"}, func(k string) bool { return strings.EqualFold(k, e) }) {
			return s.encoding(shown(e))
		}
	}
	return nil
}

// end reads an end tag after its "</".
func (s *addressScan) end() error {
	tag, err := s.tag()
	if err != nil {
		return err
	}
	switch local(tag) {
	case "delta":
		s.delta = max(0, s.delta-1)
	case "filename":
		if !s.name {
			return nil
		}
		s.name = false
		if strings.Contains(string(s.text), "://") {
			return s.foreign(string(bytes.TrimSpace(s.text)))
		}
	}
	return nil
}

// start reads a start tag after its '<'.
func (s *addressScan) start() error {
	tag, err := s.tag()
	if err != nil {
		return err
	}
	open := !bytes.HasSuffix(tag, []byte("/"))
	switch name := local(tag); {
	case name == "location", name == "data" && s.repoMD:
		return s.location(tag)
	case name == "delta" && open:
		s.delta++
	case name == "filename" && open && s.delta > 0:
		s.name, s.text = true, s.text[:0]
	}
	return nil
}

// tag reads a tag to its '>', which it leaves out, past any '>' inside a quoted value. Only the tag of an element the scan looks at is
// returned whole; of any other it is the first bytes. The bytes are valid until the next read.
func (s *addressScan) tag() ([]byte, error) {
	part, err := s.br.ReadSlice('>')
	quote := quoted(0, part)
	if err == nil && quote == 0 {
		return part[:len(part)-1], nil
	}
	s.kept = append(s.kept[:0], part...)
	name := local(part)
	keep := name == "location" || name == "data" && s.repoMD
	for err == nil || errors.Is(err, bufio.ErrBufferFull) {
		if err == nil && quote == 0 {
			return s.kept[:len(s.kept)-1], nil
		}
		part, err = s.br.ReadSlice('>')
		quote = quoted(quote, part)
		switch {
		case !keep && len(part) > 0:
			// The last bytes say whether the element is empty, the first ones its name.
			s.kept = append(s.kept[:min(len(s.kept), scanBuffer)], part[max(0, len(part)-2):]...)
		case len(s.kept)+len(part) > maxScanned:
			return nil, s.tooLong()
		default:
			s.kept = append(s.kept, part...)
		}
	}
	return nil, s.failed(err)
}

// quoted is the quote still open after part, which began inside quote, 0 for none.
func quoted(quote byte, part []byte) byte {
	for len(part) > 0 {
		if quote != 0 {
			i := bytes.IndexByte(part, quote)
			if i < 0 {
				return quote
			}
			quote, part = 0, part[i+1:]
			continue
		}
		i := bytes.IndexAny(part, `"'`)
		if i < 0 {
			return 0
		}
		quote, part = part[i], part[i+1:]
	}
	return quote
}

// nameEnd is where the name of a tag ends.
func nameEnd(tag []byte) int {
	n := 0
	for n < len(tag) && !space(tag[n]) && tag[n] != '/' && tag[n] != '>' {
		n++
	}
	return n
}

// local is the name of a tag without its prefix.
func local(tag []byte) string {
	n := nameEnd(tag)
	return string(tag[bytes.LastIndexByte(tag[:n], ':')+1 : n])
}

func space(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// location refuses an element with a base or an address of its own.
func (s *addressScan) location(tag []byte) error {
	attrs, err := s.attributes(bytes.TrimSuffix(tag[nameEnd(tag):], []byte("/")))
	if err != nil {
		return err
	}
	for i, a := range attrs {
		if slices.ContainsFunc(attrs[:i], func(b attribute) bool { return a.name == b.name && a.name != "xmlns" }) {
			return invalid(s.file, "an element that names a file has two attributes %s", shown(a.name))
		}
		if a.name != "base" && a.name != "href" {
			continue
		}
		v, err := s.unescape(a.value)
		if err != nil {
			return err
		}
		if a.name == "base" && v != "" || a.name == "href" && strings.Contains(v, "://") {
			return s.foreign(v)
		}
	}
	return nil
}

func (s *addressScan) foreign(address string) error {
	return &ForeignAddress{File: s.file, Address: address}
}

// keepText adds text of a delta's filename, its references resolved where it is no CDATA section.
func (s *addressScan) keepText(text []byte, escaped bool) error {
	if len(s.text)+len(text) > maxScanned {
		return s.tooLong()
	}
	if !escaped || bytes.IndexByte(text, '&') < 0 {
		s.text = append(s.text, text...)
		return nil
	}
	v, err := s.unescape(text)
	s.text = append(s.text, v...)
	return err
}

// attribute is one attribute of a tag: its name without the prefix, and its value as the file writes it.
type attribute struct {
	name  string
	value []byte
}

// attributes reads the attributes of a tag.
func (s *addressScan) attributes(b []byte) ([]attribute, error) {
	var out []attribute
	for {
		b = bytes.TrimLeft(b, " \t\r\n")
		if len(b) == 0 {
			return out, nil
		}
		name, rest, ok := bytes.Cut(b, []byte("="))
		rest = bytes.TrimLeft(rest, " \t\r\n")
		if !ok || len(rest) == 0 || rest[0] != '"' && rest[0] != '\'' {
			return nil, invalid(s.file, "an attribute without a quoted value")
		}
		n := bytes.IndexByte(rest[1:], rest[0])
		if n < 0 {
			return nil, invalid(s.file, "an attribute without a quoted value")
		}
		name = bytes.TrimRight(name, " \t\r\n")
		if len(name) == 0 || bytes.ContainsAny(name, " \t\r\n") {
			return nil, invalid(s.file, "an attribute without a value")
		}
		short := string(name[bytes.LastIndexByte(name, ':')+1:])
		if bytes.HasPrefix(name, []byte("xmlns:")) {
			short = "xmlns" // a declaration, whatever prefix it declares
		}
		out = append(out, attribute{name: short, value: rest[1 : 1+n]})
		b = rest[n+2:]
	}
}

// unescape resolves the references of a value: characters, and the five entities XML defines. Any other entity is refused, since no
// declaration that could define it is read.
func (s *addressScan) unescape(v []byte) (string, error) {
	if bytes.IndexByte(v, '&') < 0 {
		return string(v), nil
	}
	var out strings.Builder
	for {
		i := bytes.IndexByte(v, '&')
		if i < 0 {
			out.Write(v)
			return out.String(), nil
		}
		out.Write(v[:i])
		ref, rest, ok := bytes.Cut(v[i+1:], []byte(";"))
		c, known := reference(string(ref))
		if !ok || !known {
			return "", invalid(s.file, "a reference nothing defines")
		}
		out.WriteRune(c)
		v = rest
	}
}

// reference is the character a reference names, without its '&' and ';'.
func reference(ref string) (rune, bool) {
	if c, ok := map[string]rune{"amp": '&', "lt": '<', "gt": '>', "quot": '"', "apos": '\''}[ref]; ok {
		return c, true
	}
	digits, ok := strings.CutPrefix(ref, "#")
	base := 10
	if hex, x := strings.CutPrefix(digits, "x"); x {
		digits, base = hex, 16
	}
	n, err := strconv.ParseUint(digits, base, 32)
	if !ok || err != nil || n > utf8.MaxRune {
		return 0, false
	}
	return rune(n), true
}

// shown is a value of the file as a refusal names it.
func shown(v string) string {
	if len(v) > 64 {
		v = strings.ToValidUTF8(v[:64], "") + "…"
	}
	return strconv.Quote(v)
}
