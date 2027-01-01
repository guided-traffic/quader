package formattest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"reflect"
	"regexp"
	"runtime"
	"runtime/metrics"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"text/template"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/httpserver/content"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/rowfilter"
)

// Bounds of check 6 (R-ARCH-028 acceptance): a crafted input is rejected within
// inspectDeadline, and the heap stays within heapBudget of its baseline.
const (
	inspectDeadline = 5 * time.Second
	heapBudget      = 512 << 20
	// raceSlowdown stretches inspectDeadline in a build under the race detector, which with the atomic coverage of
	// make test makes the kit's inspections up to ten times slower (TestR_ARCH_010_Defects: 3.8 s plain, 39 s
	// instrumented; the slowest crafted input took 5.9 s on a CI runner). The stretched bound, 25 s, stays below the
	// 30 s deadline of untrusted.DefaultLimits, so the kit's own cancellation still ends an Inspect that does not return,
	// and it still catches an inspection that runs unbounded; the bound of R-ARCH-028 itself is held by the plain run of
	// the kit that make test adds.
	raceSlowdown = 5
)

// TimeBound is the time an inspection may take in this build: inspectDeadline, stretched under the race detector.
func TimeBound() time.Duration {
	if raceDetector {
		return inspectDeadline * raceSlowdown
	}
	return inspectDeadline
}

// ambiguity is check 1: every route matches its examples and no other route of
// its method does. formats.Validate is the check Register runs; the kit adds the
// routing through the format's own Match, so a Match that does not use the
// format's routes fails too.
func (r *run) ambiguity() {
	if err := formats.Validate(r.f); err != nil {
		r.failf("%v", err)
		return
	}
	if err := registers(r.f); err != nil {
		r.failf("%v", err)
		return
	}
	routes := r.f.Routes()
	if len(routes) == 0 {
		r.failf("%s: the format has no routes and the check is not skipped (Skip[%d] needs a reason)", CheckAmbiguity, CheckAmbiguity)
		return
	}
	for _, rt := range routes {
		for _, ex := range rt.Examples {
			got, _, err := r.f.Match(rt.Method, ex)
			switch {
			case err != nil:
				r.failf("route %q: Match(%s, %q) fails: %v", rt.Name, rt.Method, ex, err)
			case got.Name != rt.Name:
				r.failf("route %q: its example %q is matched by route %q (ambiguous routes)", rt.Name, ex, got.Name)
			}
		}
	}
}

// registers runs what Register does on a private catalog: Validate and the
// catalog's own rules.
func registers(f formats.Format) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("register would panic: %v", p)
		}
	}()
	catalog.NewRegistry().Register(formats.CatalogEntry(f))
	return nil
}

// traversalInputs are the inputs Match refuses whatever the format's routes.
func traversalInputs() []string {
	return []string{
		"..", "../x", "x/..", "a/../b", "%2e%2e", "%2E%2e%2f", "%2e%2e/x", "a/%2e%2e/b", "a/%2E%2e%2fb", "..%2f", "..%2F..%2F",
		".", "a/./b", "a//b", `a\b`, "a%5Cb", "a%5cb", "a\x00b", "a%00b", "a\x01b", "a%01b", "a%1fb", "a%7fb", "a%zz", "a%", "%ff",
		strings.Repeat("a", repository.MaxPathBytes+1), strings.Repeat("a/", repository.MaxPathBytes/2) + "b", strings.Repeat("a", 256),
	}
}

// mutate returns the traversal variants of an example.
func mutate(ex string) []string {
	return []string{
		ex + "/..", "../" + ex, ex + "/%2e%2e", ex + "/%2E%2e%2f", "%2e%2e/" + ex, ex + "\x00", ex + "%00", ex + "\x01",
		ex + "/./" + ex, strings.Repeat("a/", repository.MaxPathBytes/2) + ex, ex + "/" + strings.Repeat("a", repository.MaxPathBytes+1),
	}
}

// traversal is check 2: Match refuses traversal, NUL, control characters and
// overlong paths. It runs on a format without routes as well: its Match must
// still refuse them, and generic's Match is the same one call.
func (r *run) traversal() {
	methods := map[string]bool{http.MethodGet: true}
	var inputs []string
	inputs = append(inputs, traversalInputs()...)
	inputs = append(inputs, r.fx.Rejects...)
	for _, rt := range r.f.Routes() {
		methods[rt.Method] = true
		for _, ex := range rt.Examples {
			inputs = append(inputs, mutate(ex)...)
		}
	}
	for m := range methods {
		for _, in := range inputs {
			rt, _, err := safeMatch(r.f, m, in)
			if err == nil {
				name := "<nil>"
				if rt != nil {
					name = rt.Name
				}
				r.failf("Match(%s, %s) resolves to route %s", m, show(in), name)
			}
		}
	}
}

// safeMatch calls Match and names the input of a panic: a format that panics on
// hostile input is as broken as one that resolves it.
func safeMatch(f formats.Format, method, p string) (rt *formats.Route, params formats.Params, err error) {
	defer func() {
		if x := recover(); x != nil {
			panic(fmt.Sprintf("Match(%s, %s) panics: %v", method, show(p), x))
		}
	}()
	return f.Match(method, p)
}

func show(s string) string {
	if len(s) > 60 {
		return fmt.Sprintf("%q... (%d bytes)", s[:40], len(s))
	}
	return fmt.Sprintf("%q", s)
}

// handedOn is check 3's part of Fixture.HandedOn: each entry is a Download route of a format with StoredPath, with its reason.
func (r *run) handedOn() {
	if len(r.fx.HandedOn) > 0 && formats.CapabilitiesOf(r.f).StoredPather == nil {
		r.failf("HandedOn lists routes and the format has no StoredPath: every example of a format without it is its own stored path")
	}
	for _, name := range slices.Sorted(maps.Keys(r.fx.HandedOn)) {
		switch rt := r.routeNamed(name); {
		case rt == nil || rt.Kind != formats.Download:
			r.failf("HandedOn lists %q, which is no Download route of the format", name)
		case r.fx.HandedOn[name] == "":
			r.failf("HandedOn lists %q without a reason", name)
		}
	}
}

// classify is check 3: Classify says a kind for every example and for the fixture's
// paths, and a metadata route is never content. A path the remote adapter names by a
// document is held to what the engine needs of it (documentNamed).
func (r *run) classify() {
	r.handedOn()
	n := 0
	named := formats.CapabilitiesOf(r.f).Remote.DocumentNamed
	for _, rt := range r.f.Routes() {
		if rt.Identity {
			continue // an identity route addresses no path of the repository; it answers through Host.Logins (ADR-334)
		}
		for _, ex := range rt.Examples {
			n++
			clean, err := repository.CleanPath(ex)
			if err != nil {
				r.failf("route %q: example %q is no clean path: %v", rt.Name, ex, err)
				continue
			}
			if canon, ok, mapped := r.storedPath(ex); mapped {
				// The example is a protocol path; Classify is asked about the canonical path
				// it stands for. A route that addresses none (a service index, a search, a
				// write) has no path to classify, and checks 7 and 9 hold it to its kind; a
				// download serves a stored item, so its example must address one.
				if !ok {
					if rt.Kind == formats.Download && r.fx.HandedOn[rt.Name] == "" {
						r.failf("route %q is a download and its example %q addresses no canonical path", rt.Name, ex)
					}
					continue
				}
				if _, listed := r.fx.HandedOn[rt.Name]; listed {
					r.failf("route %q is listed in HandedOn and StoredPath reads its example %q as the stored path %q", rt.Name, ex, canon)
				}
				if clean, err = repository.CleanPath(canon); err != nil {
					r.failf("route %q: the canonical path %q of example %q is no clean path: %v", rt.Name, canon, ex, err)
					continue
				}
			}
			info := r.f.Classify(clean)
			r.documentNamed(named, clean, info)
			switch {
			case !validPathKind(info.Kind):
				r.failf("route %q: Classify(%q) has no kind", rt.Name, clean.Path)
			case rt.Kind == formats.Download && info.Kind != formats.Content:
				r.failf("route %q is a download and Classify(%q) says %s, not content", rt.Name, clean.Path, info.Kind)
			case (rt.Kind == formats.Metadata || rt.Kind == formats.Computed) && info.Kind == formats.Content:
				r.failf("route %q serves documents and Classify(%q) says content", rt.Name, clean.Path)
			case rt.Kind == formats.Volatile && info.Kind != formats.PathVolatile:
				r.failf("route %q is volatile and Classify(%q) says %s", rt.Name, clean.Path, info.Kind)
			}
		}
	}
	for _, pc := range r.fx.Paths {
		n++
		clean, err := repository.CleanPath(pc.Path)
		if err != nil {
			r.failf("path case %q is no clean path: %v", pc.Path, err)
			continue
		}
		got := r.f.Classify(clean)
		if got != pc.Want {
			r.failf("Classify(%q) = %+v, want %+v", clean.Path, got, pc.Want)
		}
		r.documentNamed(named, clean, got)
	}
	if n == 0 {
		r.failf("%s: the format has no route example and the fixture no Paths, and the check is not skipped", CheckClassify)
	}
	r.storedPlans()
}

