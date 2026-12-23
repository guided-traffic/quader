package repodata

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of the streaming reader of a classic index (Q-CONDA-32).
const (
	// MaxRawRecordBytes bounds one record as the document writes it, white space included: an indented record is larger than its
	// compact form, which condapkg.MaxRecordBytes bounds.
	MaxRawRecordBytes = 4 * condapkg.MaxRecordBytes
	// maxKeyBytes bounds a member's name: a file name has at most condapkg.MaxFileNameLen characters, a top-level key fewer.
	maxKeyBytes = 1 << 10
	// maxInfoBytes bounds the info member.
	maxInfoBytes = 64 << 10
)

// Writer writes a classic repodata.json as a stream (R-CONDA-007): no tree of the document is built, the records go out as they are
// added. The document is {"info": {"subdir": …}, "packages": {…}, "packages.conda": {…}, "removed": [], "repodata_version": 1}, its keys
// sorted and compact. Every .tar.bz2 record comes before the first .conda record; the order within a section is the caller's (a local
// adds its rows sorted by file name).
type Writer struct {
	w       io.Writer
	subdir  string
	section condapkg.Type
	empty   bool
	closed  bool
	err     error
}

// NewWriter starts a classic index of subdir on w.
func NewWriter(w io.Writer, subdir string) *Writer {
	cw := &Writer{w: w, subdir: subdir, section: condapkg.TarBz2, empty: true}
	cw.write(`{"info":{"subdir":`, jsonString(subdir), `},"packages":{`)
	return cw
}

// Add writes the record of file, a compact JSON object (condapkg.Record.ClassicJSON, or a record [Reader] read), into the section of
// t. A .tar.bz2 after a .conda, or a record after Close, is an error of the caller.
func (w *Writer) Add(t condapkg.Type, file string, record []byte) error {
	if w.closed || t == condapkg.TarBz2 && w.section == condapkg.Conda {
		return errors.New("repodata: a .tar.bz2 record after a .conda record, or a record after the end")
	}
	if t == condapkg.Conda && w.section == condapkg.TarBz2 {
		w.write(`},"packages.conda":{`)
		w.section, w.empty = condapkg.Conda, true
	}
	if !w.empty {
		w.write(",")
	}
	w.empty = false
	w.write(jsonString(file), ":")
	if w.err == nil {
		_, w.err = w.w.Write(record)
	}
	return w.err
}

// Close ends the document. It does not close the underlying writer.
func (w *Writer) Close() error {
	if w.closed {
		return w.err
	}
	if w.section == condapkg.TarBz2 {
		w.write(`},"packages.conda":{`)
	}
	w.write(`},"removed":[],"repodata_version":1}`)
	w.closed = true
	return w.err
}

func (w *Writer) write(parts ...string) {
	for _, p := range parts {
		if w.err != nil {
			return
		}
		_, w.err = io.WriteString(w.w, p)
	}
}

// jsonString is s as a JSON string, without HTML escapes.
func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return string(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
}

// Entry is one record of a classic index: its section's file type, its file name and the record, compacted.
type Entry struct {
	Type   condapkg.Type
	File   string
	Record []byte
}

// Info is what the reader keeps of a classic index's info: the subdir and the base_url of CEP-15.
type Info struct {
	Subdir  string `json:"subdir"`
	BaseURL string `json:"base_url"`
}

// Reader reads a classic repodata.json as a stream (R-CONDA-007, Q-CONDA-32): one record at a time, never the document. It reads at
// most l.StreamBytes of the stream; a member's name is at most 1 KiB, the info at most 64 KiB, a record at most MaxRawRecordBytes as
// written and nested no deeper than l.JSONDepth. Members other than info, packages and packages.conda are passed over without being
// kept. A record is a JSON object, compacted on the way (untrusted.CompactJSON), so a record that is no valid JSON, or that two parsers
// read differently, never leaves the reader. A document that is not such JSON, or names info, packages or packages.conda twice, is
// Refused; a bound crossed is TooLarge; a failure of the stream passes through.
type Reader struct {
	br      *bufio.Reader
	lim     untrusted.Limits
	info    Info
	seen    map[string]bool
	section condapkg.Type
	inSec   bool
	first   bool // no member read yet in the open object
	started bool
	done    bool
}

