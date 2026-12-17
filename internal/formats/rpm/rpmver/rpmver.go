// Package rpmver holds the version order and the name grammar of RPM packages (formats/rpm.md R-RPM-004): rpm's rpmvercmp, the
// <EVR> of a package and its order, and the grammar of a package name. It is a leaf: the format, its data port, the metadata merge and
// the advisory matching order versions one way.
package rpmver

import (
	"strconv"
	"strings"
)

// MaxNameBytes is the longest package name Quader takes (R-RPM-004).
const MaxNameBytes = 255

// ValidName reports whether s is a package name of R-RPM-004: letters, digits and "._+-", starting with a letter or a digit, at most
// 255 bytes. The name is case-sensitive; the check folds nothing.
func ValidName(s string) bool {
	if s == "" || len(s) > MaxNameBytes || !isAlnum(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; !isAlnum(c) && c != '.' && c != '_' && c != '+' && c != '-' {
			return false
		}
	}
	return true
}

// EVR is the version of a package: epoch, version and release. An empty Epoch is epoch 0.
type EVR struct {
	Epoch   string
	Version string
	Release string
}

// ParseEVR splits "[<epoch>:]<version>[-<release>]" as rpm does: the epoch is the part before the first colon when it is all digits,
// the release the part after the last hyphen. It validates nothing beyond that; Compare orders any value.
func ParseEVR(s string) EVR {
	var v EVR
	if i := strings.IndexByte(s, ':'); i >= 0 && allDigits(s[:i]) {
		v.Epoch, s = s[:i], s[i+1:]
	}
	if i := strings.LastIndexByte(s, '-'); i >= 0 {
		v.Version, v.Release = s[:i], s[i+1:]
	} else {
		v.Version = s
	}
	return v
}

// String writes the <EVR> of R-RPM-004: the epoch only when it is not 0, the release after a hyphen when there is one.
func (v EVR) String() string {
	var b strings.Builder
	if e := strings.TrimLeft(v.Epoch, "0"); e != "" {
		b.WriteString(e)
		b.WriteByte(':')
	}
	b.WriteString(v.Version)
	if v.Release != "" {
		b.WriteByte('-')
		b.WriteString(v.Release)
	}
	return b.String()
}

// EpochNumber is the epoch as a number: 0 when it is empty or no number that fits 32 bits, as rpm reads an INT32 tag.
func (v EVR) EpochNumber() uint32 {
	n, err := strconv.ParseUint(v.Epoch, 10, 32)
	if err != nil {
		return 0
	}
	return uint32(n)
}

// CompareEVR orders two versions as rpm orders packages: the epoch numerically, then the version, then the release, each by Compare.
func CompareEVR(a, b EVR) int {
	if c := cmpEpoch(a.Epoch, b.Epoch); c != 0 {
		return c
	}
	if c := Compare(a.Version, b.Version); c != 0 {
		return c
	}
	return Compare(a.Release, b.Release)
}

// cmpEpoch compares two epochs as decimal numbers of any length; an empty epoch is 0.
func cmpEpoch(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// Compare is rpm's rpmvercmp: negative when a is older than b, zero when they are equal, positive when a is newer. Both are split
// into segments of ASCII digits and of ASCII letters; every other byte separates. Digits compare as numbers and are newer than
// letters; letters compare as bytes; '~' sorts before anything, the end included; '^' sorts after the end and before anything else.
func Compare(a, b string) int {
	if a == b {
		return 0
	}
	one, two := a, b
	for one != "" || two != "" {
		one, two = skipSeparators(one), skipSeparators(two)
		if c, ok := tilde(&one, &two); ok {
			if c != 0 {
				return c
			}
			continue
		}
		if c, ok := caret(&one, &two); ok {
			if c != 0 {
				return c
			}
			continue
		}
		if one == "" || two == "" {
			break
		}
		var s1, s2 string
		num := isDigit(one[0])
		if num {
			s1, one = cut(one, isDigit)
			s2, two = cut(two, isDigit)
		} else {
			s1, one = cut(one, isAlpha)
			s2, two = cut(two, isAlpha)
		}
		if s2 == "" {
			// The segments are of different kinds: a number is newer than letters.
			if num {
				return 1
			}
			return -1
		}
		if num {
			s1, s2 = strings.TrimLeft(s1, "0"), strings.TrimLeft(s2, "0")
			if len(s1) != len(s2) {
				if len(s1) > len(s2) {
					return 1
				}
				return -1
			}
		}
		if c := strings.Compare(s1, s2); c != 0 {
			return c
		}
	}
	switch {
	case one == "" && two == "":
		return 0
	case one == "":
		return -1
	default:
		return 1
	}
}

// tilde handles the separator '~', which sorts before everything: ok when either string is at one.
func tilde(one, two *string) (int, bool) {
	t1, t2 := strings.HasPrefix(*one, "~"), strings.HasPrefix(*two, "~")
	switch {
	case !t1 && !t2:
		return 0, false
	case !t1:
		return 1, true
	case !t2:
		return -1, true
	}
	*one, *two = (*one)[1:], (*two)[1:]
	return 0, true
}

// caret handles the separator '^', which sorts after the end of a string and before anything else: ok when either string is at one.
func caret(one, two *string) (int, bool) {
	c1, c2 := strings.HasPrefix(*one, "^"), strings.HasPrefix(*two, "^")
	switch {
	case !c1 && !c2:
		return 0, false
	case *one == "":
		return -1, true
	case *two == "":
		return 1, true
	case !c1:
		return 1, true
	case !c2:
		return -1, true
	}
	*one, *two = (*one)[1:], (*two)[1:]
	return 0, true
}

func skipSeparators(s string) string {
	i := 0
	for i < len(s) && !isAlnum(s[i]) && s[i] != '~' && s[i] != '^' {
		i++
	}
	return s[i:]
}

func cut(s string, class func(byte) bool) (string, string) {
	i := 0
	for i < len(s) && class(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isAlnum(c byte) bool { return isDigit(c) || isAlpha(c) }
