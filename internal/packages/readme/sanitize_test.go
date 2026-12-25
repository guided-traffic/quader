package readme

import (
	"regexp"
	"strings"
	"testing"
)

// TestR_ANS_039_SanitizeHTMLAppliesTheREADMEPolicyToForeignHTML: the HTML of an upstream's documentation runs through the allowlist and
// the link and image rules of R-UI-008, so none of the executable forms of the corpus survives and the harmless markup does.
func TestR_ANS_039_SanitizeHTMLAppliesTheREADMEPolicyToForeignHTML(t *testing.T) {
	r := renderer(t)
	forbidden := regexp.MustCompile(`(?i)<script|<style|<iframe|<object|<embed|<form|<svg|<math|\bon[a-z]+\s*=|javascript:|data:|\bstyle\s*=`)
	for name, src := range map[string]string{
		"script":          `<h1>x</h1><script>alert(1)</script>`,
		"event handler":   `<img src="https://img.example/x.png" onerror="alert(1)">`,
		"javascript link": `<a href="javascript:alert(1)">x</a>`,
		"iframe":          `<iframe src="https://evil.example"></iframe>`,
		"style attribute": `<p style="background:url(https://evil.example)">x</p>`,
		"svg":             `<svg onload="alert(1)"></svg>`,
		"mixed case":      `<ScRiPt>alert(1)</sCrIpT>`,
	} {
		if got := r.SanitizeHTML(src); forbidden.MatchString(got) {
			t.Errorf("%s: %q survived in %q", name, forbidden.FindString(got), got)
		}
	}
	got := r.SanitizeHTML(`<h1>Title</h1><p>See <a href="https://example.com/x">the page</a> and <code>x</code>.</p>`)
	if !strings.Contains(got, ">Title</h1>") || !strings.Contains(got, `href="https://example.com/x"`) || !strings.Contains(got, `rel="nofollow noopener noreferrer"`) {
		t.Errorf("harmless HTML = %q", got)
	}
	if got := r.SanitizeHTML(`<img src="https://img.example/x.png" alt="a">`); strings.Contains(got, "<img") {
		t.Errorf("an external image stays under an empty origin list: %q", got)
	}
	big := r.SanitizeHTML(strings.Repeat("<p>x</p>", MaxHTMLBytes/8+10))
	if !strings.HasPrefix(big, "<pre>") || len(big) > MaxHTMLBytes {
		t.Errorf("an input above the limit is not parsed: %d bytes, starts %q", len(big), big[:min(len(big), 12)])
	}
}

// TestR_UI_008_CodeReadsInTheOrderItIsCopied: what a document shows as code or preformatted text holds no bidirectional control, however
// it was written and whichever entry rendered it; prose keeps them (Q-UI-3430).
func TestR_UI_008_CodeReadsInTheOrderItIsCopied(t *testing.T) {
	r := renderer(t)
	for name, c := range map[string]struct{ got, want string }{
		"fenced block":        {r.Render("```sh\nrm \u202e-rf\u2066 x\n```\n").HTML, "rm -rf x"},
		"inline code":         {r.Render("run `a\u202eb\u2066c` now").HTML, "<code>abc</code>"},
		"character reference": {r.SanitizeHTML("<pre><b><em>a&#x202E;b</em></b></pre>"), "<pre><em>ab</em></pre>"},
		"kbd":                 {r.RenderHTML("<kbd>a\u200fb</kbd>").HTML, "<kbd>ab</kbd>"},
		"samp":                {r.SanitizeHTMLLinked("<samp>a\u061cb</samp>", func(string) (string, bool) { return "", false }, ""), "<samp>ab</samp>"},
		"an image's label":    {r.RenderHTML("<code><img src=\"https://img.example/x.png\" alt=\"a\u202eb\"></code>").HTML, ">ab</span>"},
		"plain text":          {r.RenderText("a\u202eb").HTML, "<pre>ab</pre>"},
		"prose":               {r.Render("a\u200fb").HTML, "<p>a\u200fb</p>"},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s = %q, want %q in it", name, c.got, c.want)
		}
	}
}

// TestR_UI_008_SanitizedHTMLStaysWithinTheLimit: a dropped image becomes a link several times its size, so the result is measured as well
// as the input (Q-UI-3431). 216 KB, because the size is what is tested.
func TestR_UI_008_SanitizedHTMLStaysWithinTheLimit(t *testing.T) {
	r := renderer(t)
	src := strings.Repeat("<img src=http://a>", 12_000)
	res := r.RenderHTML(src)
	if !res.Truncated || res.ExternalImagesBlocked != 0 {
		t.Errorf("RenderHTML: truncated = %v, blocked = %d, want the escaped source", res.Truncated, res.ExternalImagesBlocked)
	}
	for name, got := range map[string]string{
		"RenderHTML":         res.HTML,
		"SanitizeHTML":       r.SanitizeHTML(src),
		"SanitizeHTMLLinked": r.SanitizeHTMLLinked(src, func(string) (string, bool) { return "", false }, ""),
	} {
		if len(got) > MaxHTMLBytes || !strings.HasPrefix(got, "<pre>&lt;img ") {
			t.Errorf("%s: %d bytes, starts %q, want the escaped source within %d", name, len(got), got[:min(len(got), 20)], MaxHTMLBytes)
		}
	}
}
