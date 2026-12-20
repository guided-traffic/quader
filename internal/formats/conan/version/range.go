package version

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// Range is a parsed version range, Conan's VersionRange: alternatives joined by "||", each a list of conditions separated by white
// space that a version must all meet, and the option include_prerelease after a comma.
type Range struct {
	text       string
	sets       [][]Condition
	prerelease bool
}

// Condition is one comparison of a range. Op is one of >, >=, <, <=, = and *, the last a prefix of the version as written ("1.2." of
// 1.2.*). Version is what the version is compared with: for >= and < a "-" is appended to a version without a pre-release and without
// build metadata, so that >=1.0 admits 1.0's pre-releases where pre-releases are admitted and <2.0 excludes 2.0's.
type Condition struct {
	Op      string
	Version Version
	display Version
}

// String is the condition as Conan writes it: the operator and the version as given, or the prefix and "*".
func (c Condition) String() string {
	if c.Op == "*" {
		return c.display.text + "*"
	}
	return c.Op + c.display.text
}

// Prereleases says whether a pre-release may be in a range: as the range's include_prerelease says ([ByRange], Conan's default of
// core.version_ranges:resolve_prereleases), always or never.
type Prereleases int

// The three settings of Prereleases.
const (
	ByRange Prereleases = iota
	Always
	Never
)

// IsRange reports whether a version as written in a requirement is a range, "[>=1.0 <2]", and returns its expression without the
// brackets.
func IsRange(version string) (expression string, ok bool) {
	if len(version) >= 2 && version[0] == '[' && version[len(version)-1] == ']' {
		return version[1 : len(version)-1], true
	}
	return "", false
}

// ParseRange reads an expression as Conan's VersionRange does: the part before the first comma holds the alternatives, an option
// after it that contains include_prerelease admits pre-releases and ends the options, an option that starts with a letter is ignored,
// any other option is refused. An empty alternative or "*" is >=0.0.0; a condition is an operator (>, >=, <, <=, =, ~, ^) and a
// version, a version alone (=), or a prefix and "*". ~ and ^ bump the item after which the version may change: ~1.2 is >=1.2 <1.3-,
// ^1.2 is >=1.2 <2.0-, ^0.1.2 is >=0.1.2 <0.2.0-. The error is 400 conan_invalid_version_range naming the part.
func ParseRange(expression string) (Range, error) {
	if expression == "" {
		return Range{}, invalidRange(expression, "it is empty")
	}
	r := Range{text: expression}
	tokens := strings.Split(expression, ",")
	for _, t := range tokens[1:] {
		if strings.Contains(t, "include_prerelease") {
			r.prerelease = true
			break
		}
		t = strings.TrimFunc(t, pyIsSpace)
		if first, _ := utf8.DecodeRuneInString(t); t == "" || !unicode.IsLetter(first) {
			return Range{}, invalidRange(expression, fmt.Sprintf("%q is no option", t))
		}
	}
	for _, alternative := range strings.Split(tokens[0], "||") {
		fields := strings.FieldsFunc(alternative, pyIsSpace)
		if len(fields) == 0 {
			fields = []string{""}
		}
		var set []Condition
		for _, f := range fields {
			cs, err := parseCondition(f)
			if err != nil {
				return Range{}, invalidRange(expression, err.Error())
			}
			set = append(set, cs...)
		}
		r.sets = append(r.sets, set)
	}
	return r, nil
}

// parseCondition is _ConditionSet._parse_expression. Python indexes the expression by character; the operators are ASCII, so a byte
// index past an operator is a character index.
func parseCondition(e string) ([]Condition, error) {
	if e == "" || e == "*" {
		return []Condition{newCondition(">=", Parse("0.0.0"))}, nil
	}
	runes := []rune(e)
	if len(runes) == 1 {
		return nil, fmt.Errorf("%q is a single character", e)
	}
	op, index := string(runes[0]), 1
	if !strings.Contains("><^~=", op) {
		op, index = "=", 0
		if runes[len(runes)-1] == '*' {
			op, runes = "*", runes[:len(runes)-1]
			if len(runes) < 2 { // Conan fails reading the second character of what is left
				return nil, fmt.Errorf("%q is too short for a pattern", e)
			}
		}
	}
	switch {
	case (op == ">" || op == "<") && runes[1] == '=':
		op, index = op+"=", 2
	case op != ">" && op != "<" && runes[1] == '=':
		return nil, fmt.Errorf("%q starts with the operator %q, which Conan does not have", e, op+"=")
	}
	text := string(runes[index:])
	if text == "" {
		return nil, fmt.Errorf("%q names no version", e)
	}
	v := Parse(text)
	switch op {
	case "~":
		at := 0
		if len(v.main) > 1 {
			at = 1
		}
		return bounds(v, at)
	case "^":
		at := len(v.main) - 1
		for i, it := range v.main {
			if !it.isZero() {
				at = i
				break
			}
		}
		return bounds(v, at)
	}
	return []Condition{newCondition(op, v)}, nil
}

// bounds is >=v and <v.upper_bound(at): the main items before at, the item at plus one, and "-" to exclude the pre-releases. A main
// item holds no "-", so a number there is never negative.
func bounds(v Version, at int) ([]Condition, error) {
	if !v.main[at].isNum {
		return nil, fmt.Errorf("the item %q of %q is no number to increase", v.main[at].text, v.text)
	}
	parts := make([]string, 0, at+1)
	for _, it := range v.main[:at] {
		parts = append(parts, it.str())
	}
	parts = append(parts, increment(v.main[at].num))
	return []Condition{newCondition(">=", v), newCondition("<", Parse(strings.Join(parts, ".")+"-"))}, nil
}

// newCondition is _Condition: for >= and < a version without "-" and without build metadata gets a "-" appended.
func newCondition(op string, v Version) Condition {
	c := Condition{Op: op, Version: v, display: v}
	if (op == ">=" || op == "<") && !strings.Contains(v.text, "-") && v.build == nil {
		c.Version = Parse(v.text + "-")
	}
	return c
}

// String is the expression as written.
func (r Range) String() string { return r.text }

// Alternatives are the range's condition sets, one per alternative.
func (r Range) Alternatives() [][]Condition { return r.sets }

// IncludesPrereleases reports the option include_prerelease.
func (r Range) IncludesPrereleases() bool { return r.prerelease }

// Contains reports whether v meets every condition of one alternative. A pre-release is in the range only where p admits it: by the
// range's include_prerelease ([ByRange]), always or never.
func (r Range) Contains(v Version, p Prereleases) bool {
	if v.pre != nil && (p == Never || p == ByRange && !r.prerelease) {
		return false
	}
	for _, set := range r.sets {
		if meets(v, set) {
			return true
		}
	}
	return false
}

func meets(v Version, set []Condition) bool {
	for _, c := range set {
		cmp := Compare(v, c.Version)
		ok := false
		switch c.Op {
		case ">":
			ok = cmp > 0
		case "<":
			ok = cmp < 0
		case ">=":
			ok = cmp >= 0
		case "<=":
			ok = cmp <= 0
		case "=":
			ok = cmp == 0
		case "*":
			ok = strings.HasPrefix(v.text, c.Version.text)
		}
		if !ok {
			return false
		}
	}
	return true
}

func invalidRange(expression, why string) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeConanInvalidVersionRange,
		fmt.Sprintf("The version range %q is not one Conan reads: %s.", short(expression), why))
}

// short cuts a string the caller sent to a length an error detail can repeat.
func short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}
