package names

import (
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// The reserved words of pub's lib/src/utils.dart at the revision the Dart SDK 3.14.4 pins (eca8f8ada939be70f0be3189db31e421dd0be7fd),
// copied here so that a change of the list in names.go shows.
var pubReservedWords = []string{
	"abstract", "as", "assert", "await", "break", "case", "catch", "class", "const", "continue", "covariant", "default", "deferred",
	"do", "else", "enum", "export", "extends", "external", "false", "final", "finally", "for", "hide", "if", "implements", "import",
	"in", "inline", "interface", "is", "late", "library", "mixin", "new", "null", "of", "on", "operator", "part", "required",
	"rethrow", "return", "sealed", "set", "super", "switch", "this", "throw", "true", "try", "type", "var", "void", "while", "with",
	"yield",
}

// R-PUB-003: a package name follows the client's rule (NameValidator._checkName of pub's lib/src/validator/name.dart at the revision
// above): letters, digits and _, the first a letter or _, no reserved word in lower case; upper case accepted; Quader's bound of 64.
func TestR_PUB_003_NamesFollowTheClientsRule(t *testing.T) {
	allowed := []string{
		"http", "acme_core", "Acme_core", "_private", "a", "A", "flutter_lints", "a1", "x_", strings.Repeat("a", MaxLength),
		// Reserved in Dart, but left out of pub's list since packages of these names exist.
		"async", "base", "dynamic", "extension", "factory", "get", "show", "static", "sync", "typedef", "when",
		// A reserved word only as part of a name.
		"classes", "if_", "new_thing",
	}
	for _, name := range allowed {
		if err := Valid(name); err != nil {
			t.Errorf("Valid(%q): %v", name, err)
		}
	}
	refused := map[string]string{
		"":                      "it is empty",
		strings.Repeat("a", 65): "longer than 64",
		"1abc":                  "first character",
		"9":                     "first character",
		"a-b":                   "a character other than",
		"a.b":                   "a character other than",
		"a b":                   "a character other than",
		"ä":                     "a character other than",
		"aä":                    "a character other than",
		"a/b":                   "a character other than",
		"a\x00":                 "a character other than",
		"-a":                    "a character other than",
		"Class":                 "reserved word",
		"NULL":                  "reserved word",
		"Await":                 "reserved word",
	}
	for _, w := range pubReservedWords {
		refused[w] = "reserved word"
	}
	for name, why := range refused {
		var e *errs.Error
		if err := Valid(name); !errors.As(err, &e) || e.Code != errs.CodePubInvalidName || !strings.Contains(e.Detail, why) {
			t.Errorf("Valid(%q) = %v, want pub_invalid_name for %q", name, err, why)
		}
	}
	if len(reserved) != len(pubReservedWords) {
		t.Errorf("names.go lists %d reserved words, pub %d", len(reserved), len(pubReservedWords))
	}
}

// R-PUB-003: a local holds one spelling per name ignoring case; the fold is the key of that spelling.
func TestR_PUB_003_OneSpellingPerNameIgnoringCase(t *testing.T) {
	if Fold("Acme_core") != Fold("acme_core") || Fold("ACME_CORE") != "acme_core" || Fold("http") != "http" {
		t.Error("Fold does not fold case")
	}
	if Fold("acme_core") == Fold("acme_core2") {
		t.Error("Fold folds two names into one")
	}
}
