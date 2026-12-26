package upstreamurl

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// WithinOrigin is the part of a chain of redirects that stayed in the origin it began in, the first request first: the remote's own
// request, then each request a redirect led to until one left the origin. last is the request of the answer (http.Response.Request); nil
// has none. A format reads from it that its upstream answers a path under another of its paths.
func WithinOrigin(last *http.Request) []*http.Request {
	var chain []*http.Request
	for r := last; r != nil; {
		chain = append(chain, r)
		if r.Response == nil {
			break
		}
		r = r.Response.Request
	}
	slices.Reverse(chain)
	for i, r := range chain {
		if !SameOrigin(r.URL, chain[0].URL) {
			return chain[:i]
		}
	}
	return chain
}

// SameOrigin reports whether two addresses have one origin: scheme, host and port, the scheme's own port where one names none.
func SameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Hostname(), b.Hostname()) && portOf(a) == portOf(b)
}

func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}
