// Package names holds the name rules of the pub format (formats/pub.md R-PUB-003, Q-PUB-5): the rule `dart pub publish` checks a
// package name against (NameValidator of pub's lib/src/validator/name.dart and reservedWords of lib/src/utils.dart, at the revision the
// Dart SDK 3.14.4 pins), Quader's bound, and the fold that keeps one spelling per name in a local repository.
//
// It is a leaf: it imports errs and the standard library only.
package names

import (
	"fmt"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// MaxLength is the longest package name, Quader's bound: pub has none.
const MaxLength = 64

// reserved is pub's reservedWords: Dart's reserved words a package name may not be in lower case. pub leaves async, base, dynamic,
// extension, factory, get, show, static, sync, typedef and when out, since packages of those names already exist.
var reserved = [...]string{
	"abstract", "as", "assert", "await", "break", "case", "catch", "class", "const", "continue", "covariant", "default",
	"deferred", "do", "else", "enum", "export", "extends", "external", "false", "final", "finally", "for", "hide", "if",
	"implements", "import", "in", "inline", "interface", "is", "late", "library", "mixin", "new", "null", "of", "on",
	"operator", "part", "required", "rethrow", "return", "sealed", "set", "super", "switch", "this", "throw", "true", "try",
	"type", "var", "void", "while", "with", "yield",
}

// Valid checks name against the client's rule: ASCII letters, digits and "_", the first a letter or "_", no Dart reserved word in
// lower case, and at most [MaxLength] characters. Upper case is accepted, as the client only warns about it. The error is 400
// pub_invalid_name naming the rule.
func Valid(name string) error {
	if why := rule(name); why != "" {
		return errs.E(errs.Invalid, errs.CodePubInvalidName, fmt.Sprintf("The package name %q is refused: %s.", short(name), why))
	}
	return nil
}

func rule(name string) string {
	switch {
	case name == "":
		return "it is empty"
	case len(name) > MaxLength:
		return fmt.Sprintf("it is longer than %d characters", MaxLength)
	}
	for i := 0; i < len(name); i++ {
		if c := name[i]; !letter(c) && c != '_' && (c < '0' || c > '9') {
			return "it holds a character other than ASCII letters, digits and _"
		}
	}
	if !letter(name[0]) && name[0] != '_' {
		return "its first character is not an ASCII letter or _"
	}
	if slices.Contains(reserved[:], strings.ToLower(name)) {
		return "it is a reserved word of Dart"
	}
	return ""
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// Fold is the key under which a local repository holds one spelling of a name (Q-PUB-5): the name in lower case, so that Acme_core and
// acme_core are one package there. The name as written stays the package's identity in every path a client asks.
func Fold(name string) string { return strings.ToLower(name) }

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
