package repodata

import (
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Unread are the records of a classic index a reader left out, each alone, because they do not read (Q-CONDA-36220): how many, and why the
// first.
type Unread struct {
	Count int
	First error
}

func (u *Unread) add(why error) {
	if u.Count == 0 {
		u.First = why
	}
	u.Count++
}

// refusal is the error of an index that has records and of which none was read: it is no index of packages. read is how many were.
func (u *Unread) refusal(read int) error {
	if u.Count == 0 || read > 0 {
		return nil
	}
	return untrusted.Refused(fmt.Sprintf("none of the %d records of the classic index reads, the first because %s", u.Count, u.First))
}

// The faults of a single record.
var errLongName = fmt.Errorf("the file name of a record is larger than %d bytes", maxKeyBytes)

func errLongRecord(file string) error {
	return fmt.Errorf("the record of %q is larger than %d bytes", shorten(file), MaxRawRecordBytes)
}

func errNoObject(file string) error {
	return fmt.Errorf("the record of %q is not a JSON object", shorten(file))
}

// form holds a JSON value fed in pieces of any size to JSON's grammar of objects, arrays and commas and keeps nothing of it but the kinds
// of the open brackets, which the reader's depth bounds. A value past its bound is passed over by it: a text or a bracket that does not
// end where it should would take the records behind it with it. What stands in a text, and how a literal is spelled, moves no end and is
// not looked at.
type form struct {
	open             []byte // the closing bracket of each open object and array
	want             formNext
	inText, inEscape bool
	inLiteral        bool
}

// formNext is what may stand next outside a text.
type formNext uint8

const (
	aValue      formNext = iota
	aValueOrEnd          // after the bracket of an array
	aNameOrEnd           // after the bracket of an object
	aName                // after a comma in an object
	aColon
	aCommaOrEnd
)

func (f *form) feed(p []byte) error {
	for _, c := range p {
		switch {
		case f.inEscape:
			f.inEscape = false
		case f.inText:
			f.inEscape, f.inText = c == '\\', c != '"'
		case f.inLiteral && literalByte(c), jsonSpace(c):
			f.inLiteral = !jsonSpace(c)
		default:
			f.inLiteral = false
			if !f.next(c) {
				return untrusted.Refused("the classic index is not valid JSON")
			}
		}
	}
	return nil
}

// next takes c, a byte that is not white space and stands outside a text and a literal, and says whether it may stand there.
func (f *form) next(c byte) bool {
	value := f.want == aValue || f.want == aValueOrEnd
	switch {
	case c == '"' && value:
		f.inText, f.want = true, aCommaOrEnd
	case c == '"' && (f.want == aName || f.want == aNameOrEnd):
		f.inText, f.want = true, aColon
	case c == '{' && value:
		f.open, f.want = append(f.open, '}'), aNameOrEnd
	case c == '[' && value:
		f.open, f.want = append(f.open, ']'), aValueOrEnd
	case literalByte(c) && value:
		f.inLiteral, f.want = true, aCommaOrEnd
	case c == ':' && f.want == aColon:
		f.want = aValue
	default:
		return f.after(c)
	}
	return true
}

// after takes c where a value ended or a bracket was just opened: a comma, or the end of the innermost bracket.
func (f *form) after(c byte) bool {
	if len(f.open) == 0 {
		return false
	}
	end := f.open[len(f.open)-1]
	switch {
	case c == ',' && f.want == aCommaOrEnd:
		f.want = aValue
		if end == '}' {
			f.want = aName
		}
		return true
	case c == end && (f.want == aCommaOrEnd || f.want == aValueOrEnd || f.want == aNameOrEnd):
		f.open, f.want = f.open[:len(f.open)-1], aCommaOrEnd
		return true
	}
	return false
}
