// Package semver holds the version rules of the Composer format (formats/composer.md R-COMPOSER-004, Q-COMPOSER-8): versions normalized,
// their stability, their order and Composer's version constraints, ported from composer/semver 3.6.0 (the version Composer 2.11.4 locks):
// VersionParser's normalize, normalizeBranch, parseStability, parseNumericAliasPrefix and parseConstraints, Constraint's and
// MultiConstraint's matches, and Comparator, over PHP's version_compare (php-src, ext/standard/versioning.c). A version or a constraint
// reads here as Composer reads it, so that an advisory's range, an exposure's range, a dependency and the runtime mean what Composer
// means.
//
// PHP's regular expressions are kept with their semantics: a case-insensitive one matches ASCII letters only (PCRE without the u flag),
// a "$" without the D flag also matches before a final newline, and a possessive quantifier, which Go's regexp does not have, stands
// where giving characters back could not change the match.
//
// It is a leaf: it imports errs, internal/formats/versionkey (the sort key, key.go) and the standard library only.
package semver

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// The bounds of R-COMPOSER-004.
const (
	// MaxVersionBytes bounds a version.
	MaxVersionBytes = 256
	// MaxConstraintBytes bounds a constraint.
	MaxConstraintBytes = 1024
	// MaxAlternatives bounds the alternatives of a constraint (its parts joined by "||" or "|").
	MaxAlternatives = 64
)

// Stability is a version's stability as Composer names it.
type Stability string

// The stabilities, from the least stable.
const (
	Dev    Stability = "dev"
	Alpha  Stability = "alpha"
	Beta   Stability = "beta"
	RC     Stability = "RC"
	Stable Stability = "stable"
)

// modifier is VersionParser's $modifierRegex in lower case, for a match against a string folded to lower case: the stability, its
// numbers and a dev suffix.
const modifier = `[._-]?(?:(stable|beta|b|rc|alpha|a|patch|pl|p)((?:[.-]?[0-9]+)*)?)?([.-]?dev)?`

// eol is PCRE's "$" without the D flag: the end, or before a newline that ends the string.
const eol = `\n?$`

var (
	reStability    = regexp.MustCompile(modifier + `(?:\+[^\n]*)?` + eol)
	reAlias        = regexp.MustCompile(`^([^,\s\v]+) +as +([^,\s\v]+)` + eol)
	reFlag         = regexp.MustCompile(`@(?:stable|rc|beta|alpha|dev)` + eol)
	reBuild        = regexp.MustCompile(`^([^,\s\v+]+)\+[^\s\v]+` + eol)
	reClassical    = regexp.MustCompile(`^v?([0-9]{1,5})(\.[0-9]+)?(\.[0-9]+)?(\.[0-9]+)?` + modifier + eol)
	reDate         = regexp.MustCompile(`^v?([0-9]{4}(?:[.:-]?[0-9]{2}){1,6}(?:[.:-]?[0-9]{1,3}){0,2})` + modifier + eol)
	reDevBranch    = regexp.MustCompile(`(.*?)[.-]?dev` + eol)
	reBranch       = regexp.MustCompile(`^v?([0-9]+)(\.(?:[0-9]+|[x*]))?(\.(?:[0-9]+|[x*]))?(\.(?:[0-9]+|[x*]))?` + eol)
	reNumericAlias = regexp.MustCompile(`^((?:[0-9]+\.)*[0-9]+)(?:\.x)?-dev` + eol)
	reNonDigit     = regexp.MustCompile(`[^0-9]`)
)

// match runs re against s folded to lower case in ASCII (PCRE's i flag without u) and returns the groups as s spells them: "" for a
// group that took no part. nil when re does not match.
func match(re *regexp.Regexp, s string) []string {
	idx := re.FindStringSubmatchIndex(asciiLower(s))
	if idx == nil {
		return nil
	}
	out := make([]string, len(idx)/2)
	for i := range out {
		if idx[2*i] >= 0 {
			out[i] = s[idx[2*i]:idx[2*i+1]]
		}
	}
	return out
}

func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// ParseStability is VersionParser::parseStability: dev for a dev- branch or a version ending in -dev, else the stability its modifier
// names (beta for b, alpha for a, RC for rc), else stable. A patch is stable.
func ParseStability(version string) Stability {
	version = stripRef(version)
	if strings.HasPrefix(version, "dev-") || strings.HasSuffix(version, "-dev") {
		return Dev
	}
	m := match(reStability, version)
	if m == nil {
		return Stable
	}
	if m[3] != "" {
		return Dev
	}
	switch strings.ToLower(m[1]) {
	case "beta", "b":
		return Beta
	case "alpha", "a":
		return Alpha
	case "rc":
		return RC
	}
	return Stable
}

