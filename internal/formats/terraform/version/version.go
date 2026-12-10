// Package version is the version rule of the Terraform format (formats/terraform.md R-TF-003): semantic versioning 2.0.0 without build
// metadata. A version is parsed strictly (no leading zero, no empty identifier); an uploaded version may carry a leading "v", which is
// dropped before it is stored. Two versions are ordered by the precedence of semantic versioning, and [Key] is a byte string whose
// memcmp order is that precedence, so that PostgreSQL orders a version list by an index.
//
// It is a leaf: it imports the standard library and versionkey only.
package version

import (
	"bytes"
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// MaxLength bounds a version string.
const MaxLength = 128

// ErrInvalid is the error of a string that is not a semantic version 2.0.0 without build metadata within [MaxLength].
var ErrInvalid = errors.New("not a semantic version 2.0.0 without build metadata")

// Semver is a parsed version: the three numbers as their digits, which have no leading zero, and the pre-release identifiers.
type Semver struct {
	// String is the version as stored: without a leading "v".
	String              string
	Major, Minor, Patch string
	// Pre are the dot-separated identifiers of the pre-release, nil for a release.
	Pre []string
}

// Parse reads s as a semantic version 2.0.0 (https://semver.org/spec/v2.0.0.html) without build metadata and without a leading "v":
// the form a version is stored and served in.
func Parse(s string) (Semver, error) {
	if s == "" || len(s) > MaxLength || strings.ContainsRune(s, '+') {
		return Semver{}, ErrInvalid
	}
	v := Semver{String: s}
	core := s
	if i := strings.IndexByte(core, '-'); i >= 0 {
		pre := core[i+1:]
		core = core[:i]
		if !identifiers(pre) {
			return Semver{}, ErrInvalid
		}
		v.Pre = strings.Split(pre, ".")
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Semver{}, ErrInvalid
	}
	for _, p := range parts {
		if !numeric(p) || (len(p) > 1 && p[0] == '0') {
			return Semver{}, ErrInvalid
		}
	}
	v.Major, v.Minor, v.Patch = parts[0], parts[1], parts[2]
	return v, nil
}

// ParseUpload reads the version of an upload's path (R-TF-003): a leading "v" is dropped, build metadata is refused.
func ParseUpload(s string) (Semver, error) {
	return Parse(strings.TrimPrefix(s, "v"))
}

// Valid reports whether s is a version in its stored form.
func Valid(s string) bool {
	_, err := Parse(s)
	return err == nil
}

// identifiers checks the pre-release: dot-separated identifiers of [0-9A-Za-z-], a numeric one without a leading zero.
func identifiers(s string) bool {
	if s == "" {
		return false
	}
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		for i := 0; i < len(id); i++ {
			c := id[i]
			if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '-' {
				return false
			}
		}
		if numeric(id) && len(id) > 1 && id[0] == '0' {
			return false
		}
	}
	return true
}

func numeric(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// The tags of the precedence encoding. A pre-release sorts before the release of its core (preMark < releaseMark); inside a pre-release
// a numeric identifier sorts before an alphanumeric one (numTag < alphaTag) and the end of the list before any identifier (endTag), so a
// shorter list precedes a longer one it is the prefix of.
const (
	endTag      = 0x00
	preMark     = 0x01
	releaseMark = 0x02
	numTag      = 0x02
	alphaTag    = 0x03
)

// Precedence is the self-delimiting byte string whose memcmp order is the precedence of semantic versioning.
func Precedence(v Semver) []byte {
	k := make([]byte, 0, 16+len(v.String))
	for _, n := range []string{v.Major, v.Minor, v.Patch} {
		k = versionkey.Number(k, n)
	}
	if v.Pre == nil {
		return append(k, releaseMark)
	}
	k = append(k, preMark)
	for _, id := range v.Pre {
		if numeric(id) {
			k = versionkey.Number(append(k, numTag), id)
			continue
		}
		k = versionkey.Text(append(k, alphaTag), id)
	}
	return append(k, endTag)
}

// Key is the stored sort key of a version string (api-and-ui.md Q-API-429): the precedence for a version, the string alone for one
// that is not.
func Key(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	return versionkey.Of(Precedence(v), true, s)
}

// Compare orders two version strings by precedence; a string that is no version sorts before every version, two such strings by their
// bytes.
func Compare(a, b string) int { return bytes.Compare(Key(a), Key(b)) }
