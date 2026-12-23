package dcf

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// The renderer writes a record so that R's read.dcf, reading it as it reads an index (every field folded), gives back every field as
// given, and the reader of this package with [Options] of nil does the same (R-CRAN-005, Q-CRAN-38). A value's line breaks become
// continuation lines of one leading space, an empty line " .". What would not read back is refused, never written: no index Quader
// serves holds a field or a record a DESCRIPTION's bytes added (R-DEB-034, "index injection").

// Check reports why the record would not read back, nil when it would: 1 to 512 fields, each name of the reader's rule and once, each
// value at most 1 MiB of UTF-8 without a control character but a line feed or a tab, no line of it starting or ending with a blank (R
// folds them away), no line after the first a lone "." (R reads an empty line), no line break at its end (R drops an empty last line).
func (r Record) Check() error {
	if len(r.Fields) == 0 {
		return &Error{Reason: "a record has no field"}
	}
	if len(r.Fields) > MaxFields {
		return &Error{Reason: "a record has more than 512 fields"}
	}
	seen := make(map[string]bool, len(r.Fields))
	for _, f := range r.Fields {
		if why := nameProblem(f.Name); why != "" {
			return &Error{Field: shorten(f.Name), Reason: why}
		}
		if seen[f.Name] {
			return &Error{Field: f.Name, Reason: "the field appears more than once"}
		}
		seen[f.Name] = true
		if why := valueProblem(f.Value); why != "" {
			return &Error{Field: f.Name, Reason: why}
		}
	}
	return nil
}

// valueProblem says why a value would not read back, "" when it would.
func valueProblem(v string) string {
	if len(v) > MaxFieldBytes {
		return "the field is longer than 1 MiB"
	}
	if !utf8.ValidString(v) {
		return "the value is not valid UTF-8"
	}
	for _, c := range v {
		if (c < 0x20 && c != '\n' && c != '\t') || c == 0x7f || (c >= 0x80 && c < 0xa0) {
			return fmt.Sprintf("the value holds the control character U+%04X", c)
		}
	}
	if strings.HasSuffix(v, "\n") {
		return "the value ends with a line break, which R does not read back"
	}
	n := 0
	for l := range strings.SplitSeq(v, "\n") {
		n++
		if l == "" {
			continue
		}
		if strings.Trim(l, " \t") != l {
			return "a line of the value starts or ends with white space"
		}
		if n > 1 && l == "." {
			return "a line of the value is a lone dot, which R reads as an empty line"
		}
	}
	return ""
}

// Append appends the record to dst after [Record.Check]: "Name: first line", each further line after one space, an empty line as " .",
// each line ended by "\n". After an empty first line one " ." more: R joins the first continuation line to an empty value without a
// line break. No blank line follows the record; [Writer] separates records.
func (r Record) Append(dst []byte) ([]byte, error) {
	if err := r.Check(); err != nil {
		return dst, err
	}
	for _, f := range r.Fields {
		first, rest, more := strings.Cut(f.Value, "\n")
		dst = append(dst, f.Name...)
		dst = append(dst, ':')
		if first != "" {
			dst = append(dst, ' ')
			dst = append(dst, first...)
		}
		dst = append(dst, '\n')
		if first == "" && more {
			dst = append(dst, " .\n"...)
		}
		for more {
			var l string
			l, rest, more = strings.Cut(rest, "\n")
			if l == "" {
				l = "."
			}
			dst = append(dst, ' ')
			dst = append(dst, l...)
			dst = append(dst, '\n')
		}
	}
	return dst, nil
}

// Bytes renders the one record, as for a DESCRIPTION.
func (r Record) Bytes() ([]byte, error) {
	return r.Append(nil)
}

// Writer writes records to a stream, a blank line between two, as an index holds them.
type Writer struct {
	w   io.Writer
	n   int
	buf []byte
}

// NewWriter returns a writer of records to w.
func NewWriter(w io.Writer) *Writer {
	return &Writer{w: w}
}

// Write writes one record; a record [Record.Check] refuses is not written, and the stream stays as it was.
func (w *Writer) Write(r Record) error {
	buf := w.buf[:0]
	if w.n > 0 {
		buf = append(buf, '\n')
	}
	buf, err := r.Append(buf)
	if err != nil {
		return err
	}
	w.buf = buf
	if _, err := w.w.Write(buf); err != nil {
		return err
	}
	w.n++
	return nil
}

// Records returns how many records were written.
func (w *Writer) Records() int {
	return w.n
}
