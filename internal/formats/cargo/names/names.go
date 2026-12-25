// Package names holds the name rules of the Cargo format (formats/cargo.md R-CARGO-004, Q-CARGO-6): crates.io's rules for a crate
// name, the canonical name that is a crate's identity in a repository, the index file a sparse index serves a crate's lines at, and the
// storage path of a version's .crate (R-CARGO-002, Q-CARGO-3).
//
// It is a leaf: it imports errs, internal/formats/cargo/semver and the standard library only.
package names

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// MaxLength is the longest crate name, crates.io's bound.
const MaxLength = 64

// reserved reports a name of Windows' devices, which crates.io refuses in any case: a crate of that name could not be unpacked there.
func reserved(lower string) bool {
	switch lower {
	case "con", "prn", "aux", "nul":
		return true
	}
	return len(lower) == 4 && (lower[:3] == "com" || lower[:3] == "lpt") && lower[3] >= '1' && lower[3] <= '9'
}

// Valid checks name against crates.io's rules, the Cargo Book's list (registry-index.md, "Name restrictions"): ASCII letters, digits,
// "-" and "_", the first a letter, at most [MaxLength] characters, no reserved name of Windows in any case. The error is
// 400 cargo_invalid_name naming the rule.
func Valid(name string) error {
	if why := rule(name); why != "" {
		return errs.E(errs.Invalid, errs.CodeCargoInvalidName, fmt.Sprintf("The crate name %q is refused: %s.", short(name), why))
	}
	return nil
}

// Rune reports a character a crate name may hold.
func Rune(r rune) bool {
	return letter(r) || r >= '0' && r <= '9' || r == '-' || r == '_'
}

func rule(name string) string {
	switch {
	case name == "":
		return "it is empty"
	case len(name) > MaxLength:
		return fmt.Sprintf("it is longer than %d characters", MaxLength)
	case !letter(name[0]):
		return "its first character is not an ASCII letter"
	}
	for i := 1; i < len(name); i++ {
		if !Rune(rune(name[i])) {
			return "it holds a character other than ASCII letters, digits, - and _"
		}
	}
	if reserved(strings.ToLower(name)) {
		return "it is a reserved name of Windows"
	}
	return ""
}

func letter[T byte | rune](c T) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// Canonical is the identity of a crate in a repository (R-CARGO-004): the name in lower case with every "-" read as "_", so that
// Acme-Core, acme_core and ACME-CORE are one crate.
func Canonical(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), "-", "_")
}

// Prefix is the index directory of name as the Book's index files place it (registry-index.md, "Index files"), the case kept: "1" for
// one character, "2" for two, "3/<first>" for three, "<first two>/<third and fourth>" for more. It is Cargo's marker {prefix};
// Prefix of the lower-case name is {lowerprefix}.
func Prefix(name string) string {
	switch len(name) {
	case 0:
		return ""
	case 1:
		return "1"
	case 2:
		return "2"
	case 3:
		return "3/" + name[:1]
	}
	return name[:2] + "/" + name[2:4]
}

// IndexPath is the path of a crate's index file below the index URL (R-CARGO-004): the directory and the name, both in lower case
// ("ac/me/acme_core" for Acme_Core). The other spelling of "-" and "_" has a file of its own, which Cargo asks itself after a miss.
func IndexPath(name string) string {
	lower := strings.ToLower(name)
	return Prefix(lower) + "/" + lower
}

// ParseIndexPath reads the path of an index file below the index URL: the name in lower case in its own directory. ok is false for
// any other path, a name in another case or in another directory included, which a repository answers 404 (R-CARGO-002).
func ParseIndexPath(p string) (lname string, ok bool) {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return "", false
	}
	lname = p[i+1:]
	if rule(lname) != "" || lname != strings.ToLower(lname) || p[:i] != Prefix(lname) {
		return "", false
	}
	return lname, true
}

// CratePath is the storage path of a version's .crate (R-CARGO-002, Q-CARGO-3): crates/<name>/<name>-<version>.crate, the name in the
// crate's spelling, the version as published.
func CratePath(name, version string) string {
	return "crates/" + name + "/" + name + "-" + version + ".crate"
}

// ParseCratePath reads a storage path of a .crate. ok is false for any other path, one whose name or version is invalid or whose file
// names another crate included.
func ParseCratePath(p string) (name, version string, ok bool) {
	parts := strings.Split(p, "/")
	if len(parts) != 3 || parts[0] != "crates" || rule(parts[1]) != "" {
		return "", "", false
	}
	name = parts[1]
	rest, ok := strings.CutPrefix(parts[2], name+"-")
	if !ok {
		return "", "", false
	}
	version, ok = strings.CutSuffix(rest, ".crate")
	if !ok {
		return "", "", false
	}
	if _, err := semver.Parse(version); err != nil {
		return "", "", false
	}
	return name, version, true
}

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
