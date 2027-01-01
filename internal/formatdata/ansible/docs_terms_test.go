package ansible

import (
	"slices"
	"testing"
)

// TestR_ANS_036_ATermIsSearchedByItsWords: what joins the words of a name is no letter of it, so every word of a term begins a word of the
// stored text, which is split the same way.
func TestR_ANS_036_ATermIsSearchedByItsWords(t *testing.T) {
	terms := []string{"listen_port", "copy-file", "1.2", "Port", "_"}
	_, words := termQueries(terms)
	want := []string{"'listen':* & 'port':*", "'copy':* & 'file':*", "'1':* & '2':*", "'port':*", ""}
	if !slices.Equal(words, want) {
		t.Errorf("the words of %q: %q, want %q", terms, words, want)
	}
}
