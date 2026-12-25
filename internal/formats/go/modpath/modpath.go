// Package modpath holds the rules of a Go module path (formats/go.md R-GO-003): its syntax, its case escape in a URL and a storage
// path, its major version suffix, the confusion of two paths that differ only by case, and the prefix match of GONOSUMDB and GOPRIVATE.
// Every rule is golang.org/x/mod/module's, the go command's own; this package adds Quader's bound of 512 bytes and the case rule of a
// local repository (Q-GO-2).
//
// It is a leaf: it imports golang.org/x/mod/module and the standard library only, so that the format, its data port and its jobs read
// a module path one way.
package modpath

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/mod/module"
)

// MaxBytes is the longest module path Quader takes (R-GO-003).
const MaxBytes = 512

// Toolchain is the module path under which the go command downloads a Go toolchain (`GOTOOLCHAIN`, the `toolchain` line of a go.mod). The
// go command checks its versions against the checksum database whatever GOSUMDB and GONOSUMDB say (Q-GO-3600).
const Toolchain = "golang.org/toolchain"

// ErrInvalid is under every error of a module path the go command would not take, or that crosses MaxBytes.
var ErrInvalid = errors.New("not a valid module path")

// Check reports whether p is a module path: what module.CheckPath accepts (a valid import path whose first element is a host name in
// lower case with a dot, a valid major version suffix, no element that begins with a dot), at most MaxBytes long.
func Check(p string) error {
	if len(p) > MaxBytes {
		return fmt.Errorf("%w: longer than %d bytes", ErrInvalid, MaxBytes)
	}
	if err := module.CheckPath(p); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalid, reason(err))
	}
	return nil
}

// Escape returns the case-encoded form of a valid module path that a URL and a storage path carry: every upper-case letter as `!` and
// the letter in lower case (module.EscapePath), so that two paths that differ by case never name one file on any file system.
func Escape(p string) (string, error) {
	if err := Check(p); err != nil {
		return "", err
	}
	e, err := module.EscapePath(p)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrInvalid, reason(err))
	}
	return e, nil
}

// Unescape returns the module path of a case-encoded form, the inverse of Escape. A form that is not the encoding of a valid path (an
// upper-case letter, `!` before anything but a lower-case letter, a path Check refuses) is refused, so one path has one form.
func Unescape(e string) (string, error) {
	p, err := module.UnescapePath(e)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrInvalid, reason(err))
	}
	if err := Check(p); err != nil {
		return "", err
	}
	return p, nil
}

// EscapeVersion and UnescapeVersion are module.EscapeVersion and module.UnescapeVersion: a version in a URL is case-encoded as a path
// is, so a non-canonical query such as `v1.0.0-RC1` reaches an upstream as the go command sends it.
func EscapeVersion(v string) (string, error) {
	e, err := module.EscapeVersion(v)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrInvalid, reason(err))
	}
	return e, nil
}

// UnescapeVersion is the inverse of EscapeVersion.
func UnescapeVersion(e string) (string, error) {
	v, err := module.UnescapeVersion(e)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrInvalid, reason(err))
	}
	return v, nil
}

// SplitMajor splits a valid module path into its prefix and its major version suffix: `/vN` with N ≥ 2, gopkg.in's `.vN`, or "" for a
// path without one (module.SplitPathVersion). `example.com/lib/v2` is `example.com/lib` and `/v2`.
func SplitMajor(p string) (prefix, major string) {
	prefix, major, _ = module.SplitPathVersion(p)
	return prefix, major
}

// Fold is the key under which two module paths that differ only by case are one: a module path is ASCII (module.CheckPath), so its
// lower-case form is the fold.
func Fold(p string) string { return strings.ToLower(p) }

// Confused reports whether a and b are two module paths a person reads as one: equal under Fold and not equal. A local repository
// refuses a path confused with one it holds (Q-GO-2); a remote stores both, as the go command reads them as two modules.
func Confused(a, b string) bool { return a != b && Fold(a) == Fold(b) }

// MatchPrefix reports whether a path prefix of p matches one of the comma-separated glob patterns of globs, as the go command matches
// GONOSUMDB, GONOPROXY and GOPRIVATE (module.MatchPrefixPatterns): `git.example.com/acme` matches `git.example.com/acme/lib/v2`.
func MatchPrefix(globs, p string) bool { return module.MatchPrefixPatterns(globs, p) }

// reason is the text of an error of golang.org/x/mod without the path it repeats.
func reason(err error) string {
	var ip *module.InvalidPathError
	if errors.As(err, &ip) && ip.Err != nil {
		return ip.Err.Error()
	}
	var iv *module.InvalidVersionError
	if errors.As(err, &iv) && iv.Err != nil {
		return iv.Err.Error()
	}
	return err.Error()
}
