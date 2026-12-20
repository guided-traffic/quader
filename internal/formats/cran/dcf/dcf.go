// Package dcf reads and writes R's Debian Control File format as R 4.6.2's read.dcf reads it (src/main/dcf.c; formats/cran.md R-CRAN-004,
// R-CRAN-005, Q-CRAN-3, Q-CRAN-38): a package's DESCRIPTION and the records of a PACKAGES index. It is a leaf: the standard library alone.
//
// The reader takes R's rules: a field name is everything before the first ':' of a line that does not start with a space, a tab or '#';
// names are case-sensitive; a line that starts with '#' is a comment wherever it stands; a line that starts with a space or a tab
// continues the field before it; a line of spaces and tabs ends a record; CR and CRLF end a line as R's text connections map them. A
// value is folded as R folds it (each line without its leading and trailing blanks, " ." an empty line before the next line) unless its
// field is one the caller keeps white, as tools:::.read_description keeps those of [DescriptionKeepWhite].
//
// Where R would read an input in a way a renderer could not say back, the reader refuses it with the field and the line (Q-CRAN-3,
// Q-CRAN-38): a field repeated (R keeps the last), a name that is not printable ASCII or holds ':', a line of " ." that ends a field (R
// carries it into the next field), a control character other than a tab. It holds the bounds of R-DEB-034 per record, 512 fields and
// 1 MiB a field, and R-CRAN-004's 1 MiB for a whole DESCRIPTION; the size of an index and its number of records are the caller's to bound.
package dcf

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// The bounds of a record (R-DEB-034, R-CRAN-004).
const (
	MaxFields     = 512
	MaxFieldBytes = 1 << 20
	// MaxDescriptionBytes bounds the input of [Parse], a DESCRIPTION in all (R-CRAN-004).
	MaxDescriptionBytes = 1 << 20
	// MaxNameBytes bounds a field name: R's longest names (Config/<package>/<key>) are a few dozen bytes (Q-CRAN-38).
	MaxNameBytes = 128
)

// maxLine bounds one physical line: a field of at most 1 MiB, its name and a little more.
const maxLine = MaxFieldBytes + MaxNameBytes + 64

// DescriptionKeepWhite returns the fields R 4.6.2's tools:::.read_description reads without folding (.keep_white_description_fields):
// the reading of a package's DESCRIPTION.
func DescriptionKeepWhite() []string {
	return []string{"Description", "Authors@R", "Author", "Built", "Packaged"}
}

// Field is one field of a record: its name as written and its value as R reads it, lines joined by "\n".
type Field struct {
	Name  string
	Value string
}

// Record is the fields of one record in their order; no name appears twice.
type Record struct {
	Fields []Field
}

// Get returns the value of the field of that name, compared as R compares names: case-sensitively.
func (r Record) Get(name string) (string, bool) {
	for _, f := range r.Fields {
		if f.Name == name {
			return f.Value, true
		}
	}
	return "", false
}

// Value returns the value of the field of that name, "" when there is none.
func (r Record) Value(name string) string {
	v, _ := r.Get(name)
	return v
}

// Error is an input the reader refuses or a record the renderer refuses. Line is the physical line it concerns, counted from 1, and 0
// for a record handed to the renderer; Field the field's name, "" for the record as a whole.
type Error struct {
	Line   int
	Field  string
	Reason string
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("dcf: ")
	if e.Line > 0 {
		b.WriteString("line " + strconv.Itoa(e.Line) + ": ")
	}
	if e.Field != "" {
		b.WriteString("field " + e.Field + ": ")
	}
	b.WriteString(e.Reason)
	return b.String()
}

// Options are the reader's choices, R's arguments of read.dcf.
type Options struct {
	// KeepWhite names the fields read without folding (R's keep.white): the first line after the colon and its blanks, then every
	// continuation line whole, " ." an empty line. Nil folds every field, as R reads an index.
	KeepWhite []string
}

// Reader reads the records of a DCF document one after the other.
type Reader struct {
	br   *bufio.Reader
	keep map[string]bool
	line int
}

// NewReader returns a reader of records.
func NewReader(r io.Reader, opts Options) *Reader {
	keep := make(map[string]bool, len(opts.KeepWhite))
	for _, n := range opts.KeepWhite {
		keep[n] = true
	}
	return &Reader{br: bufio.NewReaderSize(&crReader{r: r}, 64<<10), keep: keep}
}

