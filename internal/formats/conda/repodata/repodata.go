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
	begun   bool
	empty   bool
	closed  bool
	err     error
}

// NewWriter is the writer of a classic index of subdir on w. Nothing reaches w before the first record, or Close.
func NewWriter(w io.Writer, subdir string) *Writer {
	return &Writer{w: w, subdir: subdir, section: condapkg.TarBz2, empty: true}
}

// begin writes what stands before the first record, once.
func (w *Writer) begin() {
	if !w.begun {
		w.begun = true
		w.write(`{"info":{"subdir":`, jsonString(w.subdir), `},"packages":{`)
	}
}

// Add writes the record of file, a compact JSON object (condapkg.Record.ClassicJSON, or a record [Reader] read), into the section of
// t. A .tar.bz2 after a .conda, or a record after Close, is an error of the caller.
func (w *Writer) Add(t condapkg.Type, file string, record []byte) error {
	if w.closed || t == condapkg.TarBz2 && w.section == condapkg.Conda {
		return errors.New("repodata: a .tar.bz2 record after a .conda record, or a record after the end")
	}
	w.begin()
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
	w.begin()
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
	// Unread is why the record does not read, of an entry [Reader.NextAny] returned: it has no Record, and no File where that is what does
	// not read.
	Unread error
}

// Info is what the reader keeps of a classic index's info: the subdir and the base_url of CEP-15.
type Info struct {
	Subdir  string
	BaseURL string
}

// Reader reads a classic repodata.json as a stream (R-CONDA-007, Q-CONDA-32): one record at a time, never the document. It reads at
// most l.StreamBytes of the stream; a member's name is at most 1 KiB, the info at most 64 KiB, a record at most MaxRawRecordBytes as
// written. Members other than info, packages and packages.conda are passed over without being kept. A record is a JSON object, compacted
// on the way (untrusted.CompactJSON), so one that two parsers read differently never leaves the reader.
//
// A record past its bound, one two parsers read differently, one that is no object and one whose file name is past its bound cost only
// themselves: they are left out and counted (Unread, Q-CONDA-36220). The rest is the document's fault: one that is not JSON, wherever, that
// names info, packages or packages.conda twice, or none of whose records reads is Refused; one past l.StreamBytes or nested deeper than
// l.JSONDepth is TooLarge; a failure of the stream passes through.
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
	address *addressScan // set by CheckAddresses, which reads for addresses and yields no record
	unread  Unread
	read    int // the records that read
}

// NewReader returns a reader of the classic index r.
func NewReader(r io.Reader, l untrusted.Limits) *Reader {
	l = untrusted.DefaultLimits().Tighten(l)
	return &Reader{br: bufio.NewReaderSize(untrusted.Limit(r, l.StreamBytes), 64<<10), lim: l, seen: map[string]bool{}}
}

// Info is the document's info as far as it was read: complete once Next returned io.EOF, and as soon as it was passed (conda-index
// writes it first).
func (r *Reader) Info() Info { return r.info }

// CheckAddresses reads the document to its end, in place of Next: an *AddressError where a member of it, at any depth, names a place of its
// own for the files (Q-CONDA-79), a refusal where the document is out of form as Next refuses it. It keeps no record and does not check one
// further than its texts end, so it costs a fraction of Next, and of the records Next leaves out it counts those past a bound and those
// that are no object.
func (r *Reader) CheckAddresses() error {
	r.address = &addressScan{}
	for {
		if _, err := r.Next(); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
	}
}

// addressIn reads the value of the member key for addresses; place and key say where it stands, and seen is told of each piece.
func (r *Reader) addressIn(place, key string, seen func([]byte)) error {
	*r.address = addressScan{text: r.address.text[:0]}
	if condapkg.AddressMember(key) && place == placeMember {
		r.address.member, r.address.value = key, valueNext
	}
	return inPlace(r.scan(func(p []byte) error {
		seen(p)
		return r.address.feed(p)
	}), place, key)
}

// Unread are the records left out so far.
func (r *Reader) Unread() Unread { return r.unread }

// Next returns the next record that reads, or io.EOF after the document's end.
func (r *Reader) Next() (Entry, error) {
	for {
		if e, err := r.NextAny(); err != nil || e.Unread == nil {
			return e, err
		}
	}
}

