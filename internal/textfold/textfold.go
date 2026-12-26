// Package textfold is the one case fold of text in Quader (ha-and-helm.md R-HA-013, Q-HA-511). The database orders and classifies
// text like C (Q-HA-510), so it folds no letter outside ASCII: wherever a search or a match ignores case, Quader folds the text here,
// when a value is stored and when a question is asked, and the database compares the folded bytes.
//
// [Fold] is Unicode's canonical composition (NFC) followed by simple case folding, one code point at a time: two texts are equal
// under it exactly when their NFC forms are equal code point by code point under the equivalence of [unicode.SimpleFold]. A class is
// written as its lower-case member: "ÖLMANN" and "ölmann" fold to "ölmann", "ΣΟΦΟΣ" and "σοφος" to "σοφοσ". Simple folding
// keeps the length of a text: "ß" stays "ß" ("STRASSE" is "strasse"), and "İ" (dotted capital I) is a class of its own.
//
// [Words] are the words a full-text vector and its question are built of, [Pattern] the regular expression that finds a question in
// a column that is not stored folded. The package imports the standard library and golang.org/x/text only (leaf layer).
package textfold

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Fold returns the folded form of s: NFC, then every code point replaced by the lower-case member of its simple case folding class,
// then NFC again, so the result is NFC and Fold(Fold(s)) == Fold(s). Invalid UTF-8 becomes U+FFFD.
func Fold(s string) string {
	if ascii(s) {
		return asciiLower(s)
	}
	s = norm.NFC.String(strings.ToValidUTF8(s, "�"))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(foldRune(r))
	}
	return norm.NFC.String(b.String())
}

// foldRune is the member that stands for r's simple case folding class (the orbit of unicode.SimpleFold): the lower-case member
// unicode.ToLower(unicode.ToUpper(m)) gives for every member m, when they all agree on one inside the class, else the class's
// smallest code point. The check keeps a code point that ToUpper and ToLower lead out of its class where it is: "İ" and "ı" are
// classes of their own under simple folding, so neither becomes "i".
func foldRune(r rune) rune {
	if r < utf8.RuneSelf {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}
	if unicode.SimpleFold(r) == r {
		return r // a class of one
	}
	f := unicode.ToLower(unicode.ToUpper(r))
	least, agree, inside := r, true, f == r
	for o := unicode.SimpleFold(r); o != r; o = unicode.SimpleFold(o) {
		least = min(least, o)
		agree = agree && unicode.ToLower(unicode.ToUpper(o)) == f
		inside = inside || o == f
	}
	if agree && inside {
		return f
	}
	return least
}

// Words returns the words of the folded text: the runs of letters, marks and digits of Fold(s), in order. A full-text vector is
// built of words joined by one space and its question of the same words, so no character between two words joins them. Inside a
// word the database's parser may still cut: a word that starts with ASCII digits, e and digits starts with a number in scientific
// notation, so 00e3f8 is read as 00e3 and f8, and 1e5x as 1e5 and x. Every question is therefore read by the parser of its vector,
// the database's prefix_tsquery, never cast to tsquery (ADR-619).
func Words(s string) []string {
	return strings.FieldsFunc(Fold(s), func(r rune) bool { return !wordRune(r) })
}

// WordText is the words of s joined by one space: the text a full-text vector of s is built of.
func WordText(s string) string { return strings.Join(Words(s), " ") }

func wordRune(r rune) bool {
	if r < utf8.RuneSelf {
		return 'a' <= r && r <= 'z' || '0' <= r && r <= '9'
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// PrefixQuery is the tsquery text of the words of s, each a prefix and every one required: 'w1':* & 'w2':*. A word holds only
// letters, marks and digits, so no operator of the tsquery syntax reaches the database from a request. "" for a text without a word.
// The text is for the database's prefix_tsquery (migration 00287), which cuts each word as the vector's parser did and puts the prefix
// mark on its last part alone: '1e5x':* becomes '1e5' <-> 'x':*, which finds 1e5xylo and not 1e55 xylophone, and the prefix '00e3f':*
// becomes '00e3' <-> 'f':*, which finds 00e3f8 (ADR-619, Q-NPM-124). Cast to tsquery it would look for 00e3f8 whole.
func PrefixQuery(s string) string {
	words := Words(s)
	parts := make([]string, 0, len(words))
	for _, w := range words {
		parts = append(parts, "'"+w+"':*")
	}
	return strings.Join(parts, " & ")
}

// AnyPrefixQuery is the tsquery text that finds what holds a word of any of the texts: [PrefixQuery] of each, one of them required. It is
// for prefix_tsquery too. "" when no text has a word.
func AnyPrefixQuery(texts []string) string {
	parts := make([]string, 0, len(texts))
	for _, t := range texts {
		if q := PrefixQuery(t); q != "" {
			parts = append(parts, q)
		}
	}
	return strings.Join(parts, " | ")
}

// maxPattern is the most code points of a folded text [Pattern] makes a pattern of. It lies above every bound a request's search text has
// where it is read (256 characters in a list, 511 in a VS Code search), so it is met only by a caller that forgot one: PostgreSQL compiles
// a pattern several times as long as the text, and seconds long at tens of thousands of characters.
const maxPattern = 1024

// matchesNothing is a regular expression no text matches, alone and between ^ and $: a character before the text's start.
const matchesNothing = ".^"

// Pattern returns a regular expression in PostgreSQL's syntax (the ~ operator) that matches a text holding s anywhere, with every
// code point of Fold(s) standing for its whole simple case folding class: the question is folded here, and the database compares
// code points it is given, never a letter it classifies. It serves a column that is not stored folded (a filter over a page); a
// column that is stored folded is compared with Fold(s) itself. Every code point is written as a \u or \U escape inside a bracket,
// so nothing of s is an operator. "" for an empty s, which the statements read as no filter. A folded text of more than maxPattern code
// points gives the pattern no text matches: cut, it would find rows the text does not name.
//
// The column's text is not normalized: a stored "ö" (o and a combining diaeresis) is not found by "ö".
func Pattern(s string) string {
	f := Fold(s)
	if f == "" {
		return ""
	}
	if utf8.RuneCountInString(f) > maxPattern {
		return matchesNothing
	}
	var b strings.Builder
	for _, r := range f {
		b.WriteByte('[')
		writeEscape(&b, r)
		for o := unicode.SimpleFold(r); o != r; o = unicode.SimpleFold(o) {
			writeEscape(&b, o)
		}
		b.WriteByte(']')
	}
	return b.String()
}

const hexDigits = "0123456789abcdef"

func writeEscape(b *strings.Builder, r rune) {
	if r <= 0xFFFF {
		b.WriteString(`\u`)
		for shift := 12; shift >= 0; shift -= 4 {
			b.WriteByte(hexDigits[(r>>shift)&0xF])
		}
		return
	}
	b.WriteString(`\U`)
	for shift := 28; shift >= 0; shift -= 4 {
		b.WriteByte(hexDigits[(r>>shift)&0xF])
	}
}

func ascii(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if 'A' <= s[i] && s[i] <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if 'A' <= b[j] && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}
