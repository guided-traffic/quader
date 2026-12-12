// Package pep440 is the version rule of the PyPI format (formats/pypi.md R-PYPI-004): PEP 440's versions as the version specifiers
// specification of packaging.python.org defines them. It parses a version in the permissive spelling installers accept, writes its
// normal form and the canonical form a version row is keyed by (Q-PYPI-3), orders two versions, derives the stored sort key whose memcmp
// order is that order (api-and-ui.md R-API-029), and parses and matches specifier sets (`>=3.9`, `==2.5.*`, `~=1.4.2`).
//
// It is a leaf: it imports the standard library and internal/formats/versionkey only, so that the format, its data port and the
// runtime grading of internal/vuln/runtimeeol read a version one way.
package pep440

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// MaxLength bounds a version string as written, white space included (Q-PYPI-22): a file name of at most 255 bytes cannot carry a
// longer one, and the bound keeps every number of the sort key far below the 65,535 digits versionkey.Number can prefix.
const MaxLength = 255

// ErrInvalid is the error of a string that is not a PEP 440 version within [MaxLength].
var ErrInvalid = errors.New("not a PEP 440 version")

// Version is a parsed version. Its numbers are kept as decimal digits without leading zeros ("0" for zero), so a number of any length
// compares exactly; the letters are lowercase. The zero value is no version: use [Parse].
type Version struct {
	original string
	epoch    string   // "0" when the version writes none
	release  []string // at least one number
	preL     string   // "a", "b" or "rc"; "" for no pre-release
	preN     string
	post     string // the post-release number, "" for none
	dev      string // the development release number, "" for none
	hasPost  bool
	hasDev   bool
	local    []string // the local label's segments, lowercase, a numeric one without leading zeros; nil for none
}

// pattern is the version pattern of the specification's appendix (the one of the packaging project), compiled case-insensitively
// and anchored. Go's regexp picks the match a backtracking engine picks, so the groups are the ones packaging reads.
var pattern = regexp.MustCompile(`(?i)^v?` +
	`(?:(?P<epoch>[0-9]+)!)?` +
	`(?P<release>[0-9]+(?:\.[0-9]+)*)` +
	`(?P<pre>[-_.]?(?P<pre_l>alpha|a|beta|b|preview|pre|c|rc)[-_.]?(?P<pre_n>[0-9]+)?)?` +
	`(?P<post>(?:-(?P<post_n1>[0-9]+))|(?:[-_.]?(?P<post_l>post|rev|r)[-_.]?(?P<post_n2>[0-9]+)?))?` +
	`(?P<dev>[-_.]?(?P<dev_l>dev)[-_.]?(?P<dev_n>[0-9]+)?)?` +
	`(?:\+(?P<local>[a-z0-9]+(?:[-_.][a-z0-9]+)*))?$`)

// group indexes of pattern.
var (
	gEpoch   = pattern.SubexpIndex("epoch")
	gRelease = pattern.SubexpIndex("release")
	gPreL    = pattern.SubexpIndex("pre_l")
	gPreN    = pattern.SubexpIndex("pre_n")
	gPost    = pattern.SubexpIndex("post")
	gPostN1  = pattern.SubexpIndex("post_n1")
	gPostN2  = pattern.SubexpIndex("post_n2")
	gDev     = pattern.SubexpIndex("dev")
	gDevN    = pattern.SubexpIndex("dev_n")
	gLocal   = pattern.SubexpIndex("local")
)

// space is the white space PEP 440 ignores around a version: space, tab, newline, carriage return, form feed and vertical tab.
const space = " \t\n\r\f\v"

// Parse reads s as a PEP 440 version: white space around it and a leading "v" are ignored, letters in any case, the separators
// ".", "-" and "_" where the specification allows them, the spellings alpha, beta, c, pre, preview, rev and r, implicit numbers, and
// the post-release "-N". A string that is not ASCII is refused: case folding beyond ASCII would make two spellings one version.
func Parse(s string) (Version, error) {
	if len(s) > MaxLength {
		return Version{}, fmt.Errorf("%w: longer than %d bytes", ErrInvalid, MaxLength)
	}
	t := strings.Trim(s, space)
	for i := 0; i < len(t); i++ {
		if t[i] >= 0x80 {
			return Version{}, fmt.Errorf("%w: %q holds a character that is not ASCII", ErrInvalid, s)
		}
	}
	m := pattern.FindStringSubmatch(t)
	if m == nil {
		return Version{}, fmt.Errorf("%w: %q", ErrInvalid, s)
	}
	v := Version{original: s, epoch: number(m[gEpoch])}
	for n := range strings.SplitSeq(m[gRelease], ".") {
		v.release = append(v.release, number(n))
	}
	if l := strings.ToLower(m[gPreL]); l != "" {
		v.preL, v.preN = preLabel(l), number(m[gPreN])
	}
	if m[gPost] != "" {
		v.hasPost, v.post = true, number(m[gPostN1]+m[gPostN2])
	}
	if m[gDev] != "" {
		v.hasDev, v.dev = true, number(m[gDevN])
	}
	if m[gLocal] != "" {
		for seg := range strings.FieldsFuncSeq(strings.ToLower(m[gLocal]), func(r rune) bool { return r == '.' || r == '-' || r == '_' }) {
			if numeric(seg) {
				seg = number(seg)
			}
			v.local = append(v.local, seg)
		}
	}
	return v, nil
}

