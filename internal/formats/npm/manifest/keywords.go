package manifest

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// MaxKeywords and MaxKeywordBytes bound the keywords [Keywords] reads: a manifest's keywords are the publisher's, and what npm's search
// finds and shows of them is bounded (formats/npm.md R-NPM-037).
const (
	MaxKeywords     = 64
	MaxKeywordBytes = 256
)

// Keywords reads the keywords member of a manifest or a package document: a list of strings, or the legacy single string of keywords
// separated by commas or white space, as npm's own search output reads it. Anything else, and a member that is absent, is none (an empty
// list). At most MaxKeywords, each trimmed, valid UTF-8 and cut to MaxKeywordBytes at a character boundary; empty ones are dropped.
func Keywords(raw []byte) []string {
	out := []string{}
	add := func(s string) (more bool) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, cutText(s, MaxKeywordBytes))
		}
		return len(out) < MaxKeywords
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		strings.FieldsFuncSeq(one, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' })(add)
		return out
	}
	var list []json.RawMessage // an element is read alone: one that is a tree is passed as the bytes it came as
	if json.Unmarshal(raw, &list) != nil {
		return out
	}
	for _, el := range list {
		var s string
		if json.Unmarshal(el, &s) == nil && !add(s) {
			break
		}
	}
	return out
}

// cutText is s as valid UTF-8 without NUL, at most max bytes, cut at a character boundary.
func cutText(s string, max int) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "�")
	if len(s) <= max {
		return s
	}
	end := max
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}
