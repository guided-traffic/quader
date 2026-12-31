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
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxLineBytes bounds one line read: rubygems.org's longest versions line, sorbet-static's with 13,704 entries, is 357,188 bytes
// (2026-12-23).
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
	s := l.Name + " " + JoinEntries(l.Versions)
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
// each split at its first "-" into version and platform and removed where it begins with "-", and the MD5, which an old line may lack. A
// line that is no UTF-8 is refused: a build's state is JSON, which would read it back as another name or version.
func ParseVersionsLine(line string) (VersionsLine, error) {
	line = strings.TrimSuffix(line, "\n")
	if len(line) > MaxLineBytes {
		return VersionsLine{}, untrusted.TooLarge(fmt.Sprintf("a line of versions is larger than %d bytes", MaxLineBytes),
			errs.WithBound(errs.BoundUpstreamDocumentLineBytes, MaxLineBytes, int64(len(line))))
	}
	fields := strings.SplitN(line, " ", 3)
	switch {
	case strings.Contains(line, "\n") || len(fields) < 2 || fields[0] == "" || fields[1] == "":
		return VersionsLine{}, refused("versions", line, "is not a name and its versions")
	case !utf8.ValidString(line):
		return VersionsLine{}, refused("versions", line, "is not UTF-8")
	}
	es, ok := ParseEntries(fields[1])
	if !ok {
		return VersionsLine{}, refused("versions", line, "holds an empty version")
	}
	l := VersionsLine{Name: fields[0], Versions: es}
	if len(fields) == 3 {
		l.MD5 = fields[2]
	}
	return l, nil
}

// JoinEntries writes entries as a versions line lists them, joined by ",".
func JoinEntries(es []Entry) string {
	var b strings.Builder
	for i, e := range es {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(e.String())
	}
	return b.String()
}

// ParseEntries reads what JoinEntries wrote, of any length; ok is false where an entry names no version.
func ParseEntries(list string) (es []Entry, ok bool) {
	es = make([]Entry, 0, strings.Count(list, ",")+1)
	for v := range strings.SplitSeq(list, ",") {
		e := Entry{}
		v, e.Removed = strings.CutPrefix(v, "-")
		e.Version, e.Platform, _ = strings.Cut(v, "-")
		if e.Version == "" {
			return nil, false
		}
		es = append(es, e)
	}
	return es, true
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

// Fold adds the lines of one gem up as a client does: an entry adds its version, a removal takes it out, an entry added again moves to
// the end, the last line's MD5 stands. Its work is linear in the entries: the place of each version and platform is kept in a map, and
// what a later entry took out is dropped once at the end.
func Fold(name string, lines []VersionsLine) GemState {
	s := GemState{Name: name}
	n := 0
	for _, l := range lines {
		n += len(l.Versions)
	}
	s.Versions = make([]Entry, 0, n)
	at := make(map[Entry]int, n)
	for _, l := range lines {
		s.MD5 = l.MD5
		for _, e := range l.Versions {
			key := Entry{Version: e.Version, Platform: e.Platform}
			if i, ok := at[key]; ok {
				s.Versions[i].Removed = true
				delete(at, key)
			}
			if !e.Removed {
				at[key] = len(s.Versions)
				s.Versions = append(s.Versions, key)
			}
		}
	}
	s.Versions = slices.DeleteFunc(s.Versions, func(e Entry) bool { return e.Removed })
	return s
}

// Dependency is a runtime dependency of an info line: a gem's name and its constraints as text, "<op> <version>".
type Dependency struct {
	Name        string
	Constraints []string
}

// InfoLine is a line of an info file: a file of a version and what a resolver needs of it.
type InfoLine struct {
	Version string
	// Platform is the last part of the file's name, empty for a pure gem.
	Platform     string
	Dependencies []Dependency
	// Checksum is the SHA-256 of the .gem in lower-case hexadecimal.
	Checksum string
	// Ruby and RubyGems are the constraints of required_ruby_version and required_rubygems_version, none where it is ">= 0".
	Ruby, RubyGems []string
	// BuiltFor is the value of the key platform, as written: the platform of a file whose Platform is a content address (names.Address),
	// by which a client knows the line for such a file's; empty in every other line.
	BuiltFor string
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
	if l.BuiltFor != "" {
		b.WriteString(",platform:" + l.BuiltFor)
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

// RenderKept writes the info file of the kept lines of a gem's files, in RubyGems' order ([SortInfo]): the lines read back and written
// again, so that the order is the one place that decides it.
func RenderKept(kept []string) ([]byte, error) {
	lines := make([]InfoLine, len(kept))
	for i, k := range kept {
		l, err := ParseInfoLine(k)
		if err != nil {
			return nil, err
		}
		lines[i] = l
	}
	SortInfo(lines)
	return RenderInfo(lines), nil
}

// InfoMD5 is the MD5 of the info file the kept lines give, "" for none: the last field of the gem's versions line (R-GEMS-005), kept with
// the gem's rows whenever its files change.
func InfoMD5(kept []string) (string, error) {
	if len(kept) == 0 {
		return "", nil
	}
	body, err := RenderKept(kept)
	if err != nil {
		return "", err
	}
	return MD5(body), nil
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
// fields checksum, ruby, rubygems, platform and created_at; a field it does not know is skipped.
func ParseInfoLine(line string) (InfoLine, error) {
	line = strings.TrimSuffix(line, "\n")
	if len(line) > MaxLineBytes {
		return InfoLine{}, untrusted.TooLarge(fmt.Sprintf("a line of info is larger than %d bytes", MaxLineBytes),
			errs.WithBound(errs.BoundUpstreamDocumentLineBytes, MaxLineBytes, int64(len(line))))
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
		case "platform":
			l.BuiltFor = value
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
