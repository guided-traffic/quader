// Package marshal writes Ruby's Marshal 4.8 of the closed set of classes a RubyGems client reads from a repository (formats/rubygems.md
// R-GEMS-006, Q-GEMS-4): a version's quick/Marshal.4.8/<full>.gemspec.rz and the specs files. It writes and never reads: there is no
// way to put a class, a symbol or an instance variable into its output that Gem::SafeMarshal does not permit, because the writer has a
// method per permitted class and none that takes a Ruby value of any kind.
//
//	.rz    zlib(Marshal.dump(Gem::Specification))   u:Gem::Specification ─▶ _dump's array of 19 fields
//	specs  gzip(Marshal.dump([[name, Gem::Version, platform], …]))
//
// The bytes are Ruby 4.0.10's for the same specification read from the same .gem: the order of the object table, the links to
// objects written before and the encodings of the strings follow Ruby's marshal.c (testdata/README.md).
//
// It is a leaf: it imports the RubyGems leaves gemfile and gemver and the standard library only.
package marshal

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"io"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
)

// The bytes of Marshal 4.8 the writer uses.
const (
	major, minor = 4, 8

	typeNil      = '0'
	typeTrue     = 'T'
	typeFalse    = 'F'
	typeFixnum   = 'i'
	typeIvar     = 'I'
	typeString   = '"'
	typeArray    = '['
	typeHash     = '{'
	typeObject   = 'o'
	typeUserDef  = 'u'
	typeUserMar  = 'U'
	typeSymbol   = ':'
	typeSymlink  = ';'
	typeLink     = '@'
	encodingUTF8 = "E" // the instance variable of a string in UTF-8 (true) or US-ASCII (false)
)

// The classes and symbols of the closed set.
const (
	classSpecification = "Gem::Specification"
	classVersion       = "Gem::Version"
	classRequirement   = "Gem::Requirement"
	classDependency    = "Gem::Dependency"
	classPlatform      = "Gem::Platform"
	classTime          = "Time"
)

// encoder is one Marshal.dump: its bytes, its symbol table and its object table. Ruby numbers every object it writes but nil, true,
// false, a Fixnum and a Symbol, in the order it begins them (an object that writes its own bytes through _dump when it ends them), and
// writes an object met again as a link to its number.
type encoder struct {
	buf     bytes.Buffer
	symbols map[string]int
	objects int
	// versions are the objects of the version strings written: Gem::Version keeps its string frozen and deduplicated (-string), so
	// every Gem::Version of one text holds the same string, which Ruby writes once and links after.
	versions map[string]int
}

func newEncoder() *encoder {
	e := &encoder{symbols: map[string]int{}, versions: map[string]int{}}
	e.buf.Write([]byte{major, minor})
	return e
}

func (e *encoder) bytes() []byte { return e.buf.Bytes() }

// remember gives the next object its number.
func (e *encoder) remember() int {
	n := e.objects
	e.objects++
	return n
}

// long writes an integer as Marshal's w_long does: 0; 1 to 122 plus 5; -123 to -1 minus 5; else its length in bytes, negative for a
// negative number, and its bytes little-endian.
func (e *encoder) long(n int64) {
	switch {
	case n == 0:
		e.buf.WriteByte(0)
	case n > 0 && n < 123:
		e.buf.WriteByte(byte(n + 5))
	case n < 0 && n > -124:
		e.buf.WriteByte(byte((n - 5) & 0xff))
	default:
		size := 1
		for size < 4 && (n >= 0 && n>>(8*size) != 0 || n < 0 && n>>(8*size) != -1) {
			size++
		}
		if n < 0 {
			e.buf.WriteByte(byte(-size & 0xff))
		} else {
			e.buf.WriteByte(byte(size))
		}
		for i := range size {
			e.buf.WriteByte(byte(n >> (8 * i) & 0xff))
		}
	}
}

func (e *encoder) raw(b []byte) {
	e.long(int64(len(b)))
	e.buf.Write(b)
}

func (e *encoder) symbol(s string) {
	if n, ok := e.symbols[s]; ok {
		e.buf.WriteByte(typeSymlink)
		e.long(int64(n))
		return
	}
	e.symbols[s] = len(e.symbols)
	e.buf.WriteByte(typeSymbol)
	e.raw([]byte(s))
}

func (e *encoder) null() { e.buf.WriteByte(typeNil) }

func (e *encoder) boolean(b bool) {
	if b {
		e.buf.WriteByte(typeTrue)
	} else {
		e.buf.WriteByte(typeFalse)
	}
}

func (e *encoder) fixnum(n int) {
	e.buf.WriteByte(typeFixnum)
	e.long(int64(n))
}

// str writes a string as one Psych read: UTF-8, its encoding an instance variable; bytes that are not UTF-8 came from YAML's !binary
// and are ASCII-8BIT, a string without one.
func (e *encoder) str(s string) {
	e.remember()
	if !utf8.ValidString(s) {
		e.buf.WriteByte(typeString)
		e.raw([]byte(s))
		return
	}
	e.encoded(s, true)
}

