package semver

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// version is VersionParser's $versionRegex in lower case: groups 1 to 4 the numbers, 5 to 7 the modifier, 8 a wildcard dev branch.
const version = `v?([0-9]+)(?:\.([0-9]+))?(?:\.([0-9]+))?(?:\.([0-9]+))?(?:` + modifier + `|\.([x*][.-]?dev))(?:\+[^\s\v]+)?`

var (
	reOr        = regexp.MustCompile(`[\t\n\v\f\r ]*\|\|?[\t\n\v\f\r ]*`)
	reFlagged   = regexp.MustCompile(`^([^,\s\v]*?)@(stable|rc|beta|alpha|dev)` + eol)
	reRef       = regexp.MustCompile(`^(dev-[^,\s\v@]+?|[^,\s\v@]+?\.x-dev)#[^\n]+` + eol)
	reAny       = regexp.MustCompile(`^(v)?[x*](\.[x*])*` + eol)
	reTilde     = regexp.MustCompile(`^~>?` + version + eol)
	reCaret     = regexp.MustCompile(`^\^` + version + `()` + eol)
	reXRange    = regexp.MustCompile(`^v?([0-9]+)(?:\.([0-9]+))?(?:\.([0-9]+))?(?:\.[xX*])+` + eol)
	reHyphen    = regexp.MustCompile(`^(` + version + `) +- +(` + version + `)()` + eol)
	reBasic     = regexp.MustCompile(`^(<>|!=|>=?|<=?|==?)?[\t\n\v\f\r ]*(.*)`)
	reModEnd    = regexp.MustCompile(`-` + modifier + eol)
	reDevSimple = regexp.MustCompile(`^[0-9a-zA-Z./-]+` + eol)
)

// ParseConstraints is VersionParser::parseConstraints (R-COMPOSER-004): alternatives joined by "||" or "|", each of parts joined by ","
// or a space; a part is a basic comparison (=, ==, !=, <>, <, <=, >, >=, or none for =), a tilde (~1.2), a caret (^1.2), a wildcard
// (1.*, 1.x, *), a hyphen range (1.0 - 2.0), a dev- branch, each with an optional @<stability> flag, "#<reference>" on a dev version
// and an inline alias ("1.0 as 2.0"), read as Composer reads them. A constraint longer than [MaxConstraintBytes], of more than
// [MaxAlternatives] alternatives or that Composer does not read is 422 composer_invalid_constraint naming the part.
func ParseConstraints(constraints string) (Constraint, error) {
	if len(constraints) > MaxConstraintBytes {
		return nil, invalidConstraint(fmt.Sprintf("The constraint %q is longer than %d bytes.", short(constraints), MaxConstraintBytes))
	}
	ors := reOr.Split(phpTrim(constraints), -1)
	if len(ors) > MaxAlternatives {
		return nil, invalidConstraint(fmt.Sprintf("The constraint %q has more than %d alternatives.", short(constraints), MaxAlternatives))
	}
	groups := make([]Constraint, 0, len(ors))
	for _, or := range ors {
		ands := andSplit(or)
		var parts []Constraint
		for _, and := range ands {
			ps, err := parseConstraint(and)
			if err != nil {
				return nil, invalidConstraint(err.Error())
			}
			parts = append(parts, ps...)
		}
		if len(parts) == 1 {
			groups = append(groups, parts[0])
		} else {
			groups = append(groups, &Multi{constraints: parts, conjunctive: true})
		}
	}
	return newMulti(groups, false), nil
}

// andSplit is preg_split('{(?<!^|as|[=>< ,]) *(?<!-)[, ](?!-) *(?!,|as|$)}', $or), which Go's regexp cannot hold for its lookarounds:
// at each position, in order, the separator is tried as PCRE tries it, its spaces greedy first.
func andSplit(s string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		if end, ok := andSeparator(s, i); ok {
			parts = append(parts, s[start:i])
			start = end
			i = end - 1
		}
	}
	return append(parts, s[start:])
}

