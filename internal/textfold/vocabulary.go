package textfold

import (
	"cmp"
	"math/bits"
	"slices"
	"strings"
	"unicode/utf8"
)

// The words of names a vocabulary holds, as search_words_of (00214) reads them: 3 to 40 characters with a letter among them, and no run of
// hexadecimal characters as long as a digest's.
const (
	minNameWord = 3
	maxNameWord = MaxNear - 1
	minHexRun   = 16
)

// maxLike is the most characters of a text compared with a vocabulary, the most a list's text has.
const maxLike = 256

// NameWords are the words of a folded name a vocabulary holds, in order, each once: its runs between the separators of [WordStart], but
// for the short and the long ones, the numbers and the digests. [HasWord] finds each of them in the name.
func NameWords(name string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !nameWordRune(r) }) {
		if vocabularyWord(w) && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func vocabularyWord(w string) bool {
	n, letter, hex := utf8.RuneCountInString(w), false, true
	for i := range len(w) {
		c := w[i]
		digit := '0' <= c && c <= '9'
		letter = letter || !digit
		hex = hex && (digit || 'a' <= c && c <= 'f')
	}
	return n >= minNameWord && n <= maxNameWord && letter && (!hex || n < minHexRun)
}

// Vocabulary is the words of the names of an index in memory, for a search whose similar rung follows the words most like the text as the
// database does over search_words (Q-API-500). The nil vocabulary holds no word.
type Vocabulary struct {
	words []string // sorted, each once
	// at are the words that hold a trigram, by their place in words.
	at map[trigram][]int32
	// outside are the words with a character outside ASCII, in order, and tails the same words by their characters in reverse: one of them
	// can be one edit from a text without a common trigram, and then starts or ends as the text does ([Near]).
	outside, tails []placed
}

// placed is a text in a sorted list, of the word at a place of Vocabulary.words.
type placed struct {
	text string
	word int32
}

// NewVocabulary is the vocabulary of folded names. Its words are parts of the names and keep them in memory.
func NewVocabulary(names []string) *Vocabulary {
	v := &Vocabulary{at: map[trigram][]int32{}}
	for _, n := range names {
		v.words = append(v.words, NameWords(n)...)
	}
	slices.Sort(v.words)
	v.words = slices.Clip(slices.Compact(v.words))
	for i, w := range v.words {
		at := int32(i) //nolint:gosec // G115: a snapshot holds far fewer words
		for _, run := range trigramWords(w) {
			for _, t := range run {
				if l := v.at[t]; len(l) == 0 || l[len(l)-1] != at {
					v.at[t] = append(l, at)
				}
			}
		}
		if !ascii(w) {
			r := []rune(w)
			slices.Reverse(r)
			v.outside, v.tails = append(v.outside, placed{w, at}), append(v.tails, placed{string(r), at})
		}
	}
	slices.SortFunc(v.tails, func(a, b placed) int { return strings.Compare(a.text, b.text) })
	return v
}

// candidates are the places of the words that can be like the text, in order: those that share a trigram with it and, for a text with a
// character outside ASCII, those with one that start or end as it does or are it with two neighbours swapped. Where the text or the word is
// ASCII alone, a text of the similar rung and a word one edit away share the trigrams of their start or of their end.
func (v *Vocabulary) candidates(text string) []int32 {
	seen := make([]uint64, (len(v.words)+63)/64)
	mark := func(i int32) { seen[i/64] |= 1 << (i % 64) }
	for _, run := range trigramWords(text) {
		for _, t := range run {
			for _, i := range v.at[t] {
				mark(i)
			}
		}
	}
	if len(v.outside) > 0 && !ascii(text) {
		near := NearOf(text)
		for _, p := range between(v.outside, near.HeadLow, near.HeadHigh) {
			mark(p.word)
		}
		for _, p := range between(v.tails, near.TailLow, near.TailHigh) {
			mark(p.word)
		}
		for _, s := range near.Swaps {
			if i, ok := slices.BinarySearch(v.words, s); ok {
				mark(int32(i)) //nolint:gosec // G115: as in NewVocabulary
			}
		}
	}
	var out []int32
	for at, set := range seen {
		for ; set != 0; set &= set - 1 {
			out = append(out, int32(at*64+bits.TrailingZeros64(set))) //nolint:gosec // G115: as in NewVocabulary
		}
	}
	return out
}

// between is the range of a sorted list from low to before high.
func between(list []placed, low, high string) []placed {
	at := func(text string) int {
		i, _ := slices.BinarySearchFunc(list, text, func(p placed, text string) int { return strings.Compare(p.text, text) })
		return i
	}
	return list[at(low):max(at(low), at(high))]
}

// Like are the words most like a folded text, the most similar first, then by the word, at most [SimilarWords], as SearchSimilarWords
// chooses them: two neighbours swapped, which keep every letter of the text, then another edit, then those of a similarity of at least
// [SimilarityThreshold] ([Likeness.Of]). A word that holds the text is left out: its names are on the rung of a part already. So is a word
// held does not take, before the words are counted: a search follows the words of names it shows. None for a text without the similar rung
// ([HasSimilar]).
func (v *Vocabulary) Like(text string, held func(word string) bool) []string {
	if v == nil || len(text) > maxLike*utf8.UTFMax || !HasSimilar(text) || utf8.RuneCountInString(text) > maxLike {
		return nil
	}
	type scored struct {
		word  string
		score float32
	}
	like, swaps := NewLikeness(text), NearOf(text).Swaps
	best := make([]scored, 0, SimilarWords+1)
	for _, i := range v.candidates(text) {
		w := v.words[i]
		s := scored{w, like.Of(w)}
		if s.score == 0 || strings.Contains(w, text) {
			continue
		}
		if slices.Contains(swaps, w) {
			s.score = 2
		}
		at, _ := slices.BinarySearchFunc(best, s, func(a, b scored) int {
			return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.word, b.word))
		})
		if at < SimilarWords && held(w) {
			best = slices.Insert(best, at, s)
			best = best[:min(len(best), SimilarWords)]
		}
	}
	out := make([]string, len(best))
	for i, b := range best {
		out[i] = b.word
	}
	return out
}