// documentNamed holds a path the remote adapter names by a document (formats.DocumentNamedArtifacts, repositories-and-proxy.md Q-REPO-552,
// Q-REPO-570) to what the engine needs: it is an artifact (Classify says content), and its naming document is another path that Classify
// says is no content, which the engine fills first as a document. Any other path named so would never be fetched: the engine would
// answer it 404.
func (r *run) documentNamed(named formats.DocumentNamedArtifacts, p formats.Path, info formats.PathInfo) {
	if named == nil {
		return
	}
	doc, ok := named.NamingDocument(p)
	if !ok {
		return
	}
	switch {
	case info.Kind != formats.Content:
		r.failf("NamingDocument(%q) names a path Classify says is %s, not an artifact", p.Path, info.Kind)
	case doc.Path == "" || doc.Path == p.Path:
		r.failf("NamingDocument(%q) names the path itself or no path (%q) as its document", p.Path, doc.Path)
	case r.f.Classify(doc).Kind == formats.Content:
		r.failf("NamingDocument(%q) names %q, which Classify says is content, not a document", p.Path, doc.Path)
	}
}

func validPathKind(k formats.PathKind) bool { return k >= formats.Content && k <= formats.PathVolatile }

// rewrite is check 4: Rewrite is deterministic and idempotent, and no upstream
// host remains in a download link.
func (r *run) rewrite() {
	rm := r.f.Remote()
	fx := r.fx.Remote
	switch {
	case rm == nil:
		r.failf("the format has no remote adapter and the check is not skipped")
		return
	case fx == nil || len(fx.Docs) == 0 || (fx.DownloadLinks == nil && fx.Identity == ""):
		r.failf("the format has a remote adapter and the fixture has no Remote documents with DownloadLinks")
		return
	case fx.Identity != "":
		r.rewriteIdentity(rm, fx)
		return
	}
	up, err := url.Parse(fx.Upstream)
	if err != nil || up.Host == "" {
		r.failf("Remote.Upstream %q is no origin", fx.Upstream)
		return
	}
	h := r.host(formats.Remote)
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: up, Settings: fx.Settings}
	ln := LinksAt("", r.d.ProtocolBasePath, h.Repo().Name)
	ctx := context.Background()
	meaningful := false
	for _, d := range fx.Docs {
		clean, err := repository.CleanPath(d.Path)
		if err != nil {
			r.failf("document %q: %q is no clean path: %v", d.Name, d.Path, err)
			continue
		}
		in := append([]byte(nil), d.Body...)
		for _, l := range fx.DownloadLinks(in) {
			if sameHost(l, up) {
				meaningful = true
			}
		}
		out1, err1 := rm.Rewrite(ctx, rc, clean, in, ln)
		out2, err2 := rm.Rewrite(ctx, rc, clean, in, ln)
		switch {
		case err1 != nil || err2 != nil:
			r.failf("document %q: Rewrite fails: %v %v", d.Name, err1, err2)
			continue
		case !bytes.Equal(in, d.Body):
			r.failf("document %q: Rewrite changed its input", d.Name)
		case !bytes.Equal(out1, out2):
			r.failf("document %q: Rewrite is not deterministic: two runs on the same input differ", d.Name)
		}
		out3, err3 := rm.Rewrite(ctx, rc, clean, out1, ln)
		if err3 != nil {
			r.failf("document %q: Rewrite of a rewritten document fails: %v", d.Name, err3)
		} else if !bytes.Equal(out1, out3) {
			r.failf("document %q: Rewrite is not idempotent: rewriting its own output changes it", d.Name)
		}
		for _, l := range fx.DownloadLinks(out1) {
			if sameHost(l, up) {
				r.failf("document %q: the rewritten document still links to the upstream: %s", d.Name, l)
			}
		}
	}
	if !meaningful {
		r.failf("no document of the Remote fixture has a download link to %s, so the check proves nothing", fx.Upstream)
	}
}

// rewriteIdentity is check 4 for a format whose Rewrite is the identity by design (an APT archive passes its documents through byte for
// byte, so that the client verifies the upstream's own signatures): the fixture states the reason, and the check holds Rewrite to it.
func (r *run) rewriteIdentity(rm formats.RemoteAdapter, fx *RemoteFixture) {
	up, err := url.Parse(fx.Upstream)
	if err != nil || up.Host == "" {
		r.failf("Remote.Upstream %q is no origin", fx.Upstream)
		return
	}
	h := r.host(formats.Remote)
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: up, Settings: fx.Settings}
	ln := LinksAt("", r.d.ProtocolBasePath, h.Repo().Name)
	for _, d := range fx.Docs {
		clean, err := repository.CleanPath(d.Path)
		if err != nil {
			r.failf("document %q: %q is no clean path: %v", d.Name, d.Path, err)
			continue
		}
		out, err := rm.Rewrite(context.Background(), rc, clean, append([]byte(nil), d.Body...), ln)
		switch {
		case err != nil:
			r.failf("document %q: Rewrite fails: %v", d.Name, err)
		case !bytes.Equal(out, d.Body):
			r.failf("document %q: Rewrite is declared the identity (%s) and changed the document", d.Name, fx.Identity)
		}
	}
}

func sameHost(link string, up *url.URL) bool {
	u, err := url.Parse(link)
	return err == nil && strings.EqualFold(u.Host, up.Host)
}

// merge is check 5: Merge is deterministic and a version entry comes from the
// lowest (tier, position) member that holds it; a remote member the caller may not fill
// supplies only what it has cached (restricted); a remote member whose document the
// format cannot read is left out, and the others are merged (leftOut) with what it holds (heldStays);
// a remote member the core could not ask brings no part, and the merge of the others, one part
// or more, is served with the core's partial mark (unasked, partialMark); a virtual repository nested in
// another resolves as the flat list of its members (nested).
func (r *run) merge() {
	va := r.f.Virtual()
	fx := r.fx.Merge
	switch {
	case va == nil:
		r.failf("the format has no virtual adapter and the check is not skipped")
		return
	case fx == nil || len(fx.Cases) == 0 || fx.Versions == nil || fx.VersionSource == nil:
		r.failf("the format has a virtual adapter and the fixture has no Merge cases with Versions and VersionSource")
		return
	}
	h := r.host(formats.Virtual)
	restricted := false
	for _, c := range fx.Cases {
		if len(c.Sources) != len(c.Parts) || len(c.Parts) < 2 {
			r.failf("merge case %q needs at least two parts and one source marker per part", c.Name)
			continue
		}
		clean, err := repository.CleanPath(c.Path)
		if err != nil {
			r.failf("merge case %q: %q is no clean path: %v", c.Name, c.Path, err)
			continue
		}
		rq := h.bareRequest(context.Background(), http.MethodGet, c.Path)
		out1, err1 := va.Merge(rq.Context(), rq, clean, c.Parts)
		out2, err2 := va.Merge(rq.Context(), rq, clean, c.Parts)
		switch {
		case err1 != nil || err2 != nil:
			r.failf("merge case %q: Merge fails: %v %v", c.Name, err1, err2)
			continue
		case !bytes.Equal(out1.Doc, out2.Doc):
			r.failf("merge case %q: Merge is not deterministic", c.Name)
		case len(out1.LeftOut) > 0:
			r.failf("merge case %q: Merge left out %v, whose documents the fixture gives", c.Name, out1.LeftOut)
		}
		held := heldBy(fx, c.Parts, -1)
		if len(held) == 0 {
			r.failf("merge case %q: no member document holds a version", c.Name)
		}
		r.sources(fx, c, out1.Doc, held, "")
		restricted = r.restrictedMerge(va, rq, clean, fx, c, held) || restricted
		r.unasked(va, rq, clean, fx, c)
	}
	if !restricted {
		r.failf("no merge case has a remote member that supplies a version, which the case of a member the caller may not fill needs (R-AUTHZ-008)")
	}
	r.leftOut(va, h, fx)
	r.partialMark(va, fx)
	r.nested(va, fx)
}

