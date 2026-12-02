package repository

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/errs"
)

// Limits of a canonical path (Q-GENERIC-2): the total and every segment, in
// bytes of UTF-8.
const (
	MaxPathBytes    = 4096
	MaxSegmentBytes = 255
)

// Cleaned is a canonical repository path.
type Cleaned struct {
	// Path is the canonical path: segments separated by "/", no leading or
	// trailing slash, "" for the repository root.
	Path string
	// Folder reports that the request path ended in a slash (or was the root),
	// which marks a folder (R-STOR-007, R-STOR-017).
	Folder bool
}

// CleanPath canonicalises the repository-relative part of a request path
// (R-ARCH-005). The argument is the path exactly as received, still
// percent-encoded (URL.EscapedPath minus the prefix); a leading slash is
// ignored. The escapes are decoded exactly once, and only then are the
// segments looked at, so %2e%2e and ..%2f are as dead as "..". It answers 400
// invalid_path when
//
//   - an escape is malformed, or the decoded bytes are not valid UTF-8;
//   - a segment is empty, "." or "..";
//   - the path contains NUL, a backslash, any control character or a
//     bidirectional control (internal/bidi), which would display the name in
//     another order than its characters have;
//   - the path exceeds MaxPathBytes or a segment exceeds MaxSegmentBytes.
//
// One trailing slash is not part of the path; it is reported as Folder.
func CleanPath(escaped string) (Cleaned, error) {
	s := strings.TrimPrefix(escaped, "/")
	if s == "" {
		return Cleaned{Folder: true}, nil
	}
	dec, err := url.PathUnescape(s)
	if err != nil {
		return Cleaned{}, invalidPath("the path contains a malformed percent-escape")
	}
	if !utf8.ValidString(dec) {
		return Cleaned{}, invalidPath("the path is not valid UTF-8")
	}
	folder := strings.HasSuffix(dec, "/")
	if folder {
		dec = dec[:len(dec)-1]
	}
	if err := CheckPath(dec); err != nil {
		return Cleaned{}, err
	}
	return Cleaned{Path: dec, Folder: folder}, nil
}

// CheckPath applies the rules of CleanPath to a path that is already decoded
// and has no trailing slash: the path a background fill of a remote takes from
// its upstream's index, which no client sent (R-ARCH-005, R-REPO-065).
func CheckPath(dec string) error {
	if !utf8.ValidString(dec) {
		return invalidPath("the path is not valid UTF-8")
	}
	if len(dec) > MaxPathBytes {
		return invalidPath("the path is longer than 4096 bytes")
	}
	for _, r := range dec {
		if r == '\\' || unicode.IsControl(r) {
			return invalidPath("the path contains a backslash or a control character")
		}
		if bidi.IsControl(r) {
			return invalidPath("the path contains a bidirectional control, which displays the name in another order than its characters have")
		}
	}
	for seg := range strings.SplitSeq(dec, "/") {
		switch seg {
		case "":
			return invalidPath("the path has an empty segment")
		case ".", "..":
			return invalidPath("the path has a . or .. segment")
		}
		if len(seg) > MaxSegmentBytes {
			return invalidPath("a path segment is longer than 255 bytes")
		}
	}
	return nil
}

func invalidPath(detail string) error {
	return errs.E(errs.Invalid, errs.CodeInvalidPath, detail)
}
