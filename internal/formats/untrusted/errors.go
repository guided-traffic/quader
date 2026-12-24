package untrusted

import (
	"errors"

	"github.com/guided-traffic/quader/internal/errs"
)

// CodeRefused is the code of content that the helpers refuse because of its
// structure: ambiguous or forbidden (R-ARCH-028). A bound that is crossed answers
// with errs.CodeTooLarge.
const CodeRefused = errs.CodeContentRefused

// TooLarge is the error of a bound crossed: a Limits field, a declared size, an
// entry count or a ratio (413).
func TooLarge(detail string, opts ...errs.Option) *errs.Error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, detail, opts...)
}

// ErrWindow is under the TooLarge error of a decompression that would hold more memory than its reader was allowed, whatever the stream
// decompresses to: a header declares a window or dictionary past the bound, or, in a stream read by need ([NewZstdReaderByNeed]), the
// content reaches back further (R-DEB-039; malware-scanning.md R-MAL-007).
var ErrWindow = errors.New("the window of the compressed stream is past its bound")

// ErrThroughLink is under the refusal of an archive that holds an entry a client would write through one of the archive's own links
// ([ContainedSymlinks]): what the client then has on its disk is not what Quader read (Q-ARCH-1597). Its text ends the sentence of a
// format that prints the whole chain.
var ErrThroughLink = errors.New("a client would write through the link")

// CopiesDiffer is under the refusal of an archive that holds a file twice with other content each time ([EqualCopies]), for a format that
// says what helps. Its text ends the sentence of a format that prints the whole chain.
type CopiesDiffer struct {
	// Name is the file's name as the archive spells it.
	Name string
}

func (*CopiesDiffer) Error() string { return "a client may take either copy" }

func windowTooLarge(detail string) *errs.Error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, detail, errs.WithCause(ErrWindow))
}

// Refused is the error of a structure the helpers will not read: duplicate names,
// link entries, a document type declaration, names that two readers resolve
// differently, a document that is not well-formed (422).
func Refused(detail string, opts ...errs.Option) *errs.Error {
	return errs.E(errs.Unprocessable, CodeRefused, detail, opts...)
}

// IsTooLarge reports whether err is a bound crossed (413).
func IsTooLarge(err error) bool {
	var e *errs.Error
	return errors.As(err, &e) && e.Kind == errs.TooLarge
}

// IsRefused reports whether err is a refused structure (422).
func IsRefused(err error) bool {
	var e *errs.Error
	return errors.As(err, &e) && e.Kind == errs.Unprocessable
}
