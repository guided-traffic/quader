// Package archetypes reads and writes a Maven repository's archetype-catalog.xml (formats/maven.md R-MVN-4900), the list Maven's
// archetype plugin offers a project from. Both sides stream: a public repository's catalogue holds tens of thousands of entries, so no
// reader and no writer holds one whole.
//
// It is a leaf: it imports the untrusted readers and the standard library only.
package archetypes

import (
	"bufio"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Name is the catalogue's file name at a repository's root.
const Name = "archetype-catalog.xml"

// The bounds of a catalogue that is read (R-MVN-4900). A copy of Maven Central's of 2025-08-16 has 17,027,376 bytes and 69,346 entries,
// the largest of 1,076 bytes.
const (
	MaxBytes      = 128 << 20
	MaxEntries    = 1_000_000
	MaxEntryBytes = 16 << 10
)

// ErrNotCatalogue is under the error of a well-formed document whose root is not a catalogue's.
var ErrNotCatalogue = errors.New("the document is no archetype catalogue")

// Entry is one version of an archetype: the four elements that are read and written, whatever else an entry carries.
type Entry struct {
	GroupID, ArtifactID, Version string
	Description                  string
}

// Limits bound a read; a zero field is the package's bound.
type Limits struct {
	Bytes      int64
	Entries    int
	EntryBytes int
}

func (l Limits) effective() Limits {
	if l.Bytes <= 0 {
		l.Bytes = MaxBytes
	}
	if l.Entries <= 0 {
		l.Entries = MaxEntries
	}
	if l.EntryBytes <= 0 {
		l.EntryBytes = MaxEntryBytes
	}
	return l
}

// The elements of a catalogue, by their local names: a root with the catalogue's namespace and one without read alike.
const (
	elemCatalogue = "archetype-catalog"
	elemList      = "archetypes"
	elemEntry     = "archetype"
)

// Read hands the entries of the catalogue in r to emit, in the document's order, each with the space around its values cut. It holds the
// rules untrusted.CheckXML has for a document in memory: no declaration, no element nested deeper than its bound, UTF-8 (or US-ASCII that is),
// well-formed. What it refuses: a document of more bytes or entries than l, an entry or any other single piece of markup or text of more than
// l.EntryBytes, a document whose root is not a catalogue's. An error of emit ends the read and is returned as it is.
func Read(ctx context.Context, r io.Reader, l Limits, emit func(Entry) error) error {
	l = l.effective()
	in := &guard{r: bufio.NewReaderSize(r, 64<<10), left: l.Bytes, l: l}
	in.mark()
	dec := xml.NewDecoder(in)
	dec.CharsetReader = in.charset
	p := parser{ctx: ctx, l: l, depth: untrusted.DefaultLimits().XMLDepth, emit: emit}
	for {
		tok, err := dec.Token()
		switch {
		case errors.Is(err, io.EOF):
			if !p.root {
				return untrusted.Refused("the document is empty")
			}
			return nil
		case in.err != nil:
			return in.err
		case err != nil:
			return untrusted.Refused("the document is not well-formed XML", errs.WithCause(err))
		}
		if err := p.token(tok); err != nil {
			return err
		}
		if !p.inEntry {
			in.mark() // the bound counts one entry, or one piece of markup outside an entry
		}
	}
}

// parser follows the path of open elements down to an entry's fields.
type parser struct {
	ctx     context.Context
	l       Limits
	depth   int
	emit    func(Entry) error
	open    []string
	root    bool
	inEntry bool
	entry   Entry
	text    *strings.Builder // the field that is open, nil for none
	entries int
}

func (p *parser) token(tok xml.Token) error {
	switch t := tok.(type) {
	case xml.Directive:
		return untrusted.Refused("the document holds a declaration; a document type declaration is not accepted")
	case xml.StartElement:
		return p.start(t.Name.Local)
	case xml.EndElement:
		return p.end(t.Name.Local)
	case xml.CharData:
		if p.text != nil && len(p.open) == 4 {
			p.text.Write(t)
		}
	}
	return nil
}

func (p *parser) start(name string) error {
	p.open = append(p.open, name)
	switch n := len(p.open); {
	case n > p.depth:
		return untrusted.TooLarge(fmt.Sprintf("the document is nested deeper than %d elements", p.depth),
			errs.WithBound(errs.BoundUpstreamDocumentDepth, int64(p.depth), int64(n)))
	case n == 1:
		if name != elemCatalogue || p.root {
			return fmt.Errorf("%w: its root is <%s>", ErrNotCatalogue, name)
		}
		p.root = true
	case n == 3 && name == elemEntry && p.open[1] == elemList:
		if p.entries++; p.entries > p.l.Entries {
			return untrusted.TooLarge(fmt.Sprintf("the catalogue has more than %d entries", p.l.Entries),
				errs.WithBound(errs.BoundUpstreamListEntries, int64(p.l.Entries), int64(p.entries)))
		}
		if p.entries%1024 == 0 && p.ctx.Err() != nil {
			return p.ctx.Err()
		}
		p.inEntry, p.entry = true, Entry{}
	case n == 4 && p.inEntry && p.field(name) != nil:
		p.text = &strings.Builder{}
	}
	return nil
}

func (p *parser) end(name string) error {
	n := len(p.open)
	p.open = p.open[:n-1]
	switch {
	case n == 4 && p.text != nil:
		*p.field(name) = strings.TrimSpace(p.text.String())
		p.text = nil
	case n == 3 && p.inEntry:
		p.inEntry = false
		return p.emit(p.entry)
	}
	return nil
}

// field is the entry's field an element names, nil for an element that is not read.
func (p *parser) field(name string) *string {
	switch name {
	case "groupId":
		return &p.entry.GroupID
	case "artifactId":
		return &p.entry.ArtifactID
	case "version":
		return &p.entry.Version
	case "description":
		return &p.entry.Description
	}
	return nil
}

// guard counts the bytes the decoder takes: in all, and since the last mark. The decoder keeps a piece of markup or text until it ends, so
// the second count is what bounds its memory.
type guard struct {
	r     *bufio.Reader
	l     Limits
	left  int64
	piece int
	ascii bool
	err   error
}

func (g *guard) mark() { g.piece = g.l.EntryBytes }

func (g *guard) ReadByte() (byte, error) {
	if g.err != nil {
		return 0, g.err
	}
	b, err := g.r.ReadByte()
	switch {
	case errors.Is(err, io.EOF):
		return 0, err // the decoder says whether the document ends where it may
	case err != nil:
		g.err = err
	case g.left == 0:
		g.err = untrusted.TooLarge(fmt.Sprintf("the catalogue is larger than %d bytes", g.l.Bytes),
			errs.WithBound(errs.BoundUpstreamDocumentBytes, g.l.Bytes, g.l.Bytes+1))
	case g.piece == 0:
		g.err = untrusted.TooLarge(fmt.Sprintf("an entry of the catalogue is larger than %d bytes", g.l.EntryBytes),
			errs.WithBound(errs.BoundUpstreamDocumentBytes, int64(g.l.EntryBytes), int64(g.l.EntryBytes)+1))
	case g.ascii && b >= 0x80:
		g.err = untrusted.Refused("the document is not UTF-8")
	}
	if g.err != nil {
		return 0, g.err
	}
	g.left--
	g.piece--
	return b, nil
}

// Read is there for the decoder, which takes an [io.Reader] and reads it byte by byte where it is an [io.ByteReader].
func (g *guard) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b, err := g.ReadByte()
	if err != nil {
		return 0, err
	}
	p[0] = b
	return 1, nil
}

