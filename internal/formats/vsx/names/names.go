// Package names holds the name rules of the VS Code extension format (formats/vsx.md R-VSX-003, Q-VSX-21, Q-VSX-38): an extension ID
// is <namespace>.<name>, each part of the characters Open VSX's server accepts, compared without regard to case; and the gallery's
// identifiers of an extension and a publisher, UUIDs of version 5 of the folded names (R-VSX-009, Q-VSX-11, Q-VSX-35).
//
// The rule is Open VSX's: ExtensionValidator.namePattern "[\w\-\+\$~]+" (Java's \w is [A-Za-z0-9_]), at most DEFAULT_STRING_SIZE 255
// characters, a namespace not "-" alone (validateNamespace, validateExtensionName), and an ID split at its one dot with both parts
// non-empty (NamingUtil.fromExtensionId), read in eclipse/openvsx at tag v1.5.0, commit a2dd0d02439d
// (server/src/main/java/org/eclipse/openvsx/ExtensionValidator.java, util/NamingUtil.java).
//
// It is a leaf: it imports errs and the standard library only.
package names

import (
	"crypto/sha1" //nolint:gosec // RFC 9562 defines a UUID of version 5 by SHA-1; it is an identifier, not a protection
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// MaxPartLength is the longest namespace and the longest name, Open VSX's DEFAULT_STRING_SIZE.
const MaxPartLength = 255

// MaxIDLength is the longest extension ID: two parts of [MaxPartLength] and the dot.
const MaxIDLength = 2*MaxPartLength + 1

// ID is an extension ID in the spelling it was given.
type ID struct {
	Namespace, Name string
}

// ParseID reads s as <namespace>.<name>: exactly one dot, both parts valid by [ValidNamespace] and [ValidName]. The error is 400
// vsx_invalid_name naming what is wrong.
func ParseID(s string) (ID, error) {
	if len(s) > MaxIDLength {
		return ID{}, invalid("extension ID", s, fmt.Sprintf("it is longer than %d characters", MaxIDLength))
	}
	ns, name, ok := strings.Cut(s, ".")
	if !ok || strings.Contains(name, ".") {
		return ID{}, invalid("extension ID", s, "it is not <namespace>.<name> with one dot")
	}
	if err := ValidNamespace(ns); err != nil {
		return ID{}, err
	}
	if err := ValidName(name); err != nil {
		return ID{}, err
	}
	return ID{Namespace: ns, Name: name}, nil
}

// ValidNamespace checks a namespace (VS Code's "publisher") against Open VSX's rule: 1 to 255 of ASCII letters, digits, _, -, +, $
// and ~, and not "-" alone. The error is 400 vsx_invalid_name.
func ValidNamespace(ns string) error {
	if ns == "-" {
		return invalid("namespace", ns, `it is "-" alone`)
	}
	if why := rule(ns); why != "" {
		return invalid("namespace", ns, why)
	}
	return nil
}

// ValidName checks an extension's name against Open VSX's rule: 1 to 255 of ASCII letters, digits, _, -, +, $ and ~. The error is
// 400 vsx_invalid_name.
func ValidName(name string) error {
	if why := rule(name); why != "" {
		return invalid("extension name", name, why)
	}
	return nil
}

func rule(s string) string {
	switch {
	case s == "":
		return "it is empty"
	case len(s) > MaxPartLength:
		return fmt.Sprintf("it is longer than %d characters", MaxPartLength)
	}
	for i := 0; i < len(s); i++ {
		if !nameChar(s[i]) {
			return "it holds a character other than ASCII letters, digits, _, -, +, $ and ~"
		}
	}
	return ""
}

// IDRune reports a character an extension ID may hold.
func IDRune(r rune) bool { return r == '.' || nameChar(r) }

func nameChar[T byte | rune](c T) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.ContainsRune("_-+$~", rune(c))
}

// String is the ID as given, <namespace>.<name>.
func (id ID) String() string { return id.Namespace + "." + id.Name }

// Fold is the ID in lower case, the key every comparison of Quader uses (Q-VSX-21): the row key, the patterns of the delivery and
// exposure rules, the claims and OSV's names. The parts are ASCII, so the fold is ASCII's.
func (id ID) Fold() string { return Fold(id.String()) }

// Equal reports two IDs that name one extension: equal without regard to case.
func (id ID) Equal(other ID) bool { return id.Fold() == other.Fold() }

// Fold is s in lower case, for a namespace or an ID as [ID.Fold] folds it.
func Fold(s string) string { return strings.ToLower(s) }

// GalleryNamespace is the namespace UUID of the gallery's identifiers (Q-VSX-35): the UUID of version 5 of RFC 9562's URL namespace
// and the URL https://guided-traffic.com/products/quader/vsx, computed once and fixed here, so every repository of every installation
// derives the same identifiers.
const GalleryNamespace = "a306056c-5d9e-5f24-bba8-0bdd4adf9583"

// ExtensionUUID is an extension's gallery identifier, its extensionId (R-VSX-009): the UUID of version 5 of the UTF-8 bytes of the
// folded ID in [GalleryNamespace]. Two spellings of one ID have one identifier.
func ExtensionUUID(id ID) string { return uuid5(namespaceBytes, id.Fold()) }

// PublisherUUID is a namespace's gallery identifier, its publisherId (R-VSX-009): the UUID of version 5 of the UTF-8 bytes of the
// folded namespace in [GalleryNamespace]. A namespace holds no dot and an ID always one, so no publisher shares an extension's input.
func PublisherUUID(ns string) string { return uuid5(namespaceBytes, Fold(ns)) }

var namespaceBytes = mustUUIDBytes(GalleryNamespace)

// uuid5 is RFC 9562 section 5.5: SHA-1 of the namespace's 16 bytes and the name, its first 16 bytes with the version 5 and the
// variant 10 set.
func uuid5(namespace [16]byte, name string) string {
	h := sha1.New() //nolint:gosec // RFC 9562's version 5 is defined by SHA-1
	h.Write(namespace[:])
	h.Write([]byte(name))
	var b [16]byte
	copy(b[:], h.Sum(nil))
	b[6] = b[6]&0x0f | 0x50
	b[8] = b[8]&0x3f | 0x80
	return formatUUID(b)
}

func formatUUID(b [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// mustUUIDBytes reads a UUID in its canonical form of 36 characters; it panics on any other, since it only reads constants.
func mustUUIDBytes(s string) [16]byte {
	var b [16]byte
	hex := strings.ReplaceAll(s, "-", "")
	if len(s) != 36 || len(hex) != 32 {
		panic("names: no canonical UUID: " + s)
	}
	for i := range b {
		hi, lo := unhex(hex[2*i]), unhex(hex[2*i+1])
		if hi < 0 || lo < 0 {
			panic("names: no canonical UUID: " + s)
		}
		b[i] = byte(hi<<4 | lo) //nolint:gosec // two hexadecimal digits are below 256
	}
	return b
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}
	return -1
}

func invalid(what, s, why string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeVSXInvalidName, fmt.Sprintf("The %s %q is refused: %s.", what, short(s), why))
}

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
