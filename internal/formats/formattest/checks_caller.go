package formattest

import (
	"bytes"
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckCaller is check 38 (bastion.md R-BAS-013, Q-BAS-10460): an answer that depends on who asks is given by a Volatile route, so that no
// Bastion keeps one caller's answer for another. Check 12 compares what the anonymous caller is served too, so it never sees a route that
// answers 401 to that caller, a whoami. This check serves those routes, the client's logins and every Volatile one to two signed-in callers
// who may both read the whole repository. In process, bytes, milliseconds.
const CheckCaller Check = 38

// caller is check 38.
func (r *run) caller() {
	var base authz.Subject
	if r.fx.Host != nil {
		base = r.fx.Host().Subject
	}
	callers := sharedSubjects(base)[:2]
	found := false
	for _, rt := range r.f.Routes() {
		if rt.Action != formats.ActionRead || rt.Handler == nil {
			continue
		}
		for _, c := range r.identityCases(rt) {
			if !r.leftByShared(rt, c) {
				continue
			}
			a, b := r.serveCallers(c, callers[0], callers[1])
			if a == nil || b == nil || !callersDiffer(a, b) {
				continue
			}
			found = true
			r.judgeCallers(rt, c, a, b)
		}
	}
	if !found && len(r.res.Failures) == 0 {
		r.res.Skipped = "no route of the format answers two signed-in callers differently"
	}
}

// leftByShared reports whether check 12 does not compare the case: a Volatile route, a login, a route or a case the fixture's anonymous
// caller is refused.
func (r *run) leftByShared(rt formats.Route, c ContentCase) bool {
	switch _, listed := r.fx.NoContent[rt.Name]; {
	case rt.Kind == formats.Volatile, rt.Identity, listed, c.Status == http.StatusUnauthorized:
		return true
	default:
		return false
	}
}

// serveCallers serves the case to two signed-in callers on one host, seeded once as the fixture says, so that only the caller differs; nil
// where the case cannot be asked, which check 7 reports.
func (r *run) serveCallers(c ContentCase, first, second authz.Subject) (*Response, *Response) {
	h := r.contentHost(c, false, func(o *HostOptions) {
		o.Grants, o.XetTokens, o.Logins = callerGrants{}, callerXetTokens{}, kitLogins{starts: new(atomic.Int64)}
	})
	if !r.seeded(c, h) {
		return nil, nil
	}
	serve := func(sub authz.Subject, headers http.Header) *Response {
		rq, err := h.NewRequest(callerContext(sub), cmp.Or(c.Method, http.MethodGet), c.Path, bytes.NewReader(c.Body))
		if err != nil {
			return nil
		}
		rq.Subject = sub
		rq.Header.Set("Authorization", headers.Get("Authorization"))
		return h.ServeRequest(rq, false)
	}
	return serve(first, callerHeaders()[0]), serve(second, callerHeaders()[1])
}

// callersDiffer reports whether one of the two callers is served and the other is not served the same.
func callersDiffer(a, b *Response) bool {
	if a.Code >= http.StatusBadRequest && b.Code >= http.StatusBadRequest {
		return false // no document
	}
	return a.Code != b.Code || !bytes.Equal(a.Body.Bytes(), b.Body.Bytes()) || a.Header().Get("Location") != b.Header().Get("Location")
}

// judgeCallers holds a route that answers its callers differently to the kind Volatile, and its answers to headers that let no HTTP cache
// between the client and Quader reuse an answer to an authenticated request (RFC 9111 section 3.5).
func (r *run) judgeCallers(rt formats.Route, c ContentCase, answers ...*Response) {
	if rt.Kind != formats.Volatile {
		r.failf("%s %s (route %q, %s): two callers who may both read the whole repository get different answers; a Bastion keeps the answer of "+
			"a %s route and serves it to the next caller, so make the route Volatile", rt.Method, c.Path, rt.Name, rt.Kind, rt.Kind)
	}
	for _, a := range answers {
		if d := sharedDirective(a.Header()); d != "" && a.Code < http.StatusBadRequest {
			r.failf("%s %s (route %q): the answer depends on the caller and says Cache-Control: %s, which lets a shared HTTP cache serve it to another "+
				"caller: answer no-store", rt.Method, c.Path, rt.Name, d)
			return
		}
	}
}

// sharedDirective is the directive of Cache-Control that lets a shared cache reuse the answer to an authenticated request, "" for none.
func sharedDirective(h http.Header) string {
	for _, line := range h.Values("Cache-Control") {
		for _, d := range strings.Split(line, ",") {
			name, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(d)), "=")
			if slices.Contains([]string{"public", "must-revalidate", "s-maxage"}, name) {
				return name
			}
		}
	}
	return ""
}

// callerGrants puts the caller on a URL, as the download grant of a token does (endpoints.md R-EP-021): what a document says with it is
// that caller's alone. The anonymous caller's URL stays as it is.
type callerGrants struct{}

func (callerGrants) URL(rq *formats.Request, rawURL string) (string, error) {
	if rq.Subject.Anonymous {
		return rawURL, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("qdr_tid", rq.Subject.ID)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// callerXetTokens issues a token that names its caller.
type callerXetTokens struct{}

func (callerXetTokens) Issue(rq *formats.Request, pkg string, _ bool) (string, time.Time, error) {
	return "xet-of-" + rq.Subject.ID + "-" + pkg, time.Unix(1_800_000_000, 0), nil
}
