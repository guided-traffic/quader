package formattest

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
)

// CheckExposedDocuments is check 35 (endpoints.md R-EP-018, H-295): a format whose exposure adapter narrows versions filters every document
// a client reads to learn a package's versions by the endpoint's view, on the local, the remote and the virtual class. The core calls no
// filter (Q-ARCH-257): a document handler that forgets the format's own filter names a version the endpoint hides. The check serves each
// document on an endpoint whose rules hide one version of the package (hidingRules), under which the Host decides every target with the
// decision point's code and builds the format's view (Host.SetEndpoint, Q-ARCH-1359), and once on an endpoint without rules: with the rule,
// the answer is 200 and names no hidden version, and every other version it named without the rule it still names; for a format whose
// document names its versions in a file it links to, the text is what a client reads by following the link (ExposureFixture.Reach). The
// local documents are the Exposure fixture's (ExposureFixture.Documents) over the View fixture's seed and the Exposure fixture's
// (ExposureFixture.Seed), the remote ones the Delivery fixture's documents and listings over its upstream, the version Refused hidden,
// besides the Exposure fixture's own remote case (ExposureFixture.Remote), and the virtual ones the merged documents of the Merge fixture's
// cases that name a Hidden version, on a virtual repository whose resolver answers the case's merge and whose members are the case's
// (H-295), or the Exposure fixture's own virtual case for a format that builds its virtual documents itself (ExposureFixture.Virtual). A
// format whose adapter narrows no versions passes with no documents, as check 29 passes it with no fixture. In process, bytes,
// milliseconds.
const CheckExposedDocuments Check = 35

// exposedEndpoint is the name of the kit's endpoint with rules, and its fingerprint.
const exposedEndpoint = "kit-exposure"

// hidingRules are the rules of an endpoint that hide one version of a package and expose everything else, as an administrator writes
// them (R-EP-012): one rule exposes the package without the version, in the form the API takes (Q-EP-69), and one every
// other package. Without a package, one rule hides the version in every package: a merged document's package is the format's name of
// it. The Host decides with them as the decision point does and builds the view the format filters with from them.
func hidingRules(pkg, hidden string) []authz.ExposureRuleInput {
	versions := authz.VersionLists{Exclude: []string{hidden}}
	if pkg == "" {
		return []authz.ExposureRuleInput{{Name: "hide-version", Enabled: true, Versions: versions, Prereleases: true}}
	}
	return []authz.ExposureRuleInput{
		{Name: "hide-version", Enabled: true, Packages: authz.PatternLists{Include: []string{pkg}}, Versions: versions, Prereleases: true},
		{Name: "others", Enabled: true, Packages: authz.PatternLists{Exclude: []string{pkg}}, Prereleases: true},
	}
}

// ruleVersion is the version in the form in which an exposure rule names it.
func (r *run) ruleVersion(v string) string {
	if c := formats.CatalogEntry(r.f).RuleVersions(); c != nil {
		if out, ok := c.Canonical(v); ok {
			return out
		}
	}
	return v
}

// exposedDocuments is check 35.
func (r *run) exposedDocuments() {
	x := r.f.Exposure()
	if x == nil || !x.Dimensions().Versions {
		if fx := r.fx.Exposure; fx != nil && (len(fx.Documents) > 0 || fx.Hidden != "" || fx.Remote != nil || fx.Virtual != nil) {
			r.failf("the Exposure fixture names documents and the format's exposure adapter narrows no versions: drop them, or declare Versions")
		}
		if m := r.fx.Merge; m != nil && slices.ContainsFunc(m.Cases, func(c MergeCase) bool { return c.Hidden != "" }) {
			r.failf("a case of the Merge fixture names a Hidden version and the format's exposure adapter narrows no versions: drop it, or " +
				"declare Versions")
		}
		return
	}
	r.exposedLocal()
	r.exposedRemote()
	r.exposedVirtual()
}