// Parse reads the one record of a DESCRIPTION: blank lines and comments around it are allowed; no record or a second one is refused, as
// tools:::.read_description refuses a DESCRIPTION that "contains a blank line".
func Parse(data []byte, opts Options) (Record, error) {
	if len(data) > MaxDescriptionBytes {
		return Record{}, &Error{Reason: "the file is longer than 1 MiB"}
	}
	r := NewReader(bytes.NewReader(data), opts)
	rec, err := r.Next()
	if errors.Is(err, io.EOF) {
		return Record{}, &Error{Reason: "the file holds no field"}
	}
	if err != nil {
		return Record{}, err
	}
	if _, err := r.Next(); !errors.Is(err, io.EOF) {
		if err != nil {
			return Record{}, err
		}
		return Record{}, &Error{Line: r.line, Reason: "the file holds more than one record (a blank line ends a record)"}
	}
	return rec, nil
}

// readLine returns the next physical line without its end; io.EOF at the end of the input, a last line without an end first.
func (r *Reader) readLine() (string, error) {
	var buf []byte
	for {
		part, err := r.br.ReadSlice('\n')
		buf = append(buf, part...)
		if len(buf) > maxLine {
			return "", &Error{Line: r.line + 1, Reason: "a line is longer than 1 MiB"}
		}
		switch {
		case err == nil:
			r.line++
			return string(buf[:len(buf)-1]), nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if len(buf) == 0 {
				return "", io.EOF
			}
			r.line++
			return string(buf), nil
		default:
			return "", err
		}
	}
}

// state is the record being read.
type state struct {
	rec     Record
	seen    map[string]bool
	cur     int    // the field continuation lines join, -1 before the first
	val     []byte // cur's value so far, set on the field when it ends: one copy per field, not one per line
	fold    bool   // whether cur is folded
	blanks  int    // escaped blank lines of a folded field not yet joined
	blankAt int    // the line of an escaped blank line that is the field's last so far, 0 when there is none
}

// Next returns the next record, io.EOF after the last one. Any other error is an *Error or an error of the input.
func (r *Reader) Next() (Record, error) {
	s := state{seen: map[string]bool{}, cur: -1}
	for {
		l, err := r.readLine()
		if errors.Is(err, io.EOF) {
			if len(s.rec.Fields) == 0 {
				return Record{}, io.EOF
			}
			return s.finish()
		}
		if err != nil {
			return Record{}, err
		}
		if blank(l) {
			if len(s.rec.Fields) == 0 {
				continue // R skips the blank lines before a record and after one
			}
			return s.finish()
		}
		if l[0] == '#' {
			continue // a comment, wherever it stands, as R reads it
		}
		if err := r.take(&s, l); err != nil {
			return Record{}, err
		}
	}
}

// take adds one line that is neither blank nor a comment to the record.
func (r *Reader) take(s *state, l string) error {
	if l[0] == ' ' || l[0] == '\t' {
		return r.continuation(s, l)
	}
	if err := s.endField(); err != nil {
		return err
	}
	i := strings.IndexByte(l, ':')
	if i <= 0 {
		return &Error{Line: r.line, Reason: "a line is neither a field nor a continuation line"}
	}
	name := l[:i]
	if why := nameProblem(name); why != "" {
		return &Error{Line: r.line, Field: shorten(name), Reason: why}
	}
	if s.seen[name] {
		return &Error{Line: r.line, Field: name, Reason: "the field appears more than once"}
	}
	if len(s.rec.Fields) >= MaxFields {
		return &Error{Line: r.line, Reason: "a record has more than 512 fields"}
	}
	s.seen[name] = true
	value := strings.TrimLeft(l[i+1:], " \t")
	if why := controlProblem(value); why != "" {
		return &Error{Line: r.line, Field: name, Reason: why}
	}
	s.fold = !r.keep[name]
	if s.fold {
		value = strings.TrimRight(value, " \t")
	}
	if len(value) > MaxFieldBytes {
		return &Error{Line: r.line, Field: name, Reason: "the field is longer than 1 MiB"}
	}
	s.rec.Fields = append(s.rec.Fields, Field{Name: name})
	s.cur, s.val = len(s.rec.Fields)-1, append(s.val[:0], value...)
	return nil
}

// continuation joins a continuation line to the current field as dcf.c joins it.
func (r *Reader) continuation(s *state, l string) error {
	if s.cur < 0 {
		return &Error{Line: r.line, Reason: "a continuation line starts a record"}
	}
	name := s.rec.Fields[s.cur].Name
	if why := controlProblem(l); why != "" {
		return &Error{Line: r.line, Field: name, Reason: why}
	}
	switch {
	case escapedBlank(l):
		s.blankAt = r.line
		if s.fold {
			s.blanks++ // joined before the next line of the field, as dcf.c defers it
			return nil
		}
		s.val = append(s.val, '\n')
	case !s.fold:
		s.blankAt = 0
		s.val = append(append(s.val, '\n'), l...)
	default:
		s.blankAt = 0
		if len(s.val) > 0 {
			s.val = append(s.val, '\n')
		}
		for ; s.blanks > 0; s.blanks-- {
			s.val = append(s.val, '\n')
		}
		s.val = append(s.val, strings.TrimRight(strings.TrimLeft(l, " \t"), " \t")...)
	}
	if len(s.val) > MaxFieldBytes {
		return &Error{Line: r.line, Field: name, Reason: "the field is longer than 1 MiB"}
	}
	return nil
}

