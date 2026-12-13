package token

import (
	"regexp"
	"strings"
	"testing"
)

// hubScannerPattern is the scanner pattern of the Hub spelling (R-AUTH-022).
var hubScannerPattern = regexp.MustCompile(`\bhf_qdr(?:pat|sat|cit)[0-9A-Za-z]{49}\b`)

// llamaCppAccepts is llama.cpp's is_valid_hf_token (common/hf-cache.cpp, build 13186): hf_, 37 to 256 characters in all, letters and
// digits after the prefix.
func llamaCppAccepts(s string) bool {
	if len(s) < 37 || len(s) > 256 || !strings.HasPrefix(s, "hf_") {
		return false
	}
	for i := 3; i < len(s); i++ {
		if !isBase62(s[i]) {
			return false
		}
	}
	return true
}

// TestR_AUTH_022_TheHubSpellingIsTheSameToken: every type a client sends has the Hub spelling hf_qdr<type><rest>, 58 characters that
// llama.cpp sends, the scanner pattern matches, and that maps back to the token it was made from; the test vector's spelling is fixed.
func TestR_AUTH_022_TheHubSpellingIsTheSameToken(t *testing.T) {
	var zero [32]byte
	// The vector is assembled at run time: a literal of this shape is what a secret scanner takes for a Hub token.
	if got, want := HubSpelling(FromRandom(TypePAT, zero)), "hf_"+"qdrpat"+strings.Repeat("0", 43)+"3INAaE"; got != want {
		t.Fatalf("Hub spelling of the test vector: got %s, want %s", got, want)
	}
	for _, typ := range []Type{TypePAT, TypeSAT, TypeCIT} {
		for range 200 {
			raw, err := Generate(typ)
			if err != nil {
				t.Fatal(err)
			}
			hub := HubSpelling(raw)
			if len(hub) != HubLength || hub != "hf_"+strings.ReplaceAll(raw, "_", "") || !llamaCppAccepts(hub) || !hubScannerPattern.MatchString(hub) {
				t.Fatalf("%s: spelling %q (length %d, llama.cpp %v, scanner %v)", raw, hub, len(hub), llamaCppAccepts(hub), hubScannerPattern.MatchString(hub))
			}
			if back, ok := FromHubSpelling(hub); !ok || back != raw {
				t.Fatalf("FromHubSpelling(%q) = %q, %v; want %q", hub, back, ok, raw)
			}
		}
	}
}

// TestR_AUTH_022_OnlyTheHubSpellingOfATokenIsOne: a token of the Hub itself, a wrong checksum, a wrong length, a type without a spelling,
// the token itself and a character outside the alphabet are no Hub spelling.
func TestR_AUTH_022_OnlyTheHubSpellingOfATokenIsOne(t *testing.T) {
	var zero [32]byte
	hub := HubSpelling(FromRandom(TypePAT, zero))
	flipped := []byte(hub)
	flipped[20] = 'x'
	lnk := "hf_qdrlnk" + FromRandom(TypeLNK, zero)[prefixLength:]
	bst := "hf_qdrbst" + FromRandom(TypeBST, zero)[prefixLength:]
	for name, v := range map[string]string{
		"a token of the Hub":     "hf_" + strings.Repeat("aB3", 11) + "x",
		"a wrong checksum":       hub[:len(hub)-1] + "F",
		"a flipped character":    string(flipped),
		"one character more":     hub + "0",
		"one character less":     hub[:len(hub)-1],
		"a link":                 lnk,
		"a Bastion token":        bst,
		"an unknown type":        "hf_qdrxyz" + hub[9:],
		"the token itself":       FromRandom(TypePAT, zero),
		"an underscore in it":    hub[:30] + "_" + hub[31:],
		"the prefix in capitals": "HF_QDRPAT" + hub[9:],
	} {
		if back, ok := FromHubSpelling(v); ok {
			t.Errorf("%s: %q read as %q", name, v, back)
		}
	}
	if HubSpelling(FromRandom(TypeLNK, zero)) != "" || HubSpelling(FromRandom(TypeBST, zero)) != "" || HubSpelling("qdr_pat_x") != "" {
		t.Error("a link, a Bastion token or a malformed value has a Hub spelling")
	}
}
