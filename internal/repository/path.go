package repository

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/sidecar"
)

// Limits of a canonical path (R-GENERIC-002, Q-GENERIC-53): the total and every
// segment, in bytes of UTF-8. An index row of the database holds 2,704 bytes, so
// a path of the bound fits every key beside what the key holds besides it
// (R-STOR-003). A migration that changes the bound changes the checks of the
// tables with it.
const (
	MaxPathBytes    = 2048
	MaxSegmentBytes = 255
)

// PathRule is the rule a refused path breaks: the member rule of the 400 invalid_path that CleanPath, CheckPath and the items API answer
// (R-ARCH-005, Q-ARCH-219560), from which a screen words the refusal. The list is closed and is the API's enum PathRule. A format's own
// refusal of a path, outside its layout for one, has the code and no rule.
type PathRule string

// The rules of a path, each one's own.
const (
	PathTooLong              PathRule = "too_long"
	PathSegmentTooLong       PathRule = "segment_too_long"
	PathEmptySegment         PathRule = "empty_segment"
	PathDotSegment           PathRule = "dot_segment"
	PathForbiddenCharacter   PathRule = "forbidden_character"
	PathBidirectionalControl PathRule = "bidirectional_control"
	PathEncoding             PathRule = "encoding"
)

// PathRules lists every rule, in the order of the API's enum.
func PathRules() []PathRule {
	return []PathRule{
		PathTooLong, PathSegmentTooLong, PathEmptySegment, PathDotSegment, PathForbiddenCharacter, PathBidirectionalControl, PathEncoding,
	}
}

// PathRuleMember is the member of the problem that holds the rule.
const PathRuleMember = "rule"

// InvalidPath is the 400 invalid_path of a path that breaks rule.
func InvalidPath(rule PathRule, detail string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeInvalidPath, detail, errs.WithExtension(PathRuleMember, string(rule)))
}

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
//   - the path exceeds MaxPathBytes or a segment exceeds MaxSegmentBytes. The
//     ending of a checksum file (internal/sidecar) is not counted, so every file
//     that can be stored has its checksum files (Q-GENERIC-21220). Nothing is
//     stored at such a path: the item store asks CheckPath, which counts it.
//
// The problem's member rule names the fault ([PathRule]). One trailing slash is not part of the path; it is reported as Folder.
func CleanPath(escaped string) (Cleaned, error) {
	s := strings.TrimPrefix(escaped, "/")
	if s == "" {
		return Cleaned{Folder: true}, nil
	}
	dec, err := url.PathUnescape(s)
	if err != nil {
		return Cleaned{}, InvalidPath(PathEncoding, "the path contains a malformed percent-escape")
	}
	if !utf8.ValidString(dec) {
		return Cleaned{}, InvalidPath(PathEncoding, "the path is not valid UTF-8")
	}
	folder := strings.HasSuffix(dec, "/")
	if folder {
		dec = dec[:len(dec)-1]
	}
	ending := 0
	if file, _, ok := sidecar.Split(dec); ok && !folder {
		ending = len(dec) - len(file)
	}
	if err := checkPath(dec, ending); err != nil {
		return Cleaned{}, err
	}
	return Cleaned{Path: dec, Folder: folder}, nil
}

// CheckPath applies the rules of CleanPath to the path of a file or a folder
// that is stored, already decoded and without a trailing slash, every byte
// counted: the path the item store writes, and the one a background fill of a
// remote takes from its upstream's index, which no client sent (R-ARCH-005,
// R-REPO-065).
func CheckPath(dec string) error { return checkPath(dec, 0) }

// checkPath is CheckPath with the last ending bytes of the path not counted into its two bounds; every other rule holds for the whole path.
func checkPath(dec string, ending int) error {
	if !utf8.ValidString(dec) {
		return InvalidPath(PathEncoding, "the path is not valid UTF-8")
	}
	bounded := dec[:len(dec)-ending]
	if err := CheckPathLength(bounded); err != nil {
		return err
	}
	for _, r := range dec {
		if r == '\\' || unicode.IsControl(r) {
			return InvalidPath(PathForbiddenCharacter, "the path contains a backslash or a control character")
		}
		if bidi.IsControl(r) {
			return InvalidPath(PathBidirectionalControl, "the path contains a bidirectional control, which displays the name in another order than its characters have")
		}
	}
	for seg := range strings.SplitSeq(dec, "/") {
		switch seg {
		case "":
			return InvalidPath(PathEmptySegment, "the path has an empty segment")
		case ".", "..":
			return InvalidPath(PathDotSegment, "the path has a . or .. segment")
		}
	}
	for seg := range strings.SplitSeq(bounded, "/") {
		if len(seg) > MaxSegmentBytes {
			return InvalidPath(PathSegmentTooLong, "a path segment is longer than 255 bytes")
		}
	}
	return nil
}

// CheckPathLength answers 400 invalid_path for a decoded path of more than
// MaxPathBytes. CheckPath asks it among its rules; the items API asks it before
// any other work on a path.
func CheckPathLength(dec string) error {
	if len(dec) <= MaxPathBytes {
		return nil
	}
	return InvalidPath(PathTooLong, fmt.Sprintf("the path is longer than %d bytes: it has %d", MaxPathBytes, len(dec)))
}