// MustParse is Parse for a version known to be valid, such as a constant of a test. It panics otherwise.
func MustParse(s string) Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

// Valid reports whether s is a PEP 440 version.
func Valid(s string) bool {
	_, err := Parse(s)
	return err == nil
}

// preLabel maps a pre-release spelling to its normal form: alpha is a, beta is b, c, pre and preview are rc.
func preLabel(l string) string {
	switch l {
	case "a", "alpha":
		return "a"
	case "b", "beta":
		return "b"
	}
	return "rc"
}

// number returns decimal digits without leading zeros, "0" for zero and for the empty string (an implicit number).
func number(digits string) string {
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return "0"
	}
	return digits
}

func numeric(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// Original returns the string the version was parsed from, verbatim.
func (v Version) Original() string { return v.original }

// String returns the normal form: `[N!]N(.N)*[{a|b|rc}N][.postN][.devN][+local]`, lowercase, numbers without leading zeros, the
// epoch only when it is not 0, the release segments as written (trailing zeros kept), the local label's segments joined by ".".
func (v Version) String() string { return v.format(len(v.release), true) }

// Canonical returns the form a version row is keyed by (Q-PYPI-3): the normal form without the trailing zero release segments, at least
// one segment kept. `1.0`, `1.0.0` and `v1` are one version, `1`; `1.0+cu121` is `1+cu121`. Two versions are the same version exactly
// when their canonical forms are equal, which is when [Compare] says 0.
func (v Version) Canonical() string { return v.format(significant(v.release), true) }

// Public returns the normal form without the local label: the version an index's public part knows.
func (v Version) Public() string { return v.format(len(v.release), false) }

// BaseVersion returns the epoch and the release segments in normal form, without pre-, post-, development release and local label.
func (v Version) BaseVersion() string {
	var b strings.Builder
	v.writeBase(&b, len(v.release))
	return b.String()
}

func (v Version) writeBase(b *strings.Builder, segments int) {
	if v.epoch != "0" {
		b.WriteString(v.epoch)
		b.WriteByte('!')
	}
	b.WriteString(strings.Join(v.release[:segments], "."))
}

func (v Version) format(segments int, local bool) string {
	var b strings.Builder
	v.writeBase(&b, segments)
	if v.preL != "" {
		b.WriteString(v.preL)
		b.WriteString(v.preN)
	}
	if v.hasPost {
		b.WriteString(".post")
		b.WriteString(v.post)
	}
	if v.hasDev {
		b.WriteString(".dev")
		b.WriteString(v.dev)
	}
	if local && v.local != nil {
		b.WriteByte('+')
		b.WriteString(strings.Join(v.local, "."))
	}
	return b.String()
}

// significant returns the number of release segments without the trailing zeros, at least 1.
func significant(release []string) int {
	n := len(release)
	for n > 1 && release[n-1] == "0" {
		n--
	}
	return n
}

// Epoch returns the epoch's digits, "0" when the version writes none.
func (v Version) Epoch() string { return v.epoch }

// Release returns the release segments as decimal digits without leading zeros, trailing zeros as written.
func (v Version) Release() []string { return append([]string(nil), v.release...) }

// Local returns the local label in normal form without the "+", "" for a public version.
func (v Version) Local() string { return strings.Join(v.local, ".") }

// IsPrerelease reports whether the version is a pre-release in PEP 440's sense: it carries a, b or rc, or is a development release.
func (v Version) IsPrerelease() bool { return v.preL != "" || v.hasDev }

// IsPostrelease reports whether the version carries a post-release segment.
func (v Version) IsPostrelease() bool { return v.hasPost }

// IsDevrelease reports whether the version is a development release.
func (v Version) IsDevrelease() bool { return v.hasDev }

// IsLocal reports whether the version carries a local label.
func (v Version) IsLocal() bool { return v.local != nil }
