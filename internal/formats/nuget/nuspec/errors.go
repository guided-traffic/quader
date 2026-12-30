package nuspec

import (
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
)

// CodeInvalidPackage is the code of every refusal of a package's content: the
// archive, its names, its .nuspec and the bounds on them (R-NUGET-005, 400).
const CodeInvalidPackage = errs.CodeNuGetInvalidPackage

// The reasons a refusal carries as its cause, so that a caller and a test can
// tell the cases apart with errors.Is without reading the message.
var (
	ErrNotXML        = errors.New("the .nuspec is not well-formed XML")
	ErrEncoding      = errors.New("the .nuspec is neither UTF-8 nor UTF-16 with a byte order mark")
	ErrDoctype       = errors.New("the .nuspec holds a document type declaration")
	ErrTooLarge      = errors.New("a bound on the .nuspec is crossed")
	ErrShape         = errors.New("the .nuspec does not have the structure of a package manifest")
	ErrDuplicate     = errors.New("an element that must occur once occurs several times")
	ErrMixedDeps     = errors.New("the .nuspec mixes dependency groups and plain dependencies")
	ErrMissingFields = errors.New("the .nuspec lacks a required element")
)

// Invalid builds the 400 error of a refused package. reason is one of the Err
// values of this package or of nupkg and is kept as the cause; a bound that was crossed is marked with opts (errs.WithBound).
func Invalid(reason error, detail string, opts ...errs.Option) *errs.Error {
	return errs.E(errs.Invalid, CodeInvalidPackage, detail, append([]errs.Option{errs.WithCause(reason)}, opts...)...)
}

// TooLarge is the refusal of a .nuspec of size bytes above the limit; entry is its name in the package, "" where it is read alone. An
// operator raises the limit only where nuget.archive.max_nuspec_bytes lowers it: its default is its maximum.
func TooLarge(limit, size int64, entry string) *errs.Error {
	opts := []errs.BoundOption{errs.AtEntry(entry)}
	if limit < DefaultMaxBytes {
		opts = append(opts, errs.RaisedBy(errs.RaisedByOperator, "nuget.archive.max_nuspec_bytes"))
	}
	return Invalid(ErrTooLarge, fmt.Sprintf("the .nuspec is larger than %d bytes", limit), errs.WithBound(errs.BoundArchiveEntryBytes, limit, size, opts...))
}
