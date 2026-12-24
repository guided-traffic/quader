package engine

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestR_BAS_016_ADownloadEventHoldsTextTheMainInstallationTakes: the path and the user agent of a download event stay within the
// interface document's bound (R-API-017), counted in characters and never cut inside one, and hold no U+0000
// (R-API-003), so no request of a Bastion's client has the batch refused that reports it.
func TestR_BAS_016_ADownloadEventHoldsTextTheMainInstallationTakes(t *testing.T) {
	h := newHarness(t, options{})
	for name, c := range map[string]struct {
		path, agent         string
		wantPath, wantAgent string
	}{
		"plain":          {"/api/npm/web/npm/a.tgz", "npm/11", "/api/npm/web/npm/a.tgz", "npm/11"},
		"at the bound":   {"/" + strings.Repeat("a", maxEventText-1), "npm/11", "/" + strings.Repeat("a", maxEventText-1), "npm/11"},
		"past the bound": {"/" + strings.Repeat("%C3%A4", maxEventText+7), strings.Repeat("a", maxEventText+1), "/" + strings.Repeat("ä", maxEventText-1), strings.Repeat("a", maxEventText)},
		"a decoded NUL":  {"/api/files/web/f/a%00b", "npm/11", "/api/files/web/f/a\uFFFDb", "npm/11"},
	} {
		r := httptest.NewRequest(http.MethodGet, c.path, nil)
		r.Header.Set("User-Agent", c.agent)
		h.e.downloadEvent(&rq{r: r}, "web/npm", "")
		evs := h.dl.list()
		if ev := evs[len(evs)-1]; ev.Path != c.wantPath || ev.UserAgent != c.wantAgent {
			t.Errorf("%s: a path of %d characters and a user agent of %d", name, utf8.RuneCountInString(ev.Path), utf8.RuneCountInString(ev.UserAgent))
		}
	}
}