// andSeparator matches the separator of andSplit at i and returns its end.
func andSeparator(s string, i int) (int, bool) {
	if i == 0 || (i >= 2 && s[i-2:i] == "as") || strings.IndexByte("=>< ,", s[i-1]) >= 0 {
		return 0, false
	}
	lead := spaces(s, i)
	for l := lead; l >= 0; l-- {
		p := i + l
		if s[p-1] == '-' || p >= len(s) || (s[p] != ',' && s[p] != ' ') {
			continue
		}
		q := p + 1
		if q < len(s) && s[q] == '-' {
			continue
		}
		for t := spaces(s, q); t >= 0; t-- {
			e := q + t
			if e == len(s) || (e == len(s)-1 && s[e] == '\n') || s[e] == ',' || strings.HasPrefix(s[e:], "as") {
				continue
			}
			return e, true
		}
	}
	return 0, false
}

func spaces(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == ' ' {
		n++
	}
	return n
}

// parseConstraint is VersionParser::parseConstraint: one part, which becomes one or two constraints.
func parseConstraint(constraint string) ([]Constraint, error) {
	if m := reAlias.FindStringSubmatch(constraint); m != nil {
		constraint = m[1]
	}
	stabilityModifier := ""
	if m := match(reFlagged, constraint); m != nil {
		constraint = orDefault(m[1], "*")
		if m[2] != "stable" {
			stabilityModifier = m[2]
		}
	}
	if m := match(reRef, constraint); m != nil {
		constraint = m[1]
	}
	if m := match(reAny, constraint); m != nil {
		if m[1] != "" || m[2] != "" {
			return []Constraint{&Single{op: opGE, version: "0.0.0.0-dev"}}, nil
		}
		return []Constraint{MatchAll{}}, nil
	}
	if m := match(reTilde, constraint); m != nil {
		return tilde(constraint, m)
	}
	if m := match(reCaret, constraint); m != nil {
		return caret(constraint, m)
	}
	if m := reXRange.FindStringSubmatch(constraint); m != nil {
		return xRange(m), nil
	}
	if m := match(reHyphen, constraint); m != nil {
		return hyphen(m)
	}
	return basic(constraint, stabilityModifier)
}

func tilde(constraint string, m []string) ([]Constraint, error) {
	if strings.HasPrefix(constraint, "~>") {
		return nil, sentence(fmt.Sprintf("Could not parse version constraint %s: Invalid operator \"~>\", you probably meant to use the \"~\" "+
			"operator", constraint))
	}
	position := 1
	switch {
	case m[4] != "":
		position = 4
	case m[3] != "":
		position = 3
	case m[2] != "":
		position = 2
	}
	if m[8] != "" {
		position++
	}
	low, err := normalize(constraint[1:]+devSuffix(m[5], m[7], m[8]), constraint[1:]+devSuffix(m[5], m[7], m[8]))
	if err != nil {
		return nil, err
	}
	high := manipulate(m[:5], max(1, position-1), 1) + "-dev"
	return []Constraint{&Single{op: opGE, version: low}, &Single{op: opLT, version: high}}, nil
}

func caret(constraint string, m []string) ([]Constraint, error) {
	position := 3
	switch {
	case m[1] != "0" || m[2] == "":
		position = 1
	case m[2] != "0" || m[3] == "":
		position = 2
	}
	low, err := normalize(constraint[1:]+devSuffix(m[5], m[7], m[8]), constraint[1:]+devSuffix(m[5], m[7], m[8]))
	if err != nil {
		return nil, err
	}
	high := manipulate(m[:5], position, 1) + "-dev"
	return []Constraint{&Single{op: opGE, version: low}, &Single{op: opLT, version: high}}, nil
}

// devSuffix is the stability suffix of a tilde and a caret: -dev unless the version names a stability, a dev suffix or a wildcard
// dev branch.
func devSuffix(stability, dev, wildcard string) string {
	if stability == "" && dev == "" && wildcard == "" {
		return "-dev"
	}
	return ""
}

func xRange(m []string) []Constraint {
	position := 1
	switch {
	case m[3] != "":
		position = 3
	case m[2] != "":
		position = 2
	}
	parts := []string{"", m[1], m[2], m[3], ""}
	low := manipulate(parts, position, 0) + "-dev"
	high := manipulate(parts, position, 1) + "-dev"
	if low == "0.0.0.0-dev" {
		return []Constraint{&Single{op: opLT, version: high}}
	}
	return []Constraint{&Single{op: opGE, version: low}, &Single{op: opLT, version: high}}
}

