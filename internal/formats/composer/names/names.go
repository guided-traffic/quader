// Package names holds Composer's package names (formats/composer.md R-COMPOSER-003, Q-COMPOSER-7): the rule of hasPackageNamingError of
// Composer 2.11.4's src/Composer/Package/Loader/ValidatingArrayLoader.php, the platform packages of PlatformRepository's
// PLATFORM_PACKAGE_REGEX, and Quader's bound of 214 bytes. A leaf: it imports errs and the standard library only.
//
// PHP's "i" flag folds ASCII letters only; the expressions spell both cases instead of using Go's (?i), which also folds "ſ" and the
// Kelvin sign. Their possessive quantifiers are dropped: the loops they guard can give back nothing that would let a match succeed.
package names

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// MaxBytes bounds a package name (R-COMPOSER-003).
const MaxBytes = 214

var (
	reName     = regexp.MustCompile(`^[A-Za-z0-9](?:[_.-]?[A-Za-z0-9]+)*/[A-Za-z0-9](?:(?:[_.]|-{1,2})?[A-Za-z0-9]+)*$`)
	rePlatform = regexp.MustCompile(`^(?:[Pp][Hh][Pp](?:-64[Bb][Ii][Tt]|-[Ii][Pp][Vv]6|-[Zz][Tt][Ss]|-[Dd][Ee][Bb][Uu][Gg])?|[Hh][Hh][Vv][Mm]|` +
		`(?:[Ee][Xx][Tt]|[Ll][Ii][Bb])-[A-Za-z0-9](?:[_.-]?[A-Za-z0-9]+)*|` +
		`[Cc][Oo][Mm][Pp][Oo][Ss][Ee][Rr](?:-(?:[Pp][Ll][Uu][Gg][Ii][Nn]|[Rr][Uu][Nn][Tt][Ii][Mm][Ee])-[Aa][Pp][Ii])?)$`)
	reUpper   = regexp.MustCompile(`[A-Z]`)
	reSuggest = regexp.MustCompile(`([a-z])([A-Z])|([A-Z])([A-Z][a-z])`)
)

var reserved = [...]string{
	"nul", "con", "prn", "aux", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9", "lpt1",
	"lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9",
}

// IsPlatformPackage is PlatformRepository::isPlatformPackage: php and its variants, hhvm, ext-… and lib-…, composer and its two API
// packages, in any case.
func IsPlatformPackage(name string) bool { return rePlatform.MatchString(name) }

// NamingError is ValidatingArrayLoader::hasPackageNamingError: Composer's sentence for a name outside its rule, "" for a name inside it
// or a platform package. isLink is the check of a link's target, whose upper-case sentence names the name in lower case instead of a
// suggestion.
func NamingError(name string, isLink bool) string {
	if IsPlatformPackage(name) {
		return ""
	}
	if !reName.MatchString(name) {
		return name + ` is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be ` +
			`words separated by -, . or _. The complete name should match "^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$".`
	}
	vendor, pkg, _ := strings.Cut(asciiLower(name), "/")
	for _, r := range reserved {
		if vendor == r || pkg == r {
			return name + " is reserved, package and vendor names can not match any of: " + strings.Join(reserved[:], ", ") + "."
		}
	}
	if strings.HasSuffix(name, ".json") {
		return name + " is invalid, package names can not end in .json, consider renaming it or perhaps using a -json suffix instead."
	}
	if reUpper.MatchString(name) {
		if isLink {
			return name + " is invalid, it should not contain uppercase characters. Please use " + asciiLower(name) + " instead."
		}
		return name + " is invalid, it should not contain uppercase characters. We suggest using " + Suggest(name) + " instead."
	}
	return ""
}

// Suggest is the name Composer suggests for a name with upper-case letters: a "-" between a lower-case and an upper-case letter and
// before the last of a run of capitals that starts a word, then everything in lower case ("Acme/HelloWorld" gives "acme/hello-world").
func Suggest(name string) string {
	return asciiLower(reSuggest.ReplaceAllString(name, "${1}${3}-${2}${4}"))
}

// Valid checks a package name a repository holds: Composer's rule (a platform package is no package a repository holds) and at most
// MaxBytes. A name outside them is 422 composer_invalid_name with Composer's sentence.
func Valid(name string) error {
	if len(name) > MaxBytes {
		return errs.E(errs.Unprocessable, errs.CodeComposerInvalidName,
			fmt.Sprintf("The package name %q is longer than %d bytes.", short(name), MaxBytes))
	}
	if IsPlatformPackage(name) {
		return errs.E(errs.Unprocessable, errs.CodeComposerInvalidName,
			fmt.Sprintf("%s is a platform package, which no repository holds; a package name is <vendor>/<package>.", name))
	}
	if msg := NamingError(name, false); msg != "" {
		return errs.E(errs.Unprocessable, errs.CodeComposerInvalidName, msg)
	}
	return nil
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}
