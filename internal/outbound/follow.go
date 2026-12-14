package outbound

import (
	"context"
	"errors"
	"net/http"
	"slices"
)

// ErrNoRedirect is the answer of [FollowPastOrigin] for an answer that names no redirect it can follow.
var ErrNoRedirect = errors.New("the answer names no redirect to follow")

// FollowPastOrigin continues the chain of a request marked by [WithRedirectsWithinOrigin] past the 3xx it stopped at, the redirect to
// another origin: it sends that redirect's request through c as c would have followed it, so every rule of a redirect holds (R-REPO-039):
// the hop limit counted over the whole chain, no https to http, the egress rules and the timeouts of every hop. It carries no credential,
// custom header or client certificate to any hop ([WithoutCredentials]): it reads what another host states, and that host's address is
// the upstream's to choose. The returned answer's request leads back through stopped's chain, so the last hop within the origin stays
// readable; a refused hop is the error, and the caller closes the body (formats/generic.md R-GENERIC-013, Q-GENERIC-51). ctx must not
// carry the mark: c would stop again at once.
func FollowPastOrigin(ctx context.Context, c *http.Client, stopped *http.Response) (*http.Response, error) {
	last := stopped.Request
	loc := stopped.Header.Get("Location")
	if last == nil || loc == "" || stopped.StatusCode < 300 || stopped.StatusCode > 399 || (last.Method != http.MethodHead && last.Method != http.MethodGet) {
		return nil, ErrNoRedirect
	}
	u, err := last.URL.Parse(loc)
	if err != nil {
		return nil, ErrNoRedirect
	}
	next, err := http.NewRequestWithContext(WithoutCredentials(ctx), last.Method, u.String(), nil)
	if err != nil {
		return nil, err
	}
	via := []*http.Request{last}
	for r := last; r.Response != nil && r.Response.Request != nil; r = r.Response.Request {
		via = append(via, r.Response.Request)
	}
	slices.Reverse(via)
	// The headers the chain started with, as net/http copies them to a hop on another host: without the ones that authenticate.
	next.Header = via[0].Header.Clone()
	for _, k := range []string{"Authorization", "Www-Authenticate", "Cookie", "Cookie2", "Proxy-Authorization"} {
		next.Header.Del(k)
	}
	next.Response = stopped
	if c.CheckRedirect != nil {
		if err := c.CheckRedirect(next, via); err != nil {
			return nil, err
		}
	}
	return c.Do(next)
}
