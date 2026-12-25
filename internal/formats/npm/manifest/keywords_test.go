package manifest

import (
	"reflect"
	"strings"
	"testing"
)

// TestR_NPM_037_TheKeywordsOfAManifest: a list or the legacy string, trimmed, bounded; anything else is none.
func TestR_NPM_037_TheKeywordsOfAManifest(t *testing.T) {
	long := strings.Repeat("ä", 200)
	cases := []struct {
		raw  string
		want []string
	}{
		{`["ui", " kit ", "", 3, null, ["a"]]`, []string{"ui", "kit"}},
		{`"ui, kit\tcli"`, []string{"ui", "kit", "cli"}},
		{`null`, []string{}},
		{``, []string{}},
		{`{"a":1}`, []string{}},
		{`["` + long + `"]`, []string{strings.Repeat("ä", MaxKeywordBytes/2)}},
	}
	for _, c := range cases {
		if got := Keywords([]byte(c.raw)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Keywords(%.40q) = %q, want %q", c.raw, got, c.want)
		}
	}
	many := `["` + strings.Repeat(`k","`, 100) + `k"]`
	if n := len(Keywords([]byte(many))); n != MaxKeywords {
		t.Errorf("%d keywords", n)
	}
}