// encoded writes a string in UTF-8 (utf8) or US-ASCII.
func (e *encoder) encoded(s string, utf8 bool) {
	e.buf.WriteByte(typeIvar)
	e.buf.WriteByte(typeString)
	e.raw([]byte(s))
	e.long(1)
	e.symbol(encodingUTF8)
	e.boolean(utf8)
}

func (e *encoder) optStr(s *string) {
	if s == nil {
		e.null()
		return
	}
	e.str(*s)
}

func (e *encoder) array(n int) {
	e.remember()
	e.buf.WriteByte(typeArray)
	e.long(int64(n))
}

func (e *encoder) strs(list []string) {
	e.array(len(list))
	for _, s := range list {
		e.str(s)
	}
}

// version writes a Gem::Version: marshal_dump's [@version].
func (e *encoder) version(v gemver.Version) {
	e.remember()
	e.buf.WriteByte(typeUserMar)
	e.symbol(classVersion)
	e.array(1)
	text := v.String()
	if n, ok := e.versions[text]; ok {
		e.buf.WriteByte(typeLink)
		e.long(int64(n))
		return
	}
	e.versions[text] = e.objects
	e.str(text)
}

// requirement writes a Gem::Requirement: marshal_dump's [@requirements], each an [operator, Gem::Version].
func (e *encoder) requirement(r gemver.Requirement) {
	if len(r) == 0 {
		r = gemver.Default()
	}
	e.remember()
	e.buf.WriteByte(typeUserMar)
	e.symbol(classRequirement)
	e.array(1)
	e.array(len(r))
	for _, c := range r {
		e.array(2)
		e.str(string(c.Op))
		e.version(c.Version)
	}
}

// object begins an object of class with n instance variables.
func (e *encoder) object(class string, n int) {
	e.remember()
	e.buf.WriteByte(typeObject)
	e.symbol(class)
	e.long(int64(n))
}

// dependency writes a Gem::Dependency with the instance variables Psych sets of RubyGems 4's YAML, in its order; @requirement and
// @version_requirements are two objects of the same requirement.
func (e *encoder) dependency(d gemfile.Dependency) {
	e.object(classDependency, 5)
	e.symbol("@name")
	e.str(d.Name)
	e.symbol("@requirement")
	e.requirement(d.Requirement)
	e.symbol("@type")
	e.symbol(d.Type)
	e.symbol("@prerelease")
	e.boolean(d.Prerelease)
	e.symbol("@version_requirements")
	e.requirement(d.Requirement)
}

// platform writes the platform Gem::Specification#platform= makes: the string "ruby", or a Gem::Platform with @cpu, @os and @version.
func (e *encoder) platform(s string) {
	if s == gemver.Ruby {
		e.str(s)
		return
	}
	p := gemver.NewPlatform(s)
	e.object(classPlatform, 3)
	e.symbol("@cpu")
	if p.HasCPU {
		e.str(p.CPU)
	} else {
		e.null()
	}
	e.symbol("@os")
	e.str(p.OS)
	e.symbol("@version")
	if p.HasVersion {
		e.str(p.Version)
	} else {
		e.null()
	}
}

// day writes the specification's date as Time#_dump writes Time.utc of that day: eight bytes, little-endian, of the UTC flag, the year
// from 1900, the month, the day and the time of day, and the zone "UTC" as an instance variable. The Time is numbered after its zone.
func (e *encoder) day(date string) {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil || d.Year() < 1900 {
		d = time.Date(1980, 1, 2, 0, 0, 0, 0, time.UTC) // gemfile reads no other date; this is RubyGems' date of a build
	}
	// time.Parse reads a year of four digits: 0 to 8099 from 1900, within the field's 16 bits.
	p := int64(1)<<31 | int64(1)<<30 | int64(d.Year()-1900)<<14 | int64(d.Month()-1)<<10 | int64(d.Day())<<5
	var b [8]byte
	for i := range 4 {
		b[i] = byte(p >> (8 * i) & 0xff)
	}
	e.buf.WriteByte(typeIvar)
	e.buf.WriteByte(typeUserDef)
	e.symbol(classTime)
	e.raw(b[:])
	e.long(1)
	e.symbol("zone")
	e.remember()
	e.encoded("UTC", false)
	e.remember()
}

// email writes the specification's e-mail addresses: nil, one string, or a list whose nil entries keep their places (Q-GEMS-66).
func (e *encoder) email(s gemfile.Strings) {
	switch {
	case s.List:
		e.array(len(s.Values))
		for _, v := range s.Values {
			e.optStr(v)
		}
	case len(s.Values) == 1:
		e.optStr(s.Values[0])
	default:
		e.null()
	}
}

func (e *encoder) metadata(pairs []gemfile.Pair) {
	e.remember()
	e.buf.WriteByte(typeHash)
	e.long(int64(len(pairs)))
	for _, p := range pairs {
		e.str(p.Key)
		e.str(p.Value)
	}
}

