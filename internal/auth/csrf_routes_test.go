package auth

import (
	"slices"
	"strings"
	"testing"
)

// R-AUTH-012: the session cookie reaches no route with a method the CSRF check does not check, other than GET, HEAD and OPTIONS.
// The check over a route table of a few patterns; the real one is checked in internal/app (TestListeners). Under a millisecond.
func TestR_AUTH_012_TheSessionReachesNoMethodTheCSRFCheckMisses(t *testing.T) {
	gaps := SessionMethodGaps([]string{
		"GET /api/v1/tokens", "POST /api/v1/tokens", "DELETE /api/v1/tokens/{id}", // methods the check covers
		"PROPFIND /api/v1/files/{path...}", // a method the stage calls unsafe and the check does not
		"/api/v1/anything",                 // no method: every method, PROPFIND and the others among them
		"/files/",                          // no method, but the cookie counts only for GET, HEAD, PUT and DELETE there
		"MKCOL /files/{path...}",
		"LOCK /api/npm/{repo}/x",           // a format route: the cookie counts for GET and HEAD only
		"PROPFIND /v2/{name}/x",            // never the cookie below /v2/
		"example.com/api/v1/hosted/{x...}", // a host pattern without a method
	}, []string{"/files/raw/", "/api/v1/raw/"})
	want := []string{
		`"PROPFIND /api/v1/files/{path...}" answers PROPFIND`,
		`"/api/v1/anything" answers PROPFIND`,
		`"/api/v1/anything" answers CONNECT`,
		`"example.com/api/v1/hosted/{x...}" answers LOCK`,
		`"/api/v1/raw/" answers MKCOL`,
	}
	joined := strings.Join(gaps, "\n")
	for _, w := range want {
		if !strings.Contains(joined, w) {
			t.Errorf("%s is not named:\n%s", w, joined)
		}
	}
	for _, never := range []string{"/files/", "MKCOL /files/", "/files/raw/", "LOCK /api/npm", "/v2/", "POST", "DELETE /api"} {
		if slices.ContainsFunc(gaps, func(g string) bool { return strings.HasPrefix(g, `"`+never) }) {
			t.Errorf("%s is named:\n%s", never, joined)
		}
	}
}
