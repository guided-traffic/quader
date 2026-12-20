// Package version holds Conan's versions and version ranges (formats/conan.md R-CONAN-004, Q-CONAN-29) as Conan 2.35.0 reads, orders and
// matches them (conan/internal/model/version.py and version_range.py at the tag 2.35.0): a version is any text, split into a main part,
// a pre-release after the first "-" and build metadata after the last "+", each a list of dot-separated items that compare as numbers
// when both are numbers and as text otherwise; a range is Conan's expression of requires = "name/[...]". [Key] is a byte string whose
// memcmp order is a total order of versions for the stored sort key.
//
// It is a leaf: it imports errs, internal/formats/versionkey and the standard library only.
package version

import (
	"bytes"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// Version is a parsed version. Every text is a version: Conan's Version refuses nothing; what a reference allows is the rule of
// package refs.
type Version struct {
	text  string
	main  []item // the items as written, zeros included: what a range's ~ and ^ bump
	nz    []item // main without its trailing zeros: what compares, so that 1.2 equals 1.2.0
	pre   *qualifier
	build *qualifier
}

// qualifier is a pre-release or build metadata, Conan's Version(qualifier=True): items split by "." alone, trailing zeros dropped.
type qualifier struct {
	text string
	nz   []item
}

// Parse reads s as Conan's Version does: build metadata after the last "+", then a pre-release after the first "-" of what is left,
// then the main items split by ".". Each part is kept as written.
func Parse(s string) Version {
	v := Version{text: s}
	value := s
	if i := strings.LastIndexByte(value, '+'); i >= 0 {
		v.build = newQualifier(value[i+1:])
		value = value[:i]
	}
	if i := strings.IndexByte(value, '-'); i >= 0 {
		v.pre = newQualifier(value[i+1:])
		value = value[:i]
	}
	v.main = items(value)
	v.nz = trimZeros(v.main)
	return v
}

func newQualifier(s string) *qualifier { return &qualifier{text: s, nz: trimZeros(items(s))} }

func items(s string) []item {
	parts := strings.Split(s, ".")
	out := make([]item, len(parts))
	for i, p := range parts {
		out[i] = newItem(p)
	}
	return out
}

func trimZeros(its []item) []item {
	n := len(its)
	for n > 0 && its[n-1].isZero() {
		n--
	}
	return its[:n:n]
}

// String is the version as written.
func (v Version) String() string { return v.text }

// IsPreRelease reports a version with a pre-release, also an empty one ("1.0-").
func (v Version) IsPreRelease() bool { return v.pre != nil }

// Pre is the pre-release as written; ok is false for a version without one.
func (v Version) Pre() (pre string, ok bool) {
	if v.pre == nil {
		return "", false
	}
	return v.pre.text, true
}

// Build is the build metadata as written; ok is false for a version without it.
func (v Version) Build() (build string, ok bool) {
	if v.build == nil {
		return "", false
	}
	return v.build.text, true
}

// Main is the main part's items as written, "1.2.3" of 1.2.3-rc1+b2.
func (v Version) Main() []string {
	out := make([]string, len(v.main))
	for i, it := range v.main {
		out[i] = it.text
	}
	return out
}

// Compare is Conan's order of two versions: the main items without trailing zeros; a pre-release before the release of the same main
// items, whatever their build metadata; two pre-releases by their main items, pre-release items and build metadata; two releases by
// their main items and build metadata. A version without build metadata comes before one with it. Exactly one of a < b, a == b and
// a > b holds for every pair; the order is not transitive where a number meets a text that starts with a digit (2 < 10, 10 < "1a",
// "1a" < 2), as in Conan.
func Compare(a, b Version) int {
	c := compareLists(a.nz, b.nz)
	switch {
	case a.pre != nil && b.pre != nil:
		if c != 0 {
			return c
		}
		if c = compareLists(a.pre.nz, b.pre.nz); c != 0 {
			return c
		}
		return compareQualifiers(a.build, b.build)
	case a.pre != nil:
		if c == 0 {
			return -1
		}
		return c
	case b.pre != nil:
		if c == 0 {
			return 1
		}
		return c
	case c != 0:
		return c
	}
	return compareQualifiers(a.build, b.build)
}

// compareQualifiers orders two build metadata: none before any, else their items.
func compareQualifiers(a, b *qualifier) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	}
	return compareLists(a.nz, b.nz)
}