// NextAny is Next for a caller that goes by the file names: it also returns the records that are left out, with Unread set.
func (r *Reader) NextAny() (Entry, error) {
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
		return r.readInfo(raw)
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
	if r.address == nil {
		return r.skip()
	}
	return r.addressIn(placeMember, key, func([]byte) {})
}

// readInfo reads the info's subdir and base_url by their exact names, as the clients do; an info that two parsers read differently (a
// member named twice, at any depth) is refused.
func (r *Reader) readInfo(raw []byte) error {
	invalid := func(err error) error {
		return untrusted.Refused("the info of the classic index is not an object of strings", errs.WithCause(err))
	}
	raw, err := untrusted.CompactJSON(raw, r.lim)
	if err != nil {
		if e, ok := errs.As(err); ok && untrusted.IsRefused(err) {
			return untrusted.Refused("the info of the classic index: "+e.Detail, errs.WithCause(err))
		}
		return err
	}
	members, err := untrusted.JSONObject(raw, r.lim)
	if err != nil {
		return invalid(err)
	}
	for name, to := range map[string]*string{keySubdir: &r.info.Subdir, keyBaseURL: &r.info.BaseURL} {
		if v, ok := members[name]; ok {
			if err := json.Unmarshal(v, to); err != nil {
				return invalid(err)
			}
		}
	}
	if r.address == nil {
		return nil
	}
	if r.info.BaseURL != "" {
		return &AddressError{Member: keyBaseURL, In: `its member "info"`, Value: r.info.BaseURL}
	}
	return inPlace((&addressScan{}).feed(raw), placeMember, "info")
}

// record reads one member of the open section.
func (r *Reader) record() (Entry, error) {
	e := Entry{Type: r.section}
	var long bool
	var err error
	if e.File, long, err = r.fileName(); err != nil {
		return Entry{}, err
	}
	if r.address != nil {
		e.Unread, err = r.addressRecord(e.File)
	} else {
		e.Record, e.Unread, err = r.recordOf(e.File)
	}
	if err != nil {
		return Entry{}, err
	}
	if long {
		e.Record, e.Unread = nil, errLongName
	}
	if e.Unread != nil {
		r.unread.add(e.Unread)
	} else {
		r.read++
	}
	return e, nil
}

// fileName reads the name of a record's file and its ':'; long is set, and the name empty, for one past maxKeyBytes.
func (r *Reader) fileName() (name string, long bool, err error) {
	if err := r.atName(); err != nil {
		return "", false, err
	}
	raw, long, err := r.valueOrPass(maxKeyBytes)
	if err != nil {
		return "", false, err
	}
	if long {
		return "", true, r.expect(':')
	}
	name, err = r.nameOf(raw)
	return name, false, err
}

// recordOf reads the record of file: unread is why it is left out, err what ends the reading of the document.
func (r *Reader) recordOf(file string) (rec []byte, unread, err error) {
	raw, long, err := r.valueOrPass(MaxRawRecordBytes)
	switch {
	case err != nil:
		return nil, nil, err
	case long:
		return nil, errLongRecord(file), nil
	}
	rec, err = untrusted.CompactJSON(raw, r.lim)
	if err != nil {
		e, ok := errs.As(err)
		switch {
		case !ok:
			return nil, nil, err
		case !json.Valid(raw): // the document is no JSON either
			return nil, nil, untrusted.Refused(fmt.Sprintf("the record of %q in the classic index: %s", shorten(file), e.Detail), errs.WithCause(err))
		}
		return nil, fmt.Errorf("the record of %q does not read: %s", shorten(file), e.Detail), nil
	}
	if rec[0] != '{' {
		return nil, errNoObject(file), nil
	}
	return rec, nil, nil
}

// addressRecord reads the record of file for addresses. It says that a record is left out as far as it can tell without keeping it.
func (r *Reader) addressRecord(file string) (unread, err error) {
	c, err := r.peek()
	if err != nil {
		return nil, err
	}
	size := 0
	err = r.addressIn(placeRecord, file, func(p []byte) { size += len(p) })
	switch {
	case err != nil:
		return nil, err
	case c != '{':
		return errNoObject(file), nil
	case size > MaxRawRecordBytes:
		return errLongRecord(file), nil
	}
	return nil, nil
}

