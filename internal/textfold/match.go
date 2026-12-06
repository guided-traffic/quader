package textfold

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// How a name matches a text (api-and-ui.md R-API-028, R-API-062, Q-API-274 as revised on 2026-12-06): one ladder for every search of
// names, best first. Both the name and the text are folded ([Fold]); the statements compare the folded bytes, and the trigram index
// (pg_trgm) finds the parts and the similar names.
type Match int

// The rungs of the ladder.
const (
	// MatchExact is a name equal to the text.
	MatchExact Match = iota
	// MatchPrefix is a name that starts with the text.
	MatchPrefix
	// MatchWord is a name in which a word starts with the text: the text follows a character that is no letter or digit
	// ([WordStart]).
	MatchWord
	// MatchPart is a name that holds the text anywhere else; only a text of at least [MinPart] characters matches so.
	MatchPart
	// MatchSimilar is a name with a word like the text (pg_trgm's strict word similarity of at least [SimilarityThreshold]): a
	// letter left out, one too many or another in a longer word; only a text of at least [MinSimilar] characters matches so.
	MatchSimilar
	// MatchNone is no match of the first four rungs: a row the database found similar, or no row of a name search.
	MatchNone
)

// String is the rung's name as the API's member `match` shows it.
func (m Match) String() string {
	switch m {
	case MatchExact:
		return "exact"
	case MatchPrefix:
		return "prefix"
	case MatchWord:
		return "word"
	case MatchPart:
		return "part"
	case MatchSimilar:
		return "similar"
	}
	return ""
}

// MinPart is the least number of characters of a text that matches a part inside a name: a trigram index needs three characters, and
// two characters inside words match too much to be useful.
const MinPart = 3

// MinSimilar is the least number of characters of a text that matches a similar name: below it a typo is a different word.
const MinSimilar = 4

// SimilarityThreshold is the least strict word similarity (pg_trgm) of a similar name, the value of
// pg_trgm.strict_word_similarity_threshold that every transaction of a search sets (pg_trgm's default). It decides the cost as well
// as the finding: the trigram index hands every name that shares this share of the text's trigrams to the check, so at 0.4 a typo of a
// common word's start (pluign) had the check read every name that starts like it, a second at 1,000,000 files, while at 0.5 it reads a
// few dozen (docs/developer/search.md). A letter left out or added in a word of eight letters or more is found (quadrsetup: 0.64);
// in a word of six it may not be (plugn: 0.44), and two letters swapped in a short word are not (pluign: 0.27, H-2614).
const SimilarityThreshold = "0.5"

// MatchOf is the rung on which a folded name matches a folded text, MatchNone when it matches none of the first four; a name the
// database found similar is MatchNone here and MatchSimilar by the statement that found it.
func MatchOf(name, text string) Match {
	switch {
	case text == "":
		return MatchNone
	case name == text:
		return MatchExact
	case strings.HasPrefix(name, text):
		return MatchPrefix
	}
	part := false
	for i := 0; i <= len(name)-len(text); {
		j := strings.Index(name[i:], text)
		if j < 0 {
			break
		}
		at := i + j
		if at > 0 {
			r, _ := utf8.DecodeLastRuneInString(name[:at])
			if !nameWordRune(r) {
				return MatchWord
			}
		}
		part = true
		_, size := utf8.DecodeRuneInString(name[at:])
		i = at + size
	}
	if part && utf8.RuneCountInString(text) >= MinPart {
		return MatchPart
	}
	return MatchNone
}

// nameWordRune is a character of a word of a name as the statements' [WordStart] reads it: an ASCII letter or digit, or any character
// outside ASCII. It differs from [Words] only for a punctuation mark outside ASCII, which the database's regular expression cannot
// tell from a letter under the C character type (Q-HA-510).
func nameWordRune(r rune) bool {
	if r < utf8.RuneSelf {
		return 'a' <= r && r <= 'z' || '0' <= r && r <= '9'
	}
	return true
}

// Contains is the LIKE pattern of a name that holds the folded text anywhere: the text between two %, with %, _ and the escape
// character \ escaped, so nothing of the text is an operator. "" for an empty text.
func Contains(text string) string {
	if text == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(text) + 2)
	b.WriteByte('%')
	writeLikeEscaped(&b, text)
	b.WriteByte('%')
	return b.String()
}

// LikeEscaped is text with the operators of LIKE (%, _ and the escape character \) escaped.
func LikeEscaped(text string) string {
	var b strings.Builder
	writeLikeEscaped(&b, text)
	return b.String()
}

func writeLikeEscaped(b *strings.Builder, text string) {
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '%', '_', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
}

// WordStart is the regular expression in PostgreSQL's syntax (the ~ operator) that matches a folded name in which the folded text
// follows a character that is no word character of [MatchOf] (not an ASCII letter or digit, nothing outside ASCII), or starts it.
// Every code point of the text is written as a \u or \U escape, so nothing of the text is an operator. "" for an empty text. The
// separators are named as ranges of ASCII that hold no letter and no digit, not as a negated class: pg_trgm then reads a word's start
// from the expression and the trigram index narrows it (a negated class would hold the capital letters, which it reads as letters,
// and the index would read every row).
func WordStart(text string) string {
	if text == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(wordBoundary)
	b.WriteString(RegexpLiteral(text))
	return b.String()
}

// wordBoundary is the start of a word in a folded name: the name's start, or a character of ASCII that is no letter and no digit.
const wordBoundary = `(^|[\u0001-\u002f\u003a-\u0040\u005b-\u0060\u007b-\u007f])`

// PrefixBounds are the bounds of the names that start with the text in byte order: low is the text, high the least string above
// every string that starts with it, the text with its last character raised by one (a character above which none exists is dropped
// first). ok is false when no such string exists, for a text of U+10FFFF characters only. The bounds are values, not a pattern, so
// a B-tree serves them and no character of the text is an operator (Q-API-283).
func PrefixBounds(text string) (low, high string, ok bool) {
	rest := text
	for rest != "" {
		r, size := utf8.DecodeLastRuneInString(rest)
		rest = rest[:len(rest)-size]
		if next, ok := nextRune(r); ok {
			return text, rest + string(next), true
		}
	}
	return text, "", false
}

// nextRune is the code point after r that UTF-8 encodes, skipping the surrogates.
func nextRune(r rune) (rune, bool) {
	switch {
	case r >= unicode.MaxRune:
		return 0, false
	case r+1 == 0xD800:
		return 0xE000, true
	}
	return r + 1, true
}

// RegexpLiteral is s as a regular expression in PostgreSQL's syntax that matches s exactly, code point for code point (no case
// folding): every code point is written as a \u or \U escape, so nothing of s is an operator.
func RegexpLiteral(s string) string {
	var b strings.Builder
	for _, r := range s {
		writeEscape(&b, r)
	}
	return b.String()
}
