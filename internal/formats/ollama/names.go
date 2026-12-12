package ollama

import (
	"encoding/hex"
	"strings"
)

// The grammar of R-OLL-002, as Ollama's own ParseNameBare and isValidPart read a name (types/model/name.go): a namespace is 1 to 80 of
// [A-Za-z0-9_-], a model and a tag 1 to 80 of [A-Za-z0-9_.-], each starting with an ASCII letter, a digit or '_'. A digest is sha256:
// and 64 lower-case hexadecimal digits. Ollama compares names without regard to case, so Quader folds a name and a tag to lower case
// for storage and every decision (Q-OLL-3).
const (
	// MaxPartBytes bounds a namespace, a model and a tag.
	MaxPartBytes = 80
	// MaxNameBytes bounds a name, "<namespace>/<model>".
	MaxNameBytes = 2*MaxPartBytes + 1
)

// patternChars are the characters of a name pattern (R-AUTHZ-005); a string that holds one is a pattern and is not checked against
// the grammar.
const patternChars = `*?[]{},!\`

func alnumOrUnderscore(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// validPart is isValidPart of Ollama for a namespace (dots refused) or a model and a tag (dots allowed).
func validPart(s string, dots bool) bool {
	if s == "" || len(s) > MaxPartBytes || !alnumOrUnderscore(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '-', alnumOrUnderscore(c):
		case c == '.' && dots:
		default:
			return false
		}
	}
	return true
}

// ValidNamespace reports whether s is a namespace.
func ValidNamespace(s string) bool { return validPart(s, false) }

// ValidModel reports whether s is a model's part of a name.
func ValidModel(s string) bool { return validPart(s, true) }

// ValidTag reports whether s is a tag, in any case.
func ValidTag(s string) bool { return validPart(s, true) }

// ValidName reports whether s is a name, "<namespace>/<model>", in any case.
func ValidName(s string) bool {
	ns, model, ok := strings.Cut(s, "/")
	return ok && ValidNamespace(ns) && ValidModel(model)
}

// FoldName returns the name a repository stores and decides on: s in lower case; ok is false for a string outside the grammar.
func FoldName(s string) (string, bool) {
	if !ValidName(s) {
		return "", false
	}
	return strings.ToLower(s), true
}

// FoldTag returns the tag a repository stores: s in lower case; ok is false for a string outside the grammar.
func FoldTag(s string) (string, bool) {
	if !ValidTag(s) {
		return "", false
	}
	return strings.ToLower(s), true
}

// ValidDigest reports whether s is a digest: sha256: and 64 lower-case hexadecimal digits.
func ValidDigest(s string) bool {
	_, ok := ParseDigest(s)
	return ok
}

// ParseDigest reads a digest into the 32 bytes it names.
func ParseDigest(s string) (d [32]byte, ok bool) {
	h, found := strings.CutPrefix(s, "sha256:")
	if !found || len(h) != 64 || strings.ToLower(h) != h {
		return d, false
	}
	if _, err := hex.Decode(d[:], []byte(h)); err != nil {
		return d, false
	}
	return d, true
}

// DigestText is "sha256:<hex>" of 32 bytes.
func DigestText(d [32]byte) string { return "sha256:" + hex.EncodeToString(d[:]) }

// names is the package-name rule of the format (R-OLL-002, R-AUTHZ-005): a package is a name, folded to lower case. A pattern is
// folded as well, which leaves its pattern characters as they are, so that it matches the folded names.
type names struct{}

func (names) Normalize(s string) (string, bool) {
	if strings.ContainsAny(s, patternChars) {
		return strings.ToLower(s), true
	}
	return FoldName(s)
}