// end reads past the document's '}': only white space may follow.
func (r *Reader) end() error {
	for {
		c, err := r.br.ReadByte()
		if errors.Is(err, io.EOF) {
			if err := r.unread.refusal(r.read); err != nil {
				return err
			}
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
	if err := r.atName(); err != nil {
		return "", err
	}
	raw, err := r.value(maxKeyBytes)
	if err != nil {
		return "", err
	}
	return r.nameOf(raw)
}

// atName is an error where no text begins next.
func (r *Reader) atName() error {
	c, err := r.peek()
	if err == nil && c != '"' {
		err = syntax("a member's name")
	}
	return err
}

// nameOf is the name raw spells, whose ':' it reads.
func (r *Reader) nameOf(raw []byte) (string, error) {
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
	err := r.scan(func(p []byte) error {
		if len(out)+len(p) > max {
			return untrusted.TooLarge(fmt.Sprintf("a value of the classic index is larger than %d bytes", max),
				errs.WithBound(errs.BoundUpstreamEntryBytes, int64(max), int64(len(out)+len(p))))
		}
		out = append(out, p...)
		return nil
	})
	return out, err
}

// valueOrPass is value, but one past max is read to its end, held to JSON's form, and dropped: over is then set.
func (r *Reader) valueOrPass(max int) (out []byte, over bool, err error) {
	var f form
	err = r.scan(func(p []byte) error {
		if !over && len(out)+len(p) <= max {
			out = append(out, p...)
			return nil
		}
		if !over {
			over = true
			if err := f.feed(out); err != nil {
				return err
			}
			out = nil
		}
		return f.feed(p)
	})
	return out, over, err
}

func (r *Reader) skip() error { return r.scan(func([]byte) error { return nil }) }

// scan hands the bytes of the next value to keep, in pieces it must not hold on to: a string, an object or an array with everything
// inside, or a literal up to the byte that ends it. It checks no more of the value than is needed to find its end; what the reader keeps
// is checked by a decoder after.
func (r *Reader) scan(keep func([]byte) error) error {
	c, err := r.peek()
	if err != nil {
		return err
	}
	if c != '"' && c != '{' && c != '[' {
		return r.literal(keep)
	}
	end := valueEnd{maxDepth: r.lim.JSONDepth}
	for {
		if _, err := r.br.Peek(1); err != nil {
			return r.cut(err)
		}
		piece, _ := r.br.Peek(r.br.Buffered())
		n, done, err := end.find(piece)
		if err != nil {
			return err
		}
		if err := keep(piece[:n]); err != nil {
			return err
		}
		_, _ = r.br.Discard(n)
		if done {
			return nil
		}
	}
}

// valueEnd finds the end of a string, an object or an array read in pieces.
type valueEnd struct {
	maxDepth, depth  int
	inString, escape bool
}

// find returns how much of p belongs to the value and whether it ends there.
func (v *valueEnd) find(p []byte) (n int, done bool, err error) {
	for i, c := range p {
		switch {
		case v.escape:
			v.escape = false
		case v.inString:
			switch c {
			case '\\':
				v.escape = true
			case '"':
				v.inString = false
				if v.depth == 0 {
					return i + 1, true, nil
				}
			}
		case c == '"':
			v.inString = true
		case c == '{' || c == '[':
			if v.depth++; v.depth > v.maxDepth {
				return i, false, untrusted.TooLarge(fmt.Sprintf("the classic index is nested deeper than %d levels", v.maxDepth),
					errs.WithBound(errs.BoundUpstreamDocumentDepth, int64(v.maxDepth), int64(v.depth)))
			}
		case c == '}' || c == ']':
			if v.depth--; v.depth == 0 {
				return i + 1, true, nil
			}
		}
	}
	return len(p), false, nil
}

// literal reads a number, true, false or null up to the byte after it.
func (r *Reader) literal(keep func([]byte) error) error {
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
		if err := keep([]byte{c}); err != nil {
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
