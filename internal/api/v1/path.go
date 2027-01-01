package v1

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// Item paths and reserved names (R-API-004).

// codeInvalidPath is the problem code of a path that violates R-API-004. The
// files area registers it in the code registry (docs/developer/m1-contracts.md);
// this package only uses the string.
const codeInvalidPath = "invalid_path"

// PathOptions say which shapes of an item path an operation accepts.
type PathOptions struct {
	// AllowRoot accepts the empty path, the root of a repository.
	AllowRoot bool
	// AllowTrailingSlash accepts one final "/", which names a folder.
	AllowTrailingSlash bool
}

// CheckItemPath validates an item path, which the caller has percent-decoded
// exactly once (net/http does that for a path value and a query parameter).
// It applies the rules of repository.CleanPath to the decoded path, so an item
// path means the same in the items API as under /files/ (R-API-004,
// R-GENERIC-002): empty segments, "." and "..", NUL, a backslash, control
// characters, bidirectional controls, invalid UTF-8, more than repository.MaxPathBytes and a segment of
// more than 255 bytes answer 400 invalid_path, whose member rule names the
// fault; a missing path has none. The length is checked first, so an oversized
// path costs no further work. It returns the path as it was given.
func CheckItemPath(p string, o PathOptions) (string, error) {
	bad := func(rule repository.PathRule, why string) error {
		return repository.InvalidPath(rule, "The path is not valid: "+why+".")
	}
	if p == "" {
		if o.AllowRoot {
			return p, nil
		}
		return "", errs.E(errs.Invalid, codeInvalidPath, "The path is not valid: it is empty.")
	}
	body := p
	if o.AllowTrailingSlash {
		body = strings.TrimSuffix(body, "/")
		if body == "" {
			return "", bad(repository.PathEmptySegment, "it has an empty segment")
		}
	}
	if err := repository.CheckPathLength(body); err != nil {
		return "", err
	}
	if !utf8.ValidString(p) {
		return "", bad(repository.PathEncoding, "it is not valid UTF-8")
	}
	for _, r := range p {
		if r == 0 || r == '\\' || unicode.IsControl(r) {
			return "", bad(repository.PathForbiddenCharacter, "it contains a backslash or a control character")
		}
		if bidi.IsControl(r) {
			return "", bad(repository.PathBidirectionalControl, "it contains a bidirectional control, which displays the name in another order than its characters have")
		}
	}
	for seg := range strings.SplitSeq(body, "/") {
		switch seg {
		case "":
			return "", bad(repository.PathEmptySegment, "it has an empty segment")
		case ".", "..":
			return "", bad(repository.PathDotSegment, "it has a segment "+seg)
		}
		if len(seg) > repository.MaxSegmentBytes {
			return "", bad(repository.PathSegmentTooLong, "a segment is longer than 255 bytes")
		}
	}
	return p, nil
}

// CheckReservedName answers 422 reserved_name when a create uses a name that a
// route of the collection reserves (R-API-004), with the JSON pointer of the
// member that holds it. reserved is the list the key schema carries as
// x-quader-reserved-names.
func CheckReservedName(pointer, name string, reserved ...string) error {
	for _, r := range reserved {
		if name == r {
			return errs.E(errs.Unprocessable, errs.CodeReservedName,
				fmt.Sprintf("The name %q is reserved by a route of this collection.", name),
				errs.WithFields(errs.InvalidValue(pointer, errs.ReasonReserved, "the name is reserved")))
		}
	}
	return nil
}
