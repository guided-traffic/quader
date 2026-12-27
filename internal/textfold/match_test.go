package textfold

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestR_API_028_TheLadderOfAName: a folded name matches a folded text on the first rung that holds, best first (Q-API-500).
func TestR_API_028_TheLadderOfAName(t *testing.T) {
	cases := []struct {
		name, text string
		want       Match
	}{
		{"setup", "setup", MatchExact},
		{"setup-guide.pdf", "setup", MatchPrefix},
		{"readme-setup.txt", "setup", MatchWord},
		{"docs/x setup", "setup", MatchWord},
		{"quadersetup.msi", "setup", MatchPart},
		{"settup.exe", "setup", MatchNone},
		{"ölmann-setup.zip", "setup", MatchWord},
		{"größesetup.zip", "setup", MatchPart}, // a letter outside ASCII is a word character
		{"ab-xy", "xy", MatchWord},
		{"abxy", "xy", MatchNone}, // two characters inside a word are no part
		{"abxyz", "xyz", MatchPart},
		{"anything", "", MatchNone},
		{"setupsetup-x", "setup", MatchPrefix},
		{"xsetup-setup", "setup", MatchWord}, // the second occurrence starts a word
	}
	for _, c := range cases {
		if got := MatchOf(c.name, c.text); got != c.want {
			t.Errorf("MatchOf(%q, %q) = %v, want %v", c.name, c.text, got, c.want)
		}
	}
	if MatchSimilar.String() != "similar" || MatchNone.String() != "" {
		t.Fatal("the rungs' names")
	}
}

// TestR_API_064_NoCharacterOfATextIsAnOperator: the LIKE pattern escapes %, _ and \, and the regular expressions write every code
// point as an escape; Go's regexp, which reads \x{…} but not \u, is given the same expression with the escapes translated, and finds the
// rungs MatchOf finds.
func TestR_API_064_NoCharacterOfATextIsAnOperator(t *testing.T) {
	if got := Contains(`50%_a\b`); got != `%50\%\_a\\b%` {
		t.Fatalf("Contains: %s", got)
	}
	if Contains("") != "" || WordStart("") != "" {
		t.Fatal("an empty text is no pattern")
	}
	if strings.ContainsAny(strings.TrimPrefix(WordStart("a.b*c"), wordBoundary), ".*") {
		t.Fatalf("an operator of the text in %s", WordStart("a.b*c"))
	}
	goRE := func(pg string) *regexp.Regexp {
		u := regexp.MustCompile(`\\u([0-9a-f]{4})|\\U([0-9a-f]{8})`)
		return regexp.MustCompile(u.ReplaceAllString(pg, `\x{$1$2}`))
	}
	for _, c := range []struct {
		name string
		want bool
	}{{"readme-set.up", true}, {"set.up", true}, {"xset.up", false}, {"öset.up", false}, {"a/set.up", true}} {
		if got := goRE(WordStart("set.up")).MatchString(c.name); got != c.want {
			t.Errorf("WordStart(set.up) on %q = %v", c.name, got)
		}
	}
	if !goRE(RegexpLiteral("a+b")).MatchString("a+b") || goRE(RegexpLiteral("a+b")).MatchString("aab") {
		t.Fatal("RegexpLiteral")
	}
}

// TestR_API_064_ThePrefixBounds: the bounds of the names that start with a text, in byte order.
func TestR_API_064_ThePrefixBounds(t *testing.T) {
	low, high, ok := PrefixBounds("ab")
	if low != "ab" || high != "ac" || !ok {
		t.Fatal(low, high, ok)
	}
	if _, high, ok := PrefixBounds("a\U0010FFFF"); high != "b" || !ok {
		t.Fatal(high, ok)
	}
	if _, _, ok := PrefixBounds("\U0010FFFF"); ok {
		t.Fatal("no bound above the last code point")
	}
}