// exposedOthers are the versions besides hidden, for a fixture whose versions are all: hidden must be one of them and part of no other,
// since the check reads a document's body for it as text. what names the fixture in a failure.
func (r *run) exposedOthers(what string, all []string, hidden string) ([]string, bool) {
	others := make([]string, 0, len(all))
	for _, ver := range all {
		switch {
		case ver == hidden:
		case strings.Contains(ver, hidden):
			r.failf("%s: the Hidden %q is part of the version %q: the check reads a document's body for it as text", what, hidden, ver)
			return nil, false
		default:
			others = append(others, ver)
		}
	}
	if len(others) == len(all) {
		r.failf("%s: the Hidden %q is no version of %v", what, hidden, all)
		return nil, false
	}
	return others, true
}

// exposedLocal is check 35 over the local class: the View fixture's package seeded, the Exposure fixture's documents served with the
// version Hidden hidden.
func (r *run) exposedLocal() {
	if !r.supports(formats.Local) {
		return
	}
	fx, v := r.fx.Exposure, r.fx.View
	switch {
	case fx == nil || len(fx.Documents) == 0 || fx.Hidden == "":
		r.failf("the format's exposure rules narrow versions and the Exposure fixture names no Documents and no Hidden version: check 35 " +
			"cannot hold the local class's documents to the endpoint's view")
		return
	case v == nil || v.Seed == nil:
		r.failf("check 35 seeds the View fixture's package and the fixture has no View with a Seed")
		return
	}
	others, ok := r.exposedOthers("the Exposure fixture over the View fixture's versions", v.Versions, fx.Hidden)
	if !ok {
		return
	}
	seed := v.Seed
	if fx.Seed != nil {
		seed = func(h *Host) error {
			if err := v.Seed(h); err != nil {
				return err
			}
			return fx.Seed(h)
		}
	}
	set := exposedSet{class: formats.Local, pkg: v.Package, hidden: fx.Hidden, others: others, seed: seed}
	r.exposedSet(set, fx.Documents)
}

// exposedRemote is check 35 over the remote class: the Delivery fixture's upstream, its documents and listings served with the version
// Refused hidden, and the Exposure fixture's own remote case. A format whose documents the fixture says it has none of (NoLists) has
// nothing to hold.
func (r *run) exposedRemote() {
	r.exposedOwnRemote()
	fx := r.fx.Delivery
	if r.f.Remote() == nil || fx == nil || fx.Remote == nil || fx.Package == "" || fx.Refused == "" {
		return // a format with the class remote and no such fixture fails check 23
	}
	docs := append(append([]string(nil), fx.Documents...), fx.Listings...)
	if len(docs) == 0 {
		return
	}
	set := exposedSet{
		class: formats.Remote, pkg: fx.Package, hidden: fx.Refused, others: []string{fx.Kept}, seed: fx.Seed,
		edit: func(o *HostOptions) { o.RemoteURL, o.Remote = fx.Upstream, fx.Remote() },
	}
	r.exposedSet(set, docs)
}

// exposedOwnRemote is the Exposure fixture's remote case of check 35: its documents over its upstream, with its Hidden version hidden.
func (r *run) exposedOwnRemote() {
	if r.fx.Exposure == nil || r.fx.Exposure.Remote == nil {
		return
	}
	x := r.fx.Exposure.Remote
	switch {
	case r.f.Remote() == nil:
		r.failf("the Exposure fixture names a remote case and the format has no remote adapter")
		return
	case x.Remote == nil || x.Package == "" || len(x.Documents) == 0 || x.Hidden == "":
		r.failf("the Exposure fixture's remote case names no Remote, Package, Documents or Hidden version")
		return
	}
	others, ok := r.exposedOthers("the Exposure fixture's remote case", x.Versions, x.Hidden)
	if !ok {
		return
	}
	set := exposedSet{
		class: formats.Remote, pkg: x.Package, hidden: x.Hidden, others: others, seed: x.Seed,
		edit: func(o *HostOptions) { o.RemoteURL, o.Remote = x.Upstream, x.Remote() },
	}
	r.exposedSet(set, x.Documents)
}