// without is the case without its part i: what the core hands Merge when it could not ask that member.
func (c MergeCase) without(i int) MergeCase {
	out := c
	out.Name = c.Name + ", without " + c.Sources[i]
	out.Parts = slices.Delete(slices.Clone(c.Parts), i, i+1)
	out.Sources = slices.Delete(slices.Clone(c.Sources), i, i+1)
	return out
}

// unasked is check 5's case of a remote member the core could not ask (repositories-and-proxy.md R-REPO-020): the engine drops its
// part and marks the result partial, so Merge gets the other parts, one or more. It merges them without an error and without leaving
// one out, and every version comes from the part the source rule picks among them.
func (r *run) unasked(va formats.VirtualAdapter, rq *formats.Request, clean formats.Path, fx *MergeFixture, c MergeCase) {
	for i, p := range c.Parts {
		if p.Tier == formats.TierLocal {
			continue
		}
		rc := c.without(i)
		out, err := va.Merge(rq.Context(), rq, clean, rc.Parts)
		switch {
		case err != nil:
			r.failf("merge case %q: Merge fails (%v); the members the core could ask are merged without the one it could not (R-REPO-020)", rc.Name, err)
			continue
		case len(out.LeftOut) > 0:
			r.failf("merge case %q: Merge left out %v, whose documents the fixture gives", rc.Name, out.LeftOut)
		}
		r.mergeSources(fx, rc, rc.Name, rc.Parts, out.Doc, heldBy(fx, rc.Parts, -1))
	}
}

// partialStatus is the Cache-Status of a merge the core marked partial (R-REPO-020).
const partialStatus = "quader; detail=partial"

// partialMark serves each merge case's document on a virtual Host whose resolver answers the merge without the case's last remote member,
// marked partial as the core marks it (R-REPO-020), and whose members are those the case's parts name (withMembers): the answer is 200
// and carries the core's Cache-Status, so that a client and a cache see that a member is missing. A virtual read that plans its members
// itself (Resolver.Plan: OCI's manifests and tag lists, Debian's and Helm's indexes) is not served whole by this resolver:
// such a case, which never asks for the merge, is not asked.
func (r *run) partialMark(va formats.VirtualAdapter, fx *MergeFixture) {
	for _, c := range fx.Cases {
		last := -1
		for i, p := range c.Parts {
			if p.Tier != formats.TierLocal {
				last = i
			}
		}
		if last < 0 || len(c.Sources) != len(c.Parts) {
			continue
		}
		rc := c.without(last)
		asked := new(atomic.Int64)
		h := r.classHost(formats.Virtual, func(o *HostOptions) {
			o.Resolver = mergeResolver{va: va, parts: rc.Parts, status: partialStatus, asked: asked}
			r.withMembers(o, c.Parts)
		})
		resp, err := h.Serve(context.Background(), http.MethodGet, orPath(c.Request, c.Path), nil, false)
		switch {
		case err != nil:
			continue // a case that matches no route is check 13's finding
		case resp.Code != http.StatusOK && asked.Load() > 0:
			r.failf("merge case %q: the handler asked the core for the partial merge and answered %d, want 200 with the members that "+
				"answered (R-REPO-020): %s", rc.Name, resp.Code, snippet(resp.Body.String()))
			continue
		case resp.Code != http.StatusOK:
			continue
		}
		if got := resp.Header().Get("Cache-Status"); !strings.Contains(got, "detail=partial") {
			r.failf("merge case %q: the partial merge is answered with Cache-Status %q, want the core's %q: a client is not told that a member is missing (R-REPO-020)",
				rc.Name, got, partialStatus)
		}
	}
}

// restrictedMerge is check 5's case of a remote member the caller may not fill (R-AUTHZ-008, endpoints.md Q-EP-97), derived from the
// fixture's case for every remote part that supplies a version: once with nothing cached, once with the first version it supplies cached.
// The part then supplies its cached versions only, and a version it held besides comes from the next part that holds it, or from none, so
// that every version the merged document lists can be downloaded by the caller. It reports whether the case had such a part.
func (r *run) restrictedMerge(va formats.VirtualAdapter, rq *formats.Request, clean formats.Path, fx *MergeFixture, c MergeCase, held map[string]int) bool {
	checked := false
	for i, p := range c.Parts {
		if p.Tier == formats.TierLocal {
			continue
		}
		var supplied []string
		for v, j := range held {
			if j == i {
				supplied = append(supplied, v)
			}
		}
		if len(supplied) == 0 {
			continue
		}
		checked = true
		slices.Sort(supplied)
		for _, cached := range []map[string]bool{nil, {supplied[0]: true}} {
			parts := slices.Clone(c.Parts)
			parts[i].Restricted, parts[i].CachedVersions = true, cached
			name := fmt.Sprintf("%s, %s restricted with %d cached", c.Name, c.Sources[i], len(cached))
			out, err := va.Merge(rq.Context(), rq, clean, parts)
			if err != nil {
				r.failf("merge case %q: Merge fails: %v", name, err)
				continue
			}
			r.mergeSources(fx, c, name, parts, out.Doc, heldBy(fx, parts, -1))
		}
	}
	return checked
}

// mergeSources checks a merged document against the source rule: every version a part may supply comes from the part sources picks, and a
// version no part may supply is not listed.
func (r *run) mergeSources(fx *MergeFixture, c MergeCase, name string, parts []formats.MemberDocument, out []byte, want map[string]int) {
	seen := map[string]bool{}
	for _, p := range parts {
		for _, v := range fx.Versions(p.Doc) {
			if seen[v] {
				continue
			}
			seen[v] = true
			i, ok := want[v]
			switch got := fx.VersionSource(out, v); {
			case !ok && got != "":
				r.failf("merge case %q: version %s came from %q, though no member may supply it: a member the caller may not fill lists only its cached versions",
					name, v, got)
			case ok && got != c.Sources[i]:
				r.failf("merge case %q: version %s came from %q, the per-version source rule picks %q (tier %d, position %d)",
					name, v, got, c.Sources[i], parts[i].Tier, parts[i].Position)
			}
		}
	}
}

// unreadable is a member document no format reads: it is neither JSON nor a document of lines.
const unreadable = "\x00\xff\x00 this is no member document {["

// leftOut is the second part of check 5 (repositories-and-proxy.md R-REPO-020, ADR-325): in each merge case, the last remote
// member's document is replaced by one the format cannot read. The merge does not fail: it names that member as left out, holding
// nothing, and every version the other members hold comes from the member the source rule picks among them. A case whose other
// members hold no version is not asked; the fixture needs one case that is. With the fixture's Hold, the member left out then
// holds the versions of its document, and the merge lists them (heldStays, Q-REPO-500).
func (r *run) leftOut(va formats.VirtualAdapter, h *Host, fx *MergeFixture) {
	if fx.Hold == nil && fx.NoHold == "" {
		r.failf("the Merge fixture names neither Hold nor NoHold, so check 5 cannot ask whether a member left out keeps listing what it holds")
	}
	asked := false
	for _, c := range fx.Cases {
		bad := -1
		for i, p := range c.Parts {
			if p.Tier != formats.TierLocal {
				bad = i
			}
		}
		if bad < 0 || len(c.Sources) != len(c.Parts) {
			continue
		}
		held := heldBy(fx, c.Parts, bad)
		if len(held) == 0 {
			continue
		}
		asked = true
		clean, err := repository.CleanPath(c.Path)
		if err != nil {
			continue // reported by the first part of the check
		}
		parts := slices.Clone(c.Parts)
		parts[bad].Doc = []byte(unreadable)
		rq := h.bareRequest(context.Background(), http.MethodGet, c.Path)
		out, err := va.Merge(rq.Context(), rq, clean, parts)
		switch {
		case err != nil:
			r.failf("merge case %q: a remote member whose document cannot be read fails the merge (%v); it is left out (R-REPO-020)", c.Name, err)
			continue
		case len(out.LeftOut) != 1 || out.LeftOut[0].Member.Name != parts[bad].Member.Name || out.LeftOut[0].Cause == nil:
			r.failf("merge case %q: the merge left out %v, want %s with its cause", c.Name, out.LeftOut, parts[bad].Member.Name)
		case out.LeftOut[0].Held:
			r.failf("merge case %q: the merge says it lists what %s holds, which holds nothing", c.Name, parts[bad].Member.Name)
		}
		r.sources(fx, c, out.Doc, held, " without the member left out")
		if fx.Hold != nil {
			r.heldStays(va, fx, c, clean, bad)
		}
	}
	if !asked {
		r.failf("the Merge fixture has no case with a remote member beside members that hold a version, so check 5 cannot leave one out")
	}
}

