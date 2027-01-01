// Package version reads and orders apk package versions (formats/alpine.md R-APK-005) and the dependencies that name them. The
// grammar is apk-package(5)'s, <digits>{.<digits>}[<letter>]{_<suffix>[<digits>]}[~<hash>][-r<digits>]; the order was written from
// apk-package(5) and apk-version(8) and is held to apk-tools' own answers by the table of testdata/order.txt. It is a leaf: the
// standard library only.
package version

import (
	"errors"
	"strconv"
	"strings"
)

// MaxBytes bounds a version: a package's, an index entry's and the one a dependency names.
const MaxBytes = 128

// ErrInvalid is the error of a version outside the grammar or longer than [MaxBytes].
var ErrInvalid = errors.New("not an apk version")

// class is what a token of a version is. At the same position two tokens of different classes order by their class, in the order
// of the constants; the end of a version stands between a pre-release suffix and everything else, so 1.0_rc1 < 1.0 < 1.0-r0.
type class uint8

const (
	classPre    class = iota // _alpha, _beta, _pre, _rc
	classEnd                 // the version has ended
	classRev                 // -r<digits>
	classHash                // ~<hex>
	classPost                // _cvs, _svn, _git, _hg, _p
	classLetter              // the one letter after the numbers
	classNum                 // a number of the dotted part
)

// suffixes in their order: the first four come before the release, the others after it.
var suffixes = [...]string{"alpha", "beta", "pre", "rc", "cvs", "svn", "git", "hg", "p"}

const firstPost = 4

type token struct {
	class  class
	rank   uint8  // the suffix's place in suffixes
	num    uint64 // a number's, a suffix's or the revision's value
	hasNum bool   // a suffix carries a number
	text   string // the digits of a number, the letter, the hash
	first  bool   // the first number of the version, always compared as a number
}

// Version is a parsed version.
type Version struct {
	s      string
	tokens []token
}

// String returns the version as it was written.
func (v Version) String() string { return v.s }

// Parse reads s by the grammar of R-APK-005. Every number fits 64 bits, as apk-tools requires.
func Parse(s string) (Version, error) {
	if len(s) > MaxBytes {
		return Version{}, ErrInvalid
	}
	p := parser{s: s}
	toks, ok := p.parse()
	if !ok {
		return Version{}, ErrInvalid
	}
	return Version{s: s, tokens: toks}, nil
}

// Valid reports whether s is an apk version.
func Valid(s string) bool {
	_, err := Parse(s)
	return err == nil
}

type parser struct {
	s string
	i int
}

func (p *parser) parse() ([]token, bool) {
	var out []token
	for n := 0; ; n++ {
		digits, ok := p.digits()
		if !ok {
			return nil, false
		}
		num, err := strconv.ParseUint(digits, 10, 64)
		if err != nil {
			return nil, false
		}
		out = append(out, token{class: classNum, num: num, text: digits, first: n == 0})
		if !p.take(".") {
			break
		}
	}
	if p.i < len(p.s) && p.s[p.i] >= 'a' && p.s[p.i] <= 'z' {
		out = append(out, token{class: classLetter, text: p.s[p.i : p.i+1]})
		p.i++
	}
	for p.take("_") {
		t, ok := p.suffix()
		if !ok {
			return nil, false
		}
		out = append(out, t)
	}
	if p.take("~") {
		start := p.i
		for p.i < len(p.s) && isHex(p.s[p.i]) {
			p.i++
		}
		if p.i == start {
			return nil, false
		}
		out = append(out, token{class: classHash, text: p.s[start:p.i]})
	}
	if p.take("-r") {
		digits, ok := p.digits()
		if !ok {
			return nil, false
		}
		num, err := strconv.ParseUint(digits, 10, 64)
		if err != nil {
			return nil, false
		}
		out = append(out, token{class: classRev, num: num})
	}
	return out, p.i == len(p.s)
}

func (p *parser) suffix() (token, bool) {
	for rank := uint8(0); int(rank) < len(suffixes); rank++ {
		name := suffixes[rank]
		if !strings.HasPrefix(p.s[p.i:], name) {
			continue
		}
		// "pre" and "p" share a prefix: the longer name is tried first by its place in the list, and a name must not run on into
		// a letter.
		rest := p.s[p.i+len(name):]
		if rest != "" && rest[0] >= 'a' && rest[0] <= 'z' {
			continue
		}
		p.i += len(name)
		t := token{class: classPre, rank: rank}
		if rank >= firstPost {
			t.class = classPost
		}
		if p.i < len(p.s) && isDigit(p.s[p.i]) {
			digits, _ := p.digits()
			num, err := strconv.ParseUint(digits, 10, 64)
			if err != nil {
				return token{}, false
			}
			t.num, t.hasNum = num, true
		}
		return t, true
	}
	return token{}, false
}

func (p *parser) digits() (string, bool) {
	start := p.i
	for p.i < len(p.s) && isDigit(p.s[p.i]) {
		p.i++
	}
	return p.s[start:p.i], p.i > start
}

func (p *parser) take(lit string) bool {
	if strings.HasPrefix(p.s[p.i:], lit) {
		p.i += len(lit)
		return true
	}
	return false
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHex(c byte) bool { return isDigit(c) || (c >= 'a' && c <= 'f') }

// Compare orders two parsed versions: -1, 0 or +1.
func (v Version) Compare(w Version) int {
	for i := 0; i < len(v.tokens) || i < len(w.tokens); i++ {
		a, b := at(v.tokens, i), at(w.tokens, i)
		if a.class != b.class {
			return cmp(a.class, b.class)
		}
		if c := compareSame(a, b); c != 0 {
			return c
		}
	}
	return 0
}

func at(ts []token, i int) token {
	if i < len(ts) {
		return ts[i]
	}
	return token{class: classEnd}
}

func compareSame(a, b token) int {
	switch a.class {
	case classNum:
		// After the first number, a number written with a leading zero is a fraction: 1.01 < 1.1, 1.0 < 1.00.
		if !a.first && (a.text[0] == '0' || b.text[0] == '0') {
			return strings.Compare(a.text, b.text)
		}
		return cmp(a.num, b.num)
	case classLetter, classHash:
		return strings.Compare(a.text, b.text)
	case classPre, classPost:
		if a.rank != b.rank {
			return cmp(a.rank, b.rank)
		}
		if a.hasNum != b.hasNum {
			if a.hasNum {
				return 1
			}
			return -1
		}
		return cmp(a.num, b.num)
	case classRev:
		return cmp(a.num, b.num)
	}
	return 0
}

func cmp[T ~uint8 | ~int | ~uint64](a, b T) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Compare orders two version strings. A string outside the grammar orders before every version, and two of them by their bytes, so
// that a sort never fails; a caller that must refuse one checks Valid first.
func Compare(a, b string) int {
	va, ea := Parse(a)
	vb, eb := Parse(b)
	switch {
	case ea != nil && eb != nil:
		return strings.Compare(a, b)
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	return va.Compare(vb)
}

// Less reports whether a orders before b.
func Less(a, b string) bool { return Compare(a, b) < 0 }
