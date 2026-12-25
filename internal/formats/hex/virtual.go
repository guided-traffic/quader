package hex

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The class virtual (R-HEX-019, R-HEX-020): one Hex repository over its members, which it signs with a key of its own. The core resolves
// no path of a format route; the handlers merge the members' rows at each request (Q-HEX-100), as a local's Package is rendered at each.
//
//	packages/<name>      ─▶ the name's plan (patterns, pins, claims, the caller's read of each member)
//	                        ─▶ each member's releases: a local's rows; a remote's upstream Package, checked as the remote's own reader
//	                           checks it, less what its delivery rules hold back
//	                        ─▶ each version from the first member that holds it: locals, then what remotes store, then what they list
//	tarballs, docs       ─▶ the member that release comes from, by its own handler, and no other member
//	names, versions      ─▶ the same choice over what the members hold (Q-HEX-24)
//	api/packages/<name>  ─▶ the same choice over what the members hold, described by the member each release comes from
//	a write              ─▶ writeTarget: the deploy target

// resolvedFromHeader names the member that served a file (R-REPO-019); an endpoint with exposure rules sends none (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// statusPartial is the Cache-Status of a Package a remote member was left out of (R-REPO-020).
const statusPartial = "quader; detail=partial"

// virtualFacts are the descriptor's rows of the class virtual (R-HEX-001): the class; priority members, pins and claims are the format's.
func virtualFacts(d *formats.Descriptor) { d.Classes = append(d.Classes, formats.Virtual) }

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter is what the format contributes to the core's virtual resolution, which walks a file below /files/ alone: no path is
// merged there (Strategy), so Merge and LocalDocument are never asked.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: no path is merged by the core.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: no path is merged by the core.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errNoCoreMerge()
}

// LocalDocument is never asked: the merged-metadata cache keeps no Hex document.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, errNoCoreMerge()
}

// ArtifactPrefix: a name's tarballs are not below one prefix per package.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

func errNoCoreMerge() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The Hex format merges a virtual repository's members in its own handlers, not in the core.")
}

// vmember is a member of a virtual repository's plan with the request made for it.
type vmember struct {
	pm  formats.PlannedMember
	mrq *formats.Request
}

func (m *vmember) local() bool { return m.pm.Tier == formats.TierLocal }

// virtualMembers are the members that take part in the request for a path, in the resolution order (R-REPO-019 steps 1 to 5).
func (f *Format) virtualMembers(ctx context.Context, rq *formats.Request, path string) (*formats.VirtualPlan, []*vmember, error) {
	p := formats.Path{Path: path}
	plan, err := rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
	if err != nil || !plan.Admitted {
		return plan, nil, err
	}
	requests := map[qname.Repo]*formats.Request{}
	for _, m := range rq.Repo.Members() {
		if requests[m.Name], err = rq.Member(&m); err != nil {
			return nil, nil, err
		}
	}
	out := make([]*vmember, 0, len(plan.Members))
	for _, pm := range plan.Members {
		if mrq := requests[pm.Member.Name]; mrq != nil {
			out = append(out, &vmember{pm: pm, mrq: mrq})
		}
	}
	return plan, out, nil
}

// offer is a release a member holds or lists, by which it takes part in the choice of its version's member.
type offer[T any] struct {
	release
	from *vmember
	// held says that the member stores the tarball; withheld that it does and the malware gate serves it to nobody: the version is then
	// served from no other member (R-REPO-019 step 7), as the member's own answer ends the walk.
	held, withheld bool
	row            T
}

// rank is the tier of R-REPO-019 step 6 the member serves the release's tarball in: a local's, a remote's stored one, one its upstream has.
func (o *offer[T]) rank() int {
	switch {
	case o.from.local():
		return 0
	case o.held:
		return 1
	}
	return 2
}

func (o *offer[T]) before(b *offer[T]) bool {
	return cmp.Or(cmp.Compare(o.rank(), b.rank()), cmp.Compare(o.from.pm.Position, b.from.pm.Position)) < 0
}