// heldStays is the third part of check 5 (repositories-and-proxy.md Q-REPO-500): the member left out of case c, the part at bad,
// holds the versions of its document in a Host of its own. Its document cannot be read; the merge leaves it out, says that it still
// lists what the member holds, and lists every one of those versions.
func (r *run) heldStays(va formats.VirtualAdapter, fx *MergeFixture, c MergeCase, clean formats.Path, bad int) {
	h := r.host(formats.Virtual)
	versions := fx.Versions(c.Parts[bad].Doc)
	if err := fx.Hold(h, c.Parts[bad].Member, versions); err != nil {
		r.failf("merge case %q: Hold fails: %v", c.Name, err)
		return
	}
	parts := slices.Clone(c.Parts)
	parts[bad].Doc = []byte(unreadable)
	parts[bad].CachedVersions = map[string]bool{} // what a remote holds is cached
	for _, v := range versions {
		parts[bad].CachedVersions[v] = true
	}
	rq := h.bareRequest(context.Background(), http.MethodGet, c.Path)
	out, err := va.Merge(rq.Context(), rq, clean, parts)
	switch {
	case err != nil:
		r.failf("merge case %q: a remote member that holds versions and whose document cannot be read fails the merge (%v)", c.Name, err)
		return
	case len(out.LeftOut) != 1 || !out.LeftOut[0].Held:
		r.failf("merge case %q: the merge left out %v, want %s with what it holds still listed (Held, Q-REPO-500)", c.Name, out.LeftOut, parts[bad].Member.Name)
	}
	listed := fx.Versions(out.Doc)
	for _, v := range versions {
		if !slices.Contains(listed, v) {
			r.failf("merge case %q: version %s, which %s holds, is not listed after the member was left out (Q-REPO-500)", c.Name, v, parts[bad].Member.Name)
		}
	}
}

// heldBy maps each version the parts may supply, but the part at skip, to the index of the lowest part that holds it; a part marked
// Restricted supplies only its CachedVersions (R-AUTHZ-008).
func heldBy(fx *MergeFixture, parts []formats.MemberDocument, skip int) map[string]int {
	held := map[string]int{}
	for i, p := range parts {
		if i == skip {
			continue
		}
		for _, v := range fx.Versions(p.Doc) {
			if p.Restricted && !p.CachedVersions[v] {
				continue
			}
			if j, ok := held[v]; !ok || less(p, parts[j]) {
				held[v] = i
			}
		}
	}
	return held
}

// sources checks that every version of held came from the part the per-version source rule picks.
func (r *run) sources(fx *MergeFixture, c MergeCase, merged []byte, held map[string]int, what string) {
	for v, i := range held {
		if got := fx.VersionSource(merged, v); got != c.Sources[i] {
			r.failf("merge case %q%s: version %s came from %q, the per-version source rule picks %q (tier %d, position %d)",
				c.Name, what, v, got, c.Sources[i], c.Parts[i].Tier, c.Parts[i].Position)
		}
	}
}

func less(a, b formats.MemberDocument) bool {
	if a.Tier != b.Tier {
		return a.Tier < b.Tier
	}
	return a.Position < b.Position
}

// inspect is check 6: every crafted input is rejected with 413 or 422 within
// five seconds, and the heap stays within 512 MiB of its baseline. A format whose
// remote adapter inspects fills runs the inputs its hook takes through it as well,
// and one whose remote adapter follows a discovery document runs crafted discovery
// documents through its parser (discovery).
func (r *run) inspect() {
	disc := formats.CapabilitiesOf(r.f).Remote.Discovery
	if len(r.fx.Inspect) == 0 && (disc == nil || r.hasRoute(formats.Upload)) {
		r.failf("the fixture has no crafted Inspect case and the check is not skipped")
		return
	}
	lim := untrusted.DefaultLimits().Tighten(r.d.Limits)
	if r.d.MaxDocumentBytes > 0 {
		lim = lim.Tighten(untrusted.Limits{DocumentBytes: r.d.MaxDocumentBytes})
	}
	returned := true
	for _, c := range r.fx.Inspect {
		clean, err := repository.CleanPath(c.Path)
		if err != nil {
			r.failf("inspect case %q: %q is no clean path: %v", c.Name, c.Path, err)
			continue
		}
		in := formats.InspectInput{Path: clean, MediaType: c.MediaType, Body: inputSpool{c.Input}, Limits: lim}
		read := func(ctx context.Context) error {
			_, e := r.f.Inspect(ctx, in)
			return e
		}
		m := measure(read, lim)
		returned = returned && m.elapsed <= TimeBound()
		if m.returned() {
			r.withoutRoom(fmt.Sprintf("inspect case %q: Inspect", c.Name), craftedCharges, read)
		}
		switch e, ok := errs.As(m.err); {
		case m.elapsed > TimeBound():
			r.failf("inspect case %q: Inspect took %v, the bound is %v", c.Name, m.elapsed.Round(time.Millisecond), TimeBound())
		case m.err == nil:
			r.failf("inspect case %q: Inspect accepted the input", c.Name)
		case !ok || (e.Kind != errs.TooLarge && e.Kind != errs.Unprocessable):
			r.failf("inspect case %q: Inspect failed with %v, want 413 or 422", c.Name, m.err)
		}
		if m.held != 0 && r.fx.Held == "" {
			r.failf("inspect case %q: Inspect left %d bytes charged to the memory guard", c.Name, m.held)
		}
		if m.peak > heapBudget {
			r.failf("inspect case %q: the heap grew by %d MiB, the bound is %d MiB", c.Name, m.peak>>20, heapBudget>>20)
		}
		if fill := formats.CapabilitiesOf(r.f).Remote.Fill; fill != nil && fill.InspectsFill(clean) {
			r.inspectFill(fill, c.Name, in, lim)
		}
	}
	if returned {
		r.inspectTime(lim)
	}
	if disc != nil {
		r.discovery(disc, lim)
	}
}

// craftedCharges are the charges of a crafted input's reading that check 6 refuses in turn: an archive of 100,000 entries is charged in
// hundreds of equal steps, each a reading of its own up to there.
const craftedCharges = 3

// withoutRoom runs one reading on a replica whose memory guard has no room for its first charge, then once more for each later one up to
// the given number of charges, with room for those before it: the guard's refusal is what the reading ends with, 503 server_busy, and never a refusal of the file, a file
// that is taken or a mark (R-ARCH-028). A reading that asks for nothing is judged by nothing here. One that asks ends at the refused
// charge.
func (r *run) withoutRoom(what string, charges int, read func(ctx context.Context) error) {
	for granted := range charges {
		l := &WorkLedger{Refuse: true, Grants: granted}
		err := read(l.In(context.Background()))
		if l.Refused == 0 {
			return
		}
		if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable || e.Code != errs.CodeServerBusy {
			r.failf("%s without room for charge %d ended with %v, want the memory guard's own refusal", what, granted+1, err)
		}
		if l.Held != 0 && r.fx.Held == "" {
			r.failf("%s without room for charge %d left %d bytes charged to the memory guard", what, granted+1, l.Held)
		}
	}
}

// inspectTime is the last part of check 6: a read whose own time is up is a refusal of the file that names the time, and a read whose
// request ended is not (R-ARCH-028). It reads the first crafted input within a nanosecond that has passed before the read begins
// ([slowParent]), so a file is refused before a byte of it is decompressed, however short its reading is, and the part costs a format
// microseconds.
func (r *run) inspectTime(lim untrusted.Limits) {
	if len(r.fx.Inspect) == 0 {
		return
	}
	c := r.fx.Inspect[0]
	clean, err := repository.CleanPath(c.Path)
	if err != nil {
		return // the case above reports it
	}
	lim.Deadline = time.Nanosecond
	in := formats.InspectInput{Path: clean, MediaType: c.MediaType, Body: inputSpool{c.Input}, Limits: lim}
	_, err = r.f.Inspect(slowParent{context.Background()}, in)
	b, _ := errs.BoundOf(err)
	e, ok := errs.As(err)
	refused := ok && (e.Kind == errs.Invalid || e.Kind == errs.Unprocessable || e.Kind == errs.TooLarge)
	named := refused && b.Key == errs.BoundReadSeconds && strings.Contains(e.Detail, "did not end within")
	switch {
	case r.fx.Timeless != "" && named:
		r.failf("inspect case %q: Inspect reads within its time and the fixture's Timeless says %q", c.Name, r.fx.Timeless)
	case r.fx.Timeless == "" && !named:
		r.failf("inspect case %q: Inspect whose time was up failed with %v, want a refusal that names the time", c.Name, err)
	}
	if r.fx.Timeless != "" {
		return
	}
	in.Limits.Deadline = untrusted.DefaultLimits().Deadline
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = r.f.Inspect(ctx, in); err == nil {
		r.failf("inspect case %q: Inspect accepted the input of a request that ended", c.Name)
	} else if _, unread := untrusted.UnreadCode(err); unread {
		r.failf("inspect case %q: Inspect refused the file of a request that ended with %v", c.Name, err)
	}
}