// NewReader returns a reader of the classic index r.
func NewReader(r io.Reader, l untrusted.Limits) *Reader {
	l = untrusted.DefaultLimits().Tighten(l)
	return &Reader{br: bufio.NewReaderSize(untrusted.Limit(r, l.StreamBytes), 64<<10), lim: l, seen: map[string]bool{}}
}

// Info is the document's info as far as it was read: complete once Next returned io.EOF, and as soon as it was passed (conda-index
// writes it first).
func (r *Reader) Info() Info { return r.info }

// InfoRead reports whether the document's info has been read: a remote reads a stored index no further than its info (R-CONDA-013).
func (r *Reader) InfoRead() bool { return r.seen["info"] }

// Next returns the next record, or io.EOF after the document's end.
func (r *Reader) Next() (Entry, error) {
	if r.done {
		return Entry{}, io.EOF
	}
	if !r.started {
		if err := r.expect('{'); err != nil {
			return Entry{}, err
		}
		r.started, r.first = true, true
	}
	for {
		more, err := r.member()
		if err != nil {
			return Entry{}, err
		}
		if !more {
			if r.inSec {
				r.inSec, r.first = false, false
				continue
			}
			return Entry{}, r.end()
		}
		if r.inSec {
			return r.record()
		}
		if err := r.topMember(); err != nil {
			return Entry{}, err
		}
	}
}

// member reads up to the next member of the open object: false at its '}', which it consumes.
func (r *Reader) member() (bool, error) {
	c, err := r.peek()
	if err != nil {
		return false, err
	}
	if c == '}' {
		_, _ = r.br.ReadByte()
		return false, nil
	}
	if !r.first {
		if err := r.expect(','); err != nil {
			return false, err
		}
	}
	r.first = false
	return true, nil
}

// topMember reads one member of the document: info is kept, a section is opened, anything else passed over.
func (r *Reader) topMember() error {
	key, err := r.key()
	if err != nil {
		return err
	}
	if key == "info" || key == keyPackages || key == keyPackagesConda {
		if r.seen[key] {
			return untrusted.Refused(fmt.Sprintf("the classic index names %q twice", key))
		}
		r.seen[key] = true
	}
	switch key {
	case "info":
		raw, err := r.value(maxInfoBytes)
		if err != nil {
			return err
		}
		if err := untrusted.UnmarshalJSON(raw, r.lim, &r.info); err != nil {
			return untrusted.Refused("the info of the classic index is not an object of strings", errs.WithCause(err))
		}
		return nil
	case keyPackages, keyPackagesConda:
		if err := r.expect('{'); err != nil {
			return err
		}
		r.section, r.inSec, r.first = condapkg.TarBz2, true, true
		if key == keyPackagesConda {
			r.section = condapkg.Conda
		}
		return nil
	}
	return r.skip()
}

// record reads one member of the open section.
func (r *Reader) record() (Entry, error) {
	file, err := r.key()
	if err != nil {
		return Entry{}, err
	}
	raw, err := r.value(MaxRawRecordBytes)
	if err != nil {
		return Entry{}, err
	}
	rec, err := untrusted.CompactJSON(raw, r.lim)
	if err != nil {
		if e, ok := errs.As(err); ok && untrusted.IsRefused(err) {
			return Entry{}, untrusted.Refused(fmt.Sprintf("the record of %q in the classic index: %s", file, e.Detail), errs.WithCause(err))
		}
		return Entry{}, err
	}
	if rec[0] != '{' {
		return Entry{}, untrusted.Refused(fmt.Sprintf("the record of %q in the classic index is not a JSON object", file))
	}
	return Entry{Type: r.section, File: file, Record: rec}, nil
}

