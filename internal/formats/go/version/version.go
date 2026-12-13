// Package version holds the rules of a Go module's version (formats/go.md R-GO-004): a canonical semantic version with a leading `v`,
// its agreement with the module path's major version suffix, `+incompatible`, pseudo-versions, and the order the go command sorts
// versions in. The grammar and the order are golang.org/x/mod's semver and module; this package adds Quader's bound of 128 bytes, the
// rules of `+incompatible` the go command applies when it builds a version from a repository (Q-GO-7), and the stored sort key.
//
// It is a leaf: it imports golang.org/x/mod, internal/formats/versionkey and the standard library only, so that the format and its data
// port order a module's versions one way.
package version

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxBytes is the longest version Quader takes (R-GO-004).
const MaxBytes = 128

// incompatible is the build suffix of a version of major 2 or more of a module path without a major version suffix.
const incompatible = "+incompatible"

// ErrInvalid is under every error of a version that is not a version of the module.
var ErrInvalid = errors.New("not a version of the module")

// Canonical reports whether v is a canonical version: valid, with a leading `v`, every part of major, minor and patch written, no build
// metadata but `+incompatible` (module.CanonicalVersion). `v1.2`, `1.2.3` and `v1.2.3+build` are not.
func Canonical(v string) bool {
	return len(v) <= MaxBytes && semver.IsValid(v) && module.CanonicalVersion(v) == v
}

// Check reports whether v is a version of the module path p (R-GO-004): canonical, at most MaxBytes long, its major version agreeing
// with p's suffix (module.Check: v0 and v1 without a suffix, vN only below /vN), and `+incompatible` only on a major version of 2 or
// more of a path without a suffix. p is a valid module path.
func Check(p, v string) error {
	if len(v) > MaxBytes {
		return fmt.Errorf("%w: longer than %d bytes", ErrInvalid, MaxBytes)
	}
	if !semver.IsValid(v) {
		return fmt.Errorf("%w: %q is not a semantic version with a leading v", ErrInvalid, v)
	}
	if c := module.CanonicalVersion(v); c != v {
		return fmt.Errorf("%w: %q is not canonical, the canonical form is %q", ErrInvalid, v, c)
	}
	if err := module.Check(p, v); err != nil {
		var iv *module.InvalidVersionError
		if errors.As(err, &iv) && iv.Err != nil {
			return fmt.Errorf("%w: %s %s", ErrInvalid, v, iv.Err.Error())
		}
		return fmt.Errorf("%w: %s", ErrInvalid, err.Error())
	}
	if !Incompatible(v) {
		return nil
	}
	if _, major, _ := module.SplitPathVersion(p); major != "" {
		return fmt.Errorf("%w: %s: +incompatible is not taken for a path with the major version suffix %s", ErrInvalid, v, major)
	}
	if m := semver.Major(v); m == "v0" || m == "v1" {
		return fmt.Errorf("%w: %s: +incompatible is only for a major version of 2 or more", ErrInvalid, v)
	}
	return nil
}

// CheckIncompatible reports whether a zip may carry v by its go.mod (Q-GO-7): a version `+incompatible` names a module that has no
// go.mod, so one whose zip holds a go.mod is refused, as the go command refuses it.
func CheckIncompatible(v string, hasGoMod bool) error {
	if Incompatible(v) && hasGoMod {
		return fmt.Errorf("%w: %s: a module with a go.mod has no +incompatible version", ErrInvalid, v)
	}
	return nil
}

// Incompatible reports whether v carries the build suffix `+incompatible`.
func Incompatible(v string) bool { return semver.Build(v) == incompatible }

// IsPseudo reports whether v is a pseudo-version (`v0.0.0-20261213101500-0123456789ab`, `v1.2.4-0.20261213101500-0123456789ab`):
// module.IsPseudoVersion. A pseudo-version is a version; no `@v/list` names one (Q-GO-6).
func IsPseudo(v string) bool { return module.IsPseudoVersion(v) }

// IsPrerelease reports whether v is a pre-release that is no pseudo-version.
func IsPrerelease(v string) bool { return semver.Prerelease(v) != "" && !IsPseudo(v) }

// Compare orders two versions by semantic version precedence (semver.Compare), `+incompatible` after the same version without it, as
// the go command sorts a list (semver.Sort). A pseudo-version is a pre-release of the version it precedes. A string that is no version
// sorts before every version.
func Compare(a, b string) int {
	if c := semver.Compare(a, b); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// Sort sorts versions oldest first by Compare (semver.Sort).
func Sort(vs []string) { semver.Sort(vs) }

// The tags of the sort key: inside a pre-release a numeric identifier sorts before an alphanumeric one (numTag < alphaTag) and the end of
// the list before any identifier (endTag), so a shorter list precedes a longer one it is the prefix of; a pre-release sorts before the
// release of its core (preMark < releaseMark).
const (
	endTag      = 0x00
	preMark     = 0x01
	releaseMark = 0x02
	numTag      = 0x02
	alphaTag    = 0x03
)

// SortKey is the stored sort key of a version (api-and-ui.md R-API-029): its bytewise order is Compare's, the build suffix left out of
// the encoding as semver leaves it out and the string itself at the end, so `v3.1.0+incompatible` follows `v3.1.0`. A string that is
// no canonical version is versionkey.NotVersion and its bytes.
func SortKey(v string) []byte {
	if !Canonical(v) {
		return versionkey.Of(nil, false, v)
	}
	core, pre, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(v, "v"), incompatible), "-")
	k := make([]byte, 0, 32)
	for _, n := range strings.SplitN(core, ".", 3) {
		k = versionkey.Number(k, n)
	}
	if pre == "" {
		return versionkey.Of(append(k, releaseMark), true, v)
	}
	k = append(k, preMark)
	for _, id := range strings.Split(pre, ".") {
		if numeric(id) {
			k = versionkey.Number(append(k, numTag), id)
			continue
		}
		k = versionkey.Text(append(k, alphaTag), id)
	}
	return versionkey.Of(append(k, endTag), true, v)
}

// numeric reports whether a pre-release identifier holds digits only, which semver compares as a number.
func numeric(id string) bool {
	for i := range len(id) {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	return id != ""
}