// slowParent is a context whose deadline is told a nanosecond after it is asked for. [context.WithTimeout] fixes the end of its time, asks
// the parent for its deadline and then looks whether the end has passed: a child with a time of a nanosecond is ended when it is made, and
// no timer has to fire while the read runs. A format that does not take the time of its limits makes no such child and is not ended.
type slowParent struct{ context.Context }

func (p slowParent) Deadline() (time.Time, bool) {
	time.Sleep(time.Nanosecond)
	return p.Context.Deadline()
}

// inspectFill holds the fill hook of a remote adapter (formats.FillInspector) to the bounds of
// R-ARCH-028 on the same crafted input: it reads what an upstream sent, which is as untrusted as an
// upload (Q-ARCH-267). What it answers is the format's - NuGet refuses most archives it cannot
// read and serves content that is no package as it came (Q-NUGET-84) - so the check asks that it
// returns in time, within the heap budget and without a panic (Q-ARCH-281).
func (r *run) inspectFill(fill formats.FillInspector, name string, in formats.InspectInput, lim untrusted.Limits) {
	// The data port is bound as the engine binds it (formathost's remoteContext), so that a hook that reads the replica's port is held
	// to the bounds on the road it takes in production.
	h := r.host(formats.Remote)
	rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(r.d.ID)}
	read := func(ctx context.Context) error {
		_, e := fill.InspectFill(ctx, rc, in.Path, in.Body)
		return e
	}
	m := measure(read, lim)
	if m.returned() {
		r.withoutRoom(fmt.Sprintf("inspect case %q: InspectFill", name), craftedCharges, read)
	}
	if m.held != 0 && r.fx.Held == "" {
		r.failf("inspect case %q: InspectFill left %d bytes charged to the memory guard", name, m.held)
	}
	switch {
	case m.elapsed > TimeBound():
		r.failf("inspect case %q: InspectFill took %v, the bound is %v", name, m.elapsed.Round(time.Millisecond), TimeBound())
	case errors.Is(m.err, errPanicked):
		r.failf("inspect case %q: InspectFill %s", name, strings.TrimPrefix(m.err.Error(), "inspect "))
	}
	if m.peak > heapBudget {
		r.failf("inspect case %q: InspectFill grew the heap by %d MiB, the bound is %d MiB", name, m.peak>>20, heapBudget>>20)
	}
}

// measurement is what one run of Inspect cost.
type measurement struct {
	err     error
	elapsed time.Duration
	// peak is how far the heap rose above its baseline.
	peak uint64
	// held is what the call charged to the memory guard and did not give back.
	held int64
}

// returned reports whether the call came back by itself and in time, so that it can be made again.
func (m measurement) returned() bool {
	return m.elapsed <= TimeBound() && !errors.Is(m.err, errPanicked)
}

// errPanicked marks the error of a measured call that panicked.
var errPanicked = errors.New("panicked")

// measure runs one reading of a crafted input - Inspect, or the fill hook of a remote
// adapter - under the input's limits. A run that is not done after the deadline is
// cancelled and reported with the time it took until it stopped.
func measure(call func(ctx context.Context) error, lim untrusted.Limits) measurement {
	runtime.GC()
	base := heapBytes()
	var work WorkLedger
	ctx, cancel := lim.Context(work.In(context.Background()))
	defer cancel()
	stop := make(chan struct{})
	var top uint64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(5 * time.Millisecond)
		defer t.Stop()
		for {
			if h := heapBytes(); h > top {
				top = h
			}
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}()
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Errorf("inspect %w: %v", errPanicked, p)
			}
		}()
		done <- call(ctx)
	}()
	var m measurement
	select {
	case m.err = <-done:
	case <-time.After(TimeBound()):
		cancel()
		select {
		case m.err = <-done:
		case <-time.After(time.Second):
			m.err = errors.New("inspect did not return after its context was cancelled")
		}
		if m.err == nil {
			m.err = context.Canceled
		}
	}
	if m.elapsed = time.Since(start); m.elapsed <= TimeBound() {
		m.held = work.Held
	}
	close(stop)
	wg.Wait()
	if top > base {
		m.peak = top - base
	}
	return m
}

func heapBytes() uint64 {
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return s[0].Value.Uint64()
}

// contentHeaders are the header names the wrapper owns; the kit's handler wrapper
// deletes them to prove the core puts them back.
func contentHeaders() []string {
	return []string{"X-Content-Type-Options", "Content-Security-Policy", "Cross-Origin-Resource-Policy", "Content-Disposition"}
}

// stripper deletes the content headers right before the status line and the
// first byte, the way a handler that tries to weaken them would.
type stripper struct{ http.ResponseWriter }

func (s stripper) strip() {
	for _, h := range contentHeaders() {
		s.Header().Del(h)
	}
}

func (s stripper) WriteHeader(code int) { s.strip(); s.ResponseWriter.WriteHeader(code) }
func (s stripper) Write(p []byte) (int, error) {
	s.strip()
	return s.ResponseWriter.Write(p)
}
func (s stripper) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// headers is check 7: the responses of Download, Metadata, Computed and Volatile
// routes carry the content headers even when the handler deletes them, and no other
// route returns package content. A Volatile route (a search) may return
// package-derived bytes under the headers of Metadata (Q-ARCH-258); it serves no
// stored item.
func (r *run) headers() {
	routes := r.f.Routes()
	if len(routes) == 0 {
		r.failf("%s: the format has no routes and the check is not skipped (Skip[%d] needs a reason)", CheckHeaders, CheckHeaders)
		return
	}
	// served are the routes a content case reached, checked those whose headers a case
	// checked: a case that expects a refusal checks none (an error is no content).
	served, checked := map[string]bool{}, map[string]bool{}
	for _, c := range r.fx.Content {
		for _, sameOrigin := range []bool{false, true} {
			h := r.contentHost(c, false, nil)
			if c.Seed != nil {
				if err := c.Seed(h); err != nil {
					r.failf("content case %q: the seed fails: %v", c.Name, err)
					break
				}
			}
			method := c.Method
			if method == "" {
				method = http.MethodGet
			}
			var body *bytes.Reader
			if c.Body != nil {
				body = bytes.NewReader(c.Body)
			} else {
				body = bytes.NewReader(nil)
			}
			rq, err := h.NewRequest(context.Background(), method, c.Path, body)
			if err != nil {
				r.failf("content case %q: %v", c.Name, err)
				break
			}
			served[rq.Route.Name] = true
			if rq.Route.Kind.WrapsContent() {
				rt := *rq.Route
				orig := rt.Handler
				rt.Handler = func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
					s := stripper{w}
					s.strip()
					return orig(ctx, rq, s)
				}
				rq.Route = &rt
			}
			resp := h.ServeRequest(rq, sameOrigin)
			r.checkContent(c, rq, resp, sameOrigin)
			if c.Status < http.StatusBadRequest {
				checked[rq.Route.Name] = true
			}
			for _, v := range h.Violations() {
				r.failf("content case %q: %s", c.Name, v)
			}
		}
	}
	for _, rt := range routes {
		if !rt.Kind.WrapsContent() || rt.Identity {
			continue // an identity route serves no content: it answers a login through Host.Logins (ADR-334)
		}
		reason, listed := r.fx.NoContent[rt.Name]
		switch {
		case !served[rt.Name]:
			r.failf("route %q (%s) has no content case", rt.Name, rt.Kind)
		case listed && reason == "":
			r.failf("route %q is listed in NoContent without a reason", rt.Name)
		case listed && checked[rt.Name]:
			r.failf("route %q is listed in NoContent and a content case serves it: its headers are checked, the entry goes", rt.Name)
		case !listed && !checked[rt.Name]:
			r.failf("route %q (%s) has only content cases that refuse, so its content headers are never checked: "+
				"give it a case it serves, or list it in NoContent with the reason", rt.Name, rt.Kind)
		}
	}
	for n := range r.fx.NoContent {
		if !slices.ContainsFunc(routes, func(rt formats.Route) bool { return rt.Name == n && rt.Kind.WrapsContent() }) {
			r.failf("NoContent names %q, which is no Download, Metadata, Computed or Volatile route of the format", n)
		}
	}
	r.challenge()
	r.placeholder()
}

