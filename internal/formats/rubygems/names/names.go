// Package names holds the name rules of the RubyGems format (formats/rubygems.md R-GEMS-002, R-GEMS-003, Q-GEMS-6): RubyGems' rules for
// a gem name, the fold that keeps one spelling per name in a local repository, a file's full name and the paths a client asks:
//
//	full name   <name>-<version>              rack-3.2.9
//	            <name>-<version>-<last part>  nokogiri-1.19.7-x86_64-linux-gnu, prometheus-client-mmap-1.9.0-a6fa4896
//	.gem        gems/<full>.gem
//	.rz         quick/Marshal.4.8/<full>.gemspec.rz
//	info        info/<name>
//
// It is a leaf: it imports errs, internal/formats/rubygems/gemver and the standard library only.
package names

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
)

// MaxLength is the longest gem name, Quader's bound: RubyGems has none.
const MaxLength = 128

// Valid checks name against Gem::SpecificationPolicy#validate_name: ASCII letters, digits, ".", "-" and "_", at least one letter, the
// first character none of ".", "-" and "_", and at most [MaxLength] characters. The error is 422 rubygems_invalid_name naming the rule.
func Valid(name string) error {
	if why := rule(name); why != "" {
		return errs.E(errs.Unprocessable, errs.CodeRubyGemsInvalidName, fmt.Sprintf("The gem name %q is refused: %s.", short(name), why))
	}
	return nil
}

func rule(name string) string {
	switch {
	case name == "":
		return "it is empty"
	case len(name) > MaxLength:
		return fmt.Sprintf("it is longer than %d characters", MaxLength)
	case name[0] == '.' || name[0] == '-' || name[0] == '_':
		return "it starts with ., - or _"
	}
	letters := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !isLetter && (c < '0' || c > '9') && c != '.' && c != '-' && c != '_' {
			return "it holds a character other than ASCII letters, digits, ., - and _"
		}
		letters = letters || isLetter
	}
	if !letters {
		return "it holds no letter"
	}
	return ""
}

// Fold is the key under which a local repository holds one spelling of a name (Q-GEMS-6): the name in lower case, so that Rack and rack
// are one gem there. The name as written stays the gem's identity in every path a client asks.
func Fold(name string) string { return strings.ToLower(name) }

// Full is a file of a gem version: the gem's name, the version as RubyGems writes it and the last part of the file's name.
type Full struct {
	Name    string
	Version gemver.Version
	// Platform is the file name's last part, [gemver.Ruby] for a pure gem's file, which has none: the platform or the file's content address
	// (Address), in a remote also the platform in the gem's own spelling.
	Platform string
}

// String is the file's full name (Gem::BasicSpecification#full_name): <name>-<version>, and -<last part> unless the platform is ruby.
func (f Full) String() string {
	if f.Platform == "" || f.Platform == gemver.Ruby {
		return f.Name + "-" + f.Version.String()
	}
	return f.Name + "-" + f.Version.String() + "-" + f.Platform
}

// IsRuby reports whether the file is a pure-Ruby gem's.
func (f Full) IsRuby() bool { return f.Platform == "" || f.Platform == gemver.Ruby }

