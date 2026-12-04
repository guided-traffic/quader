package observability

import (
	"strings"
	"testing"
)

// TestR_AUTH_047_ProviderTokensAreScrubbed: the tokens of a connected account at a CI provider never stand in a log line, an error
// text or a stored detail, and neither does the query of a connect's callback (R-OPS-013 rule 3).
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
	cb := Scrub("GET /auth/connect/forge/callback?code=abcdef123456&state=xyz")
	if strings.Contains(cb, "abcdef123456") || strings.Contains(cb, "xyz") {
		t.Errorf("callback query kept: %q", cb)
	}
	if keep := Scrub("the forge and the high road"); keep != "the forge and the high road" {
		t.Errorf("plain text changed: %q", keep)
	}
}