func hyphen(m []string) ([]Constraint, error) {
	lowSuffix := devSuffix(m[6], m[8], m[9])
	low, err := normalize(m[1], m[1])
	if err != nil {
		return nil, err
	}
	lower := &Single{op: opGE, version: low + lowSuffix}
	empty := func(x string) bool { return x == "" } // PHP's empty() but for "0"
	if (!empty(m[12]) && !empty(m[13])) || m[15] != "" || m[17] != "" || m[18] != "" {
		high, err := normalize(m[10], m[10])
		if err != nil {
			return nil, err
		}
		return []Constraint{lower, &Single{op: opLE, version: high}}, nil
	}
	if _, err := normalize(m[10], m[10]); err != nil {
		return nil, err
	}
	position := 2
	if empty(m[12]) {
		position = 1
	}
	high := manipulate([]string{"", m[11], m[12], m[13], m[14]}, position, 1) + "-dev"
	return []Constraint{lower, &Single{op: opLT, version: high}}, nil
}

func basic(constraint, stabilityModifier string) ([]Constraint, error) {
	m := reBasic.FindStringSubmatch(constraint)
	v, err := normalize(m[2], m[2])
	if err != nil {
		// foobar-dev is read as dev-foobar, unless an operator stands before it.
		if strings.HasSuffix(m[2], "-dev") && reDevSimple.MatchString(m[2]) {
			v, err = normalize("dev-"+m[2][:len(m[2])-4], "dev-"+m[2][:len(m[2])-4])
		}
		if err != nil {
			return nil, sentence(fmt.Sprintf("Could not parse version constraint %s: %s", constraint, err.Error()))
		}
	}
	operator := orDefault(m[1], "=")
	switch {
	case operator != "==" && operator != "=" && stabilityModifier != "" && ParseStability(v) == Stable:
		v += "-" + stabilityModifier
	case operator == "<" || operator == ">=":
		if reModEnd.FindStringIndex(asciiLower(m[2])) == nil && !strings.HasPrefix(m[2], "dev-") {
			v += "-dev"
		}
	}
	o, _ := parseOp(operator)
	return []Constraint{&Single{op: o, version: v}}, nil
}

// manipulate is VersionParser::manipulateVersionString: the parts m[1] to m[4] after position set to 0 and the part at position
// increased by increment, as PHP adds an integer to a numeric string.
func manipulate(m []string, position, increment int) string {
	parts := [5]string{}
	copy(parts[:], m)
	for i := 4; i > 0; i-- {
		switch {
		case i > position:
			parts[i] = "0"
		case i == position && increment != 0:
			parts[i] = phpAdd(parts[i], increment)
		}
	}
	return parts[1] + "." + parts[2] + "." + parts[3] + "." + parts[4]
}

// phpAdd is PHP's $digits + $increment converted back to a string: an integer while it fits 64 bits, else a float written as PHP
// writes one with its default precision of 14 digits ("1.0E+20").
func phpAdd(digits string, increment int) string {
	if n, err := strconv.ParseInt(digits, 10, 64); err == nil {
		if n <= math.MaxInt64-int64(increment) {
			return strconv.FormatInt(n+int64(increment), 10)
		}
		return phpFloat(float64(n) + float64(increment))
	}
	f, _ := strconv.ParseFloat(digits, 64)
	return phpFloat(f + float64(increment))
}

// phpFloat writes a float as PHP's (string) cast does at precision 14 for the values phpAdd makes, which are at least 2^63: the
// mantissa without trailing zeros but at least one decimal, "E+" and the exponent.
func phpFloat(f float64) string {
	if math.IsInf(f, 0) {
		return "INF"
	}
	s := strconv.FormatFloat(f, 'e', 13, 64)
	mant, exp, _ := strings.Cut(s, "e")
	mant = strings.TrimRight(mant, "0")
	if strings.HasSuffix(mant, ".") {
		mant += "0"
	}
	e, _ := strconv.Atoi(exp)
	return mant + "E+" + strconv.Itoa(e)
}

func invalidConstraint(detail string) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodeComposerInvalidConstraint, detail)
}