// endField refuses a field whose last line is " .": folded, R would carry the empty line into the next field's continuation; kept
// white, the value would end with a line break no renderer writes back.
func (s *state) endField() error {
	if s.cur < 0 {
		return nil
	}
	if s.blankAt != 0 {
		return &Error{Line: s.blankAt, Field: s.rec.Fields[s.cur].Name, Reason: "the field ends with an empty line (\" .\")"}
	}
	s.rec.Fields[s.cur].Value = string(s.val)
	return nil
}

func (s *state) finish() (Record, error) {
	if err := s.endField(); err != nil {
		return Record{}, err
	}
	return s.rec, nil
}

// blank reports a line R reads as blank: empty or spaces and tabs alone (dcf.c's "^[ \t]*$").
func blank(l string) bool {
	return strings.Trim(l, " \t") == ""
}

// escapedBlank reports a continuation line R reads as an empty line of the value: blanks, a dot and blanks (dcf.c's eblankline; the
// other white space its pattern names is a control character the reader refuses before).
func escapedBlank(l string) bool {
	t := strings.TrimLeft(l, " \t")
	return len(t) < len(l) && strings.TrimRight(t, " \t") == "."
}

// nameProblem says why a field name is refused, "" when it is accepted: 1 to 128 bytes of printable ASCII without ':', not starting
// with '#' (Q-CRAN-38). R takes any bytes before the first ':'.
func nameProblem(name string) string {
	if name == "" || len(name) > MaxNameBytes {
		return "the field name is empty or longer than 128 bytes"
	}
	if name[0] == '#' {
		return "the field name starts with '#', which starts a comment"
	}
	for i := 0; i < len(name); i++ {
		if c := name[i]; c <= ' ' || c >= 0x7f || c == ':' {
			return "the field name holds white space, a control character, ':' or a byte outside ASCII"
		}
	}
	return ""
}

// controlProblem says why a line of a value is refused: a control character other than a tab. The bytes are not decoded here: a
// DESCRIPTION's Encoding names how (R-CRAN-004), and [Record.Check] holds a value to UTF-8 before it is rendered.
func controlProblem(v string) string {
	for i := 0; i < len(v); i++ {
		if c := v[i]; (c < 0x20 && c != '\t') || c == 0x7f {
			return fmt.Sprintf("the value holds the control character U+%04X", c)
		}
	}
	return ""
}

func shorten(s string) string {
	if len(s) > 32 {
		return s[:32] + "..."
	}
	return s
}

// crReader maps line ends as R's text connections do (Rconn_fgetc of src/main/connections.c): CRLF and a lone CR are a line feed, and a
// CR right after a CR is a second line feed whatever follows it.
type crReader struct {
	r    io.Reader
	cr   bool // the last byte read was a CR not yet written
	eof  bool
	err  error // the input's error, returned once the bytes before it are
	in   []byte
	out  []byte // mapped bytes not yet returned
	next int
}

func (c *crReader) Read(p []byte) (int, error) {
	for c.next == len(c.out) {
		if c.err != nil {
			return 0, c.err
		}
		if c.eof {
			if !c.cr {
				return 0, io.EOF
			}
			c.cr = false
			c.out, c.next = append(c.out[:0], '\n'), 0
			break
		}
		if c.in == nil {
			c.in = make([]byte, 32<<10)
		}
		k, err := c.r.Read(c.in)
		c.out, c.next = c.mapped(c.out[:0], c.in[:k]), 0
		switch {
		case errors.Is(err, io.EOF):
			c.eof = true
		case err != nil:
			c.err = err
		}
	}
	n := copy(p, c.out[c.next:])
	c.next += n
	return n, nil
}

// mapped appends the mapping of in to out.
func (c *crReader) mapped(out, in []byte) []byte {
	for _, b := range in {
		if c.cr {
			c.cr = false
			out = append(out, '\n')
			switch b {
			case '\n':
				continue
			case '\r':
				out = append(out, '\n')
				continue
			}
		}
		if b == '\r' {
			c.cr = true
			continue
		}
		out = append(out, b)
	}
	return out
}
