// Package apkfile reads a v2 apk package (apk-v2(5), formats/alpine.md R-APK-003) in one pass: its gzip members, the signature
// members ahead of the control member, the control member's .PKGINFO, the identity (the SHA-1 of the compressed control member) and
// the data member's SHA-256, which must equal datahash. It never unpacks the data member. It also holds what the v2 and v3 readers and
// the index writers share: the package info an index lists (Info), the identity's text form, the gzip-member splitter, the
// signature members of a v2 package and a v2 index, and the bounds. It imports only the standard library, errs, untrusted and the
// apk version leaf, and it is written from the manual pages and observed bytes, not from apk-tools' code (Q-APK-13).
package apkfile

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Bounds of the format (R-APK-003).
const (
	// MaxSignatures is the number of signature members (v2) or blocks (v3) a file may carry.
	MaxSignatures = 8
	// MaxSignatureBytes bounds one signature: apk reads none larger.
	MaxSignatureBytes = 64 << 10
	// MaxNameBytes bounds a package name (R-APK-005).
	MaxNameBytes = 128
)

// Info is the package info an index lists for a package, the same for a v2 and a v3 package (apk-package(5)).
type Info struct {
	Name    string
	Version string
	// Hash is the identity: the 20-byte SHA-1 of a v2 package's compressed control member, the 32-byte SHA-256 of a v3 package's
	// ADB block.
	Hash          []byte
	Description   string
	Arch          string
	License       string
	Origin        string
	Maintainer    string
	URL           string
	Commit        string // the repository commit in hexadecimal
	BuildTime     int64
	InstalledSize int64
	// FileSize is the size of the package file; a reader sets it to the bytes it read.
	FileSize         int64
	ProviderPriority int64
	Depends          []version.Dependency
	Provides         []version.Dependency
	Replaces         []version.Dependency
	InstallIf        []version.Dependency
	Recommends       []version.Dependency
	Layer            int64
	Tags             []string
}

// Checksum returns the identity in the text form of an index's C: field: Q1 and the base64 of a SHA-1, Q2 and that of a SHA-256.
func (i Info) Checksum() string {
	switch len(i.Hash) {
	case 20:
		return "Q1" + base64.StdEncoding.EncodeToString(i.Hash)
	case 32:
		return "Q2" + base64.StdEncoding.EncodeToString(i.Hash)
	}
	return ""
}

// ErrChecksum is the error of a C: value that is not Q1 with a SHA-1 or Q2 with a SHA-256.
var ErrChecksum = errors.New("not an apk identity")

// ParseChecksum reads the text form Checksum writes.
func ParseChecksum(s string) ([]byte, error) {
	if len(s) < 2 {
		return nil, ErrChecksum
	}
	want := map[string]int{"Q1": 20, "Q2": 32}[s[:2]]
	b, err := base64.StdEncoding.Strict().DecodeString(s[2:])
	if want == 0 || err != nil || len(b) != want {
		return nil, ErrChecksum
	}
	return b, nil
}

// ValidName reports whether s is a package name of R-APK-005: 1 to 128 characters of [A-Za-z0-9._+-], not starting with "-" or ".".
func ValidName(s string) bool {
	if s == "" || len(s) > MaxNameBytes || s[0] == '-' || s[0] == '.' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !isAlnum(c) && c != '.' && c != '_' && c != '+' && c != '-' {
			return false
		}
	}
	return true
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// ValidArch reports whether s can be an architecture: 1 to 64 characters of [A-Za-z0-9._+-] starting with a letter or a digit, as a
// directory name of R-APK-002.
func ValidArch(s string) bool {
	return s != "" && len(s) <= 64 && isAlnum(s[0]) && ValidName(s)
}

// Check applies the rules of R-APK-005 to the name, the version and the architecture of an Info; its error is the detail a reader
// puts into its refusal.
func (i Info) Check() error {
	switch {
	case !ValidName(i.Name):
		return fmt.Errorf("the name %q is not an apk package name", shorten(i.Name))
	case !version.Valid(i.Version):
		return fmt.Errorf("the version %q is not an apk version", shorten(i.Version))
	case !ValidArch(i.Arch):
		return fmt.Errorf("the architecture %q is not an architecture name", shorten(i.Arch))
	}
	return nil
}

func shorten(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}

// Invalid is the error of a package the readers refuse: 422 apk_package_invalid with the detail.
func Invalid(detail string) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodeAPKPackageInvalid, "The file is not a valid apk package: "+detail+".")
}

// Digests are the hashes of one stretch of bytes: a compressed control member or an index member.
type Digests struct {
	SHA1   []byte
	SHA256 []byte
	SHA512 []byte
}

// InvalidIndex is the error of an index the readers refuse: 422 content_refused with the detail. A remote maps it to its own answer
// (R-APK-015).
func InvalidIndex(detail string) *errs.Error {
	return untrusted.Refused("The file is not a valid apk index: " + detail + ".")
}
