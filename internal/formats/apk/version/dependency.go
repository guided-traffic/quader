package version

import (
	"errors"
	"strings"
)

// Op is the relation a dependency asks of a version, a set of the bits below as apk-v3(5) stores it in a dependency's match.
type Op uint8

// The bits of an Op. Fuzzy (~) matches the version as a prefix of the candidate's.
const (
	OpEqual   Op = 1
	OpLess    Op = 2
	OpGreater Op = 4
	OpFuzzy   Op = 8
	// OpConflict marks a dependency that names a package which must not be installed (!name); it is kept in Dependency.Conflict,
	// never in Op.
	OpConflict Op = 16
)

// anyVersion is the relation of a dependency without a version, as a conflict's match carries it.
const anyVersion = OpLess | OpEqual | OpGreater

// ops are the operators of the text form in the order they are tried, the two-character ones first.
var ops = [...]struct {
	text string
	op   Op
}{
	{"<=", OpLess | OpEqual},
	{">=", OpGreater | OpEqual},
	{"<~", OpLess | OpEqual | OpFuzzy},
	{">~", OpGreater | OpEqual | OpFuzzy},
	{"><", OpLess | OpGreater},
	{"=", OpEqual},
	{"<", OpLess},
	{">", OpGreater},
	{"~", OpEqual | OpFuzzy},
}

// ErrInvalidDependency is the error of a dependency that is not of the form [!]name[<op>version].
var ErrInvalidDependency = errors.New("not an apk dependency")

// Dependency is one entry of depends, provides, replaces, install-if or recommends: a name and, optionally, a relation to a version.
type Dependency struct {
	Name     string
	Version  string // empty when the dependency names no version
	Op       Op     // zero when Version is empty
	Conflict bool
}

// ParseDependency reads the text form of a dependency, as a v2 package's .PKGINFO and a v2 index write it: an optional "!", the
// name, then an operator and a version, or nothing. The version is kept as written: a provided name's version and an identity after
// "><" are not versions of the grammar.
func ParseDependency(s string) (Dependency, error) {
	var d Dependency
	if rest, ok := strings.CutPrefix(s, "!"); ok {
		d.Conflict, s = true, rest
	}
	i := strings.IndexAny(s, "<>=~")
	if i < 0 {
		d.Name = s
		return d, d.check()
	}
	d.Name = s[:i]
	rest := s[i:]
	for _, o := range ops {
		if v, ok := strings.CutPrefix(rest, o.text); ok {
			d.Op, d.Version = o.op, v
			if d.Version == "" {
				return Dependency{}, ErrInvalidDependency
			}
			return d, d.check()
		}
	}
	return Dependency{}, ErrInvalidDependency
}

// check holds a dependency to what its text form can say: a name that holds an operator, or a version that begins with the one that may
// follow another, would read back as another dependency (R-APK-005).
func (d Dependency) check() error {
	if d.Name == "" || strings.ContainsAny(d.Name, " \t\n\r\x00!<>=~") || strings.ContainsAny(d.Version, " \t\n\r\x00<>=!") ||
		strings.HasPrefix(d.Version, "~") {
		return ErrInvalidDependency
	}
	return nil
}

// String returns the text form ParseDependency reads.
func (d Dependency) String() string {
	var b strings.Builder
	if d.Conflict {
		b.WriteByte('!')
	}
	b.WriteString(d.Name)
	if d.Version != "" {
		b.WriteString(d.Op.String())
		b.WriteString(d.Version)
	}
	return b.String()
}

// String returns the operator's text, or "" for a set no operator writes.
func (o Op) String() string {
	for _, x := range ops {
		if x.op == o {
			return x.text
		}
	}
	return ""
}

// Match returns the value of the dependency's match field in an ADB file and whether the field is written: apk-tools leaves it out
// for a plain name and for an equality, and writes a conflict without a version as the conflict of any version.
func (d Dependency) Match() (uint32, bool) {
	switch {
	case d.Version == "" && d.Conflict:
		return uint32(OpConflict | anyVersion), true
	case d.Version == "":
		return 0, false
	case d.Op == OpEqual && !d.Conflict:
		return 0, false
	}
	m := uint32(d.Op)
	if d.Conflict {
		m |= uint32(OpConflict)
	}
	return m, true
}

// FromMatch builds a dependency from the fields of an ADB dependency object; present tells whether the match field was there. What it
// takes, ParseDependency reads back from its text.
func FromMatch(name, ver string, match uint32, present bool) (Dependency, error) {
	d := Dependency{Name: name, Version: ver}
	if match > 0xff {
		return Dependency{}, ErrInvalidDependency
	}
	if present {
		d.Conflict = match&uint32(OpConflict) != 0
		d.Op = Op(match) &^ OpConflict //nolint:gosec // G115: match is at most 0xff, checked above
	} else if ver != "" {
		d.Op = OpEqual
	}
	if ver == "" {
		d.Op = 0
	} else if d.Op.String() == "" {
		return Dependency{}, ErrInvalidDependency
	}
	return d, d.check()
}
