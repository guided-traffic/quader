package ollama

import (
	"net/http"
	"strings"
	"testing"
)

// TestR_OLL_002_NamesTagsAndDigestsFollowOllamasGrammar: a namespace refuses a dot, a model and a tag allow one, each part starts with a
// letter, a digit or '_' and is at most 80 bytes; a name and a tag fold to lower case; a digest is sha256: and 64 lower-case hex digits.
func TestR_OLL_002_NamesTagsAndDigestsFollowOllamasGrammar(t *testing.T) {
	long := strings.Repeat("a", MaxPartBytes)
	for _, tc := range []struct {
		name, folded string
	}{
		{"library/llama3.2", "library/llama3.2"},
		{"Library/Llama3.2", "library/llama3.2"},
		{"_team/model-a_b.c", "_team/model-a_b.c"},
		{long + "/" + long, long + "/" + long},
		{"lib.rary/x", ""},
		{"-team/x", ""},
		{"team/.x", ""},
		{"team", ""},
		{"team/x/y", ""},
		{"team/" + long + "a", ""},
		{"team/mödel", ""},
		{"", ""},
	} {
		got, ok := FoldName(tc.name)
		if ok != (tc.folded != "") || got != tc.folded {
			t.Errorf("FoldName(%q) = %q, %v; want %q", tc.name, got, ok, tc.folded)
		}
	}
	for tag, want := range map[string]string{"latest": "latest", "70b-instruct-Q4_K_M": "70b-instruct-q4_k_m", "_x.1": "_x.1", ".x": "", "a:b": "", "": ""} {
		if got, ok := FoldTag(tag); ok != (want != "") || got != want {
			t.Errorf("FoldTag(%q) = %q, %v; want %q", tag, got, ok, want)
		}
	}
	good := "sha256:" + strings.Repeat("ab", 32)
	for d, want := range map[string]bool{good: true, strings.ToUpper(good): false, "sha256:" + strings.Repeat("A", 64): false, "sha512:" + strings.Repeat("a", 64): false, good[:70]: false} {
		if ValidDigest(d) != want {
			t.Errorf("ValidDigest(%q) = %v, want %v", d, !want, want)
		}
	}
}

// TestR_OLL_002_TwoSpellingsOfANameAreOneModel: a push in one spelling is pulled in another, and the tag item is stored folded.
func TestR_OLL_002_TwoSpellingsOfANameAreOneModel(t *testing.T) {
	fx := newFixture(t)
	if err := pushModel("Team/Llama", "Latest", "s")(fx.h); err == nil {
		t.Fatal("blobs stored under the spelled name must not satisfy a push: the push reads them under the folded name")
	}
	if err := pushModel("team/llama", "Latest", "s")(fx.h); err != nil {
		t.Fatal(err)
	}
	if _, ok := fx.h.LiveItems("team/llama/_tags/")["team/llama/_tags/latest"]; !ok {
		t.Fatalf("the tag is not stored folded: %v", fx.h.LiveItems("team/llama/"))
	}
	r, err := fx.h.Serve(t.Context(), http.MethodGet, "v2/TEAM/LLAMA/manifests/LATEST", nil, false)
	if err != nil || r.Code != http.StatusOK {
		t.Fatalf("pull in another spelling: %v %v", r, err)
	}
	r, _ = fx.h.Serve(t.Context(), http.MethodGet, "v2/te.am/llama/manifests/latest", nil, false)
	if r.Code != http.StatusNotFound || !strings.Contains(r.Body.String(), codeNameUnknown) {
		t.Fatalf("a name outside the grammar: %d %s, want 404 %s", r.Code, r.Body, codeNameUnknown)
	}
}
