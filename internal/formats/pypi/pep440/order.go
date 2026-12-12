package pep440

import (
	"bytes"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The marks of the precedence encoding. Each phase of a version writes one mark, then what the mark announces; a lower mark sorts
// first. A list (the release, the local label) ends with markEnd, which sorts before any further element, so a list that is the prefix
// of another sorts first.
const (
	markEnd  byte = 0x01 // the end of a list; also the lowest mark of a phase
	markMid  byte = 0x02 // an element of a list; also the middle mark of a phase
	markHigh byte = 0x03 // the highest mark of a phase; a numeric local segment
)

// preRank is the place of a pre-release label in the order a, b, rc.
func preRank(label string) byte {
	switch label {
	case "a":
		return 0x01
	case "b":
		return 0x02
	}
	return 0x03
}

// Precedence is the self-delimiting byte string whose memcmp order is PEP 440's order (the comparison key of the packaging project):
//
//  1. the epoch;
//  2. the release segments without their trailing zeros, so 1.0 and 1.0.0 are equal;
//  3. the pre-release: a development release of a release without pre- and post-release ("1.0.dev1") sorts before every pre-release
//     of it, a pre-release by its label (a, b, rc) and number, a version without pre-release after them;
//  4. the post-release: none before any post-release, then by number;
//  5. the development release: a development release before the version it develops, then by number;
//  6. the local label: none before any label; the segments one by one, an alphanumeric one before a numeric one, alphanumeric ones by
//     their letters, numeric ones by value; a label that is the prefix of another first.
func (v Version) Precedence() []byte {
	k := versionkey.Number(nil, v.epoch)
	for _, n := range v.release[:significant(v.release)] {
		k = versionkey.Number(append(k, markMid), n)
	}
	k = append(k, markEnd)
	switch {
	case v.preL != "":
		k = versionkey.Number(append(k, markMid, preRank(v.preL)), v.preN)
	case !v.hasPost && v.hasDev:
		k = append(k, markEnd)
	default:
		k = append(k, markHigh)
	}
	if v.hasPost {
		k = versionkey.Number(append(k, markMid), v.post)
	} else {
		k = append(k, markEnd)
	}
	if v.hasDev {
		k = versionkey.Number(append(k, markEnd), v.dev)
	} else {
		k = append(k, markMid)
	}
	if v.local == nil {
		return append(k, markEnd)
	}
	k = append(k, markMid)
	for _, seg := range v.local {
		if numeric(seg) {
			k = versionkey.Number(append(k, markHigh), seg)
		} else {
			k = versionkey.Text(append(k, markMid), seg)
		}
	}
	return append(k, markEnd)
}

// Compare orders two versions by PEP 440: negative when a sorts before b, 0 for the same version, positive after. Two versions are
// the same version exactly when their canonical forms are equal.
func Compare(a, b Version) int { return bytes.Compare(a.Precedence(), b.Precedence()) }

// Equal reports whether a and b are the same version.
func (v Version) Equal(o Version) bool { return Compare(v, o) == 0 }

// SortKey is the stored sort key of a version string (api-and-ui.md R-API-029, Q-API-429): the precedence for a version, the string
// alone for one that is not, and the string's bytes at the end, so two different strings have two different keys.
func SortKey(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	return versionkey.Of(v.Precedence(), true, s)
}

// CompareStrings orders two version strings as their sort keys do: a string that is no version before every version, two such strings
// by their bytes, two versions by PEP 440 and, when they are one version, by their bytes.
func CompareStrings(a, b string) int { return bytes.Compare(SortKey(a), SortKey(b)) }