// The forms of a file name's last part beside a platform as RubyGems writes it today (R-GEMS-003, Q-GEMS-63). A version holds no "-" and
// begins with a digit, so a last part none of whose parts does gives no file name a second reading; the other two forms are bounded.
var (
	reAddress = regexp.MustCompile(`^[0-9a-f]{8,64}$`)
	// reSpelled is a platform in a spelling of its own, as a gem of any age wrote it: mswin32, i386-mingw32, x86_64-darwin10.7.0.
	reSpelled = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._]*(?:-[A-Za-z][A-Za-z0-9._]*)*$`)
	// reRubyTail is a Windows platform of today with the one or two Ruby versions the file was built for: x64-mingw-ucrt-3.2-3.2.2.
	reRubyTail = regexp.MustCompile(`^(?:x86-mingw32|x86-mswin32|x64-mingw32|x64-mingw-ucrt)(?:-[0-9]+(?:\.[0-9]+)+){1,2}$`)
)

// The lengths of a content address: the least, which a file is given unless another file of its version begins with the same digits, and
// the whole SHA-256.
const (
	MinAddress = 8
	MaxAddress = 64
)

// Address reports whether a file name's last part is a content address: 8 to 64 lower-case hexadecimal digits, by which rubygems.org
// names a file built for one Ruby alone, the beginning of the file's SHA-256. It names no platform.
func Address(part string) bool { return reAddress.MatchString(part) }

// lastPart reports whether part may end a file's name after its version.
func lastPart(part string) bool {
	if _, err := gemver.ParsePlatform(part); err == nil {
		return true
	}
	return Address(part) || len(part) <= gemver.MaxPlatformLength && (reSpelled.MatchString(part) || reRubyTail.MatchString(part))
}

// ParseFull reads full as a file's full name; ok is false where it is none. A name and a last part may both hold "-", so more than one
// part of full may read as the version; the reading is the one with the shortest name whose rest is a version RubyGems writes as it
// stands and, after it, nothing or a last part (lastPart): sorbet-static-0.5.1-universal-darwin-20 is sorbet-static 0.5.1 on
// universal-darwin-20, never version 20 of sorbet-static-0.5.1-universal-darwin. Every reader of a path and of a full name reads it here,
// and a gem whose own full name reads as another file's is not stored ([ReadsBack]).
func ParseFull(full string) (f Full, ok bool) {
	for i := 1; i < len(full); i++ {
		if full[i] != '-' {
			continue
		}
		name, rest := full[:i], full[i+1:]
		if rule(name) != "" {
			continue
		}
		version, part, hasPart := strings.Cut(rest, "-")
		v, err := gemver.Parse(version)
		if err != nil || v.String() != version {
			continue
		}
		if !hasPart {
			return Full{Name: name, Version: v, Platform: gemver.Ruby}, true
		}
		if part != gemver.Ruby && lastPart(part) {
			return Full{Name: name, Version: v, Platform: part}, true
		}
	}
	return Full{}, false
}

// ReadsBack refuses a file whose full name reads as another gem's or another version's (ParseFull): its path would name that gem to every
// decision and to a client. The error is 422 rubygems_invalid_name and says how the file reads.
func ReadsBack(f Full) error {
	full := f.String()
	r, ok := ParseFull(full)
	if ok && r.Name == f.Name && r.Version.String() == f.Version.String() {
		return nil
	}
	as := "no gem file's name"
	if ok {
		as = "version " + r.Version.String() + " of the gem " + r.Name
		switch {
		case Address(r.Platform):
			as += " with the content address " + r.Platform
		case !r.IsRuby():
			as += " for the platform " + r.Platform
		}
	}
	return errs.E(errs.Unprocessable, errs.CodeRubyGemsInvalidName, "The gem "+f.Name+" "+f.Version.String()+" is refused: its file name "+full+
		gemExt+" reads as "+as+". Give the gem another name.")
}

// The paths below a repository's URL that name a gem's files (R-GEMS-002).
const (
	gemsDir = "gems/"
	gemExt  = ".gem"
	specDir = "quick/Marshal.4.8/"
	specExt = ".gemspec.rz"
	infoDir = "info/"
)

// GemPath is the path, and the storage path, of a file's .gem: gems/<full>.gem.
func GemPath(f Full) string { return gemsDir + f.String() + gemExt }

// SpecPath is the path of a file's specification: quick/Marshal.4.8/<full>.gemspec.rz.
func SpecPath(f Full) string { return specDir + f.String() + specExt }

// InfoPath is the path of a gem's compact index file: info/<name>.
func InfoPath(name string) string { return infoDir + name }

// ParseGemPath reads a .gem's path (ParseFull); ok is false when p is no such path.
func ParseGemPath(p string) (f Full, ok bool) { return parseIn(p, gemsDir, gemExt) }

// ParseSpecPath reads a specification's path (ParseFull); ok is false when p is no such path.
func ParseSpecPath(p string) (f Full, ok bool) { return parseIn(p, specDir, specExt) }

func parseIn(p, dir, ext string) (Full, bool) {
	rest, ok := strings.CutPrefix(p, dir)
	if !ok {
		return Full{}, false
	}
	full, ok := strings.CutSuffix(rest, ext)
	if !ok || strings.Contains(full, "/") {
		return Full{}, false
	}
	return ParseFull(full)
}

// ParseInfoPath reads the path of a gem's compact index file; ok is false for any other path, one whose name is invalid included.
func ParseInfoPath(p string) (name string, ok bool) {
	name, ok = strings.CutPrefix(p, infoDir)
	if !ok || rule(name) != "" {
		return "", false
	}
	return name, true
}

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
