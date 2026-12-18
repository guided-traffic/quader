// Package index writes and reads the lines of RubyGems' compact index, format version 2 (formats/rubygems.md R-GEMS-005, Q-GEMS-2):
// the versions file, a gem's info file and the names file. It writes what a local renders from its rows and reads, as leniently as
// Bundler's parser, what a remote stores of its upstream and a virtual builds from its members.
//
//	versions   created_at: 2026-12-18T09:30:00Z     info/<name>   ---
//	           ---                                                1.0.0 rack:~> 3.0,json:< 3&>= 2.0|checksum:<sha256>,ruby:>= 3.2,created_at:…
//	           <name> 1.0.0,2.0.0-java,-1.1.0 <md5>              2.0.0-java |checksum:<sha256>,created_at:…
//
// It is a leaf: it imports internal/formats/untrusted, the RubyGems leaves gemfile and gemver and the standard library only.
package index

import (
	"bytes"
	"crypto/md5" //nolint:gosec // the compact index names its info files by MD5; it identifies, it does not protect
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxLineBytes bounds one line read: rubygems.org's longest versions line, of a gem with thousands of versions, is about 60 KB.
const MaxLineBytes = 1 << 20

// Separator ends the header of every file of the compact index.
const Separator = "---"

// MD5 is the MD5 of an info file as served, in lower-case hexadecimal: the last field of its gem's versions line and its ETag.
func MD5(doc []byte) string {
	sum := md5.Sum(doc) //nolint:gosec // see the import
	return hex.EncodeToString(sum[:])
}

// Entry is a version of a versions line: a file's version and platform, or, Removed, the removal of one.
type Entry struct {
	Version string
	// Platform is empty for a pure gem.
	Platform string
	Removed  bool
}

// String writes the entry as the versions file does: [-]<version>[-<platform>].
func (e Entry) String() string {
	s := e.Version
	if e.Platform != "" {
		s += "-" + e.Platform
	}
	if e.Removed {
		s = "-" + s
	}
	return s
}

// VersionsLine is a line of the versions file: a gem's name, versions added or removed in order, and the MD5 of its info file.
type VersionsLine struct {
	Name     string
	Versions []Entry
	MD5      string
}

// String writes the line without its "\n", and without an MD5 it lacks.
func (l VersionsLine) String() string {
	parts := make([]string, len(l.Versions))
	for i, e := range l.Versions {
		parts[i] = e.String()
	}
	s := l.Name + " " + strings.Join(parts, ",")
	if l.MD5 != "" {
		s += " " + l.MD5
	}
	return s
}

// VersionsHeader is the head of the versions file: the time it was begun, which a client compares to see it begun again.
func VersionsHeader(createdAt time.Time) string {
	return "created_at: " + createdAt.UTC().Format(time.RFC3339) + "\n" + Separator + "\n"
}

// Versions is the versions file: its header's created_at and its lines in order.
type Versions struct {
	CreatedAt string
	Lines     []VersionsLine
}

// Render writes the versions file.
func (v Versions) Render() []byte {
	var b bytes.Buffer
	b.WriteString("created_at: " + v.CreatedAt + "\n" + Separator + "\n")
	for _, l := range v.Lines {
		b.WriteString(l.String())
		b.WriteByte('\n')
	}
	return b.Bytes()
}

// ParseVersionsLine reads a line of the versions file, with or without its "\n", as Bundler does: the name, the versions joined by ","
// each split at its first "-" into version and platform and removed where it begins with "-", and the MD5, which an old line may lack.
func ParseVersionsLine(line string) (VersionsLine, error) {
	line = strings.TrimSuffix(line, "\n")
	if len(line) > MaxLineBytes {
		return VersionsLine{}, untrusted.TooLarge(fmt.Sprintf("a line of versions is larger than %d bytes", MaxLineBytes))
	}
	fields := strings.SplitN(line, " ", 3)
	if strings.Contains(line, "\n") || len(fields) < 2 || fields[0] == "" || fields[1] == "" {
		return VersionsLine{}, refused("versions", line, "is not a name and its versions")
	}
	l := VersionsLine{Name: fields[0]}
	if len(fields) == 3 {
		l.MD5 = fields[2]
	}
	for _, v := range strings.Split(fields[1], ",") {
		e := Entry{}
		v, e.Removed = strings.CutPrefix(v, "-")
		e.Version, e.Platform, _ = strings.Cut(v, "-")
		if e.Version == "" {
			return VersionsLine{}, refused("versions", line, "holds an empty version")
		}
		l.Versions = append(l.Versions, e)
	}
	return l, nil
}

// ParseVersions reads the versions file: the header up to "---", of which created_at is kept, then its lines; an empty line is skipped.
func ParseVersions(doc []byte) (Versions, error) {
	head, body, ok := bytes.Cut(doc, []byte(Separator+"\n"))
	if !ok || len(head) > 0 && head[len(head)-1] != '\n' {
		return Versions{}, untrusted.Refused("the versions file has no " + Separator + " line")
	}
	var v Versions
	for _, h := range strings.Split(string(head), "\n") {
		if at, ok := strings.CutPrefix(h, "created_at: "); ok {
			v.CreatedAt = at
		}
	}
	for _, line := range strings.Split(string(body), "\n") {
		if line == "" {
			continue
		}
		l, err := ParseVersionsLine(line)
		if err != nil {
			return Versions{}, err
		}
		v.Lines = append(v.Lines, l)
	}
	return v, nil
}

// GemState is what the lines of one gem add up to: its versions present in the order they were added, and its last MD5.
type GemState struct {
	Name     string
	Versions []Entry
	MD5      string
}

// Fold adds the lines up per gem as a client does: an entry adds its version, a removal takes it out, the last line's MD5 stands. The
// gems are in the order of their first line.
func Fold(lines []VersionsLine) []GemState {
	var order []string
	states := map[string]*GemState{}
	for _, l := range lines {
		s, ok := states[l.Name]
		if !ok {
			s = &GemState{Name: l.Name}
			states[l.Name] = s
			order = append(order, l.Name)
		}
		s.MD5 = l.MD5
		for _, e := range l.Versions {
			kept := s.Versions[:0]
			for _, have := range s.Versions {
				if have.Version != e.Version || have.Platform != e.Platform {
					kept = append(kept, have)
				}
			}
			s.Versions = kept
			if !e.Removed {
				s.Versions = append(s.Versions, Entry{Version: e.Version, Platform: e.Platform})
			}
		}
	}
	out := make([]GemState, len(order))
	for i, n := range order {
		out[i] = *states[n]
	}
	return out
}

// Dependency is a runtime dependency of an info line: a gem's name and its constraints as text, "<op> <version>".
type Dependency struct {
	Name        string
	Constraints []string
}

// InfoLine is a line of an info file: a file of a version and what a resolver needs of it.
type InfoLine struct {
	Version string
	// Platform is empty for a pure gem.
	Platform     string
	Dependencies []Dependency
	// Checksum is the SHA-256 of the .gem in lower-case hexadecimal.
	Checksum string
	// Ruby and RubyGems are the constraints of required_ruby_version and required_rubygems_version, none where it is ">= 0".
	Ruby, RubyGems []string
	// CreatedAt is the time the file was published, RFC 3339 in UTC; empty in lines written before rubygems.org kept it.
	CreatedAt string
}

// FromSpec is the info line of a gem file: its runtime dependencies by name, each one's constraints in the order of their text, and
// required_ruby_version and required_rubygems_version where they are not ">= 0", as rubygems.org writes them.
func FromSpec(s gemfile.Spec, checksum string, createdAt time.Time) InfoLine {
	l := InfoLine{
		Version: s.Version.String(), Checksum: checksum, Ruby: constraints(s.RequiredRuby),
		RubyGems: constraints(s.RequiredRubyGems),
	}
	if s.Platform != gemver.Ruby {
		l.Platform = s.Platform
	}
	if !createdAt.IsZero() {
		l.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	}
	for _, d := range s.Runtime() {
		c := constraints(d.Requirement)
		if c == nil {
			c = []string{gemver.Default().String()}
		}
		l.Dependencies = append(l.Dependencies, Dependency{Name: d.Name, Constraints: c})
	}
	sort.SliceStable(l.Dependencies, func(i, j int) bool { return l.Dependencies[i].Name < l.Dependencies[j].Name })
	return l
}

// constraints is a requirement's constraints as text in the order of their text, nil for ">= 0".
func constraints(r gemver.Requirement) []string {
	if len(r) == 0 || r.IsDefault() {
		return nil
	}
	out := make([]string, len(r))
	for i, c := range r {
		out[i] = c.String()
	}
	sort.Strings(out)
	return out
}

// String writes the line without its "\n".
func (l InfoLine) String() string {
	var b strings.Builder
	b.WriteString(l.Version)
	if l.Platform != "" {
		b.WriteString("-" + l.Platform)
	}
	b.WriteByte(' ')
	for i, d := range l.Dependencies {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(d.Name + ":" + strings.Join(d.Constraints, "&"))
	}
	b.WriteString("|checksum:" + l.Checksum)
	if l.Ruby != nil {
		b.WriteString(",ruby:" + strings.Join(l.Ruby, "&"))
	}
	if l.RubyGems != nil {
		b.WriteString(",rubygems:" + strings.Join(l.RubyGems, "&"))
	}
	if l.CreatedAt != "" {
		b.WriteString(",created_at:" + l.CreatedAt)
	}
	return b.String()
}

// RenderInfo writes an info file of the lines in the order given.
func RenderInfo(lines []InfoLine) []byte {
	var b bytes.Buffer
	b.WriteString(Separator + "\n")
	for _, l := range lines {
		b.WriteString(l.String())
		b.WriteByte('\n')
	}
	return b.Bytes()
}

// SortInfo orders the lines as a local serves them: by version in RubyGems' order, a version's pure gem before its platforms, the
// platforms by name. A version gemver does not read sorts after those it reads, by its text.
func SortInfo(lines []InfoLine) {
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if c := compareVersions(a.Version, b.Version); c != 0 {
			return c < 0
		}
		return a.Platform < b.Platform
	})
}