// Equal is Conan's equality: the main items without trailing zeros, the pre-release and the build metadata equal (1.2 equals 1.2.0,
// 1.0-pre1.0 equals 1.0.0-pre1, 4.0.0+abc differs from 4.0.0+xyz).
func Equal(a, b Version) bool { return Compare(a, b) == 0 }

// The tags of the order's encoding. A list of items ends with endTag, below every item, so that a list sorts before a longer one it is
// the prefix of. A pre-release sorts before the release of its main items (preMark < releaseMark), a version without build metadata
// before one with it (noBuild < hasBuild). An item's class follows where Python's str() puts a number among texts: a text before
// every number (lowText: empty, its first byte below "-", or "-" and then no digit), the negative numbers, a text between them and
// the others (midText: "." or "/" first, or "-" and then a digit or a byte after "9"), the numbers from zero and the texts that start
// with a digit (numeric), a text after every number (highText).
const (
	endTag      = 0x00
	preMark     = 0x01
	releaseMark = 0x02
	noBuild     = 0x01
	hasBuild    = 0x02
	lowText     = 0x01
	negative    = 0x02
	midText     = 0x03
	numeric     = 0x04
	highText    = 0x05
)

// Order is the self-delimiting byte string whose memcmp order is a total order of versions, equal for equal versions. It is
// [Compare]'s order wherever that is transitive. Where it is not, a text that starts with digits is placed by its leading number and
// then by the rest, as a person reads it: 1.1.1w after 1.1.1 and before 1.1.2 and 1.1.10, 9a before 10a. Conan compares such a text
// with a number, or with another such text, as text, and puts 1.1.10 before 1.1.1w and 10a before 9a.
func Order(v Version) []byte {
	k := make([]byte, 0, 2*len(v.text)+8)
	k = list(k, v.nz)
	if v.pre == nil {
		k = append(k, releaseMark)
	} else {
		k = list(append(k, preMark), v.pre.nz)
	}
	if v.build == nil {
		return append(k, noBuild)
	}
	return list(append(k, hasBuild), v.build.nz)
}

func list(k []byte, its []item) []byte {
	for _, it := range its {
		k = itemKey(k, it)
	}
	return append(k, endTag)
}

func itemKey(k []byte, it item) []byte {
	if mag, neg := strings.CutPrefix(it.num, "-"); it.isNum && neg {
		start := len(k) + 1
		k = versionkey.Number(append(k, negative), mag)
		for i := start; i < len(k); i++ {
			k[i] = ^k[i] // the larger magnitude first
		}
		return k
	}
	if it.isNum {
		return versionkey.Text(versionkey.Number(append(k, numeric), it.num), "") // the empty rest of a text below
	}
	t := it.text
	switch {
	case t != "" && isDigit(t[0]):
		d := 0
		for d < len(t) && isDigit(t[d]) {
			d++
		}
		k = versionkey.Number(append(k, numeric), t[:d])
		k = versionkey.Text(k, t[d:]) // never empty: a text of digits alone is a number
		return versionkey.Text(k, t)  // 03b and 3b differ, in their order as text
	case t < "-0":
		return versionkey.Text(append(k, lowText), t)
	case t < "0":
		return versionkey.Text(append(k, midText), t)
	}
	return versionkey.Text(append(k, highText), t)
}

// Key is the stored sort key of a version string (api-and-ui.md Q-API-429). Every string is a version of Conan's, so every key has
// the class [versionkey.Version]; two strings of one version (1.2 and 1.2.0) are told apart by their bytes.
func Key(s string) []byte { return versionkey.Of(Order(Parse(s)), true, s) }

// CompareStrings orders two version strings by [Key].
func CompareStrings(a, b string) int { return bytes.Compare(Key(a), Key(b)) }
