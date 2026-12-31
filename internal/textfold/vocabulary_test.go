package textfold

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// TestR_API_062_TheWordsOfAVocabularyMostLikeAText: the vocabulary of an index in memory answers what a comparison of each of its words
// with the text gives, the most similar first and at most eight, two neighbours swapped before another edit, without a word that holds
// the text. Its words are those search_words_of (00214) takes of a name. Twenty-two names; microseconds.
func TestR_API_062_TheWordsOfAVocabularyMostLikeAText(t *testing.T) {
	v := NewVocabulary([]string{
		"left-pad", "@acme/left-pad", "leftpad", "plugin", "plugins-core", "örebro-kommun", "ab", "2026", "0123456789abcdef", strings.Repeat("x", MaxNear),
		"node-a", "node-b", "nodea", "nodeb", "nodec", "noded", "nodef", "nodeg", "nodeh", "nodei", "ndoex", "nodex-1",
	})
	all := func(string) bool { return true }
	for _, c := range []struct {
		text string
		want []string
	}{
		{"pluign", []string{"plugin"}},
		{"plugn", []string{"plugin", "plugins"}},
		{"örebor", []string{"örebro"}},
		{"letfpad", []string{"leftpad"}},
		{"nodxe", []string{"nodex", "node"}}, // the swap first
		{"nodey", []string{"node", "nodea", "nodeb", "nodec", "noded", "nodef", "nodeg", "nodeh"}}, // eight of ten
		{"pad", nil},      // too short for the rung
		{"left-pda", nil}, // two words
		{"nothing", nil},  // nothing is like it
		{"plug", nil},     // a part of plugin, on the rung above
		{"2025", nil},     // a number is no word
	} {
		got := v.Like(c.text, all)
		if !slices.Equal(got, c.want) {
			t.Errorf("%.20q: %v, want %v", c.text, got, c.want)
		}
		type scored struct {
			w string
			s float32
		}
		var every []scored
		for _, w := range v.words {
			s := NewLikeness(c.text).Of(w)
			if slices.Contains(NearOf(c.text).Swaps, w) {
				s = 2
			}
			if s > 0 && !strings.Contains(w, c.text) {
				every = append(every, scored{w, s})
			}
		}
		slices.SortFunc(every, func(a, b scored) int { return cmp.Or(cmp.Compare(b.s, a.s), strings.Compare(a.w, b.w)) })
		var scan []string
		for _, s := range every[:min(len(every), SimilarWords)] {
			scan = append(scan, s.w)
		}
		if !slices.Equal(got, scan) {
			t.Errorf("%.20q: %v, a comparison of every word %v", c.text, got, scan)
		}
	}
	if got := v.Like(strings.Repeat("plugin", 50), all); got != nil {
		t.Errorf("a text longer than a list's: %v", got)
	}
	if got := (*Vocabulary)(nil).Like("plugn", all); got != nil {
		t.Errorf("no vocabulary: %v", got)
	}
	if got := NameWords("my-plugin/my-1.20.jar-ab"); !slices.Equal(got, []string{"plugin", "jar"}) {
		t.Errorf("the words of a name: %v", got)
	}
	for _, w := range v.words {
		if strings.ContainsAny(w, "-@/") || w == "ab" || w == "2026" || len(w) > 40 || w == "0123456789abcdef" {
			t.Errorf("the vocabulary holds %q", w)
		}
	}
}

// TestR_API_062_AWordThatIsNotHeldTakesNoPlace: a word the caller does not hold is left out before the eight are counted, whatever its
// likeness. Nine words; microseconds.
func TestR_API_062_AWordThatIsNotHeldTakesNoPlace(t *testing.T) {
	v := NewVocabulary([]string{"plugin", "plugan", "plugbn", "plugcn", "plugdn", "plugen", "plugfn", "pluggn", "plughn"})
	if got := v.Like("plugn", func(string) bool { return true }); len(got) != SimilarWords || slices.Contains(got, "plugin") {
		t.Fatalf("every word held: %v", got)
	}
	if got := v.Like("plugn", func(w string) bool { return w == "plugin" }); !slices.Equal(got, []string{"plugin"}) {
		t.Errorf("one word held: %v", got)
	}
}

// TestR_API_062_ATextIsComparedWithCandidatesAlone: the words compared with a text are those that share a trigram with it and, for one
// with a character outside ASCII, those with one that start or end as the text does or are the text with two neighbours swapped. A text
// that has none of them compares none, and what is found is what a comparison of every word finds. 1,000 words of a fixed seed; milliseconds.
func TestR_API_062_ATextIsComparedWithCandidatesAlone(t *testing.T) {
	v := NewVocabulary([]string{"plugin", "plugin-core", "container", "örebro", "köln", "öäüß"})
	for text, want := range map[string][]string{
		"zzzz": nil, "plugn": {"plugin"}, "öäüx": {"öäüß"}, "äöüß": {"öäüß"}, "éèêë": nil, "contaienr": {"container", "core"},
	} {
		var got []string
		for _, i := range v.candidates(text) {
			got = append(got, v.words[i])
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q is compared with %v, want %v", text, got, want)
		}
	}

	rnd := rand.New(rand.NewPCG(3, 5)) //nolint:gosec // G404: a fixture, not a secret
	letters := []rune("abc1öéß")
	word := func(least int) string {
		w := make([]rune, least+rnd.IntN(4))
		for i := range w {
			w[i] = letters[rnd.IntN(len(letters))]
		}
		return string(w)
	}
	names := make([]string, 1000)
	for i := range names {
		names[i] = word(3)
	}
	v = NewVocabulary(names)
	found := 0
	for range 100 {
		text := word(4)
		like, swaps := NewLikeness(text), NearOf(text).Swaps
		candidates := v.candidates(text)
		for i, w := range v.words {
			if (like.Of(w) > 0 || slices.Contains(swaps, w)) && !slices.Contains(candidates, int32(i)) { //nolint:gosec // G115: 1,000 words
				t.Fatalf("%q is like %q and is not compared", w, text)
			}
		}
		found += len(candidates)
	}
	if found == 0 || found >= 100*len(v.words) {
		t.Errorf("%d comparisons of 100 texts with %d words", found, len(v.words))
	}
}
