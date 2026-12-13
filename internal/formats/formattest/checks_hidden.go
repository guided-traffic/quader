package formattest

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// CheckHidden is check 30 (authorization.md R-AUTHZ-016): a missing item and a hidden one answer the same 404. Every content case of a
// read route is served on a repository that holds nothing, where what it asks for is missing, and on its seed with every read refused,
// as a grant's pattern hides what it asks for. Where the missing item answers 404, the hidden one answers the same status, the same
// headers and the same body, byte for byte: a format's own sentence, code or header for a missing item tells a caller which names the
// rules hide. A case on a remote repository, and every document of the Remote fixture, is missing twice: at an upstream whose miss the
// engine answers with its 404 (errs.UpstreamMissing) and at one whose miss it answers with a negative entry, a document whose status is
// Negative; the hidden one is served over an upstream that holds the documents. A hidden answer that is no 404 is left to check 13. A
// format whose read routes answer no 404 at all fails: the check would judge nothing.
const CheckHidden Check = 30

// hiddenAnswers is check 30.
func (r *run) hiddenAnswers() {
	if len(r.f.Routes()) == 0 {
		r.failf("%s: the format has no routes and the check is not skipped (Skip[%d] needs a reason)", CheckHidden, CheckHidden)
		return
	}
	judged := 0
	for _, c := range r.fx.Content {
		method := cmp.Or(c.Method, http.MethodGet)
		if method != http.MethodGet && method != http.MethodHead {
			continue
		}
		if want := cmp.Or(c.Status, http.StatusOK); want >= http.StatusBadRequest && want != http.StatusNotFound {
			continue
		}
		for _, m := range misses(c.Remote != nil) {
			missing := r.contentHost(c, true, m.edit)
			hidden := r.contentHost(c, false, hideReads)
			if !r.seeded(c, hidden) {
				break
			}
			judged += r.judgeHidden(fmt.Sprintf("content case %q%s", c.Name, m.what), missing, hidden, method, c.Path)
		}
	}
	if fx := r.fx.Remote; fx != nil && r.f.Remote() != nil {
		upstream := map[string][]byte{}
		for _, d := range fx.Docs {
			if clean, err := repository.CleanPath(d.Path); err == nil {
				upstream[clean.Path] = d.Body
			}
		}
		for _, d := range fx.Docs {
			for _, m := range misses(true) {
				missing := r.classHost(formats.Remote, func(o *HostOptions) {
					o.RemoteURL, o.Remote = fx.Upstream, &MemRemote{}
					m.edit(o)
				})
				hidden := r.classHost(formats.Remote, func(o *HostOptions) {
					o.RemoteURL, o.Remote = fx.Upstream, &MemRemote{Docs: upstream}
					hideReads(o)
				})
				judged += r.judgeHidden(fmt.Sprintf("remote document %q%s", d.Name, m.what), missing, hidden, http.MethodGet, orPath(d.Request, d.Path))
			}
		}
	}
	if judged == 0 {
		r.failf("%s: no read route answered 404 for a missing item, so the check compared no hidden answer with it", CheckHidden)
	}
}

// miss is one way an item is missing: what a failure says of it, and the edit of the Host's options that makes it so.
type miss struct {
	what string
	edit func(*HostOptions)
}

// misses are the ways an item is missing: on a local repository one; over an upstream the engine's 404 and its negative entry.
func misses(remote bool) []miss {
	if !remote {
		return []miss{{"", func(*HostOptions) {}}}
	}
	return []miss{
		{" (the upstream's 404)", func(*HostOptions) {}},
		{" (a negative entry)", func(o *HostOptions) {
			if m, ok := o.Remote.(*MemRemote); ok {
				m.NegativeMisses = true
			}
		}},
	}
}

// seeded runs the case's seed on h; false when it fails, which check 13 reports.
func (r *run) seeded(c ContentCase, h *Host) bool {
	return c.Seed == nil || c.Seed(h) == nil
}

// hideReads refuses every read target as the decision point refuses a hidden one (R-AUTHZ-016), after the fixture's own Allow.
func hideReads(o *HostOptions) {
	allow := o.Allow
	o.Allow = func(t formats.Target) error {
		if slices.Contains(t.Actions, formats.ActionRead) {
			return refusal(formats.Target{Actions: []formats.Action{formats.ActionRead}})
		}
		if allow != nil {
			return allow(t)
		}
		return nil
	}
}

// judgeHidden serves the request where the item is missing and where it is hidden and holds the two 404s to one answer. It returns 1
// when the missing item answered 404, 0 otherwise.
func (r *run) judgeHidden(what string, missing, hidden *Host, method, path string) int {
	m, rq, ok := r.readRequest(missing, method, path)
	if !ok || m.Code != http.StatusNotFound {
		return 0
	}
	h, _, ok := r.readRequest(hidden, method, path)
	if !ok || h.Code != http.StatusNotFound {
		return 1
	}
	if diff := answerDiff(m, h); diff != "" {
		r.failf("%s (route %q): a missing item and a hidden one answer different 404s (%s), so the answer tells a caller which names the "+
			"rules hide: answer a missing item with the one not found of a hidden one, the cause in the log (errs.NotFoundBecause), or, where "+
			"the client's protocol needs a code of its own, answer a hidden item with that code and text too (R-AUTHZ-016)", what, rq.Route.Name, diff)
	}
	return 1
}

// answerDiff names the first difference of two answers: the body, else a header.
func answerDiff(a, b *Response) string {
	if ba, bb := a.Body.String(), b.Body.String(); ba != bb {
		return fmt.Sprintf("body: %q missing, %q hidden", ba, bb)
	}
	ha, hb := a.Header(), b.Header()
	names := slices.Sorted(func(yield func(string) bool) {
		for k := range ha {
			if !yield(k) {
				return
			}
		}
		for k := range hb {
			if _, both := ha[k]; !both && !yield(k) {
				return
			}
		}
	})
	for _, k := range names {
		if va, vb := strings.Join(ha.Values(k), ", "), strings.Join(hb.Values(k), ", "); va != vb {
			return fmt.Sprintf("%s: %q missing, %q hidden", k, va, vb)
		}
	}
	return ""
}