// charset takes a document declared US-ASCII as it is, held to that; the decoder reads UTF-8 without asking.
func (g *guard) charset(label string, _ io.Reader) (io.Reader, error) {
	if !untrusted.ASCIILabel(label) {
		g.err = untrusted.Refused("the document is not UTF-8")
		return nil, g.err
	}
	g.ascii = true
	return g, nil
}

// Writer writes a catalogue in the form Maven Central's has: one <archetype> per entry with its coordinates and, where it has one, its
// description, two spaces of indent, no namespace. The same entries give the same bytes.
type Writer struct {
	w io.Writer
	// Entries counts what was written.
	Entries int
	buf     []byte
}

// NewWriter returns a writer to w; the document starts with the first entry, or with Close.
func NewWriter(w io.Writer) *Writer {
	return &Writer{w: w, buf: []byte("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<archetype-catalog>\n  <archetypes>\n")}
}

// Write adds an entry. The caller has checked its coordinates; a character no XML document can carry becomes U+FFFD.
func (w *Writer) Write(e Entry) error {
	w.buf = append(w.buf, "    <archetype>\n"...)
	w.element("groupId", e.GroupID)
	w.element("artifactId", e.ArtifactID)
	w.element("version", e.Version)
	if e.Description != "" {
		w.element("description", e.Description)
	}
	w.buf = append(w.buf, "    </archetype>\n"...)
	w.Entries++
	return w.flush()
}

// Close ends the document; it does not close the writer beneath.
func (w *Writer) Close() error {
	w.buf = append(w.buf, "  </archetypes>\n</archetype-catalog>\n"...)
	return w.flush()
}

func (w *Writer) flush() error {
	_, err := w.w.Write(w.buf)
	w.buf = w.buf[:0]
	return err
}

func (w *Writer) element(name, text string) {
	w.buf = append(append(append(w.buf, "      <"...), name...), '>')
	w.buf = appendText(w.buf, text)
	w.buf = append(append(append(w.buf, "</"...), name...), ">\n"...)
}

func appendText(b []byte, s string) []byte {
	for _, r := range s {
		switch {
		case r == '&':
			b = append(b, "&amp;"...)
		case r == '<':
			b = append(b, "&lt;"...)
		case r == '>':
			b = append(b, "&gt;"...)
		case r < 0x20 && r != '\t' && r != '\n' || r == 0xFFFE || r == 0xFFFF:
			b = append(b, "\uFFFD"...)
		default:
			b = append(b, string(r)...)
		}
	}
	return b
}