// stripRef is parseStability's preg_replace of "{#.+$}" by nothing, where "." does not cross a newline: the first "#" whose rest to the
// end (or to a final newline) holds no newline and at least one character is removed with that rest.
func stripRef(v string) string {
	for i := 0; i < len(v); i++ {
		if v[i] != '#' {
			continue
		}
		rest := strings.TrimSuffix(v[i+1:], "\n")
		if rest != "" && !strings.Contains(rest, "\n") {
			return v[:i] + v[i+1+len(rest):]
		}
	}
	return v
}

// Normalize is VersionParser::normalize (R-COMPOSER-004): the version a "version_normalized" holds. An alias ("1.0 as 2.0") and a
// stability flag ("@dev") are stripped, master, trunk and default become dev- branches, a dev- branch keeps its name, build metadata is
// dropped, a classical version gets four numbers and its stability, a date version its numbers joined by dots, a numeric branch
// ("2.x-dev") nines. A version longer than [MaxVersionBytes], or whose normalized form is ("1A" gives "1.0.0.0-alpha"), or that does
// not normalize is 422 composer_invalid_version.
func Normalize(version string) (string, error) {
	if len(version) > MaxVersionBytes {
		return "", invalidVersion(fmt.Sprintf("The version %q is longer than %d bytes.", short(version), MaxVersionBytes))
	}
	n, err := normalize(version, version)
	if err != nil {
		return "", invalidVersion(err.Error())
	}
	if len(n) > MaxVersionBytes {
		return "", invalidVersion(fmt.Sprintf("The version %q normalizes to more than %d bytes.", short(version), MaxVersionBytes))
	}
	return n, nil
}

// normalize is the port; full is the whole string an alias was taken from, for the message.
func normalize(version, full string) (string, error) {
	version = phpTrim(version)
	orig := version
	if m := reAlias.FindStringSubmatch(version); m != nil {
		version = m[1]
	}
	if loc := reFlag.FindStringIndex(asciiLower(version)); loc != nil {
		version = version[:loc[0]]
	}
	switch version {
	case "master", "trunk", "default":
		version = "dev-" + version
	}
	if len(version) >= 4 && asciiLower(version[:4]) == "dev-" {
		return "dev-" + version[4:], nil
	}
	if m := reBuild.FindStringSubmatch(version); m != nil {
		version = m[1]
	}
	if m := match(reClassical, version); m != nil {
		v := m[1] + orDefault(m[2], ".0") + orDefault(m[3], ".0") + orDefault(m[4], ".0")
		return withModifiers(v, m[5], m[6], m[7]), nil
	}
	if m := match(reDate, version); m != nil {
		return withModifiers(reNonDigit.ReplaceAllString(m[1], "."), m[2], m[3], m[4]), nil
	}
	if m := match(reDevBranch, version); m != nil {
		if n := NormalizeBranch(m[1]); !strings.Contains(n, "dev-") {
			return n, nil
		}
	}
	return "", sentence(fmt.Sprintf("Invalid version string %q%s", orig, aliasHint(version, full)))
}

// sentence is an error whose text is Composer's own sentence, capital letter and all, as an answer's detail shows it.
type sentence string

func (s sentence) Error() string { return string(s) }

// withModifiers is the end of normalize: a stability ("stable" alone returns the version as it is), its numbers and the dev suffix.
func withModifiers(v, stability, numbers, dev string) string {
	if stability != "" {
		if stability == "stable" {
			return v
		}
		v += "-" + expandStability(stability) + strings.TrimLeft(numbers, ".-")
	}
	if dev != "" {
		v += "-dev"
	}
	return v
}

