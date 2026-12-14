// Package version holds Maven's versions (formats/maven.md R-MVN-004): the string rule of a version Quader stores, snapshot versions,
// pre-releases, the order of Maven Resolver's generic version scheme, by which Maven 3 and 4 sort versions and resolve ranges, the
// ranges and constraints of its syntax, and the stored sort key. Two strings the order makes equal (`1.0` and `1`) are distinct
// versions, ordered by their text (Q-MVN-4).
//
// The order is a port of GenericVersion of Maven Resolver 2.0.27, the resolver of Maven 3.10.3 (maven-resolver-util,
// org.eclipse.aether.util.version), and is held to it by the reference vectors of Maven's own tests (version_test.go).
//
// It is a leaf that names no format: it imports internal/formats/versionkey and the standard library only, so that the Maven format, its
// data port, the exposure rules and a generic repository in the Maven 2 layout (formats/generic.md R-GENERIC-012) order and range a version
// one way.
package version

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// MaxBytes is the longest version Quader takes (R-MVN-004).
const MaxBytes = 128

// snapshotSuffix ends a snapshot version: `4.3-SNAPSHOT` (R-MVN-008). Maven spells it in capitals, and so does this rule.
const snapshotSuffix = "-SNAPSHOT"

// ErrInvalid is under every error of a string that is not a version Quader stores.
var ErrInvalid = errors.New("not a Maven version")

// Check reports whether v is a version Quader stores (R-MVN-004): 1 to MaxBytes characters of `A-Za-z0-9._+-`, not ending in `.`.
func Check(v string) error {
	switch {
	case v == "":
		return fmt.Errorf("%w: empty", ErrInvalid)
	case len(v) > MaxBytes:
		return fmt.Errorf("%w: longer than %d bytes", ErrInvalid, MaxBytes)
	case strings.HasSuffix(v, "."):
		return fmt.Errorf("%w: %q ends in a dot", ErrInvalid, v)
	}
	for i := range len(v) {
		if !versionByte(v[i]) {
			return fmt.Errorf("%w: %q holds %q; a version is letters, digits and . _ + -", ErrInvalid, v, v[i])
		}
	}
	return nil
}

func versionByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '+' || c == '-'
}

// Base returns the base version of a snapshot version, `4.3` of `4.3-SNAPSHOT`, and whether v is one: a version that ends in
// `-SNAPSHOT` after at least one character. It returns "" for any other string.
func Base(v string) (string, bool) {
	if base, ok := strings.CutSuffix(v, snapshotSuffix); ok && base != "" {
		return base, true
	}
	return "", false
}

// IsSnapshot reports whether v is a snapshot version (Base).
func IsSnapshot(v string) bool {
	_, ok := Base(v)
	return ok
}

// IsPrerelease reports whether v is a pre-release (R-MVN-004): a version that holds a qualifier the order places below the release
// (`alpha`, `beta`, `milestone`, `rc`, `cr` and their short forms `a1`, `b1`, `m1`, and `snapshot`), which makes every snapshot version
// one. A string Check refuses is none.
func IsPrerelease(v string) bool {
	if Check(v) != nil {
		return false
	}
	return slices.ContainsFunc(parse(v), func(it item) bool { return it.kind == kindQualifier && it.qualifier < 0 })
}

// Order compares two versions as Maven Resolver's GenericVersion.compareTo does: -1, 0 or +1. It is Maven's order, in which `1.0`, `1`
// and `1-ga` are equal; ranges are decided by it. It reads any string; for a string Check refuses it follows the same rules over the
// bytes, lower-casing ASCII letters only.
func Order(a, b string) int {
	if a == b {
		return 0
	}
	return compareItems(parse(a), parse(b))
}

// Compare is Quader's order of versions (Q-MVN-4): Order, and two versions Order makes equal by their text, so that `1` sorts before
// `1.0` and every two distinct strings are two distinct places. A string Check refuses is no version and sorts before every version, by
// its text, as SortKey orders it.
func Compare(a, b string) int {
	va, vb := Check(a) == nil, Check(b) == nil
	switch {
	case !va && !vb:
		return strings.Compare(a, b)
	case !va:
		return -1
	case !vb:
		return 1
	}
	if c := Order(a, b); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// Sort sorts versions oldest first by Compare.
func Sort(vs []string) { slices.SortFunc(vs, Compare) }

// Line reads a version for the cleanup rules (storage.md R-STOR-038, R-MVN-004, R-MVN-025): one line, its leading numbers as major,
// minor and patch, each the digits of a dot-separated part up to the first other character (`4.3-SNAPSHOT` is 4, 3, 0; `1.0.0.RELEASE`
// 1, 0, 0; `2.0-rc1` 2, 0, 0), a number it does not write "0", a leading zero dropped. A pre-release and a snapshot version are in the
// numbers of the release they precede. A version that does not start with a number (`RELEASE`, `v1.0`) has no line.
func Line(v string) (major, minor, patch, line string, ok bool) {
	if Check(v) != nil {
		return "", "", "", "", false
	}
	nums := [3]string{"0", "0", "0"}
	rest := v
	for i := range nums {
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n == 0 {
			if i == 0 {
				return "", "", "", "", false
			}
			break
		}
		if d := strings.TrimLeft(rest[:n], "0"); d != "" {
			nums[i] = d
		}
		if n == len(rest) || rest[n] != '.' {
			break
		}
		rest = rest[n+1:]
	}
	return nums[0], nums[1], nums[2], "", true
}
