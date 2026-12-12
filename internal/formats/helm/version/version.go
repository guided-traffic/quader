// Package version is the version rule of the Helm format (formats/helm.md R-HELM-004, Q-HELM-4): a chart version is what Helm's
// library, github.com/Masterminds/semver/v3, reads, ordered and matched exactly as Helm orders and matches it.
//
//	"v1.2"         Parse ─▶ Original "v1.2", Canonical "1.2.0"
//	"1.2.3+a"      Parse ─▶ Canonical "1.2.3+a": build metadata keeps two builds apart (Q-HELM-4)
//	"1.0.0.0"      Parse ─▶ ErrInvalid, as Helm's validation refuses it
//
// It imports the standard library, the version library and the encoding of a stored sort key only.
package version

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxLength is the longest version in bytes (R-HELM-004).
const MaxLength = 128

// ErrInvalid is the error every refused version or constraint wraps.
var ErrInvalid = errors.New("invalid chart version")

// Version is a parsed chart version. The zero Version is no version; Parse makes the others.
type Version struct {
	v *semver.Version
}

// Parse reads s as `semver.NewVersion` reads it for Helm (a leading `v`, a missing minor or patch, SemVer 2's pre-release and build
// metadata) and refuses a version longer than MaxLength.
func Parse(s string) (Version, error) {
	if len(s) > MaxLength {
		return Version{}, fmt.Errorf("%w: a chart version has at most %d bytes", ErrInvalid, MaxLength)
	}
	v, err := semver.NewVersion(s)
	if err != nil {
		return Version{}, fmt.Errorf("%w: %q is not a semantic version as Helm reads it: %w", ErrInvalid, s, err)
	}
	return Version{v: v}, nil
}

// Original is the version as written, the form the index, the archive's file name and every screen show.
func (v Version) Original() string {
	if v.v == nil {
		return ""
	}
	return v.v.Original()
}

// Canonical is the version's identity in a repository: the library's String(), without `v`, minor and patch filled in, the
// pre-release and the build metadata kept. `v1.2` and `1.2.0` are one version; `1.2.3+a` and `1.2.3+b` are two.
func (v Version) Canonical() string {
	if v.v == nil {
		return ""
	}
	return v.v.String()
}

// Numbers are the version's major, minor and patch numbers as the library reads them (`v1.2` is 1, 2, 0); zeros for the zero Version.
func (v Version) Numbers() (major, minor, patch uint64) {
	if v.v == nil {
		return 0, 0, 0
	}
	return v.v.Major(), v.v.Minor(), v.v.Patch()
}

// Prerelease reports whether the version has a pre-release part, which a constraint without one does not admit.
func (v Version) Prerelease() bool { return v.v != nil && v.v.Prerelease() != "" }

// Compare orders a and b by SemVer precedence as Helm's library does: -1, 0 or +1. Build metadata does not count, so `1.2.3+a` and
// `1.2.3+b` compare equal. The zero Version is below every version.
func Compare(a, b Version) int {
	switch {
	case a.v == nil && b.v == nil:
		return 0
	case a.v == nil:
		return -1
	case b.v == nil:
		return 1
	}
	return a.v.Compare(b.v)
}

// Order is the order of a chart's versions in an index and every list (R-HELM-004): the higher precedence first; of equal precedence
// the newer upload first, so that `--version 1.2.3` takes the newest build when none is exactly `1.2.3`; then by canonical form and as
// written, so that the order of identical rows is one. A negative result puts a first; it fits slices.SortFunc.
func Order(a Version, aUploaded time.Time, b Version, bUploaded time.Time) int {
	if c := Compare(a, b); c != 0 {
		return -c
	}
	if c := bUploaded.Compare(aUploaded); c != 0 {
		return c
	}
	if c := strings.Compare(a.Canonical(), b.Canonical()); c != 0 {
		return c
	}
	return strings.Compare(a.Original(), b.Original())
}

// The tags of the sort key's pre-release: inside a pre-release a numeric identifier sorts before an alphanumeric one (numTag < alphaTag)
// and the end of the list before any identifier (endTag), so a shorter list precedes a longer one it is the prefix of; a pre-release
// sorts before the release of its core (preMark < releaseMark).
const (
	endTag      = 0x00
	preMark     = 0x01
	releaseMark = 0x02
	numTag      = 0x02
	alphaTag    = 0x03
)

// SortKey is the stored sort key of a version (api-and-ui.md R-API-029, Q-API-429): its bytewise order is Compare's, build metadata
// left out of the encoding as Compare leaves it out, and the string itself at the end, so that two builds of one version have two keys.
// A string that is no version is versionkey.NotVersion and its bytes. An identifier is numeric as the library reads it: digits that
// fit 64 bits.
func SortKey(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	k := make([]byte, 0, 32)
	for _, n := range []uint64{v.v.Major(), v.v.Minor(), v.v.Patch()} {
		k = versionkey.Number(k, strconv.FormatUint(n, 10))
	}
	pre := v.v.Prerelease()
	if pre == "" {
		return versionkey.Of(append(k, releaseMark), true, s)
	}
	k = append(k, preMark)
	for _, id := range strings.Split(pre, ".") {
		if _, err := strconv.ParseUint(id, 10, 64); err == nil {
			k = versionkey.Number(append(k, numTag), id)
			continue
		}
		k = versionkey.Text(append(k, alphaTag), id)
	}
	return versionkey.Of(append(k, endTag), true, s)
}

// Constraint is a version constraint as Helm reads `--version`, a dependency's `version` and `kubeVersion`.
type Constraint struct {
	c *semver.Constraints
}

// ParseConstraint reads s as `semver.NewConstraint` does.
func ParseConstraint(s string) (Constraint, error) {
	c, err := semver.NewConstraint(s)
	if err != nil {
		return Constraint{}, fmt.Errorf("%w: %q is not a version constraint as Helm reads it: %w", ErrInvalid, s, err)
	}
	return Constraint{c: c}, nil
}

// Admits reports whether v satisfies the constraint. A pre-release is admitted only by a constraint that names one, as in Helm.
func (c Constraint) Admits(v Version) bool { return c.c != nil && v.v != nil && c.c.Check(v.v) }

// Select is the version Helm installs for want among listed, the versions of one chart as written in the index's order (Order), as
// `IndexFile.Get` chooses: the version written exactly as want first; else the first one the constraint want admits, where an empty
// want is `*` (the newest version without a pre-release). It returns false when none fits; an error when want is no constraint.
func Select(listed []string, want string) (string, bool, error) {
	expr := want
	if expr == "" {
		expr = "*"
	}
	c, err := ParseConstraint(expr)
	if err != nil {
		return "", false, err
	}
	if want != "" {
		for _, s := range listed {
			if s == want {
				return s, true, nil
			}
		}
	}
	for _, s := range listed {
		v, perr := semver.NewVersion(s)
		if perr != nil {
			continue
		}
		if c.c.Check(v) {
			return s, true, nil
		}
	}
	return "", false, nil
}