// DumpSpec is Marshal.dump of the specification as Ruby writes it of the Gem::Specification RubyGems reads from the same metadata.gz:
// u:Gem::Specification with the bytes of Gem::Specification#_dump, a Marshal.dump of its own of the array below.
func DumpSpec(s gemfile.Spec) []byte {
	in := newEncoder()
	in.array(19)
	if s.RubyGemsVersion == "" {
		in.null()
	} else {
		in.str(s.RubyGemsVersion)
	}
	in.fixnum(s.SpecificationVersion)
	in.str(s.Name)
	in.version(s.Version)
	in.day(s.Date)
	in.optStr(s.Summary)
	in.requirement(s.RequiredRuby)
	in.requirement(s.RequiredRubyGems)
	in.str(s.OriginalPlatform)
	in.array(len(s.Dependencies))
	for _, d := range s.Dependencies {
		in.dependency(d)
	}
	in.str("") // rubyforge_project
	in.email(s.Email)
	in.strs(s.Authors)
	in.optStr(s.Description)
	in.optStr(s.Homepage)
	in.boolean(true) // has_rdoc
	in.platform(s.Platform)
	in.strs(s.Licenses)
	in.metadata(s.Metadata)

	out := newEncoder()
	out.buf.WriteByte(typeUserDef)
	out.symbol(classSpecification)
	out.raw(in.bytes())
	return out.bytes()
}

// SpecRZ is the version's quick/Marshal.4.8/<full>.gemspec.rz: DumpSpec, deflated by zlib.
func SpecRZ(s gemfile.Spec) []byte {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	_, _ = w.Write(DumpSpec(s)) // a bytes.Buffer does not fail
	_ = w.Close()
	return b.Bytes()
}

// Tuple is an entry of a specs file: a file's name, version and platform as its file name has them, gemver.Ruby for a pure
// gem.
type Tuple struct {
	Name     string
	Version  gemver.Version
	Platform string
}

// specsPart is how much of a dump a SpecsWriter holds before it hands it on.
const specsPart = 32 << 10

// SpecsWriter writes Marshal.dump of the tuples of a specs file as the indexer writes it after compact_specs, tuple by tuple: Begin
// with their number, which stands before them, Add for each, End. Each name, each version and each platform is one object, written once
// and linked after, so the writer keeps the distinct ones and nothing else.
type SpecsWriter struct {
	w                          io.Writer
	e                          *encoder
	left                       int
	names, versions, platforms map[string]int
}

// NewSpecsWriter returns a writer of one dump into w.
func NewSpecsWriter(w io.Writer) *SpecsWriter {
	return &SpecsWriter{w: w, e: newEncoder(), names: map[string]int{}, versions: map[string]int{}, platforms: map[string]int{}}
}

// Begin begins the list of count tuples.
func (s *SpecsWriter) Begin(count int) {
	s.left = count
	s.e.array(count)
}

// Add writes the next tuple.
func (s *SpecsWriter) Add(t Tuple) error {
	if s.left--; s.left < 0 {
		return errors.New("marshal: more tuples than the list was begun with")
	}
	e := s.e
	e.array(3)
	e.shared(s.names, t.Name, func() { e.str(t.Name) })
	e.shared(s.versions, t.Version.String(), func() { e.version(t.Version); clear(e.versions) }) // versions links every later one
	e.shared(s.platforms, t.Platform, func() { e.str(t.Platform) })
	if e.buf.Len() < specsPart {
		return nil
	}
	return s.flush()
}

// End writes what is left.
func (s *SpecsWriter) End() error {
	if s.left > 0 {
		return errors.New("marshal: fewer tuples than the list was begun with")
	}
	return s.flush()
}

// Kept is how many names, versions and platforms the writer keeps for its links.
func (s *SpecsWriter) Kept() int { return len(s.names) + len(s.versions) + len(s.platforms) }

func (s *SpecsWriter) flush() error {
	_, err := s.e.buf.WriteTo(s.w)
	return err
}

// writeSpecs writes the tuples into w, a buffer or a compressor over one, which does not fail.
func writeSpecs(w io.Writer, tuples []Tuple) {
	s := NewSpecsWriter(w)
	s.Begin(len(tuples))
	for _, t := range tuples {
		_ = s.Add(t)
	}
	_ = s.End()
}

// DumpSpecs is Marshal.dump of the tuples as a SpecsWriter writes it.
func DumpSpecs(tuples []Tuple) []byte {
	var b bytes.Buffer
	writeSpecs(&b, tuples)
	return b.Bytes()
}

// shared writes the object of key once and a link to it after.
func (e *encoder) shared(seen map[string]int, key string, write func()) {
	if n, ok := seen[key]; ok {
		e.buf.WriteByte(typeLink)
		e.long(int64(n))
		return
	}
	seen[key] = e.objects
	write()
}

// SpecsGz is a specs file as served, specs.4.8.gz, latest_specs.4.8.gz or prerelease_specs.4.8.gz: DumpSpecs, gzipped without a name
// and with the time 0.
func SpecsGz(tuples []Tuple) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	writeSpecs(w, tuples)
	_ = w.Close()
	return b.Bytes()
}
