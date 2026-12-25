package searchguard

import (
	"slices"
	"testing"
	"unicode"
)

// TestR_CUR_002_ASearchTextIsReadWordByWord: the words are the runs of the characters a name holds, as typed and without the punctuation
// at their ends, each once. Microseconds.
func TestR_CUR_002_ASearchTextIsReadWordByWord(t *testing.T) {
	name := func(r rune) bool { return unicode.IsLetter(r) || r == '-' || r == '.' }
	for text, want := range map[string][]string{
		"":                       nil,
		"acme":                   {"acme"},
		`json "acme-core", json`: {"json", "acme-core"},
		"(-acme.core.)+http":     {"-acme.core.", "acme.core", "http"},
		"-- acme":                {"--", "acme"},
	} {
		if got := Words(text, name, ".-"); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
