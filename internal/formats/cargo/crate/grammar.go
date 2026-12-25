package crate

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxPlatformDepth bounds the parentheses open at one point of a cfg expression.
const maxPlatformDepth = 32

// Platform reads the platform of a dependency, a target's name or a cfg(…) expression, and writes it as Cargo does in the index: one
// space after a comma and around an equals sign, no comma before a closing parenthesis (Q-CARGO-5752). Any predicate with arguments is
// read, not all, any and not alone, so that one a later Cargo adds still reads.
func Platform(s string) (string, error) {
	expr, ok := strings.CutPrefix(s, "cfg(")
	if !ok || !strings.HasSuffix(expr, ")") {
		if s == "" || strings.ContainsFunc(s, func(r rune) bool {
			return !unicode.In(r, unicode.L, unicode.N, unicode.M) && r != '_' && r != '-' && r != '.'
		}) {
			return "", errors.New("it is neither a target's name nor cfg(…)")
		}
		return s, nil
	}
	p := platform{rest: strings.TrimSuffix(expr, ")")}
	p.out.WriteString("cfg(")
	if !p.predicate(0) || p.peek() != 0 {
		return "", errors.New("its cfg(…) does not read")
	}
	p.out.WriteByte(')')
	return p.out.String(), nil
}

// platform reads a cfg expression from rest and writes it to out.
type platform struct {
	rest string
	out  strings.Builder
}

// peek is the next character past the spaces, 0 at the end.
func (p *platform) peek() byte {
	p.rest = strings.TrimLeft(p.rest, " ")
	if p.rest == "" {
		return 0
	}
	return p.rest[0]
}

// take passes the character c if it is the next one.
func (p *platform) take(c byte) bool {
	if p.peek() != c {
		return false
	}
	p.rest = p.rest[1:]
	return true
}

// predicate reads name, name = "value" or name(argument, …).
func (p *platform) predicate(depth int) bool {
	if !p.name() {
		return false
	}
	switch {
	case p.take('='):
		p.out.WriteString(" = ")
		return p.text()
	case p.take('('):
		return depth < maxPlatformDepth && p.arguments(depth+1)
	}
	return true
}

// arguments reads the arguments of a predicate and its closing parenthesis.
func (p *platform) arguments(depth int) bool {
	p.out.WriteByte('(')
	for first := true; !p.take(')'); first = false {
		if !first {
			if !p.take(',') {
				return false
			}
			if p.take(')') {
				break
			}
			p.out.WriteString(", ")
		}
		if ok := p.peek() == '"' && p.text() || p.predicate(depth); !ok {
			return false
		}
	}
	p.out.WriteByte(')')
	return true
}

// name reads an identifier of ASCII letters, digits and _, with r# before a keyword.
func (p *platform) name() bool {
	c := p.peek()
	if c == 0 || c >= '0' && c <= '9' {
		return false
	}
	s := strings.TrimPrefix(p.rest, "r#")
	n := 0
	for n < len(s) && (s[n] == '_' || s[n] >= '0' && s[n] <= '9' || s[n]|0x20 >= 'a' && s[n]|0x20 <= 'z') {
		n++
	}
	if n == 0 {
		return false
	}
	n += len(p.rest) - len(s)
	p.out.WriteString(p.rest[:n])
	p.rest = p.rest[n:]
	return true
}

// text reads a quoted string, which has no escapes.
func (p *platform) text() bool {
	if !p.take('"') {
		return false
	}
	s, rest, ok := strings.Cut(p.rest, `"`)
	if !ok {
		return false
	}
	p.out.WriteString(`"` + s + `"`)
	p.rest = rest
	return true
}

// featureName reports a name Cargo gives a feature: a letter of Unicode's identifiers, an ASCII digit or _ first, then letters, digits
// and marks of them, -, + and .
func featureName(s string) bool {
	first, _ := utf8.DecodeRuneInString(s)
	if !unicode.In(first, unicode.L, unicode.Nl, unicode.Other_ID_Start) && first != '_' && (first < '0' || first > '9') {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.In(r, unicode.L, unicode.Nl, unicode.Other_ID_Start, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc,
			unicode.Other_ID_Continue) && r != '-' && r != '+' && r != '.'
	})
}

// featureValue reports what a feature may enable: a feature, dep:<dependency>, <dependency>/<feature> or <dependency>?/<feature>.
func featureValue(s string) bool {
	if dep, feature, ok := strings.Cut(s, "/"); ok {
		return featureName(strings.TrimSuffix(dep, "?")) && featureName(feature)
	}
	return featureName(strings.TrimPrefix(s, "dep:"))
}

// FeatureDependency is the key of the dependency that a value of a feature names with dep: or a /, "" for a value that names a feature.
func FeatureDependency(value string) string {
	if dep, _, ok := strings.Cut(value, "/"); ok {
		return strings.TrimSuffix(dep, "?")
	}
	if dep, ok := strings.CutPrefix(value, "dep:"); ok {
		return dep
	}
	return ""
}