// TestR_API_028_AWholeWord: the similar rung reads the names that hold a similar word as a whole word, in Go (HasWord) as in the
// database's expression (WholeWords).
func TestR_API_028_AWholeWord(t *testing.T) {
	goRE := func(pg string) *regexp.Regexp {
		u := regexp.MustCompile(`\\u([0-9a-f]{4})|\\U([0-9a-f]{8})`)
		return regexp.MustCompile(u.ReplaceAllString(pg, `\x{$1$2}`))
	}
	re := goRE(WholeWords([]string{"plugin", "setup"}))
	for name, want := range map[string]bool{
		"plugin": true, "my-plugin-1.jar": true, "x/setup.msi": true, "plugins.jar": false, "myplugin": false, "quadersetup.msi": false,
		"öplugin": false, "plugin1": false,
	} {
		if got := re.MatchString(name); got != want {
			t.Errorf("WholeWords on %q = %v", name, got)
		}
		if got := HasWord(name, "plugin") || HasWord(name, "setup"); got != want {
			t.Errorf("HasWord on %q = %v", name, got)
		}
	}
	if re := goRE(WholeWordsAnyCase([]string{"plugin"})); !re.MatchString("My-PlugIn_info") || re.MatchString("MyPlugin") {
		t.Error("WholeWordsAnyCase matches a whole word in any case, and no part of one")
	}
	if WholeWords(nil) != "" || HasWord("plugin", "") {
		t.Fatal("no word matches nothing")
	}
}

// TestR_API_028_TheSimilarRungTakesOneWord: a text of one word of four characters or more is compared with the vocabulary's words.
func TestR_API_028_TheSimilarRungTakesOneWord(t *testing.T) {
	for text, want := range map[string]bool{"plugn": true, "ölmann": true, "plu": false, "team-a": false, "a b c d": false, "": false} {
		if HasSimilar(text) != want {
			t.Errorf("HasSimilar(%q) = %v", text, !want)
		}
	}
}

// TestR_API_062_ANameLikeAText: how like a text the most like run of words of a name is, with the numbers PostgreSQL's
// strict_word_similarity gives (the integration area search compares the two), 1 more for a word one edit away, and nothing below the
// threshold or for a text without the similar rung.
func TestR_API_062_ANameLikeAText(t *testing.T) {
	if s := strconv.FormatFloat(float64(similarityThreshold), 'g', -1, 32); s != SimilarityThreshold {
		t.Fatalf("the threshold in Go is %s, in the statements %s", s, SimilarityThreshold)
	}
	for _, c := range []struct {
		text string
		want float32
		name string
	}{
		{"plugn", 1 + 4./9, "plugin"},
		{"pluginn", 1 + 4./6, "my-Plugin/docs"},
		{"plugen", 1 + 4./10, "plugin"},
		{"npmlocal", 7. / 12, "web/npm-local"},
		{"pluign", 1 + 3./11, "my-plugin"},
		{"stup", 1 + 3./8, "Setup guide"},
		{"libs", 0, "libfoo"},
		{"pulgni", 0, "plugin"},
		{"plu", 0, "plu"},
		{"team-a", 0, "team-a"},
		{"plugin", 0, ""},
	} {
		if got := NewLikeness(c.text).Of("x", c.name); math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("%q and %q: %v, want %v", c.text, c.name, got, c.want)
		}
	}
	if LeastSimilarity("plugn") != similarityThreshold || LeastSimilarity("two words") <= 1 {
		t.Error("the least similarity of a text")
	}
}

// TestR_API_062_AWordOneEditAway: a letter missing, one too many, another or two neighbours swapped, in a word of any script, and nothing
// further away; the statements get the same words from their bounds (Near), which every such word but a swapped one meets.
func TestR_API_062_AWordOneEditAway(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       bool
	}{
		{"pluign", "plugin", true},
		{"lpugin", "plugin", true},
		{"plugni", "plugin", true},
		{"stup", "setup", true},
		{"redsi", "redis", true},
		{"redos", "redis", true},
		{"rediss", "redis", true},
		{"libs", "lib", true},
		{"örebor", "örebro", true},
		{"plugin", "plugin", true},
		{"pulgni", "plugin", false},
		{"plgin", "plugins", false},
		{"nigulp", "plugin", false},
		{"redis", "red", false},
	} {
		if got := NewLikeness(c.text).Of(c.word) >= 1; got != c.want {
			t.Errorf("%q and %q: one edit away %v, want %v", c.text, c.word, got, c.want)
		}
		n := NearOf(c.text)
		reversed := []rune(c.word)
		slices.Reverse(reversed)
		tail := string(reversed)
		if met := slices.Contains(n.Swaps, c.word) || c.word >= n.HeadLow && c.word < n.HeadHigh || tail >= n.TailLow && tail < n.TailHigh; c.want && !met {
			t.Errorf("%q: the bounds %+v leave out %q", c.text, n, c.word)
		}
	}
	for _, text := range []string{"plu", "team-a", "", strings.Repeat("a", MaxNear+1)} {
		if n := NearOf(text); len(n.Swaps) != 0 || n.HeadHigh != "" || n.TailHigh != "" {
			t.Errorf("%q has no words one edit away: %+v", text, n)
		}
	}
}