// exposedVirtual is check 35 over the virtual class: each case of the Merge fixture that names a Hidden version, its merged document and
// the case's further Documents of the same merge served on a virtual repository whose resolver answers the case's merge as the core's merged-metadata cache does and plans the case's
// parts as the members (plannedMerge), whose members are those the parts name (withMembers) and whose store holds what the case's Seed
// stores, with that version hidden in every package. The versions the case's parts list are its versions. A format that narrows versions
// and has the class virtual names a Hidden version on one case at least.
func (r *run) exposedVirtual() {
	va := r.f.Virtual()
	if va == nil || !r.supports(formats.Virtual) {
		return
	}
	if x := r.fx.Exposure; x != nil && x.Virtual != nil {
		r.exposedOwnVirtual(x.Virtual)
		return
	}
	fx := r.fx.Merge
	if fx == nil || !slices.ContainsFunc(fx.Cases, func(c MergeCase) bool { return c.Hidden != "" }) {
		r.failf("the format's exposure rules narrow versions and no case of the Merge fixture names a Hidden version and the Exposure " +
			"fixture has no Virtual case: check 35 cannot hold the virtual class's documents to the endpoint's view (H-295)")
		return
	}
	for _, mc := range fx.Cases {
		if mc.Hidden == "" {
			continue
		}
		var all []string
		for _, p := range mc.Parts {
			all = append(all, fx.Versions(p.Doc)...)
		}
		slices.Sort(all)
		others, ok := r.exposedOthers(fmt.Sprintf("merge case %q", mc.Name), slices.Compact(all), mc.Hidden)
		if !ok {
			continue
		}
		set := exposedSet{
			class: formats.Virtual, hidden: mc.Hidden, others: others, seed: mc.Seed,
			edit: func(o *HostOptions) {
				o.Resolver = plannedMerge{mergeResolver{va: va, parts: mc.Parts}}
				r.withMembers(o, mc.Parts)
			},
		}
		r.exposedSet(set, append([]string{orPath(mc.Request, mc.Path)}, mc.Documents...))
	}
}

// exposedOwnVirtual is the Exposure fixture's virtual case of check 35: a virtual repository whose documents the format builds itself,
// its documents served with its Hidden version hidden.
func (r *run) exposedOwnVirtual(x *ExposedVirtual) {
	if x.Seed == nil || x.Package == "" || len(x.Documents) == 0 || x.Hidden == "" {
		r.failf("the Exposure fixture's virtual case names no Seed, Package, Documents or Hidden version")
		return
	}
	others, ok := r.exposedOthers("the Exposure fixture's virtual case", x.Versions, x.Hidden)
	if !ok {
		return
	}
	r.exposedSet(exposedSet{class: formats.Virtual, pkg: x.Package, hidden: x.Hidden, others: others, seed: x.Seed, edit: x.Edit}, x.Documents)
}

// exposedSet is one class of check 35: its package ("" for every package), the version the endpoint hides and the others, and how a Host
// of the class is made.
type exposedSet struct {
	class  formats.Class
	pkg    string
	hidden string
	others []string
	seed   func(h *Host) error
	edit   func(o *HostOptions)
}