// end reads past the document's '}': only white space may follow.
func (r *Reader) end() error {
	for {
		c, err := r.br.ReadByte()
		if errors.Is(err, io.EOF) {
			r.done = true
			return io.EOF
		}
		if err != nil {
			return err
		}
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			return untrusted.Refused("the classic index holds data after its end")
		}
	}
}

// key reads a member's name and its ':'.
func (r *Reader) key() (string, error) {
	c, err := r.peek()
	if err != nil {
		return "", err
	}
	if c != '"' {
		return "", syntax("a member's name")
	}
	raw, err := r.value(maxKeyBytes)
	if err != nil {
		return "", err
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", syntax("a member's name")
	}
	return s, r.expect(':')
}

// peek returns the next byte that is not white space, without reading it.
func (r *Reader) peek() (byte, error) {
	for {
		c, err := r.br.ReadByte()
		if err != nil {
			return 0, r.cut(err)
		}
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		}
		return c, r.br.UnreadByte()
	}
}

// cut is the error of a read inside the document: its end there is a document cut short.
func (r *Reader) cut(err error) error {
	if errors.Is(err, io.EOF) {
		return untrusted.Refused("the classic index ends inside the document")
	}
	return err
}

func (r *Reader) expect(want byte) error {
	c, err := r.peek()
	if err != nil {
		return err
	}
	if c != want {
		return syntax(fmt.Sprintf("%q", want))
	}
	_, _ = r.br.ReadByte()
	return nil
}

// value reads the next value's bytes, at most max of them; skip passes over a value of any size. Both hold its nesting to the bound.
func (r *Reader) value(max int) ([]byte, error) {
	var out []byte
	err := r.scan(func(c byte) error {
		if len(out) == max {
			return untrusted.TooLarge(fmt.Sprintf("a value of the classic index is larger than %d bytes", max))
		}
		out = append(out, c)
		return nil
	})
	return out, err
}

func (r *Reader) skip() error { return r.scan(func(byte) error { return nil }) }

// scan hands each byte of the next value to keep: a string, an object or an array with everything inside, or a literal up to the byte
// that ends it. It checks no more of the value than is needed to find its end; what the reader keeps is checked by a decoder after.
func (r *Reader) scan(keep func(byte) error) error {
	c, err := r.peek()
	if err != nil {
		return err
	}
	if c != '"' && c != '{' && c != '[' {
		return r.literal(keep)
	}
	depth, inString := 0, false
	for {
		c, err := r.br.ReadByte()
		if err != nil {
			return r.cut(err)
		}
		if err := keep(c); err != nil {
			return err
		}
		switch {
		case inString && c == '\\':
			c, err = r.br.ReadByte()
			if err != nil {
				return r.cut(err)
			}
			if err := keep(c); err != nil {
				return err
			}
		case inString:
			inString = c != '"'
		case c == '"':
			inString = true
		case c == '{' || c == '[':
			if depth++; depth > r.lim.JSONDepth {
				return untrusted.TooLarge(fmt.Sprintf("the classic index is nested deeper than %d levels", r.lim.JSONDepth))
			}
		case c == '}' || c == ']':
			depth--
		}
		if depth == 0 && !inString {
			return nil
		}
	}
}

// literal reads a number, true, false or null up to the byte after it.
func (r *Reader) literal(keep func(byte) error) error {
	n := 0
	for ; ; n++ {
		c, err := r.br.ReadByte()
		if err != nil {
			return r.cut(err)
		}
		if !literalByte(c) {
			if n == 0 {
				return syntax("a value")
			}
			return r.br.UnreadByte()
		}
		if err := keep(c); err != nil {
			return err
		}
	}
}

// literalByte is whether c may stand in a number, true, false or null.
func literalByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c == '-' || c == '+' || c == '.' || c == 'E'
}

func syntax(want string) error {
	return untrusted.Refused(fmt.Sprintf("the classic index is not valid JSON: %s expected", want))
}
