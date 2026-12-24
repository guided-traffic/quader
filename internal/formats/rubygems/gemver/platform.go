package gemver

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// Ruby is the platform of a pure-Ruby gem, left out of file names and of compact index lines.
const Ruby = "ruby"

// MaxPlatformLength bounds a platform string, Quader's bound: RubyGems has none.
const MaxPlatformLength = 64

// Platform is a Gem::Platform: its cpu, os and version. HasCPU and HasVersion are false where RubyGems holds nil. The zero Platform is
// [Ruby].
type Platform struct {
	CPU, OS, Version   string
	HasCPU, HasVersion bool
}

// The patterns of the os part of Gem::Platform#initialize, compiled once; osRules puts them in RubyGems' order.
var (
	reAix            = regexp.MustCompile(`aix-?(\d+)?`)
	reCygwin         = regexp.MustCompile(`cygwin`)
	reDarwin         = regexp.MustCompile(`darwin-?(\d+)?`)
	reMacruby        = regexp.MustCompile(`^macruby$`)
	reMacrubyVersion = regexp.MustCompile(`^macruby-?(\d+(?:\.\d+)*)?`)
	reFreebsd        = regexp.MustCompile(`freebsd-?(\d+)?`)
	reJava           = regexp.MustCompile(`^(?:java|jruby)$`)
	reJavaVersion    = regexp.MustCompile(`^java-?(\d+(?:\.\d+)*)?`)
	reDalvik         = regexp.MustCompile(`^dalvik-?(\d+)?$`)
	reDotnet         = regexp.MustCompile(`^dotnet$`)
	reDotnetVersion  = regexp.MustCompile(`^dotnet-?(\d+(?:\.\d+)*)?`)
	reLinux          = regexp.MustCompile(`linux-?(\w+)?`)
	reMingw32        = regexp.MustCompile(`mingw32`)
	reMingw          = regexp.MustCompile(`mingw-?(\w+)?`)
	reMswin          = regexp.MustCompile(`(mswin\d+)(?:[_-](\d+))?`)
	reNetbsdelf      = regexp.MustCompile(`netbsdelf`)
	reOpenbsd        = regexp.MustCompile(`openbsd-?(\d+\.\d+)?`)
	reSolaris        = regexp.MustCompile(`solaris-?(\d+\.\d+)?`)
	reWasi           = regexp.MustCompile(`wasi`)
	rePlatformSuffix = regexp.MustCompile(`^(\w+_platform)-?(\d+)?`)
)

// osRule is one of Gem::Platform#initialize's patterns of the os part: the first that matches names the os, and its group, where it
// has one, the os version. A literal os ignores the groups; an empty one takes the first group as the os and the second as its
// version (mswin and *_platform).
type osRule struct {
	re      *regexp.Regexp
	os      string
	version bool // the os version is the pattern's first group
}

// osRules are the patterns in Gem::Platform#initialize's order.
func osRules() []osRule {
	return []osRule{
		{reAix, "aix", true},
		{reCygwin, "cygwin", false},
		{reDarwin, "darwin", true},
		{reMacruby, "macruby", false},
		{reMacrubyVersion, "macruby", true},
		{reFreebsd, "freebsd", true},
		{reJava, "java", false},
		{reJavaVersion, "java", true},
		{reDalvik, "dalvik", true},
		{reDotnet, "dotnet", false},
		{reDotnetVersion, "dotnet", true},
		{reLinux, "linux", true},
		{reMingw32, "mingw32", false},
		{reMingw, "mingw", true},
		{reMswin, "", false},
		{reNetbsdelf, "netbsdelf", false},
		{reOpenbsd, "openbsd", true},
		{reSolaris, "solaris", true},
		{reWasi, "wasi", false},
		{rePlatformSuffix, "", false},
	}
}

var x86CPU = regexp.MustCompile(`i\d86`)

// NewPlatform reads arch as Gem::Platform.new reads a string: the cpu before the first "-", the os and its version after it, a
// single part read as the os without a cpu, and an os none of RubyGems' patterns knows read as "unknown". It never fails; [ParsePlatform]
// checks that a platform is written as RubyGems writes it.
func NewPlatform(arch string) Platform {
	arch = strings.TrimRight(arch, "-")
	cpu, os, hasOS := strings.Cut(arch, "-")
	p := Platform{CPU: cpu, HasCPU: true}
	if x86CPU.MatchString(cpu) {
		p.CPU = "x86"
	}
	if !hasOS {
		p.CPU, p.HasCPU = "", false
		os = cpu
	}
	for _, r := range osRules() {
		m := r.re.FindStringSubmatch(os)
		if m == nil {
			continue
		}
		switch {
		case r.os != "":
			p.OS = r.os
			if r.version && len(m) > 1 && m[1] != "" {
				p.Version, p.HasVersion = m[1], true
			}
		default:
			p.OS = m[1]
			if m[2] != "" {
				p.Version, p.HasVersion = m[2], true
			}
			if !p.HasCPU && strings.HasPrefix(m[1], "mswin") && strings.HasSuffix(m[1], "32") {
				p.CPU, p.HasCPU = "x86", true
			}
		}
		return p
	}
	p.OS = "unknown"
	return p
}

// String writes the platform as Gem::Platform#to_s does: cpu, os and version joined by "-", the absent ones left out, and without a
// separator when the cpu is absent ("java", "mswin3260"); the zero Platform is [Ruby].
func (p Platform) String() string {
	if p == (Platform{}) {
		return Ruby
	}
	var parts []string
	if p.HasCPU {
		parts = append(parts, p.CPU)
	}
	parts = append(parts, p.OS)
	if p.HasVersion {
		parts = append(parts, p.Version)
	}
	if !p.HasCPU {
		return strings.Join(parts, "")
	}
	return strings.Join(parts, "-")
}

// ParsePlatform checks s as the platform of a gem file: [Ruby], or a platform written as Gem::Platform#to_s writes it (x86_64-linux,
// arm64-darwin, java, x64-mingw-ucrt), of ASCII letters, digits, ".", "_" and "-", a letter first, at most [MaxPlatformLength]
// characters. A platform that starts with a digit would read as a part of the version in a file's name. It returns the platform's parts,
// the zero Platform for [Ruby]. The error is 422 rubygems_invalid_platform.
func ParsePlatform(s string) (Platform, error) {
	if s == Ruby {
		return Platform{}, nil
	}
	if why := platformRule(s); why != "" {
		return Platform{}, errs.E(errs.Unprocessable, errs.CodeRubyGemsInvalidPlatform, fmt.Sprintf("The gem platform %q is refused: %s.", short(s), why))
	}
	return NewPlatform(s), nil
}

func platformRule(s string) string {
	switch {
	case s == "":
		return "it is empty"
	case len(s) > MaxPlatformLength:
		return fmt.Sprintf("it is longer than %d characters", MaxPlatformLength)
	case !letter(s[0]):
		return "it does not start with a letter"
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !alnum(c) && c != '.' && c != '_' && c != '-' {
			return "it holds a character other than ASCII letters, digits, ., _ and -"
		}
	}
	if p := NewPlatform(s).String(); p != s {
		return fmt.Sprintf("RubyGems writes it %q", short(p))
	}
	return ""
}
