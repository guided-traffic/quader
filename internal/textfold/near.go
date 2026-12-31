package textfold

import "slices"

// MaxNear is the most characters of a text whose words one edit away are looked for: one more than the longest word of the vocabulary
// (search_words_of, 00214). In a longer word an edit leaves enough trigrams for [SimilarityThreshold].
const MaxNear = 41

// Near is a folded text as the statements look for the words at most one edit away from it (search_one_edit, 00376; api-and-ui.md
// Q-API-13410): a letter missing, one too many or another, or two neighbours swapped. A word with the first three starts with the first
// half of the text, in byte order [HeadLow, HeadHigh), or ends with the second, its characters in reverse in [TailLow, TailHigh).
// Swaps are the texts with two neighbours swapped, which the database's levenshtein counts as two edits. The zero value finds nothing.
type Near struct {
	HeadLow, HeadHigh, TailLow, TailHigh string
	Swaps                                []string
}

// NearOf is what the statements ask for a folded text; nothing for one without the similar rung ([HasSimilar]) or longer than [MaxNear].
func NearOf(text string) Near {
	r := []rune(text)
	none := Near{Swaps: []string{}}
	if !HasSimilar(text) || len(r) > MaxNear {
		return none
	}
	half := len(r) / 2
	tail := slices.Clone(r[half:])
	slices.Reverse(tail)
	var n Near
	var head, end bool
	n.HeadLow, n.HeadHigh, head = PrefixBounds(string(r[:half]))
	n.TailLow, n.TailHigh, end = PrefixBounds(string(tail))
	if !head || !end {
		return none // nothing sorts above a text of U+10FFFF, which no name holds
	}
	for i := range len(r) - 1 {
		s := slices.Clone(r)
		s[i], s[i+1] = s[i+1], s[i]
		n.Swaps = append(n.Swaps, string(s))
	}
	return n
}

// oneEdit reports whether a and b are at most one edit apart, as search_one_edit decides it.
func oneEdit(a, b []rune) bool {
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(a)-len(b) > 1 {
		return false
	}
	i := 0
	for i < len(b) && a[i] == b[i] {
		i++
	}
	switch {
	case i == len(a):
		return true
	case len(a) > len(b):
		return slices.Equal(a[i+1:], b[i:])
	case slices.Equal(a[i+1:], b[i+1:]):
		return true
	}
	return i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && slices.Equal(a[i+2:], b[i+2:])
}

// nearWord reports whether a word of the name, in any case, is at most one edit away from the text.
func nearWord(text []rune, name string) bool {
	if len(text) == 0 {
		return false
	}
	var word [MaxNear]rune
	w := word[:0]
	for _, r := range Fold(name) {
		if nameWordRune(r) {
			w = append(w, r)
			continue
		}
		if oneEdit(text, w) {
			return true
		}
		w = w[:0]
	}
	return oneEdit(text, w)
}