// exposedSet serves each document of the set without and with the endpoint's rule. At least one document must name the hidden version
// without the rule, so that the check holds a filter to something.
func (r *run) exposedSet(s exposedSet, docs []string) {
	held := false
	for _, p := range docs {
		open, before, ok := r.exposedServe(s, p, false)
		if !ok {
			continue
		}
		if open.Code != http.StatusOK {
			r.failf("the %s document %s answered %d on an endpoint without rules, want 200: %s", s.class, p, open.Code, snippet(open.Body.String()))
			continue
		}
		ruled, body, ok := r.exposedServe(s, p, true)
		if !ok {
			continue
		}
		held = held || strings.Contains(before, s.hidden)
		switch {
		case ruled.Code != http.StatusOK:
			r.failf("the %s document %s answered %d on an endpoint whose rule hides %s, want 200 with the other versions: %s", s.class, p,
				ruled.Code, s.what(), snippet(ruled.Body.String()))
			continue
		case strings.Contains(body, s.hidden):
			r.failf("the %s document %s names %s on an endpoint whose rule hides %s: its handler serves the document without the "+
				"format's filter over the endpoint's view (R-EP-018, H-295): %s", s.class, p, s.hidden, s.what(), snippet(body))
		}
		for _, v := range s.others {
			if strings.Contains(before, v) && !strings.Contains(body, v) {
				r.failf("the %s document %s names %s without rules and not on an endpoint whose rule hides only %s: the filter hides more "+
					"than the rule", s.class, p, v, s.hidden)
			}
		}
	}
	if !held {
		r.failf("no %s document of the fixture (%s) names %s on an endpoint without rules, so check 35 held no filter to anything: name "+
			"a document that lists the package's versions", s.class, strings.Join(docs, ", "), s.what())
	}
}

// what names the hidden version in a failure: of the set's package, or of every package.
func (s exposedSet) what() string {
	if s.pkg == "" {
		return s.hidden
	}
	return s.pkg + " " + s.hidden
}

// exposedServe serves a GET of the document on a fresh Host of the set's class, seeded, on the kit's endpoint with the rule or on the
// fixture's own, and reads the text a client learns of the versions from it (ExposureFixture.Reach) when it answers 200.
func (r *run) exposedServe(s exposedSet, p string, rule bool) (*Response, string, bool) {
	h := r.hostWith(s.class, s.edit)
	if s.seed != nil {
		if err := s.seed(h); err != nil {
			r.failf("check 35: the seed of the %s repository fails: %v", s.class, err)
			return nil, "", false
		}
	}
	if rule { // after the seed, whose writes are no reads of the endpoint
		e := h.opts.Endpoint
		e.Name, e.Rules, e.ExposureFingerprint = exposedEndpoint, true, exposedEndpoint
		if err := h.SetEndpoint(e, hidingRules(s.pkg, r.ruleVersion(s.hidden))...); err != nil {
			r.failf("check 35: the %s repository's endpoint does not take the rules that hide %s: %v", s.class, s.what(), err)
			return nil, "", false
		}
	}
	get := func(path string) (*Response, error) {
		return h.Serve(context.Background(), http.MethodGet, path, nil, false)
	}
	resp, err := get(p)
	if err != nil {
		r.failf("the %s document %s matches no route: %v", s.class, p, err)
		return nil, "", false
	}
	text := documentText(resp)
	if x := r.fx.Exposure; x != nil && x.Reach != nil && resp.Code == http.StatusOK {
		if text, err = x.Reach(p, resp.Body.Bytes(), get); err != nil {
			r.failf("the %s document %s answered 200 and a client cannot read what it names (Reach): %v", s.class, p, err)
			return nil, "", false
		}
	}
	return resp, text, true
}

// plannedMerge is the resolver of check 35's virtual Host: the case's merge as mergeResolver answers it, and a plan that admits the
// members the case's parts name, in their order, each a member the caller may fill, as the virtual engine plans a caller who reads every
// member (R-REPO-019 steps 1 to 5). A read that walks its members itself (OCI's tags list) reads them from the Host.
type plannedMerge struct{ mergeResolver }

// Plan implements formats.Resolver.
func (m plannedMerge) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	parts := slices.SortedFunc(slices.Values(m.parts), func(a, b formats.MemberDocument) int { return cmp.Compare(a.Position, b.Position) })
	plan := &formats.VirtualPlan{Admitted: true}
	for _, p := range parts {
		plan.Members = append(plan.Members, formats.PlannedMember{
			Member: p.Member, Tier: p.Tier, Position: p.Position, MayFill: p.Tier != formats.TierLocal,
		})
	}
	return plan, nil
}