// choose takes each release from the first member that offers it, so that the entry a client reads and the tarball it downloads come from
// one member (R-REPO-020): by name and in Elixir's order.
func choose[T any](offers []offer[T]) []offer[T] {
	best := make(map[release]int, len(offers))
	for i := range offers {
		if j, ok := best[offers[i].release]; !ok || offers[i].before(&offers[j]) {
			best[offers[i].release] = i
		}
	}
	type keyed struct {
		order []byte
		at    int
	}
	ks := make([]keyed, 0, len(best))
	for r, i := range best {
		k := keyed{at: i}
		if v, err := hexver.Parse(r.version); err == nil {
			k.order = hexver.Precedence(v)
		}
		ks = append(ks, k)
	}
	slices.SortFunc(ks, func(a, b keyed) int {
		x, y := &offers[a.at], &offers[b.at]
		return cmp.Or(cmp.Compare(x.name, y.name), slices.Compare(a.order, b.order), cmp.Compare(x.version, y.version))
	})
	out := make([]offer[T], len(ks))
	for i, k := range ks {
		out[i] = offers[k.at]
	}
	return out
}

// shown are the chosen releases the caller may read: in the virtual repository and in the member each comes from. It runs after the choice,
// so that a permission that hides a release of one member lets no other member's release of the version in.
func shown[T any](ctx context.Context, rq *formats.Request, chosen []offer[T]) ([]offer[T], error) {
	keys := make([]release, len(chosen))
	of := map[*vmember][]int{}
	for i, o := range chosen {
		keys[i] = o.release
		of[o.from] = append(of[o.from], i)
	}
	keep, err := readable(ctx, rq, keys, false)
	if err != nil {
		return nil, err
	}
	for m, at := range of {
		all, err := readsAll(ctx, m.mrq)
		if err != nil {
			return nil, err
		}
		mine := make([]release, len(at))
		for j, i := range at {
			mine[j] = keys[i]
		}
		ok, err := readable(ctx, m.mrq, mine, all)
		if err != nil {
			return nil, err
		}
		for j, i := range at {
			keep[i] = keep[i] && ok[j]
		}
	}
	out := make([]offer[T], 0, len(chosen))
	for i, o := range chosen {
		if keep[i] {
			out = append(out, o)
		}
	}
	return out, nil
}

// withheld are the releases of names the members store and the malware gate withholds, as offers without a row.
func withheld[T any](ctx context.Context, st Store, ms []*vmember, names []string) ([]offer[T], error) {
	ids := make([]int64, len(ms))
	for i, m := range ms {
		ids[i] = m.pm.Member.ID
	}
	ws, err := st.Withheld(ctx, ids, names)
	if err != nil {
		return nil, err
	}
	var out []offer[T]
	for _, w := range ws {
		o := offer[T]{release: release{name: w.Name, version: w.Version}, from: ms[slices.Index(ids, w.RepoID)], held: true, withheld: true}
		if delivers(o.from, o.release) {
			out = append(out, o)
		}
	}
	return out, nil
}

// delivers reports whether the member's delivery rules let a release through: one they hold back is another member's to serve
// (remote-curation.md R-CUR-004).
func delivers(m *vmember, r release) bool {
	view := formats.DeliveryView(m.mrq)
	return view == nil || view.Version(r.name, r.version)
}

// vpackage is a package as a virtual repository resolves it for a request.
type vpackage struct {
	plan     *formats.VirtualPlan
	members  []*vmember
	releases []offer[rows.Served]
	// unknown are the fields of a Package Quader does not know, by the remote member whose upstream wrote them.
	unknown map[*vmember][]byte
	// failure is the first failure of a remote member, which is left out with what it stores still listed; refusal the first refusal of a
	// member's delivery rules (R-REPO-019 step 7).
	failure, refusal error
}

// virtualPackage chooses the member of each release of a package. heldOnly asks no upstream: the releases the members store.
func (f *Format) virtualPackage(ctx context.Context, rq *formats.Request, name string, heldOnly bool) (*vpackage, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	p := &vpackage{unknown: map[*vmember][]byte{}}
	if p.plan, p.members, err = f.virtualMembers(ctx, rq, PackagePath(name)); err != nil {
		return nil, err
	}
	var offers []offer[rows.Served]
	for _, m := range p.members {
		if err := formats.Undelivered(m.mrq, name, "", rules.KindDocument); err != nil {
			p.refusal = cmp.Or(p.refusal, err)
			continue
		}
		rs, err := p.read(ctx, st, m, name, heldOnly)
		if err != nil {
			return nil, err
		}
		before := len(offers)
		for _, r := range rs {
			o := offer[rows.Served]{release: release{name: name, version: r.Version}, from: m, held: r.Held, row: r}
			if delivers(m, o.release) {
				offers = append(offers, o)
			}
		}
		if set := formats.MemberDelivery(rq, m.pm.Member); set != nil && len(rs) > 0 && len(offers) == before {
			p.refusal = cmp.Or(p.refusal, set.Refusal(rq, name)) // the rules hold back every release the member has
		}
	}
	held, err := withheld[rows.Served](ctx, st, p.members, []string{name})
	if err != nil {
		return nil, err
	}
	p.releases = choose(append(offers, held...))
	return p, nil
}

