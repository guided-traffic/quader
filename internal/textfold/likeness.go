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
	// No run of words shares more of the text's trigrams than the whole name does, which decides most names at once.
	if float32(sharedTrigrams(l.text, name))/float32(len(l.text)) < least {
		return 0
	}
	words := trigramWords(name)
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

// sharedTrigrams is how many trigrams of the name's words are among the text's, one that the name holds twice counted twice: never fewer
// than the text shares with it. It keeps nothing, for the scan of many names.
func sharedTrigrams(text []trigram, name string) int {
	// A word of n characters has n+1 trigrams, so a name has at most two for each of its bytes: a share of a long text is out of reach.
	if float32(2*len(name))/float32(len(text)) < similarityThreshold {
		return 0
	}
	n := 0
	t := trigram{' ', ' ', ' '}
	in := func(c byte) {
		t = trigram{t[1], t[2], c}
		if slices.Contains(text, t) {
			n++
		}
	}
	for i := range len(name) {
		c := name[i]
		if trigramByte(c) {
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			in(c)
			continue
		}
		if t[2] != ' ' {
			in(' ')
		}
		t = trigram{' ', ' ', ' '}
	}
	if t[2] != ' ' {
		in(' ')
	}
	return n
}

func trigramByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}
