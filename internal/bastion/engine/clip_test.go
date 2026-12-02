package engine

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestR_BAS_016_ADownloadEventClipsItsTextToTheDocumentsBound: the path and the user agent of a download event stay within the
// interface document's bound (R-API-017), counted in characters and never cut inside one, so no long header has a batch refused.
func TestR_BAS_016_ADownloadEventClipsItsTextToTheDocumentsBound(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
	}{
		{"npm/10", 6},
		{strings.Repeat("a", maxEventText), maxEventText},
		{strings.Repeat("a", maxEventText+1), maxEventText},
		{strings.Repeat("ä", maxEventText+7), maxEventText},
	} {
		got := clipText(c.in)
		if n := utf8.RuneCountInString(got); n != c.want || !utf8.ValidString(got) || !strings.HasPrefix(c.in, got) {
			t.Errorf("clipText of %d characters: %d characters, valid %v", utf8.RuneCountInString(c.in), n, utf8.ValidString(got))
		}
	}
}
