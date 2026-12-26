package upstreamurl

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// R-REPO-039: the part of a chain of redirects within the origin it began in ends before the first request to another origin, also where a
// later one leads back; the scheme's own port is the same origin written or not.
func TestR_REPO_039_TheChainWithinTheOrigin(t *testing.T) {
	for _, c := range []struct{ chain, want string }{
		{"https://hub.test/a", "/a"},
		{"https://hub.test/a https://HUB.test:443/b https://hub.test/c", "/a /b /c"},
		{"https://hub.test/a https://hub.test/b https://cdn.test/c https://hub.test/d", "/a /b"},
		{"https://hub.test/a http://hub.test/b", "/a"},
		{"https://hub.test/a https://hub.test:8443/b", "/a"},
		{"http://hub.test:80/a http://hub.test/b", "/a /b"},
	} {
		var last *http.Request
		for _, s := range strings.Fields(c.chain) {
			u, err := url.Parse(s)
			if err != nil {
				t.Fatal(err)
			}
			rq := &http.Request{URL: u}
			if last != nil {
				rq.Response = &http.Response{Request: last}
			}
			last = rq
		}
		var got []string
		for _, r := range WithinOrigin(last) {
			got = append(got, r.URL.Path)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %s", c.chain, got, c.want)
		}
	}
	if WithinOrigin(nil) != nil {
		t.Error("no request has a chain")
	}
}
