package auth

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/session"
)

// probedMethods are the methods a route may name or a client may send: the standard ones, and those of WebDAV and the caches that a
// route registered without a method would answer as well.
func probedMethods() []string {
	return []string{
		http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodConnect, http.MethodTrace, "PROPFIND", "PROPPATCH", "MKCOL", "COPY", "MOVE", "LOCK", "UNLOCK", "PURGE", "QUERY",
	}
}

// SessionMethodGaps returns the routes of the route table (ServeMux patterns, "[METHOD ][HOST]/PATH") and the uncleaned prefixes
// (which answer every method) that the session cookie authenticates (R-AUTH-001 item 3) with a method the CSRF check does not
// check (R-AUTH-012), other than GET, HEAD and OPTIONS. The stage treats every method but those three as unsafe, while the check
// covers POST, PUT, PATCH and DELETE; the difference is harmless only as long as no route the cookie reaches answers another method.
func SessionMethodGaps(patterns, uncleanedPrefixes []string) []string {
	var out []string
	check := func(route, method, path string) {
		for _, m := range probedMethods() {
			served := method == "" || m == method || method == http.MethodGet && m == http.MethodHead
			if !served || !sessionAllowed(m, path) || session.CSRFChecked(m) {
				continue
			}
			if m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions {
				out = append(out, fmt.Sprintf("%q answers %s with the session cookie, a method the CSRF check does not check", route, m))
			}
		}
	}
	for _, p := range patterns {
		method, path := "", p
		if i := strings.IndexAny(p, " \t"); i >= 0 {
			method, path = p[:i], strings.TrimLeft(p[i:], " \t")
		}
		if i := strings.IndexByte(path, '/'); i > 0 {
			path = path[i:] // a host
		}
		check(p, method, path)
	}
	for _, prefix := range uncleanedPrefixes {
		check(prefix, "", prefix)
	}
	return out
}
