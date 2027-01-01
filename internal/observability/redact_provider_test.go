package observability

import (
	"strings"
	"testing"
)

// TestR_AUTH_047_ProviderTokensAreScrubbed: the tokens of a connected account at a CI provider never stand in a log line, an error
// text or a stored detail, and neither does the query of a connect's start or callback (R-OPS-013 rule 3).
func TestR_AUTH_047_ProviderTokensAreScrubbed(t *testing.T) {
	secret := "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789"
	for _, tok := range []string{
		"ghu_" + secret, "gho_" + secret, "ghs_" + secret, "ghr_" + secret, "ghp_" + secret,
		"github_pat_11ABCDEFG_" + secret, "glpat-" + secret[:20], "ATATT3xFfGF0" + secret,
	} {
		out := Scrub("the provider refused " + tok + " at /user")
		if strings.Contains(out, secret[:12]) || !strings.Contains(out, RedactedValue) {
			t.Errorf("Scrub(%q) = %q", tok, out)
		}
		js, err := ScrubJSON([]byte(`{"error":"token ` + tok + `"}`))
		if err != nil || strings.Contains(string(js), secret[:12]) {
			t.Errorf("ScrubJSON(%q) = %s, %v", tok, js, err)
		}
	}
	// A token inside a credential hides no part of the rule around it, and ScrubTokens knows the token alone.
	for in, want := range map[string]string{
		"Basic glpat-" + secret[:20] + "+tail==":           "Basic " + RedactedValue,
		"Bearer glpat-" + secret[:20] + "+tail":            "Bearer " + RedactedValue,
		"https://u:glpat-" + secret[:20] + "+t@h.example/": "https://u:" + RedactedValue + "@h.example/",
	} {
		if got := Scrub(in); got != want {
			t.Errorf("Scrub(%q) = %q, want %q", in, got, want)
		}
	}
	if got := ScrubTokens("Basic Developers of glpat-" + secret[:20] + "?token=x"); got != "Basic Developers of glpat-"+RedactedValue+"?token=x" {
		t.Errorf("ScrubTokens = %q", got)
	}
	cb := Scrub("GET /auth/connect/forge/callback?code=abcdef123456&state=xyz")
	if strings.Contains(cb, "abcdef123456") || strings.Contains(cb, "xyz") {
		t.Errorf("callback query kept: %q", cb)
	}
	// The start of a connect carries its key: the query goes whole, as the callback's does.
	for _, at := range []string{"/auth/connect/forge/start?key=abcdef123456&return_to=%2Fui%2F", "/auth/connect/forge/start?return_to=%2Fui%2F&%6bey=abcdef123456"} {
		if start := Scrub("GET " + at); strings.Contains(start, "abcdef123456") || !strings.HasPrefix(start, "GET /auth/connect/forge/start?") {
			t.Errorf("start query kept: %q", start)
		}
	}
	if keep := Scrub("the forge and the high road"); keep != "the forge and the high road" {
		t.Errorf("plain text changed: %q", keep)
	}
}