// aliasHint is the end of normalize's message when version stands in an alias of full.
func aliasHint(version, full string) string {
	if version == full {
		return ""
	}
	q := regexp.QuoteMeta(version)
	if re, err := regexp.Compile(` +as +` + q + `(?:@(?:stable|RC|beta|alpha|dev))?` + eol); err == nil && re.MatchString(full) {
		return fmt.Sprintf(" in %q, the alias must be an exact version", full)
	}
	if re, err := regexp.Compile(`^` + q + `(?:@(?:stable|RC|beta|alpha|dev))? +as +`); err == nil && re.MatchString(full) {
		return fmt.Sprintf(" in %q, the alias source must be an exact version, if it is a branch name you should prefix it with dev-", full)
	}
	return ""
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// expandStability is VersionParser::expandStability.
func expandStability(s string) string {
	switch s = strings.ToLower(s); s {
	case "a":
		return "alpha"
	case "b":
		return "beta"
	case "p", "pl":
		return "patch"
	case "rc":
		return "RC"
	}
	return s
}

// NormalizeBranch is VersionParser::normalizeBranch: a numeric branch ("v1.x", "2.0", "1.0.3.*") becomes its four numbers with each
// x or * and each missing part as 9999999 and the suffix -dev; any other name becomes dev-<name>.
func NormalizeBranch(name string) string {
	name = phpTrim(name)
	if m := match(reBranch, name); m != nil {
		var b strings.Builder
		for i := 1; i < 5; i++ {
			if m[i] == "" {
				b.WriteString(".x")
				continue
			}
			b.WriteString(strings.NewReplacer("*", "x", "X", "x").Replace(m[i]))
		}
		return strings.ReplaceAll(b.String(), "x", "9999999") + "-dev"
	}
	return "dev-" + name
}

// ParseNumericAliasPrefix is VersionParser::parseNumericAliasPrefix: "1.2." of "1.2.x-dev" or "1.2-dev", false for any other branch.
func ParseNumericAliasPrefix(branch string) (string, bool) {
	if m := match(reNumericAlias, branch); m != nil {
		return m[1] + ".", true
	}
	return "", false
}

// phpTrim is PHP's trim with its default characters: space, tab, newline, carriage return, NUL and vertical tab.
func phpTrim(s string) string { return strings.Trim(s, " \t\n\r\x00\x0b") }

// IsBranch reports whether a normalized version is a dev- branch, which composer/semver orders against nothing but itself.
func IsBranch(normalized string) bool { return strings.HasPrefix(normalized, "dev-") }

// Compare orders two normalized versions for Quader (R-COMPOSER-004): PHP's version_compare as composer/semver's Comparator applies it
// (dev < alpha < beta < RC < release < patch), a dev- branch below every other version, and two branches by their names, which
// Composer leaves unordered.
func Compare(a, b string) int {
	switch ab, bb := IsBranch(a), IsBranch(b); {
	case ab && bb:
		return strings.Compare(a, b)
	case ab:
		return -1
	case bb:
		return 1
	}
	return phpCompare(a, b)
}

// CompareOp is Comparator::compare: whether version1 op version2 holds, the operator one of ==, =, !=, <>, <, <=, >, >=. Unlike a
// constraint's match it compares a branch with a number by version_compare, so that a number is greater than any branch.
func CompareOp(version1, op, version2 string) (bool, error) {
	req, err := NewConstraint(op, version2)
	if err != nil {
		return false, err
	}
	return req.matchSpecific(&Single{op: opEQ, version: version1}, true), nil
}

func invalidVersion(detail string) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodeComposerInvalidVersion, detail)
}

// short cuts a string for a message.
func short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}

// nines is a part of a numeric branch's normalized version that stood for an x or a missing part (NormalizeBranch).
const nines = "9999999"

// Display is the form a person reads of a normalized version (formats/composer.md R-COMPOSER-018, Q-COMPOSER-41): the form packagist.org
// and composer show print for a version as most authors write it, without the fourth number of a classical version where it is 0
// (1.2.0.0 is 1.2.0, 1.0.0.0-beta1 is 1.0.0-beta1) and a numeric branch with its x (2.9999999.9999999.9999999-dev is 2.x-dev). A short
// form is taken only where it normalizes back to n and is no date's normalized form (2026.12.18.0 stays, as 2026-12-18 normalizes to
// 2026.12.18), so two normalized versions never share a display form; any other version, a dev- branch among them, is n.
func Display(n string) string {
	if IsBranch(n) {
		return n
	}
	core, suffix, _ := strings.Cut(n, "-")
	if suffix != "" {
		suffix = "-" + suffix
	}
	parts := strings.Split(core, ".")
	if len(parts) != 4 {
		return n
	}
	var short string
	switch {
	case suffix == "-dev" && parts[3] == nines:
		k := 3
		for k > 1 && parts[k-1] == nines {
			k--
		}
		short = strings.Join(parts[:k], ".") + ".x-dev"
	case parts[3] == "0":
		short = strings.Join(parts[:3], ".") + suffix
		if match(reDate, short) != nil {
			// 2026.12.18 is also the normalized form of the date 2026-12-18, a version of its own: the fourth number stays.
			return n
		}
	default:
		return n
	}
	if back, err := Normalize(short); err != nil || back != n {
		return n
	}
	return short
}
