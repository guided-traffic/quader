package conda

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_CONDA_016_TheConnectionTestsHint: the hint of each mistyped channel URL and of Anaconda's refusal, and none for a channel's
// index, a refusal of another host or a server's failure (R-CONDA-016, Q-CONDA-48). Answers of a few bytes.
func TestR_CONDA_016_TheConnectionTestsHint(t *testing.T) {
	const probe = "noarch/repodata.json"
	cases := []struct {
		name, url, contentType, body string
		status                       int
		code, says                   string
	}{
		{
			"a channel's web page", "https://anaconda.org/conda-forge/", "text/html", "<!doctype html>", 404, HintChannelPage,
			"its channel URL is https://conda.anaconda.org/conda-forge/",
		},
		{
			"a URL with its subdir", "https://conda.anaconda.org/conda-forge/linux-64/", "text/html", "<html>", 404, HintSubdirURL,
			"such as https://conda.anaconda.org/conda-forge/",
		},
		{
			"a URL that is a subdir alone", "https://mirror.example.com/noarch/", "text/html", "<html>", 404, HintSubdirURL,
			"such as https://mirror.example.com/",
		},
		{
			"Anaconda refuses", "https://repo.anaconda.com/pkgs/main/", "text/plain", "Forbidden", 403, HintAnacondaTerms,
			"https://www.anaconda.com/legal/terms/terms-of-service",
		},
		{"a page with 200", "https://www.example.com/", "text/html", "<html></html>", 200, HintChannelExpected, "not with a channel's"},
		{"200 that is no object", "https://www.example.com/", "application/json", "[]", 200, HintChannelExpected, "conda-forge"},
		{"a channel", "https://repo.anaconda.com/pkgs/main/", "application/json", " {\"info\":{}}", 200, "", ""},
		{"a refusal of another host", "https://conda.example.com/c/", "text/plain", "no", 401, "", ""},
		{"a server's failure", "https://repo.anaconda.com/pkgs/r/", "text/html", "<html>", 503, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, ok := remoteAdapter{}.ProbeHint(formats.ProbeAnswer{
				Address: c.url + probe, Status: c.status, ContentType: c.contentType, Body: []byte(c.body),
			})
			if ok != (c.code != "") || h.Code != c.code {
				t.Fatalf("hint %q (%v), want %q", h.Code, ok, c.code)
			}
			if !strings.Contains(h.Message, c.says) || ok && strings.Contains(h.Message, c.body) && len(c.body) > 3 {
				t.Errorf("the sentence %q does not say %q, or repeats the body", h.Message, c.says)
			}
		})
	}
}