// read is what a member offers of a package: a local's releases; what a remote lists by its own reader, its upstream's Package read under
// its period and checked (R-HEX-016); and what a remote stores alone where no upstream is to be asked, for a caller who may not fill it
// (R-AUTHZ-008) and for one whose upstream failed, which is kept as the failure.
func (p *vpackage) read(ctx context.Context, st Store, m *vmember, name string, heldOnly bool) ([]rows.Served, error) {
	if !m.local() && m.pm.MayFill && !heldOnly {
		l, err := remoteListing(ctx, m.mrq, nil, name)
		switch {
		case err == nil:
			p.unknown[m] = l.unknown
			return l.releases, nil
		case ctx.Err() != nil, !errs.IsMemberFailure(err) && !errs.IsMemberMiss(err):
			return nil, err
		case errs.IsMemberFailure(err):
			p.failure = cmp.Or(p.failure, err)
			observability.LoggerFrom(ctx).Warn("a remote member was left out of a virtual repository's Hex package",
				"repository", m.pm.Member.Name.String(), "package", name, "cause", err.Error())
		}
	}
	return st.PackageReleases(ctx, m.pm.Member.ID, name)
}

// missing is the answer when no member serves what is asked for (R-REPO-019 step 7): the first failure of a member, since "not found"
// would be a false statement, then the first refusal of a member's rules, then the format's not found.
func (p *vpackage) missing(rq *formats.Request, gone error) error {
	if p.failure != nil {
		return asAddressed(rq, p.failure)
	}
	return cmp.Or(asAddressed(rq, p.refusal), p.plan.Unknown(gone))
}

// asAddressed words a member's answer as the addressed repository's on an endpoint with exposure rules (R-EP-018), keeping its kind, code,
// Retry-After and headers.
func asAddressed(rq *formats.Request, err error) error {
	e, ok := errs.As(err)
	switch {
	case !rq.Endpoint.Rules || !ok:
		return err
	case e.Kind == errs.NotFound:
		return notServed("file")
	}
	out := errs.E(e.Kind, e.Code, rq.Repo.Name.String()+" could not answer the request.", errs.WithCause(err), errs.WithRetryAfter(e.RetryAfter))
	out.Headers = maps.Clone(e.Headers)
	return out
}