// placeholder is the duty of WriteError that check 7 holds for every format with the class virtual (repositories-and-proxy.md R-REPO-072,
// ADR-819): the 404 of a request a member of the project upstream that is not in use would have answered keeps the status and carries
// the sentence that names the member and its state as the message the format's client prints, read in the shape the format declares
// (catalog.Facts.Bastion.ErrorShape). A format that renders a fixed text for a 404 tells the person nothing of the member to switch on.
func (r *run) placeholder() {
	if !r.d.Supports(formats.Virtual) || r.d.Bastion.ErrorShape == "" {
		return // no virtual repository holds a placeholder; an undeclared shape is check 19's finding
	}
	// The project upstream and the state "not switched on" as the store names them (wellknown.ProjectKey, wellknown.StateNotSwitchedOn),
	// spelled out: the kit reaches the core only through the format contract (R-ARCH-008).
	const notSwitchedOn = "not-switched-on"
	member := qname.Repo{Project: "upstream", Key: "registry"}
	sentence := repository.PlaceholderSentence(member, notSwitchedOn, 1)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, DefaultBaseURL+"/", nil)
	r.f.WriteError(rec, req, repository.PlaceholderNotFound(member, notSwitchedOn, 1))
	got, err := errs.ReadShape(r.d.Bastion.Shape(), rec.Header().Get("Content-Type"), rec.Body.Bytes())
	switch {
	case rec.Code != http.StatusNotFound:
		r.failf("WriteError answers the 404 of a member of the project upstream that is not in use with %d, want 404: the format's not-found status stays (R-REPO-072)", rec.Code)
	case err != nil:
		r.failf("WriteError renders the 404 of a member that is not in use %q, which is not the declared error shape %s: %v", rec.Body.String(), r.d.Bastion.Shape(), err)
	case got.Detail != sentence:
		r.failf("WriteError renders the 404 of a member that is not in use with the message %q, want %q: the client prints the sentence that names the member and its state (R-REPO-072)", got.Detail, sentence)
	}
}

// challenge is the duty of WriteError that check 7 holds for every format with routes (identity-and-authentication.md R-AUTH-002): a
// refusal of a caller without a credential, as the chain hands it over with the challenge of the route's family (Basic for a package
// client, Bearer for a browser, a token realm for a registry), answers 401 with a challenge, so that the client answers it with its
// configured credentials. Which challenge is the format's: most keep the error's, NuGet and Ansible Galaxy offer Basic alone
// (R-NUGET-012). A format that renders the 401 and drops the header leaves its clients without a way to authenticate.
func (r *run) challenge() {
	for _, given := range []string{`Basic realm="quader"`, `Bearer realm="https://quader.example.com/v2/token",service="quader"`} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, DefaultBaseURL+"/", nil)
		r.f.WriteError(rec, req, errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "This repository requires an authenticated caller.",
			errs.WithChallenge(given)))
		if got := rec.Result().Header.Get("WWW-Authenticate"); rec.Code != http.StatusUnauthorized || strings.TrimSpace(got) == "" {
			r.failf("WriteError answers a refusal without a credential that carries the challenge %q with %d and WWW-Authenticate %q, want 401 "+
				"with a challenge: a client authenticates only when it is challenged", given, rec.Code, got)
		}
	}
}

func (r *run) checkContent(c ContentCase, rq *formats.Request, resp *Response, sameOrigin bool) {
	want := c.Status
	if want == 0 {
		want = http.StatusOK
	}
	if resp.Code != want {
		r.failf("content case %q: status %d, want %d (%s)", c.Name, resp.Code, want, snippet(resp.Body.String()))
		return
	}
	if !rq.Route.Kind.WrapsContent() || resp.Code >= 400 {
		return
	}
	kind := content.Document
	if rq.Route.Kind == formats.Download {
		kind = content.File
	}
	// what was sent is the header map at the status line, not the map a handler can
	// still edit afterwards
	sent := resp.Result().Header
	wantH := content.Headers(kind, path.Base(rq.Path.Path), sameOrigin)
	for k, v := range wantH {
		if !reflect.DeepEqual(sent[k], v) {
			r.failf("content case %q (route %q, same-origin %v): header %s is %q, want %q", c.Name, rq.Route.Name, sameOrigin, k, sent[k], v)
		}
	}
	if kind == content.Document && sent.Get("Content-Disposition") != "" {
		r.failf("content case %q: route %q serves a document and sets Content-Disposition", c.Name, rq.Route.Name)
	}
}

func snippet(s string) string {
	if len(s) > 120 {
		return s[:120] + "..."
	}
	return s
}

var tokenText = regexp.MustCompile(`(?i)token|password|_auth`)

// setup is check 8: every client has a configure and an install template; every
// template parses and executes over SetupData, which has no credential field, and
// none spells a credential; and the format's guide covers every class and client
// under the same credential rule (guide).
func (r *run) setup() {
	tpls := r.f.SetupTemplates()
	if len(r.d.Clients) == 0 && len(tpls) == 0 && len(r.f.Guide()) == 0 {
		r.failf("the format has no clients and the check is not skipped")
		return
	}
	defer r.guide(tpls)
	known := map[string]bool{}
	for _, c := range r.d.Clients {
		known[c.ID] = true
		var configure, install bool
		for _, t := range tpls {
			if t.Client == c.ID {
				configure = configure || t.Section == "configure"
				install = install || t.Section == "install"
			}
		}
		if !configure {
			r.failf("client %q has no configure template", c.ID)
		}
		if !install {
			r.failf("client %q has no install template", c.ID)
		}
	}
	ids := map[string]bool{}
	data := formats.SetupData{
		RegistryURL: DefaultBaseURL + strings.NewReplacer("{project}", "main", "{key}", "main").Replace(r.d.ProtocolBasePath), ImagePrefix: imagePrefix(r.d, DefaultBaseURL+strings.NewReplacer("{project}", "main", "{key}", "main").Replace(r.d.ProtocolBasePath)), Repository: "main", Project: "it", Key: "main", Endpoint: "default", Variant: "scope", Username: "alice",
	}
	for _, t := range tpls {
		switch {
		case t.ID == "":
			r.failf("a setup template of client %q has no ID", t.Client)
			continue
		case ids[t.ID]:
			r.failf("setup template ID %q is used twice", t.ID)
		case !known[t.Client]:
			r.failf("setup template %q belongs to client %q, which the descriptor does not list", t.ID, t.Client)
		case t.Section != "configure" && t.Section != "publish" && t.Section != "install":
			r.failf("setup template %q has section %q", t.ID, t.Section)
		case !slices.Contains([]string{"shell", "powershell", "cmd", "ini", "xml", "yaml", "python", "text"}, t.Lang):
			r.failf("setup template %q has language %q", t.ID, t.Lang)
		}
		r.fileIs(t)
		r.versionSpec(t)
		ids[t.ID] = true
		r.setupForm(t.ID, t.Template, data)
		if t.WildcardNameTemplate != "" {
			r.setupForm(t.ID, t.WildcardNameTemplate, data)
		}
	}
}

// boundHosts returns the values of SetupData.BoundHost a setup template and a guide section run over: no bound host, a host on the scheme's
// port and one with a port of its own.
func boundHosts() []string { return []string{"", "registry.quader.test", "registry.quader.test:8443"} }

