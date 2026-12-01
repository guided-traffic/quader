// Package upstreamurl is the one builder of an upstream address below a remote repository's URL (R-REPO-025): the engine, every
// format's remote adapter and the conformance kit's test format append path segments through it, so no format concatenates a
// canonical path into a URL as it is. Standard library and errs only, a leaf that the engine (domain) and the formats (edge) share.
package upstreamurl

import (
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// Join returns base with each segment appended as one percent-encoded path segment (url.PathEscape): a "/" inside a segment (npm's
// scoped name) is %2F, a ";" is %3B, a "%" is %25. A segment that is empty, ".", ".." or holds a NUL or a backslash is refused, so no
// input reaches the upstream as a dot segment, a path parameter or a separator a server might read. The user information, query and
// fragment of base are dropped; base's own path keeps its escaping.
func Join(base *url.URL, segments ...string) (*url.URL, error) {
	u := *base
	u.User, u.Fragment, u.RawFragment, u.RawQuery, u.ForceQuery = nil, "", "", "", false
	p := strings.TrimSuffix(base.Path, "/")
	raw := strings.TrimSuffix(base.EscapedPath(), "/")
	for _, s := range segments {
		if s == "" || s == "." || s == ".." || strings.ContainsAny(s, "\x00\\") {
			return nil, errs.E(errs.Invalid, errs.CodeInvalidPath, "The path has a segment that cannot be sent to an upstream.")
		}
		p += "/" + s
		raw += "/" + url.PathEscape(s)
	}
	u.Path, u.RawPath = p, raw
	if len(segments) == 0 {
		u.Path, u.RawPath = p+"/", raw+"/"
	}
	return &u, nil
}

// Dir is Join with a trailing slash: the address of a collection resource whose protocol ends its paths in "/" (Galaxy).
func Dir(base *url.URL, segments ...string) (*url.URL, error) {
	u, err := Join(base, segments...)
	if err != nil || len(segments) == 0 {
		return u, err
	}
	u.Path, u.RawPath = u.Path+"/", u.RawPath+"/"
	return u, nil
}

// Path is Join of a canonical path's segments: the address of the canonical path below base. "" is base with a trailing slash.
func Path(base *url.URL, canonical string) (*url.URL, error) {
	if canonical == "" {
		return Join(base)
	}
	return Join(base, strings.Split(canonical, "/")...)
}
