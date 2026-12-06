package textfold

import (
	"regexp"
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