// setupForm checks one text of a setup template (its Template or its WildcardNameTemplate): it parses with the quoting functions,
// runs over SetupData in both credential modes and with and without a bound host, and spells no credential.
func (r *run) setupForm(id, form string, data formats.SetupData) {
	// The API gives a template the quoting functions shell, powershell, cmd and xml
	// (R-API-030), and schemeless; the check only needs them to exist, the quoting is the API's and
	// tested there.
	quote := func(v string) string { return v }
	tp, err := template.New(id).Option("missingkey=error").Funcs(template.FuncMap{
		"shell": quote, "powershell": quote, "cmd": quote, "xml": quote, "schemeless": quote, "hostname": quote,
		"registryhost": quote,
	}).Funcs(formats.SetupFuncs()).Parse(form)
	if err != nil {
		r.failf("setup template %q does not parse: %v", id, err)
		return
	}
	// Every credential mode (SetupData.Anonymous, SetupData.TokenVariable), and a repository bound to a host of the endpoint and one bound to none
	// (SetupData.BoundHost, with and without a port): a template that branches on either runs each branch.
	anonymous := data
	anonymous.Anonymous, anonymous.RequiresAuth = true, false
	variable := data // the credential mode env, whose variable a client may read itself (SetupData.TokenVariable)
	variable.TokenVariable = "QUADER_TOKEN"
	for _, d := range []formats.SetupData{data, variable, anonymous} {
		for _, host := range boundHosts() {
			for _, login := range []bool{false, true} { // an endpoint with and without the client's own login (SetupData.CodeLogin)
				d.BoundHost, d.CodeLogin = host, login
				if err := tp.Execute(&bytes.Buffer{}, d); err != nil {
					r.failf("setup template %q does not execute over SetupData (anonymous %v, bound host %q, login %v): %v", id, d.Anonymous, host, login, err)
				}
			}
		}
	}
	text := form
	// The references to the token are not credentials, in any of their spellings.
	for _, ref := range append(formats.SetupTokenRefs(), ".TokenVariable") { // the field is a variable's name
		text = strings.ReplaceAll(text, ref, "")
	}
	for _, o := range r.fx.OptionNames {
		text = strings.ReplaceAll(text, o, "")
	}
	if m := tokenText.FindString(text); m != "" {
		r.failf("setup template %q spells a credential (%q): a template never receives a token, the user supplies it", id, m)
	}
}

// fileIs is the rule of SetupTemplate.FileIs: a template that names a file says whether its text is the whole file or a part of it, and a
// command says neither.
func (r *run) fileIs(t formats.SetupTemplate) {
	switch {
	case t.File == "" && t.FileIs != "":
		r.failf("setup template %q names no file and says %q of it", t.ID, t.FileIs)
	case t.File != "" && t.FileIs != formats.FileWhole && t.FileIs != formats.FilePart:
		r.failf("setup template %q names the file %s and does not say whether its text is the whole file or a part of it (FileIs %q)", t.ID, t.File, t.FileIs)
	}
}

// versionSpec is the rule of SetupTemplate.VersionSpec: only an install template that
// places the package has one, and it places the version; and of the fields that go with it (InString, Kind, PackageExample).
func (r *run) versionSpec(t formats.SetupTemplate) {
	switch {
	case t.VersionSpec == "":
	case t.Section != "install":
		r.failf("setup template %q has a VersionSpec and is not an install template", t.ID)
	case !strings.Contains(t.Template, formats.SetupPackageRef):
		r.failf("setup template %q has a VersionSpec and does not place %s", t.ID, formats.SetupPackageRef)
	case !strings.Contains(t.VersionSpec, formats.SetupVersionRef):
		r.failf("setup template %q has a VersionSpec that does not place %s", t.ID, formats.SetupVersionRef)
	}
	// A template that writes the version in its own text places it itself (`#r "nuget: <package>, <version>"`): it is an install
	// template that places the package, and a VersionSpec would place the version twice.
	if strings.Contains(t.Template, formats.SetupVersionRef) {
		switch {
		case !placesPackage(t):
			r.failf("setup template %q writes %s and is no install template that places the package", t.ID, formats.SetupVersionRef)
		case t.VersionSpec != "":
			r.failf("setup template %q writes %s in its text and has a VersionSpec as well", t.ID, formats.SetupVersionRef)
		}
	}
	// A shell template alone has words of a command beside strings of its own (formats.SetupTemplate.InString): PowerShell's and cmd's
	// strings expand what a plain value may hold, and every other language but XML is a string without saying so.
	if t.InString && (t.Lang != "shell" || !placesPackage(t)) {
		r.failf("setup template %q is InString and is no shell install template that places the package", t.ID)
	}
	if t.Kind != "" && t.Section != "install" {
		r.failf("setup template %q names the kind %q and is not an install template", t.ID, t.Kind)
	}
	if t.PackageExample != "" && !placesPackage(t) {
		r.failf("setup template %q has a PackageExample and is no install template that places the package", t.ID)
	}
	// The parts of the package's name are replaced where the package is: the leaf in an install template that places the package
	// whole or by its head and leaf, the head only beside the leaf (architecture.md Q-ARCH-1380).
	if strings.Contains(t.Template, formats.SetupPackageLeafRef) && !placesPackage(t) {
		r.failf("setup template %q writes %s and is no install template that places the package", t.ID, formats.SetupPackageLeafRef)
	}
	if strings.Contains(t.Template, formats.SetupPackageHeadRef) && (t.Section != "install" || !strings.Contains(t.Template, formats.SetupPackageLeafRef)) {
		r.failf("setup template %q writes %s and is no install template that writes %s", t.ID, formats.SetupPackageHeadRef, formats.SetupPackageLeafRef)
	}
	for _, e := range t.Examples {
		if strings.TrimSpace(e) == "" || !strings.Contains(t.Template, e) {
			r.failf("setup template %q names the example %q, which its text does not write", t.ID, e)
		}
		if t.WildcardNameTemplate != "" && !strings.Contains(t.WildcardNameTemplate, e) {
			r.failf("setup template %q names the example %q, which its WildcardNameTemplate does not write", t.ID, e)
		}
	}
	switch {
	case t.WildcardNameTemplate == "":
	case t.Section != "install" || !strings.Contains(t.Template, formats.SetupFileNameRef) || !strings.Contains(t.WildcardNameTemplate, formats.SetupFileNameRef):
		r.failf("setup template %q has a WildcardNameTemplate and is no install template that saves under %s in both forms", t.ID, formats.SetupFileNameRef)
	}
}

// placesPackage reports whether a setup template is an install template that places the package: whole, as
// formats.SetupPackageRef, or by its parts, formats.SetupPackageHeadRef and formats.SetupPackageLeafRef together.
func placesPackage(t formats.SetupTemplate) bool {
	if t.Section != "install" {
		return false
	}
	return strings.Contains(t.Template, formats.SetupPackageRef) ||
		strings.Contains(t.Template, formats.SetupPackageHeadRef) && strings.Contains(t.Template, formats.SetupPackageLeafRef)
}

// revision is check 9: a change leaves the affected package's rev_seq higher, and so does its removal of items without a
// request (checks_removal.go) and a change of a yank (checks_yank.go); a mark of a copied version takes manage (checks_marks.go); a removal takes the same files for every reason, the
// restore of the trash brings them back, and a backup's replay of the journal withholds them and brings them back (checks_removal.go).
func (r *run) revision() {
	if len(r.fx.Changes) == 0 && !r.hasWriteRoutes() {
		r.failf("the fixture has no Change and the check is not skipped")
		return
	}
	covered := map[string]bool{}
	for _, c := range r.fx.Changes {
		if c.Package == "" || c.Do == nil {
			r.failf("change %q needs a Package and a Do", c.Name)
			continue
		}
		h := r.host("")
		if c.Seed != nil {
			if err := c.Seed(h); err != nil {
				r.failf("change %q: the seed fails: %v", c.Name, err)
				continue
			}
		}
		before, seeded := h.RevSeq(c.Package), h.liveVersions(c.Package)
		h.mu.Lock()
		h.routes, h.hooks, h.removals = nil, nil, nil
		h.mu.Unlock()
		if err := c.Do(context.Background(), h); err != nil {
			r.failf("change %q fails: %v", c.Name, err)
			continue
		}
		r.localRevision(fmt.Sprintf("change %q", c.Name), h, c.Package)
		r.replayRemovals(c, h, seeded)
		r.replayReasons(c, h)
		r.replayJournal(c, h, seeded)
		for _, n := range h.RoutesServed() {
			covered[n] = true
		}
		for _, n := range h.HooksRun() {
			covered[n] = true
		}
		if after := h.RevSeq(c.Package); after <= before {
			r.failf("change %q: rev_seq of %q is %d before and %d after; a change of package rows must raise it (R-ARCH-009)", c.Name, c.Package, before, after)
		}
		for _, v := range h.Violations() {
			r.failf("change %q: %s", c.Name, v)
		}
	}
	names := map[string]bool{}
	for _, rt := range r.f.Routes() {
		names[rt.Name] = true
		switch rt.Kind {
		case formats.Upload, formats.Delete, formats.Admin:
			if reason, ok := r.fx.NoRevision[rt.Name]; ok {
				if reason == "" {
					r.failf("route %q is listed in NoRevision without a reason", rt.Name)
				}
				continue
			}
			if rt.UploadStep {
				r.failf("route %q is marked as a step of an upload and is not listed in NoRevision: a step changes no package row (Q-LIM-34980)", rt.Name)
			}
			if !covered[rt.Name] {
				r.failf("route %q (%s) has no change case and is not listed in NoRevision", rt.Name, rt.Kind)
			}
		}
	}
	hooks := r.hooks()
	for _, hook := range hooks {
		if reason, ok := r.fx.NoRevision[hook]; ok {
			if reason == "" {
				r.failf("the storage hook %s is listed in NoRevision without a reason", hook)
			}
			continue
		}
		if !covered[hook] {
			r.failf("the storage hook %s ran in no change case: check 9 needs a change that drives it, or a NoRevision entry with the reason", hook)
		}
	}
	for n := range r.fx.NoRevision {
		if !names[n] && !slices.Contains(hooks, n) {
			r.failf("NoRevision names the route or hook %q, which the format does not have", n)
		}
	}
	r.yank()
	r.copiedMarks()
}

