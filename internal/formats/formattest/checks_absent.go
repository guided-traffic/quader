package formattest

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// CheckAbsent is check 25 (bastion.md R-BAS-013, R-BAS-024, Q-BAS-70): the marking of a 404 as `absent`. The main installation marks a
// 404 of a read route `absent` for a reader of the whole repository when one of the core's authoritative lookups noted something missing
// and nothing noted made the 404 mean less (a refused decision, a serve-time refusal, a NotFound of the remote engine that is no upstream
// 404), and a Bastion then keeps a negative entry for every full reader. The notes say that something was missing, not what; the kit
// Host notes what the production Host notes and names what each lookup missed, and the check holds a format's routes to what the notes
// alone cannot see (H-441): an absent 404 of a request that addresses a package (the package Classify places its canonical path in, or
// one its decisions name) rests on a lookup of what it addresses - the package, a file of it or the canonical path that a local
// repository does not hold, or a document the upstream answered 404 for - and not on an optional row of another package after which the
// route answered 404 for a reason of its own.
//
// The 404s judged are every content case of a read route (GET or HEAD of a Download, Metadata or Computed route) served on a Host
// without its seed, every content case that expects 404 on its own seed, and every document of the Remote fixture on a remote repository
// whose upstream holds nothing. A format with routes whose read routes answer no 404 at all fails: the check would judge nothing.
const CheckAbsent Check = 25

// absentAnswers is check 25.
func (r *run) absentAnswers() {
	if len(r.f.Routes()) == 0 {
		r.failf("%s: the format has no routes and the check is not skipped (Skip[%d] needs a reason)", CheckAbsent, CheckAbsent)
		return
	}
	notFound := 0
	for _, c := range r.fx.Content {
		method := cmp.Or(c.Method, http.MethodGet)
		if method != http.MethodGet && method != http.MethodHead {
			continue
		}
		switch want := cmp.Or(c.Status, http.StatusOK); {
		case want < http.StatusBadRequest:
			notFound += r.judgeAbsent(fmt.Sprintf("content case %q on a repository that holds nothing", c.Name), r.contentHost(c, true, nil), method, c.Path)
		case want == http.StatusNotFound:
			h := r.contentHost(c, false, nil)
			if c.Seed != nil {
				if err := c.Seed(h); err != nil {
					r.failf("content case %q: the seed fails: %v", c.Name, err)
					continue
				}
			}
			notFound += r.judgeAbsent(fmt.Sprintf("content case %q", c.Name), h, method, c.Path)
		}
	}
	if fx := r.fx.Remote; fx != nil && r.f.Remote() != nil {
		for _, d := range fx.Docs {
			h := r.classHost(formats.Remote, func(o *HostOptions) { o.RemoteURL, o.Remote = fx.Upstream, &MemRemote{} })
			notFound += r.judgeAbsent(fmt.Sprintf("remote document %q on an upstream that holds nothing", d.Name), h, http.MethodGet, orPath(d.Request, d.Path))
		}
	}
	if notFound == 0 {
		r.failf("%s: no read route answered 404, on a repository that holds nothing or to a case that expects it, so the check judged no "+
			"marking of a 404", CheckAbsent)
	}
}

// readRequest serves a GET or HEAD of a read route on h; ok is false for a request no route takes or a route of another kind.
func (r *run) readRequest(h *Host, method, path string) (resp *Response, rq *formats.Request, ok bool) {
	rq, err := h.NewRequest(context.Background(), method, path, bytes.NewReader(nil))
	if err != nil || !keptKind(rq.Route.Kind) {
		return nil, nil, false // a case that matches no route is check 7's finding; a Volatile answer is never kept
	}
	return h.ServeRequest(rq, false), rq, true
}

// judgeAbsent serves the request and, for a 404 the notes mark absent, holds the format to a lookup of what the request addresses. It
// returns 1 for a 404 of a read route, 0 otherwise.
func (r *run) judgeAbsent(what string, h *Host, method, path string) int {
	resp, rq, ok := r.readRequest(h, method, path)
	if !ok || resp.Code != http.StatusNotFound {
		return 0
	}
	absent, missed := h.Absence()
	if !absent {
		return 1 // a 404 that proves nothing is passed on: slower, never wrong
	}
	canon, pkgs := r.addressed(rq, h)
	if len(pkgs) == 0 || slices.ContainsFunc(missed, func(m string) bool { return r.ownLookup(m, canon, pkgs) }) {
		return 1
	}
	r.failf("%s (route %q): the 404 is marked absent on the lookup of %s, and no lookup found the package the request addresses (%s) or "+
		"a file of it missing: a Bastion would keep the 404 for every reader of the repository although the route answered it for a reason "+
		"of its own after an empty lookup of something else; look up the package or the file the request addresses before answering that "+
		"it does not exist (R-BAS-013, R-BAS-024)", what, rq.Route.Name, strings.Join(missed, ", "), strings.Join(pkgs, ", "))
	return 1
}

// addressed returns the canonical path a request addresses and the packages it addresses: the package Classify places that path in
// and every package a decision of the request named.
func (r *run) addressed(rq *formats.Request, h *Host) (formats.Path, []string) {
	canon := rq.Path
	if r.fx.Canonical != nil {
		if p, ok := r.fx.Canonical(rq.Escaped); ok {
			if c, err := repository.CleanPath(p); err == nil {
				canon = c
			}
		}
	}
	var pkgs []string
	if pkg := r.f.Classify(canon).Package; pkg != "" {
		pkgs = append(pkgs, pkg)
	}
	for _, d := range h.Decisions() {
		if d.Package != "" && !slices.Contains(pkgs, d.Package) {
			pkgs = append(pkgs, d.Package)
		}
	}
	return canon, pkgs
}

// ownLookup reports whether a note of a missing lookup is one of what the request addresses: the upstream's answer (the remote's
// documents are the upstream's, which the request names), the canonical path, one of the packages, or a file Classify places in one.
func (r *run) ownLookup(note string, canon formats.Path, pkgs []string) bool {
	kind, what, _ := strings.Cut(note, " ")
	switch kind {
	case "upstream":
		return true
	case "package":
		return slices.Contains(pkgs, what)
	case "path":
		return what == canon.Path || slices.Contains(pkgs, r.f.Classify(formats.Path{Path: what}).Package)
	}
	return false
}
