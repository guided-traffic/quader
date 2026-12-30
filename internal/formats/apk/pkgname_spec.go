package apk

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// The pkgname-spec of a v3 index is the pattern apk makes a package's address of (formats/alpine.md R-APK-008). One that holds "://" is an
// address of its own: apk 3 fetches every package of the index from there, past the repository it reads the index from (Q-APK-84).
//
//	x86_64/${name}-${version}.apk            ─▶ <the line's URL>/x86_64/libfoo-1.0-r0.apk
//	https://other.test/${name}-${version}.apk ─▶ https://other.test/libfoo-1.0-r0.apk: refused

// maxPkgnameSpecBytes bounds a pkgname-spec; Alpine's has 29 bytes.
const maxPkgnameSpecBytes = 1024

// errSentElsewhere is the cause of the refusal of an index for its pkgname-spec: such an index reads, and Quader does not take it.
var errSentElsewhere = errors.New("apk: the pkgname-spec of an index leaves its directory")

// checkPkgnameSpec holds the pkgname-spec of a v3 index to a relative pattern below the directory apk resolves it against; an index
// without one passes. Any other is 502 upstream_error: a remote passes the index on under the upstream's signature, so the value cannot
// be changed, and a virtual repository would sign it (Q-APK-84).
func checkPkgnameSpec(spec string) error {
	fault := pkgnameSpecFault(spec)
	if fault == "" {
		return nil
	}
	shown := spec
	if len(shown) > 200 {
		shown = shown[:200] + "…"
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "Quader refuses the upstream's index: its pkgname-spec, which tells apk where to "+
		"fetch every package, "+fault+" ("+strconv.Quote(shown)+"). Quader takes only an index whose packages are below its own directory.",
		errs.WithCause(errSentElsewhere), errs.WithOwnRule())
}

// pkgnameSpecFault says what is wrong with a pkgname-spec, "" for none.
func pkgnameSpecFault(spec string) string {
	switch {
	case spec == "":
		return ""
	case strings.Contains(spec, "://"):
		return "names an address of its own"
	case len(spec) > maxPkgnameSpecBytes:
		return "is longer than " + strconv.Itoa(maxPkgnameSpecBytes) + " bytes"
	case strings.HasPrefix(spec, "/"):
		return "begins with a slash"
	case strings.Contains(spec, `\`):
		return "holds a backslash"
	case strings.ContainsFunc(spec, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return "holds a control character"
	case slices.ContainsFunc(strings.Split(spec, "/"), func(s string) bool { return s == "" || s == ".." }):
		return "holds an empty or a .. segment"
	}
	return ""
}