// hooks are the storage hooks check 9 drives: the commit and the removal hook of a format
// with package rows, and the restore hook of a format that has one (formats.ItemsRestorer).
func (r *run) hooks() []string {
	var out []string
	if r.d.PackageNames {
		out = append(out, "OnCommit", "OnItemsRemoved")
	}
	if formats.CapabilitiesOf(r.f).ItemsRestorer != nil {
		out = append(out, "OnItemsRestored")
	}
	return out
}

// hasRoute reports whether the format has a route of the kind.
func (r *run) hasRoute(kind formats.RouteKind) bool {
	for _, rt := range r.f.Routes() {
		if rt.Kind == kind {
			return true
		}
	}
	return false
}

// mergedPath is the first path the format knows of, a route example's canonical path or a path case, on which its virtual adapter merges
// its members' documents; "" when it merges none, so that check 5 has nothing to run over and may be skipped: a virtual class that walks its
// members itself and serves each path from one of them (formats/ollama.md R-OLL-015) has no merge to check.
func (r *run) mergedPath() string {
	va := r.f.Virtual()
	if va == nil {
		return ""
	}
	var paths []string
	for _, rt := range r.f.Routes() {
		for _, ex := range rt.Examples {
			if p, ok, mapped := r.storedPath(ex); !mapped {
				paths = append(paths, ex)
			} else if ok {
				paths = append(paths, p)
			}
		}
	}
	for _, c := range r.fx.Paths {
		paths = append(paths, c.Path)
	}
	for _, p := range paths {
		if va.Strategy(formats.Path{Path: p}) == formats.Merge {
			return p
		}
	}
	return ""
}

func (r *run) hasWriteRoutes() bool {
	for _, rt := range r.f.Routes() {
		switch rt.Kind {
		case formats.Upload, formats.Delete, formats.Admin:
			return true
		}
	}
	return false
}

// documentRewrite is part of check 10: a format that states its documents' paths as rewrite rules (formats.DocumentRewriter, Q-API-165)
// gives every sample name the path PackageDocumentPath gives it, and none where it gives none.
func (r *run) documentRewrite(name, want string, has bool) {
	d := formats.CapabilitiesOf(r.f).DocumentRewriter
	if d == nil {
		return
	}
	got, ok := rowfilter.Repo{Document: d.PackageDocumentRewrite()}.DocumentPath(name)
	if ok != has || got != want {
		r.failf("the rewrite of the document path gives %q (%v) for %q, PackageDocumentPath %q (%v)", got, ok, name, want, has)
	}
	if r.d.LowerCasePaths && got != strings.ToLower(got) {
		// The statement compares a document's path as it is, where the decision point folds the paths of such a format (Q-AUTHZ-254).
		r.failf("the document path %q of %q is not in lower case, and the format's paths are", got, name)
	}
}

// namePattern holds the format to one fold for names and patterns (R-AUTHZ-005): the first half of a spelling with "**" behind it, folded
// as the decision point and the routing rules fold a pattern (as written where the format does not take it, npm), matches the normalized
// name. A pattern that keeps the case its names lose matches nothing, and an exclude list, a claim or a pin then fails open (Q-ANS-250).
func (r *run) namePattern(spelling, norm string) {
	half := []rune(spelling)
	written := string(half[:(len(half)+1)/2]) + "**"
	folded := written
	if n, ok := r.d.Names.Normalize(written); ok {
		folded = n
	}
	p, err := repository.CompilePattern(repository.SubjectName, folded)
	if err != nil {
		r.failf("the pattern %q, folded to %q, does not compile: %v", written, folded, err)
		return
	}
	if !p.Match(norm) {
		r.failf("the pattern %q is folded to %q and does not match the name %q, which %q is folded to", written, folded, norm, spelling)
	}
}

// nameFold holds the format's fold of names (catalog.NameFold) to what package ownership needs of it: a name has a key, the key is its own
// key, a * stays and, unless the fold is exact, each character of the name is one of the key, so a pattern's key covers the spellings of
// the names it covers and no other name.
func (r *run) nameFold(n string) {
	if r.d.Fold == nil {
		return
	}
	key := r.d.Fold.Key
	k := key(n)
	switch {
	case k == "" || key(k) != k:
		r.failf("the fold of %q is %q, whose fold is %q", n, k, key(k))
	case key(n+"*") != k+"*":
		r.failf("the fold of the pattern %q is %q", n+"*", key(n+"*"))
	}
	if r.d.Fold.Exact {
		return
	}
	if utf8.RuneCountInString(k) != utf8.RuneCountInString(n) {
		r.failf("the fold %q of %q drops or adds characters and is not exact", k, n)
	}
	for i := range n {
		if !strings.HasPrefix(k, key(n[:i])) {
			r.failf("the fold of the prefix %q of %q is no prefix of its fold %q", n[:i], n, k)
			return
		}
	}
}

// names is check 10: the document path of every sample name is a GET route, the
// spellings of one name lead to one path, a pattern written in any of them
// matches the name, and the fold of names keeps its rules (nameFold).
func (r *run) names() {
	if !r.d.PackageNames {
		r.failf("the format has no package names and the check is not skipped")
		return
	}
	if len(r.fx.Names) == 0 {
		r.failf("the fixture has no sample package names")
		return
	}
	for _, nc := range r.fx.Names {
		var norm, esc string
		for i, sp := range nc.Spellings {
			n, ok := r.d.Names.Normalize(sp)
			if !ok {
				r.failf("the sample name %q is no package name of the format", sp)
				continue
			}
			if again, _ := r.d.Names.Normalize(n); again != n {
				// A listing's statement compares the stored name with patterns folded once (Q-API-165): a normalized name normalizes to itself.
				r.failf("the normalized name %q of %q normalizes to %q", n, sp, again)
			}
			r.nameFold(n)
			r.namePattern(sp, n)
			p, ok := r.f.PackageDocumentPath(n)
			r.documentRewrite(n, p.Path, ok && p.Path != "")
			// A format that says its packages have no document (catalog.Facts.NoPackageDocument, an APT archive) answers ok false
			// for every name, and the names are held to their normalization alone; the decision point then decides a package on
			// the paths of its files (R-REPO-003, Q-REPO-270), and the writers refuse a path pattern that restricts (Q-AUTHZ-343).
			if r.d.NoPackageDocument != "" {
				if ok {
					r.failf("PackageDocumentPath(%q) answers %q and the format says its packages have no document (%s)", n, p.Path, r.d.NoPackageDocument)
				}
				if i > 0 && n != norm {
					r.failf("the spellings %q and %q are given as one name and normalize to %q and %q", nc.Spellings[0], sp, norm, n)
				}
				norm = n
				continue
			}
			if !ok {
				r.failf("PackageDocumentPath(%q) answers no path for a format with package names", n)
				continue
			}
			e := EscapePath(p)
			if r.fx.Protocol != nil {
				e = r.fx.Protocol(e)
			}
			rt, _, err := r.f.Match(http.MethodGet, e)
			switch {
			case err != nil:
				r.failf("the document path %q of %q does not match a route: %v", e, n, err)
			case rt.Method != http.MethodGet:
				r.failf("the document path %q of %q matches route %q, which is not a GET route", e, n, rt.Name)
			}
			if i == 0 {
				norm, esc = n, e
				continue
			}
			if n != norm {
				r.failf("the spellings %q and %q are given as one name and normalize to %q and %q", nc.Spellings[0], sp, norm, n)
			} else if e != esc {
				r.failf("the spellings %q and %q of one name lead to two paths: %q and %q", nc.Spellings[0], sp, esc, e)
			}
		}
		if len(nc.Spellings) == 0 {
			r.failf("a name case has no spellings")
		}
	}
}
