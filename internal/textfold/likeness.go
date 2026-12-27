package textfold

import "slices"

// Likeness is a folded text the names of a small table or of a request's memory are compared with one by one: the similar rung of the
// searches that read every name anyway and need no vocabulary (Q-API-7500). It is computed as the database computes
// strict_word_similarity (pg_trgm) under the C character type (Q-HA-510) and search_words_near (00376), so a kind matched in Go and one
// matched by a statement find the same names.
type Likeness struct {
	text []trigram
	// near is the text whose words one edit away count ([NearOf]), nil for none.
	near []rune
}

// NewLikeness is the likeness to a folded text; to a text without the similar rung ([HasSimilar]) no name is like it.
func NewLikeness(text string) Likeness {
	if !HasSimilar(text) {
		return Likeness{}
	}
	var l Likeness
	if r := []rune(text); len(r) <= MaxNear {
		l.near = r
	}
	for _, w := range trigramWords(text) {
		for _, t := range w {
			if !slices.Contains(l.text, t) {
				l.text = append(l.text, t)
			}
		}
	}
	return l
}

// Of is how like the text the most like of the names is: the greatest trigram similarity of the text and a run of whole words of a name,
// in any case of an ASCII letter, and 1 more when a word of a name is at most one edit away ([NearOf]). It is 0 when no word is and no
// similarity reaches [SimilarityThreshold]. A run of several words finds a name written without its separator (npmlocal and npm-local).
func (l Likeness) Of(names ...string) float32 {
	least, above := similarityThreshold, float32(0)
	if slices.ContainsFunc(names, func(n string) bool { return nearWord(l.near, n) }) {
		least, above = 0, 1
	}
	var best float32
	for _, n := range names {
		best = max(best, l.of(n, least))
	}
	if best < least {
		return 0
	}
	return above + best
}

// of is the greatest trigram similarity of the text and a run of words of the name, 0 where it is below least.
func (l Likeness) of(name string, least float32) float32 {
	if len(l.text) == 0 {
		return 0
	}
	words := trigramWords(name)
	// No run of words shares more of the text's trigrams than the whole name does, which decides most names at once.
	all := 0
	for _, t := range l.text {
		if slices.ContainsFunc(words, func(w []trigram) bool { return slices.Contains(w, t) }) {
			all++
		}
	}
	if float32(all)/float32(len(l.text)) < least {
		return 0
	}
	var best float32
	for i := range words {
		var run []trigram
		shared := 0
		for _, w := range words[i:] {
			for _, t := range w {
				if slices.Contains(run, t) {
					continue
				}
				run = append(run, t)
				if slices.Contains(l.text, t) {
					shared++
				}
			}
			best = max(best, float32(shared)/float32(len(l.text)+len(run)-shared))
		}
	}
	return best
}

// trigram is three neighbouring characters of a word written with two spaces before it and one after it.
type trigram [3]byte

// trigramWords are the trigrams of each word of s: a word is a run of ASCII letters and digits, as pg_trgm reads one under the C character
// type, its capitals lowered.
func trigramWords(s string) [][]trigram {
	var out [][]trigram
	for i := 0; i < len(s); {
		if !trigramByte(s[i]) {
			i++
			continue
		}
		var w []trigram
		t := trigram{' ', ' ', ' '}
		for ; i < len(s) && trigramByte(s[i]); i++ {
			c := s[i]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			t = trigram{t[1], t[2], c}
			w = append(w, t)
		}
		out = append(out, append(w, trigram{t[1], t[2], ' '}))
	}
	return out
}

func trigramByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}
