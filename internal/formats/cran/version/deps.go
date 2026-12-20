package version

import (
	"strconv"
	"strings"
)

// MaxDependencies bounds the entries of one dependency field; CRAN's packages name a few dozen (Q-CRAN-39).
const MaxDependencies = 1000

// Op is a comparison of a dependency's condition.
type Op string

// The six operators of R's dependency syntax (Writing R Extensions, "Package Dependencies").
const (
	GE Op = ">="
	GT Op = ">"
	EQ Op = "=="
	LE Op = "<="
	LT Op = "<"
	NE Op = "!="
)

func (o Op) valid() bool {
	switch o {
	case GE, GT, EQ, LE, LT, NE:
		return true
	}
	return false
}

// Condition is the version a dependency asks for: "(>= 1.0)".
type Condition struct {
	Op      Op
	Version Version
}

// Holds reports whether v meets the condition in R's order (Compare).
func (c Condition) Holds(v Version) bool {
	n := Compare(v, c.Version)
	switch c.Op {
	case GE:
		return n >= 0
	case GT:
		return n > 0
	case EQ:
		return n == 0
	case LE:
		return n <= 0
	case LT:
		return n < 0
	case NE:
		return n != 0
	}
	return false
}

// String returns the condition as R writes it: "(>= 1.0)".
func (c Condition) String() string {
	return "(" + string(c.Op) + " " + c.Version.String() + ")"
}

// Dependency is one entry of a dependency field: a package, or R itself, and its condition if any.
type Dependency struct {
	Name      string
	Condition *Condition
	// Offset is the entry's first byte in its field.
	Offset int
}

// IsR reports an entry that names R's own version, as "R (>= 4.1)".
func (d Dependency) IsR() bool { return d.Name == "R" }

// String returns the entry as R writes it: "pkg" or "pkg (>= 1.0)".
func (d Dependency) String() string {
	if d.Condition == nil {
		return d.Name
	}
	return d.Name + " " + d.Condition.String()
}

// ParseDependencies reads a dependency field (Depends, Imports, LinkingTo, Suggests, Enhances) as R does (tools:::.split_dependencies):
// entries separated by ',', each a package name or R, then optionally a condition "(<op> <version>)"; white space and line breaks are
// free between the parts, also none between an operator and its version (R's R_version filter reads "R (>=4.1)"). An empty entry, as
// after a trailing ',', is passed over as R passes it over. A name repeated is a second condition that must hold as well (R-CRAN-003);
// each entry is returned in its order. Anything else is refused with the entry and its byte (Q-CRAN-39): text after an entry's
// condition, a name that is not a package name, an operator other than the six, a version R's package_version refuses, R without a
// condition's version (R's revision condition "R (>= r56550)" too), more than 1,000 entries.
func ParseDependencies(field string) ([]Dependency, error) {
	p := depParser{s: field}
	var out []Dependency
	for {
		p.space()
		if p.i == len(p.s) {
			return out, nil
		}
		if p.s[p.i] == ',' {
			p.i++
			continue
		}
		if len(out) == MaxDependencies {
			return nil, p.fail(len(out)+1, "a field has more than 1,000 dependencies")
		}
		d, err := p.entry(len(out) + 1)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
}

// Holds reports whether a version of the named package meets every condition the entries put on that name; true for a name they do not
// name or name without a condition.
func Holds(deps []Dependency, name string, v Version) bool {
	for _, d := range deps {
		if d.Name == name && d.Condition != nil && !d.Condition.Holds(v) {
			return false
		}
	}
	return true
}

type depParser struct {
	s string
	i int
}

func (p *depParser) fail(entry int, reason string) error {
	return &Error{Input: p.s, Offset: p.i, Entry: entry, Reason: reason}
}

// space passes over R's [[:space:]] in ASCII.
func (p *depParser) space() {
	for p.i < len(p.s) && strings.IndexByte(" \t\n\r\f\v", p.s[p.i]) >= 0 {
		p.i++
	}
}

// scan passes over the bytes ok takes and returns them.
func (p *depParser) scan(ok func(byte) bool) string {
	start := p.i
	for p.i < len(p.s) && ok(p.s[p.i]) {
		p.i++
	}
	return p.s[start:p.i]
}

func (p *depParser) entry(n int) (Dependency, error) {
	d := Dependency{Offset: p.i}
	d.Name = p.scan(func(c byte) bool { return alnum(c) || c == '.' })
	if d.Name == "" {
		return d, p.fail(n, "a dependency starts with a package name")
	}
	if d.Name != "R" && !ValidName(d.Name) {
		p.i = d.Offset
		return d, p.fail(n, "\""+shorten(d.Name)+"\" is not a package name")
	}
	p.space()
	if p.i < len(p.s) && p.s[p.i] == '(' {
		p.i++
		c, err := p.condition(n)
		if err != nil {
			return d, err
		}
		d.Condition = &c
		p.space()
	}
	if p.i < len(p.s) && p.s[p.i] != ',' {
		return d, p.fail(n, "a dependency ends with its condition, before ','")
	}
	return d, nil
}

func (p *depParser) condition(n int) (Condition, error) {
	p.space()
	at := p.i
	op := Op(p.scan(func(c byte) bool { return strings.IndexByte("<>=!", c) >= 0 }))
	if !op.valid() {
		p.i = at
		return Condition{}, p.fail(n, "a condition's operator is one of >=, >, ==, <=, < and !=")
	}
	p.space()
	at = p.i
	text := p.scan(func(c byte) bool { return digit(c) || c == '.' || c == '-' })
	v, err := Parse(text)
	if err != nil {
		p.i = at
		var reason string
		switch e := err.(*Error); { //nolint:errorlint // Parse returns *Error itself
		case text != "":
			reason = "the version " + strconv.Quote(shorten(text)) + " is refused: " + e.Reason
		case p.i < len(p.s) && p.s[p.i] == 'r':
			reason = "a condition names a version, not a revision of R's sources"
		default:
			reason = "a condition names a version of at least two numbers, as 1.0"
		}
		return Condition{}, p.fail(n, reason)
	}
	p.space()
	if p.i == len(p.s) || p.s[p.i] != ')' {
		return Condition{}, p.fail(n, "a condition ends with ')'")
	}
	p.i++
	return Condition{Op: op, Version: v}, nil
}