func compareVersions(a, b string) int {
	va, ea := gemver.Parse(a)
	vb, eb := gemver.Parse(b)
	switch {
	case ea == nil && eb == nil:
		return gemver.Compare(va, vb)
	case ea == nil:
		return -1
	case eb == nil:
		return 1
	}
	return strings.Compare(a, b)
}

// ParseInfoLine reads a line of an info file, with or without its "\n", as Bundler does: the version and platform split at the first
// "-", the dependencies before "|" joined by ",", each a name and its constraints joined by "&" after the first ":", and after "|" the
// fields checksum, ruby, rubygems and created_at; a field it does not know is skipped.
func ParseInfoLine(line string) (InfoLine, error) {
	line = strings.TrimSuffix(line, "\n")
	if len(line) > MaxLineBytes {
		return InfoLine{}, untrusted.TooLarge(fmt.Sprintf("a line of info is larger than %d bytes", MaxLineBytes))
	}
	head, rest, _ := strings.Cut(line, " ")
	var l InfoLine
	l.Version, l.Platform, _ = strings.Cut(head, "-")
	switch {
	case strings.Contains(line, "\n"):
		return InfoLine{}, refused("info", line, "is more than one line")
	case l.Version == "":
		return InfoLine{}, refused("info", line, "names no version")
	}
	deps, reqs, _ := strings.Cut(rest, "|")
	for _, d := range split(deps) {
		name, cs, ok := strings.Cut(d, ":")
		if !ok || name == "" {
			return InfoLine{}, refused("info", line, "holds a dependency without its requirement")
		}
		l.Dependencies = append(l.Dependencies, Dependency{Name: name, Constraints: strings.Split(cs, "&")})
	}
	for _, r := range split(reqs) {
		key, value, _ := strings.Cut(r, ":")
		switch key {
		case "checksum":
			l.Checksum = value
		case "ruby":
			l.Ruby = strings.Split(value, "&")
		case "rubygems":
			l.RubyGems = strings.Split(value, "&")
		case "created_at":
			l.CreatedAt = value
		}
	}
	return l, nil
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// ParseInfo reads an info file: the lines after its "---" line, or all of them where it has none; an empty line is skipped.
func ParseInfo(doc []byte) ([]InfoLine, error) {
	lines := strings.Split(string(doc), "\n")
	for i, l := range lines {
		if l == Separator {
			lines = lines[i+1:]
			break
		}
	}
	var out []InfoLine
	for _, line := range lines {
		if line == "" {
			continue
		}
		l, err := ParseInfoLine(line)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// RenderNames writes the names file: "---" and one name per line.
func RenderNames(names []string) []byte {
	var b bytes.Buffer
	b.WriteString(Separator + "\n")
	for _, n := range names {
		b.WriteString(n + "\n")
	}
	return b.Bytes()
}

// ParseNames reads the names file: the lines after its "---" line.
func ParseNames(doc []byte) ([]string, error) {
	_, body, ok := bytes.Cut(doc, []byte(Separator+"\n"))
	if !ok {
		return nil, untrusted.Refused("the names file has no " + Separator + " line")
	}
	var out []string
	for _, n := range strings.Split(string(body), "\n") {
		if n != "" {
			out = append(out, n)
		}
	}
	return out, nil
}

func refused(file, line, why string) error {
	if len(line) > 80 {
		line = line[:80] + "…"
	}
	return untrusted.Refused(fmt.Sprintf("the %s line %q %s", file, line, why))
}
