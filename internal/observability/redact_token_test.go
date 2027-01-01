package observability

import (
	"strings"
	"testing"
)

// TestR_OPS_013_OnlyTheFormOfAQuaderTokenIsHidden: the scrubber hides every type of token Quader issues, whole, cut or joined to
// another, and keeps its public hint and every other text that starts with qdr_. Unit, microseconds, bytes.
func TestR_OPS_013_OnlyTheFormOfAQuaderTokenIsHidden(t *testing.T) {
	const body = "Zy9xKq3LmNpQrStUvWxYz0123456789abcdefghijklmnoPQR"
	for _, typ := range quaderTokenTypes() {
		tok, want := "qdr_"+typ+"_"+body, "qdr_"+typ+"_"+RedactedValue
		for in, out := range map[string]string{
			tok:                       want,
			tok[:20]:                  want,
			tok[:13]:                  want,
			tok[:12]:                  tok[:12],
			"/f/" + tok + "/x":        "/f/" + want + "/x",
			tok + tok:                 want,
			tok + "_" + tok:           want,
			tok + "hf_" + tok:         want,
			"a " + tok + ", b " + tok: "a " + want + ", b " + want,
		} {
			if got := Scrub(in); got != out {
				t.Errorf("Scrub(%q) = %q, want %q", in, got, out)
			}
		}
	}
	const rgt = "qdr_rgt_MzpkZWFk-mVl_GZvbw.c2lnbmF0-dXJl_x"
	for in, want := range map[string]string{
		rgt:                    "qdr_rgt_" + RedactedValue,
		"refused " + rgt + ".": "refused qdr_rgt_" + RedactedValue + ".",
		rgt[:20]:               "qdr_rgt_" + RedactedValue,
		rgt[:12]:               rgt[:12],
	} {
		if got := Scrub(in); got != want {
			t.Errorf("Scrub(%q) = %q, want %q", in, got, want)
		}
	}
	// Three letters that are no type, and a body as long as a token's: a mistyped token, or a type of a newer version.
	const other = "qdr_pta_" + body
	for in, want := range map[string]string{
		other:                "qdr_pta_" + RedactedValue,
		"/f/" + other + "/x": "/f/qdr_pta_" + RedactedValue + "/x",
		other + "_" + other:  "qdr_pta_" + RedactedValue,
	} {
		if got := Scrub(in); got != want {
			t.Errorf("Scrub(%q) = %q, want %q", in, got, want)
		}
	}
	for _, name := range []string{"qdr_demo_packages", "/r/qdr_ci_tools/x", "qdr_pat_my-packages", "qdr_member_list", "qdr_dev_" + body[:42]} {
		if got := Scrub(name); got != name {
			t.Errorf("the name %q reads %q", name, got)
		}
	}
	if got := Scrub("qdr_demo_" + "qdr_pat_" + body); strings.Contains(got, body[:5]) {
		t.Errorf("a token behind a name stays: %q", got)
	}
}