// handleVirtualPackage is GET and HEAD of packages/<name> of a virtual repository (R-HEX-019): the union by version of the members,
// signed with the virtual repository's key. A Package a remote member was left out of says so in Cache-Status.
func (f *Format) handleVirtualPackage(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := parsePath(rq.Path.Path).name
	target := formats.Target{Package: name, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	p, err := f.virtualPackage(ctx, rq, name, false)
	if err != nil {
		return err
	}
	served, err := shown(ctx, rq, listedOnly(p.releases))
	if err != nil {
		return err
	}
	if len(served) == 0 {
		return p.missing(rq, notServed("release of "+short(name)+" the caller may read"))
	}
	msg := p.message(name, served)
	if err := f.advise(ctx, rq, &msg); err != nil {
		return err
	}
	if p.failure != nil {
		w.Header().Set("Cache-Status", statusPartial)
	}
	return f.writeSigned(ctx, rq, w, PackagePath(name), msg.Marshal())
}

// message is the Package of the releases served. The fields Quader does not know are the first contributing remote member's (Q-HEX-102).
func (p *vpackage) message(name string, served []offer[rows.Served]) (msg registry.Package) {
	msg = registry.Package{Name: name, Repository: repoName}
	contributes := map[*vmember]bool{}
	for _, o := range served {
		msg.Releases = append(msg.Releases, releaseOf(o.row))
		contributes[o.from] = true
	}
	for _, m := range p.members {
		if contributes[m] && len(p.unknown[m]) > 0 {
			msg.Unknown = p.unknown[m]
			break
		}
	}
	return msg
}

// listedOnly are the releases a registry resource names: those no malware gate withholds.
func listedOnly[T any](chosen []offer[T]) []offer[T] {
	return slices.DeleteFunc(slices.Clone(chosen), func(o offer[T]) bool { return o.withheld })
}

// handleVirtualFile is GET and HEAD of a tarball and of a documentation of a virtual repository (R-HEX-019): from the member the release
// comes from, as that member answers it, and from no other, so that the checksum of the tarball is the one packages/<name> names and a
// documentation is its release's. No upstream is asked for a release a member stores.
func (f *Format) handleVirtualFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	l := parsePath(rq.Path.Path)
	target := formats.Target{Package: l.name, Version: l.version, Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	gone := notServed("release " + short(l.version) + " of " + short(l.name))
	from, p, err := f.memberOf(ctx, rq, l.name, l.version)
	if err != nil {
		return err
	}
	if from == nil {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		for _, m := range p.members {
			p.refusal = cmp.Or(p.refusal, formats.Undelivered(m.mrq, l.name, l.version, rules.KindArtifact))
		}
		return p.missing(rq, gone)
	}
	source, err := memberSource(ctx, from, rq.Path)
	if err != nil {
		return asAddressed(rq, err)
	}
	if source == formats.ResolvedUpstream && !from.pm.MayFill {
		rq.Host.Resolver().Resolved(rq, formats.ResolvedNone)
		return gone // a documentation the remote does not store, asked by a caller who may not fetch it (R-AUTHZ-008)
	}
	if !rq.Endpoint.Rules {
		w.Header().Set(resolvedFromHeader, from.pm.Member.Name.String())
	}
	if err := f.memberFile(ctx, from, l.kind, w); err != nil {
		w.Header().Del(resolvedFromHeader)
		return asAddressed(rq, err)
	}
	rq.Host.Resolver().Resolved(rq, source)
	return nil
}

// memberSource is the tier a member serves a file in: a remote's cache for what it stores, its upstream for the rest, a file whose stored
// copy is lost and that the remote fetches again included.
func memberSource(ctx context.Context, m *vmember, p formats.Path) (formats.ResolutionSource, error) {
	if m.local() {
		return formats.ResolvedLocal, nil
	}
	_, stored, err := m.mrq.Host.Remote().Cached(ctx, m.mrq, p)
	switch {
	case errs.ContentLost(err) && m.pm.MayFill:
		return formats.ResolvedUpstream, nil
	case err != nil:
		return "", err
	case stored:
		return formats.ResolvedCache, nil
	}
	return formats.ResolvedUpstream, nil
}

// memberOf is the member a release comes from, nil for a release no member serves; what the members store is asked first.
func (f *Format) memberOf(ctx context.Context, rq *formats.Request, name, version string) (*vmember, *vpackage, error) {
	var p *vpackage
	for _, heldOnly := range [...]bool{true, false} {
		var err error
		if p, err = f.virtualPackage(ctx, rq, name, heldOnly); err != nil {
			return nil, nil, err
		}
		if i := slices.IndexFunc(p.releases, func(o offer[rows.Served]) bool { return o.version == version }); i >= 0 {
			return p.releases[i].from, p, nil
		}
	}
	return nil, p, nil
}

// memberFile answers a tarball or a documentation as the member itself does.
func (f *Format) memberFile(ctx context.Context, m *vmember, kind pathKind, w http.ResponseWriter) error {
	switch {
	case !m.local():
		return f.handleRemoteFile(ctx, m.mrq, w)
	case kind == kindDocs:
		return f.handleDocs(ctx, m.mrq, w)
	}
	return f.handleTarball(ctx, m.mrq, w)
}

// nameGate decides once per member and name whether the member takes part in the name as in its packages/<name>: the claims, pins and
// patterns, and the caller's read of the name there (R-REPO-019 steps 2 to 4).
type nameGate struct {
	rq    *formats.Request
	scope formats.ReadScope
	asked map[nameAsked]bool
}

type nameAsked struct {
	member int64
	name   string
}

func (g *nameGate) admits(ctx context.Context, m *vmember, name string) (bool, error) {
	k := nameAsked{m.pm.Member.ID, name}
	if ok, seen := g.asked[k]; seen {
		return ok, nil
	}
	away, err := searchguard.KeepsPackage(ctx, g.rq, m.pm.Member, name)
	if err != nil {
		return false, err
	}
	shape := g.scope.Shape(m.pm.Member.Name)
	ok := !away && (shape == formats.ReadAll || shape == formats.ReadRows && g.scope.MayRead(m.pm.Member.Name, name, ""))
	g.asked[k] = ok
	return ok, nil
}

// virtualListed are the releases of names and versions of a virtual repository (R-HEX-019): what the members hold of each package, a name
// from the members its packages/<name> would ask, each release from the first of them.
func (f *Format) virtualListed(ctx context.Context, rq *formats.Request) ([]rows.Listed, error) {
	if _, err := readAccess(ctx, rq); err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	_, ms, err := f.virtualMembers(ctx, rq, rq.Path.Path)
	if err != nil {
		return nil, err
	}
	refs := make([]qname.Repo, len(ms))
	for i, m := range ms {
		refs[i] = m.pm.Member.Name
	}
	gate := &nameGate{rq: rq, asked: map[nameAsked]bool{}}
	if gate.scope, err = rq.Host.Resolver().ReadScope(ctx, rq, refs); err != nil {
		return nil, err
	}
	offers, err := heldOffers(ctx, st, ms)
	if err != nil {
		return nil, err
	}
	admitted := offers[:0]
	for _, o := range offers {
		ok, err := gate.admits(ctx, o.from, o.name)
		if err != nil {
			return nil, err
		}
		if ok {
			admitted = append(admitted, o)
		}
	}
	chosen, err := shown(ctx, rq, listedOnly(choose(admitted)))
	if err != nil {
		return nil, err
	}
	out := make([]rows.Listed, len(chosen))
	for i, o := range chosen {
		out[i] = o.row
	}
	return out, nil
}

// heldOffers are the releases the members store of every package, the withheld ones included.
func heldOffers(ctx context.Context, st Store, ms []*vmember) ([]offer[rows.Listed], error) {
	var out []offer[rows.Listed]
	names := map[string]bool{}
	for _, m := range ms {
		ls, err := st.Listed(ctx, m.pm.Member.ID)
		if err != nil {
			return nil, err
		}
		for _, l := range ls {
			names[l.Name] = true
			o := offer[rows.Listed]{release: release{name: l.Name, version: l.Version}, from: m, held: true, row: l}
			if delivers(m, o.release) {
				out = append(out, o)
			}
		}
	}
	held, err := withheld[rows.Listed](ctx, st, ms, slices.Sorted(maps.Keys(names)))
	return append(out, held...), err
}

// virtualDetails are the releases of a package as its information shows them (R-HEX-015): what the members hold, each release described by
// the member it comes from.
func (f *Format) virtualDetails(ctx context.Context, rq *formats.Request, st Store, name string) ([]rows.Detail, error) {
	p, err := f.virtualPackage(ctx, rq, name, true)
	if err != nil {
		return nil, err
	}
	served, err := shown(ctx, rq, listedOnly(p.releases))
	if err != nil {
		return nil, err
	}
	of := map[*vmember]map[string]rows.Detail{}
	out := make([]rows.Detail, 0, len(served))
	for _, o := range served {
		if of[o.from] == nil {
			ds, err := st.PackageDetails(ctx, o.from.pm.Member.ID, name)
			if err != nil {
				return nil, err
			}
			of[o.from] = make(map[string]rows.Detail, len(ds))
			for _, d := range ds {
				of[o.from][d.Version] = d
			}
		}
		if d, ok := of[o.from][o.version]; ok {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		// No rule's refusal is told here: Mix asks before a publish and reads a 404 as a package that does not exist yet.
		return nil, p.plan.Unknown(notServed("release of " + short(name) + " the caller may read"))
	}
	return out, nil
}

// writeTarget is the request a write acts on (R-HEX-020, R-REPO-021): the request's own for a local repository, and for a virtual
// repository one made for its deploy target, decided there as a write to it is. A virtual repository without a target answers 405
// no_deploy_target.
func writeTarget(ctx context.Context, rq *formats.Request) (*formats.Request, error) {
	if rq.RepoRef().Class != formats.Virtual {
		return rq, nil
	}
	target, err := rq.Host.Resolver().DeployTarget(ctx, rq)
	if err != nil {
		return nil, err
	}
	return rq.WriteTarget(target), nil
}
