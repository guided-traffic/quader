// Package names holds the name rules of the RubyGems format (formats/rubygems.md R-GEMS-002, R-GEMS-003, Q-GEMS-6): RubyGems' rules for
// a gem name, the fold that keeps one spelling per name in a local repository, a file's full name and the paths a client asks:
//
//	full name   <name>-<version>              rack-3.2.9
//	            <name>-<version>-<platform>   nokogiri-1.19.7-x86_64-linux-gnu
//	.gem        gems/<full>.gem
//	.rz         quick/Marshal.4.8/<full>.gemspec.rz
//	info        info/<name>
//
// It is a leaf: it imports errs, internal/formats/rubygems/gemver and the standard library only.
package names

import (
	"fmt"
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

// Full is a file of a gem version: the gem's name, the version as RubyGems writes it and the platform, [gemver.Ruby] for a pure gem.
type Full struct {
	Name     string
	Version  gemver.Version
	Platform string
}

// String is the file's full name (Gem::BasicSpecification#full_name): <name>-<version>, and -<platform> unless the platform is ruby.
func (f Full) String() string {
	if f.Platform == "" || f.Platform == gemver.Ruby {
		return f.Name + "-" + f.Version.String()
	}
	return f.Name + "-" + f.Version.String() + "-" + f.Platform
}

// IsRuby reports whether the file is a pure-Ruby gem's.
func (f Full) IsRuby() bool { return f.Platform == "" || f.Platform == gemver.Ruby }

// ParseFull returns every reading of full as a file's full name: a valid name, a version RubyGems writes as it stands and, after it, no
// platform or a platform as RubyGems writes it. A name and a platform may both hold "-", so a full name may have more than one reading
// (a-1.0-1.0-java is a-1.0 1.0 java, and a 1.0 on the platform 1.0-java); the readings come with the longest name first, and the caller
// keeps the one its repository holds. None is a full name of no file.
func ParseFull(full string) []Full {
	var out []Full
	for i := len(full) - 1; i > 0; i-- {
		if full[i] != '-' {
			continue
		}
		name, rest := full[:i], full[i+1:]
		if rule(name) != "" {
			continue
		}
		version, platform, hasPlatform := strings.Cut(rest, "-")
		v, err := gemver.Parse(version)
		if err != nil || v.String() != version {
			continue
		}
		f := Full{Name: name, Version: v, Platform: gemver.Ruby}
		if hasPlatform {
			if platform == gemver.Ruby {
				continue
			}
			if _, err := gemver.ParsePlatform(platform); err != nil {
				continue
			}
			f.Platform = platform
		}
		out = append(out, f)
	}
	return out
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

// ParseGemPath returns the readings of a .gem's path (ParseFull); none when p is no such path.
func ParseGemPath(p string) []Full { return parseIn(p, gemsDir, gemExt) }

// ParseSpecPath returns the readings of a specification's path (ParseFull); none when p is no such path.
func ParseSpecPath(p string) []Full { return parseIn(p, specDir, specExt) }

func parseIn(p, dir, ext string) []Full {
	rest, ok := strings.CutPrefix(p, dir)
	if !ok {
		return nil
	}
	full, ok := strings.CutSuffix(rest, ext)
	if !ok || strings.Contains(full, "/") {
		return nil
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
