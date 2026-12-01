package textfold

import (
	"regexp"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestR_HA_013_FoldFoldsCaseOnceTheSameForEveryScript(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", ""},
		{"Acme.Widgets", "acme.widgets"},
		{"ölmann", "ölmann"},
		{"Ölmann", "ölmann"},
		{"ÖLMANN", "ölmann"},
		{"ölmann", "ölmann"}, // a combining diaeresis composes (NFC)
		{"ÖLMANN", "ölmann"},
		{"Straße", "straße"}, // simple folding keeps ß: it is no "ss"
		{"STRASSE", "strasse"},
		{"ẞ", "ß"},               // capital sharp s
		{"İstanbul", "İstanbul"}, // dotted capital I is a class of its own
		{"ISTANBUL", "istanbul"},
		{"ı", "ı"}, // dotless small i too
		{"ΣΟΦΟΣ", "σοφοσ"},
		{"σοφος", "σοφοσ"}, // final sigma
		{"КИРИЛЛ", "кирилл"},
		{"K", "k"}, // Kelvin sign: NFC makes it K
		{"ſ", "s"}, // long s
		{"ǅ", "ǆ"}, // title-case Dž
		{"a\xffb", "a�b"},
	} {
		if got := Fold(c.in); got != c.want {
			t.Errorf("Fold(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Every code point of a class of more than one folds to a member of its class, every member of a class to the same one, and a folded
// text folds to itself, alone and before a combining mark (about 3,000 code points: milliseconds).
func TestR_HA_013_FoldIsTheEquivalenceOfSimpleCaseFolding(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.SimpleFold(r) == r && r > 0x24F {
			continue // a class of one beyond Latin: foldRune keeps it
		}
		f := foldRune(r)
		if !sameClass(r, f) {
			t.Fatalf("foldRune(%U) = %U, outside its class", r, f)
		}
		for o := unicode.SimpleFold(r); o != r; o = unicode.SimpleFold(o) {
			if foldRune(o) != f {
				t.Fatalf("foldRune(%U) = %U but foldRune(%U) = %U", r, f, o, foldRune(o))
			}
		}
		s := string(r)
		if once := Fold(s); Fold(once) != once {
			t.Fatalf("Fold(%q) = %q, which folds to %q", s, once, Fold(once))
		}
		if once := Fold(s + "̈"); Fold(once) != once {
			t.Fatalf("Fold(%q) = %q, which folds to %q", s+"̈", once, Fold(once))
		}
	}
}

func sameClass(a, b rune) bool {
	if a == b {
		return true
	}
	for o := unicode.SimpleFold(a); o != a; o = unicode.SimpleFold(o) {
		if o == b {
			return true
		}
	}
	return false
}

func TestR_HA_013_WordsAreTheRunsOfLettersAndDigitsOfTheFoldedText(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"@acme/UI-kit", []string{"acme", "ui", "kit"}},
		{"Microsoft.Extensions.Logging_v2", []string{"microsoft", "extensions", "logging", "v2"}},
		{"Ölmann—Werkzeuge", []string{"ölmann", "werkzeuge"}},
		{"öl", []string{"öl"}},
		{"ΣΟΦΟΣ 12", []string{"σοφοσ", "12"}},
	} {
		got := Words(c.in)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("Words(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := PrefixQuery("Ölmann ui"); got != "'ölmann':* & 'ui':*" {
		t.Errorf("PrefixQuery = %q", got)
	}
	if got := PrefixQuery("-- ' &"); got != "" {
		t.Errorf("PrefixQuery of no word = %q", got)
	}
}

// Pattern finds a text exactly when the text, folded, holds the folded question; Go's regexp reads the escapes as PostgreSQL does.
func TestR_HA_013_PatternMatchesEveryCaseOfTheQuestion(t *testing.T) {
	if Pattern("") != "" {
		t.Fatal("an empty question is no filter")
	}
	if got := Pattern("Ök"); got != strings.ReplaceAll("[|u00f6|u00d6][|u006b|u212a|u004b]", "|", `\`) {
		t.Errorf("Pattern(Ök) = %q", got)
	}
	if got := Pattern("\U00010428"); got != strings.ReplaceAll("[|U00010428|U00010400]", "|", `\`) { // Deseret: above the BMP
		t.Errorf("Pattern(Deseret) = %s", got)
	}
	for _, c := range []struct {
		q, text string
		match   bool
	}{
		{"ölmann", "Hans Ölmann", true},
		{"ÖLMANN", "hans ölmann", true},
		{"öl", "ÖL", true},
		{"σοφος", "ΣΟΦΟΣ", true},
		{"kim", "KIM", true},
		{"strasse", "Straße", false},
		{"a.b", "axb", false}, // a dot is a dot
		{"[x]", "[X]", true},
		{`\`, `a\b`, true},
	} {
		re := regexp.MustCompile(goSyntax(Pattern(c.q)))
		if got := re.MatchString(c.text); got != c.match {
			t.Errorf("Pattern(%q) on %q = %v, want %v", c.q, c.text, got, c.match)
		}
	}
}

// goSyntax turns PostgreSQL's \uXXXX and \UXXXXXXXX escapes into Go's \x{...}.
func goSyntax(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); {
		switch {
		case strings.HasPrefix(p[i:], `\u`):
			b.WriteString(`\x{` + p[i+2:i+6] + `}`)
			i += 6
		case strings.HasPrefix(p[i:], `\U`):
			b.WriteString(`\x{` + p[i+2:i+10] + `}`)
			i += 10
		default:
			r, n := utf8.DecodeRuneInString(p[i:])
			b.WriteRune(r)
			i += n
		}
	}
	return b.String()
}
