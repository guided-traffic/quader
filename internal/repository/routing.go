package repository

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// CacheClaims is the registered cache that holds the claim index (R-ARCH-018).
const CacheClaims = "claims"

// Route reasons: why a member takes no part in a request (R-REPO-019 steps 2 and
// 3). They are the decision names of the resolution explanation.
const (
	DropDisabled         = "disabled"
	DropNotAdmitted      = "not_admitted"
	DropPinnedOut        = "pinned-out"
	DropClaimedElsewhere = "claimed-elsewhere"
	// DropRefusedClaimed is a remote member that refuses the name because a global claim covers it (R-REPO-023 "Remote refusal"): of a
	// virtual repository of any format by the package name the member's own format gives the request (Q-REPO-738), of any other one a
	// member reached through a nested repository that no pin rule on the way names (Q-REPO-588).
	DropRefusedClaimed = "refused-claimed"
)

// The kinds of RouteDecision.
const (
	DecidedByPin   = "pin"
	DecidedByClaim = "claim"
)

// RoutingOptions configure [NewRouting].
type RoutingOptions struct {
	Runner meta.Runner
	// Reader is the replica's repository snapshot, which holds the members, the
	// deploy targets and the pin rules; the claim index is built beside it.
	Reader *SnapshotReader
	// Catalog is the format catalog; nil is catalog.Default.
	Catalog *catalog.Registry
	Caches  *cache.Registry
	// Notifier and Recorder are used by the auto claim; Recorder may be nil.
	Notifier Notifier
	Recorder audit.Recorder
	// Jobs takes the job that evaluates the name of an auto claim again (Q-VULN-401); nil enqueues none.
	Jobs JobEnqueuer
	// RemoteRefusal reads proxy.claims.remote_refusal (R-REPO-023); nil means on.
	RemoteRefusal func() bool
	// SafetyTTL bounds the age of the claim index (cache.snapshot_safety_ttl).
	SafetyTTL time.Duration
	Log       *slog.Logger
}

// Routing is the caller-independent part of resolution in virtual repositories
// (R-REPO-019 steps 2, 3 and 5, R-REPO-023, R-REPO-048): which members take part
// in a request, from stored configuration only, never from the caller's
// permissions. The members, deploy targets and pin rules come from the
// repository snapshot, the claims from an index of their own; both are current
// within the change-log bound, with or without Valkey. It holds no state between
// requests beyond those two caches (R-ARCH-032).
type Routing struct {
	run      meta.Runner
	src      *SnapshotReader
	cat      *catalog.Registry
	notif    Notifier
	rec      audit.Recorder
	jobs     JobEnqueuer
	refusal  func() bool
	claims   *cache.Cache[struct{}, *claimIndex]
	log      *slog.Logger
	loadHook func() // tests: counts the loads of the claim index
}

// NewRouting registers the claim index on the cache registry, invalidated by the
// change area claims.
func NewRouting(o RoutingOptions) (*Routing, error) {
	switch {
	case o.Runner == nil:
		return nil, errors.New("repository: no transaction runner")
	case o.Reader == nil:
		return nil, errors.New("repository: routing needs the repository snapshot")
	case o.Caches == nil:
		return nil, errors.New("repository: no cache registry")
	case o.SafetyTTL <= 0:
		return nil, errors.New("repository: no claims safety TTL")
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Recorder == nil {
		o.Recorder = audit.Nop{}
	}
	if o.RemoteRefusal == nil {
		o.RemoteRefusal = func() bool { return true }
	}
	rt := &Routing{
		run: o.Runner, src: o.Reader, cat: catalog.Or(o.Catalog), notif: o.Notifier, rec: o.Recorder, jobs: o.Jobs,
		refusal: o.RemoteRefusal, log: o.Log,
	}
	rt.claims = cache.Register(o.Caches, CacheClaims, cache.Options[struct{}, *claimIndex]{
		MaxEntries: 1, SafetyTTL: o.SafetyTTL, Areas: []string{cluster.AreaClaims},
	})
	return rt, nil
}

func (rt *Routing) index(ctx context.Context) (*claimIndex, error) {
	return rt.claims.Load(ctx, struct{}{}, func(ctx context.Context) (*claimIndex, error) {
		if rt.loadHook != nil {
			rt.loadHook()
		}
		var rows []q.ListNamespaceClaimsRow
		err := rt.run.InTx(ctx, func(tx meta.Tx) error {
			qs, err := queries(tx)
			if err != nil {
				return err
			}
			rows, err = qs.ListNamespaceClaims(ctx)
			return err
		})
		if err != nil {
			return nil, err
		}
		return buildClaimIndex(rows, rt.log), nil
	})
}

// RouteRequest is what routing needs of a request descriptor (R-REPO-003).
type RouteRequest struct {
	// Name is the package name, or the routing name of a package-less artifact,
	// as the format normalized it; empty for a request that has neither (service
	// index, search, ping).
	Name string
	// Path is the canonical path, for formats whose patterns match paths.
	Path string
	// Members are the request as the formats of the members describe it, by format, for a virtual repository that takes members
	// of every format (AnyFormatMembers, Q-REPO-543): each member's patterns are matched on what its own format makes of the path.
	// A member whose format is missing here is matched on the path alone.
	Members map[string]RouteRequest
}

// RouteDecision says what narrowed the members of a request, or decided one of them (Route.MemberDecisions).
type RouteDecision struct {
	// Kind is DecidedByPin, DecidedByClaim or "" when neither applies.
	Kind string
	// Pattern is the pin-rule or claim pattern that decided, in folded form.
	Pattern string
	// ClaimedBy lists the keys of the repositories whose claims are the most
	// specific match, for a claim decision. A repository the virtual repository
	// does not contain can be among them.
	ClaimedBy []qname.Repo
}

// Route is the outcome of R-REPO-019 steps 2, 3 and 5 for one request.
type Route struct {
	// Admitted is false when the virtual repository's own patterns do not admit
	// the request (step 1: the answer is 404).
	Admitted bool
	// Members are the members that take part, in resolution order: priority
	// members first (R-REPO-022), else the order of the member list.
	Members []Repository
	// Dropped maps the name of a member that takes no part to the reason
	// (the Drop* constants).
	Dropped map[qname.Repo]string
	// keptOut maps the name of a member that a pin rule or the claims that decide the name leave out (step 3) to DropPinnedOut,
	// DropClaimedElsewhere or DropRefusedClaimed, whatever a pattern says of the name and whether or not the member takes part; nil when neither leaves one out.
	// The search guard reads it (keptFromMember). It does not read Dropped, which holds the one reason the explanation shows of a member,
	// the first in the order of the steps.
	keptOut map[qname.Repo]string
	// Decision is the pin rule or claim that narrowed the members, for the name as typed. MemberDecisions are those of the members it is
	// another one for: a member in which the name has two spellings is decided by a rule on either (formats/oci.md Q-OCI-37920). nil for none.
	Decision        RouteDecision
	MemberDecisions map[qname.Repo]RouteDecision
	// decided are the members of MemberDecisions in the order of the member list.
	decided []qname.Repo
	// Placeholders are the members of the project upstream that are not active and that steps 2 and 3 would have kept, in
	// list order: their patterns admit the request, no pin rule leaves them out and no claim takes the name elsewhere
	// (R-REPO-072, Q-REPO-382). They take no part and are in Dropped as disabled; the virtual engine names the first one the
	// caller would read in a 404.
	Placeholders []Repository

	// claims are the claims that decided the name as typed or for a remote member, which the shadowing check of a first publish records
	// for a virtual repository with a remote member (ShadowBasis).
	claims []claimHit
}

// Route evaluates a request to a virtual repository: it drops the members that
// are disabled, being deleted or whose patterns do not admit the request, applies
// the pin rule or the claims that cover the name, and orders what is left. The
// caller's permissions play no part (R-REPO-023 "Independence from the caller").
// A request without a name is only filtered by the patterns. Per-member `read`
// and the cache-fill check are the caller's, after this (R-REPO-019 step 4).
func (rt *Routing) Route(ctx context.Context, virtual Repository, req RouteRequest) (Route, error) {
	idx, err := rt.index(ctx)
	if err != nil {
		return Route{}, err
	}
	snap, err := rt.src.snapshot(ctx)
	if err != nil {
		return Route{}, err
	}
	return routeOf(rt.cat, idx, rt.refusal(), snap.nameOf, virtual, req), nil
}

// routeOf is Route on explicit inputs. refusal is proxy.claims.remote_refusal: with it on, no route holds a remote member that refuses the
// name through the virtual repository (remoteRefused). The claims in effect and the pin rules of a format with a protocol of its own drop a
// remote whatever the switch says.
func routeOf(cat *catalog.Registry, idx *claimIndex, refusal bool, nameOf func(int64) qname.Repo, virtual Repository, req RouteRequest) Route {
	out := Route{Dropped: map[qname.Repo]string{}}
	info, known := cat.Lookup(virtual.Format)
	if !known || virtual.virt == nil {
		return out
	}
	if AnyFormatMembers(info.Facts) {
		return routeAnyFormat(cat, idx, refusal, info, virtual, req)
	}
	name := req.Name
	// A name the format cannot fold is no name of the format. Looking up the spelling as
	// written would miss a claim or a pin rule on its folded form, so such a name takes no
	// lookup at all: the virtual repository admits nothing under it and no remote member is
	// asked (fail closed). A format whose folding is no validation never gets here.
	unfoldable := false
	if n, ok := cat.NormalizeName(virtual.Format, name); ok {
		// The patterns below decide on the folded name too, whatever spelling the caller passed (R-REPO-005).
		name, req.Name = n, n
	} else {
		unfoldable = name != ""
	}
	out.Admitted = !unfoldable && admits(virtual, info, req)

	var typed typedName
	if name != "" && !unfoldable {
		typed = typedName{name, ruleOf(idx, virtual, name)}
		out.Decision = typed.decision(nameOf)
		out.claims = slices.Clone(typed.claims)
	}
	for _, m := range virtual.virt.members {
		// A placeholder is dropped as disabled (R-REPO-072); the reason it would have had besides says whether it would have
		// been asked for the request had it been active.
		d := decideMember(cat, idx, refusal, info, virtual, m, req, typed)
		out.decideFor(m, d.rule, nameOf)
		out.basedOn(d.refusedBy)
		if d.keptOut != "" {
			if out.keptOut == nil {
				out.keptOut = map[qname.Repo]string{}
			}
			out.keptOut[m.Name] = d.keptOut
		}
		if unfoldable && m.Class == Remote {
			d.why = DropNotAdmitted
		}
		out.place(m, d.why)
	}
	if info.PriorityMembers {
		// Stable: within the priority members and within the others the list order
		// stays (R-REPO-019 step 5).
		sort.SliceStable(out.Members, func(i, j int) bool { return out.Members[i].PriorityMember && !out.Members[j].PriorityMember })
	}
	return out
}

// memberOutcome is what steps 2 and 3 of R-REPO-019 say of one member for one request.
type memberOutcome struct {
	// rule is the ruling that decides the name for the member.
	rule ruling
	// keptOut is why a pin rule or the claims leave the member out, whatever a pattern says of the name; "" when neither does.
	keptOut string
	// refusedBy are the global claims for which a remote member is left out that the rule alone would keep (DropRefusedClaimed).
	refusedBy []claimHit
	// why is the reason the member is not asked, the first in the order of the steps; "" when it is asked.
	why string
}

// decideMember decides one member of a virtual repository of a format with a protocol of its own, for routeOf and for the question of
// RoutedMembers. req holds the folded name, typed is its ruling (ruleOf); a name the format cannot fold has an empty one.
func decideMember(cat *catalog.Registry, idx *claimIndex, refusal bool, info catalog.Entry, virtual, m Repository, req RouteRequest, typed typedName) memberOutcome {
	chain := virtual.virt.chainOf(m.Name)
	var out memberOutcome
	if typed.name != "" {
		out.rule = ruleFor(idx, virtual, m, typed.name, typed.ruling)
		if out.keptOut = out.rule.leavesOut(virtual, m, nextOnChain(chain, m)); out.keptOut != DropPinnedOut && chainPinsOut(chain, m, typed.name) {
			out.keptOut = DropPinnedOut
		}
		if out.keptOut == "" && refusal && m.Class == Remote && remoteRefused(cat, idx, m, typed.name, &virtual) {
			out.keptOut, out.refusedBy = DropRefusedClaimed, globalClaims(idx, m, typed.name)
		}
	}
	out.why = out.keptOut
	// The patterns are the step before (R-REPO-019), so their refusal is the reason shown.
	if !admits(m, info, req) || !admitsFor(virtual, m, info, req) || !chainAdmits(chain, m, info, req) {
		out.why = DropNotAdmitted
	}
	return out
}

// typedName is a folded name as typed with its ruling; the zero value is a request that no pin rule and no claim decides.
type typedName struct {
	name string
	ruling
}

// A member reached through nested virtual repositories (R-REPO-018) takes part only if each of them does (Q-REPO-588): a nested one
// that is disabled or being deleted is not expanded at all (virtualState.link), each one's patterns admit the request, in the member's
// names as the requested one's do (Repository.AdmitsFor), and the pin
// rule each one has for the name, if any, lists the next repository on the chain or the member itself. A pin rule restricts the
// subtree of its own virtual repository only; the claims are those in effect in the requested one, over its effective members.

// chainAdmits reports whether the patterns of every virtual repository on a member's chain admit the request for the member.
func chainAdmits(chain []Repository, m Repository, info catalog.Entry, req RouteRequest) bool {
	for _, c := range chain {
		if !admitsFor(c, m, info, req) {
			return false
		}
	}
	return true
}

// nextOnChain is the repository a member is reached through from the virtual repository above chain[0]: the first nested virtual
// repository, or the member itself when it is a direct member.
func nextOnChain(chain []Repository, m Repository) qname.Repo {
	if len(chain) > 0 {
		return chain[0].Name
	}
	return m.Name
}

// chainPinsOut reports whether the pin rule a nested virtual repository on the chain has for the folded name, in the member's names, leaves
// the member out: it lists neither the next repository on the chain nor the member.
func chainPinsOut(chain []Repository, m Repository, name string) bool {
	if name == "" {
		return false
	}
	for i, c := range chain {
		pin, ok := pinFor(c, m, name)
		if !ok {
			continue
		}
		if !pin.handsTo(c, m, nextOnChain(chain[i+1:], m)) {
			return true
		}
	}
	return false
}

// place puts a member into the route: dropped as disabled when it takes no part, and then a placeholder when why is empty, the
// member that would have been asked (R-REPO-072); dropped for why; or taking part.
func (out *Route) place(m Repository, why string) {
	switch {
	case m.takesNoPart():
		out.Dropped[m.Name] = DropDisabled
		if why == "" && m.Placeholder() {
			out.Placeholders = append(out.Placeholders, m)
		}
	case why != "":
		out.Dropped[m.Name] = why
	default:
		out.Members = append(out.Members, m)
	}
}

// routeAnyFormat is routeOf for a virtual repository that takes members of every format (Q-REPO-543): its own patterns decide the
// request as its format describes it, and each member's patterns decide it as the member's format does (req.Members). No pin rule
// and no claim narrows its members (formats/generic.md Q-GENERIC-33); a global claim holds at a remote member itself, for the package name
// the member's own format gives the request: with the refusal on, such a member is asked for nothing (R-REPO-023, Q-REPO-738).
func routeAnyFormat(cat *catalog.Registry, idx *claimIndex, refusal bool, info catalog.Entry, virtual Repository, req RouteRequest) Route {
	out := Route{Dropped: map[qname.Repo]string{}, Admitted: admits(virtual, info, req)}
	for _, m := range virtual.virt.members {
		out.place(m, decideAnyFormat(cat, idx, refusal, info, virtual, m, req))
	}
	return out
}

// decideAnyFormat is decideMember for a virtual repository that takes members of every format: why the member is not asked, "" when it is.
func decideAnyFormat(cat *catalog.Registry, idx *claimIndex, refusal bool, info catalog.Entry, virtual, m Repository, req RouteRequest) string {
	switch name := req.Members[m.Format].Name; {
	// A nested virtual repository is of the requested one's format (R-REPO-018), so its patterns decide the request as the
	// requested one's do.
	case !memberAdmits(cat, m, req) || !chainAdmits(virtual.virt.chainOf(m.Name), m, info, req):
		return DropNotAdmitted
	case refusal && m.Class == Remote && name != "" && remoteRefused(cat, idx, m, name, &virtual):
		return DropRefusedClaimed
	}
	return ""
}

// memberAdmits applies a member's patterns to the request as the member's format describes it. A member of a format the catalog
// does not know, or under a name its format cannot fold, is not asked (fail closed, as routeOf is for a name of the virtual
// repository's own format).
func memberAdmits(cat *catalog.Registry, m Repository, req RouteRequest) bool {
	info, ok := cat.Lookup(m.Format)
	if !ok {
		return false
	}
	mreq, described := req.Members[m.Format]
	if !described {
		mreq = RouteRequest{Path: req.Path}
	}
	if mreq.Name != "" {
		n, ok := cat.NormalizeName(m.Format, mreq.Name)
		if !ok {
			return false
		}
		mreq.Name = n
	}
	return admits(m, info, mreq)
}

// RoutedMembers says whether a request for the package of a name through a virtual repository is put to one of its members (Q-REPO-234560):
// the decision Route makes of the member, for many questions under one state of the claims. The claim index is read before it returns, and
// the function it returns decides in memory. A name that decides no route, which the member's format cannot fold, leaves no member out; one
// with two spellings in the member is put to it if either is.
func (rt *Routing) RoutedMembers(ctx context.Context) (func(virtual, member Repository, name string) bool, error) {
	idx, err := rt.index(ctx)
	if err != nil {
		return nil, err
	}
	refusal := rt.refusal()
	return func(virtual, member Repository, name string) bool {
		return routed(rt.cat, idx, refusal, virtual, member, name)
	}, nil
}

// routed is RoutedMembers on explicit inputs, as routeOf is Route.
func routed(cat *catalog.Registry, idx *claimIndex, refusal bool, virtual, member Repository, name string) bool {
	info, known := cat.Lookup(virtual.Format)
	if !known || virtual.virt == nil {
		return false
	}
	at := slices.IndexFunc(virtual.virt.members, func(m Repository) bool { return m.rid == member.rid })
	if at < 0 || virtual.virt.members[at].takesNoPart() {
		return false
	}
	m := virtual.virt.members[at]
	n, ok := cat.NormalizeName(m.Format, name)
	if !ok {
		return true
	}
	asked := func(name string) bool {
		if AnyFormatMembers(info.Facts) {
			return decideAnyFormat(cat, idx, refusal, info, virtual, m, RouteRequest{Members: map[string]RouteRequest{m.Format: {Name: name}}}) == ""
		}
		req := RouteRequest{Name: name}
		return admits(virtual, info, req) && decideMember(cat, idx, refusal, info, virtual, m, req, typedName{name, ruleOf(idx, virtual, name)}).why == ""
	}
	if asked(n) {
		return true
	}
	s, two := m.spelled(n)
	return two && asked(s.second)
}

// inEffect keeps the claims that are in effect in a virtual repository: a
// global claim of any local repository of the format, and a members claim of a
// member of it (R-REPO-023).
func inEffect(hits []claimHit, v *virtualState) []claimHit {
	var out []claimHit
	for _, h := range hits {
		if h.scope == ScopeGlobal || v.memberIDs[h.repoID] {
			out = append(out, h)
		}
	}
	return out
}

func claimedBy(hits []claimHit, id int64) bool {
	for _, h := range hits {
		if h.repoID == id {
			return true
		}
	}
	return false
}

// admits applies the include and exclude patterns of a repository to a request
// (R-REPO-005): the normalized name for a format whose patterns match names, the
// canonical path otherwise. A request without that subject is admitted.
func admits(r Repository, info catalog.Entry, req RouteRequest) bool {
	if info.PatternSubject == SubjectName {
		return req.Name == "" || r.admitsName(req.Name)
	}
	return req.Path == "" || r.adm.Admits(req.Path)
}

// admitsFor applies the patterns of a virtual repository to a request for one of its members, as admits does and in the member's names.
func admitsFor(v, m Repository, info catalog.Entry, req RouteRequest) bool {
	if info.PatternSubject == SubjectName {
		return req.Name == "" || v.AdmitsFor(m, req.Name)
	}
	return req.Path == "" || v.adm.Admits(req.Path)
}

// RemoteRefused reports whether a remote repository must answer 404 for a name
// without asking its upstream or serving a cached copy: a global claim covers the
// name and proxy.claims.remote_refusal is on, unless the request comes through a
// virtual repository (via) whose pin rules for the name, in the remote's names, lead it to the
// remote repository (R-REPO-023 "Remote refusal", Q-REPO-588).
func (rt *Routing) RemoteRefused(ctx context.Context, remote Repository, name string, via *Repository) (bool, error) {
	if remote.Class != Remote || name == "" {
		return false, nil
	}
	// A name the format cannot fold is no name of the format: no upstream is asked for it,
	// whatever the switch says, because no claim can be looked up for it.
	if _, ok := rt.cat.NormalizeName(remote.Format, name); !ok {
		return true, nil
	}
	refused, err := rt.RemoteRefusals(ctx, remote, via)
	if err != nil {
		return false, err
	}
	return refused(name), nil
}

// RemoteRefusals is RemoteRefused for many names of the remote repository, decided under one state of the claims: the claim index is read
// before it returns, not at all with the refusal off, and the function it returns decides in memory. A caller that decides names while it
// reads rows asks it first: a miss of the index reads the database on a connection of its own.
func (rt *Routing) RemoteRefusals(ctx context.Context, remote Repository, via *Repository) (func(name string) bool, error) {
	if remote.Class != Remote {
		return func(string) bool { return false }, nil
	}
	var idx *claimIndex
	if rt.refusal() {
		var err error
		if idx, err = rt.index(ctx); err != nil {
			return nil, err
		}
	}
	return func(name string) bool {
		if name == "" {
			return false
		}
		if idx == nil {
			_, ok := rt.cat.NormalizeName(remote.Format, name)
			return !ok
		}
		return remoteRefused(rt.cat, idx, remote, name, via)
	}, nil
}

// RefusesSome reports whether RemoteRefused can refuse any name of the remote repository now: the refusal is on and a global claim of its
// format exists. A listing asks it before it looks into a folder that names no package (Q-REPO-739).
func (rt *Routing) RefusesSome(ctx context.Context, remote Repository) (bool, error) {
	if remote.Class != Remote || !rt.refusal() {
		return false, nil
	}
	idx, err := rt.index(ctx)
	if err != nil {
		return false, err
	}
	return idx.anyGlobal(remote.Format), nil
}

// remoteRefused is RemoteRefused on an explicit index, with the switch on.
func remoteRefused(cat *catalog.Registry, idx *claimIndex, remote Repository, name string, via *Repository) bool {
	n, ok := cat.NormalizeName(remote.Format, name)
	if !ok {
		return true
	}
	name = n
	if len(globalClaims(idx, remote, name)) == 0 {
		return false
	}
	if via != nil && via.virt != nil {
		// The refusal is lifted where the requested virtual repository's own pin rule hands the name down, to the next repository on the
		// remote's chain (R-REPO-018) or to the remote, and a rule on the way lists the remote itself (Q-REPO-588). For a direct member
		// both are one condition.
		chain := via.virt.chainOf(remote.Name)
		if pin, ok := pinFor(*via, remote, name); !ok || !pin.handsTo(*via, remote, nextOnChain(chain, remote)) {
			return true
		}
		for _, w := range slices.Concat([]Repository{*via}, chain) {
			if pin, ok := pinFor(w, remote, name); ok && pin.names(MemberRef(w.Name.Project, remote.Name)) {
				return false
			}
		}
	}
	return true
}

// globalClaims are the global claims that cover the folded name in the remote. A name with two spellings there (an official image of Docker
// Hub, formats/oci.md Q-OCI-279) is one package: a claim on either refuses it, and a pin rule on either decides whether the remote is asked
// all the same.
func globalClaims(idx *claimIndex, remote Repository, name string) []claimHit {
	canonical, other := remote.Spellings(name)
	hits := idx.lookup(remote.Format, canonical)
	if other != "" {
		hits = slices.Concat(hits, idx.lookup(remote.Format, other))
	}
	return slices.DeleteFunc(hits, func(h claimHit) bool { return h.scope != ScopeGlobal })
}

// CoveredByOwnClaim reports whether a claim of the local repository itself, of
// either scope and either source, covers the name: the precondition of the
// shadowing check (R-REPO-048).
func (rt *Routing) CoveredByOwnClaim(ctx context.Context, local Repository, name string) (bool, error) {
	idx, err := rt.index(ctx)
	if err != nil {
		return false, err
	}
	return coveredByOwn(rt.cat, idx, local, name), nil
}

func coveredByOwn(cat *catalog.Registry, idx *claimIndex, local Repository, name string) bool {
	n, ok := cat.NormalizeName(local.Format, name)
	if !ok { // no claim covers what is no name; the shadowing check then asks
		return false
	}
	name = n
	for _, h := range idx.lookup(local.Format, name) {
		if h.repoID == local.rid {
			return true
		}
	}
	return false
}

// ClaimMatch is a claim that covers a name.
type ClaimMatch struct {
	// Repository is the qualified name of the claiming repository, empty when the claim index holds an id the replica's
	// snapshot lacks (a repository created on another replica a moment ago): the holder is then unknown.
	Repository string
	// RepoID is its id, which the claim index knows also then.
	RepoID  int64
	Pattern string
	Scope   string
	Source  string
}

// ClaimsFor returns the claims of the format that cover the normalized name, the
// most specific first (R-REPO-023). Claims of equal specificity are ordered by
// repository id; use [MostSpecificClaims] for the ones that decide.
func (rt *Routing) ClaimsFor(ctx context.Context, format, name string) ([]ClaimMatch, error) {
	n, ok := rt.cat.NormalizeName(format, name)
	if !ok { // what is no name of the format is covered by no claim
		return nil, nil
	}
	name = n
	idx, err := rt.index(ctx)
	if err != nil {
		return nil, err
	}
	snap, err := rt.src.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var out []ClaimMatch
	for _, h := range idx.lookup(format, name) {
		out = append(out, ClaimMatch{Repository: snap.nameOf(h.repoID).String(), RepoID: h.repoID, Pattern: h.pattern.String(), Scope: h.scope, Source: h.source})
	}
	return out, nil
}

// SharesVirtual reports whether two repositories, by id, are effective members of one virtual repository of the format in the
// replica's snapshot, nested ones included (R-REPO-018): where a claim of scope members of the one is in effect for a name in the
// other (R-REPO-023). A virtual repository of another format, the files protocol's, routes by no claim (Q-REPO-543) and does not count.
func (rt *Routing) SharesVirtual(ctx context.Context, format string, repo, other int64) (bool, error) {
	snap, err := rt.src.snapshot(ctx)
	if err != nil {
		return false, err
	}
	return snap.sharesVirtual(format, repo, other), nil
}

func (s *snapshot) sharesVirtual(format string, repo, other int64) bool {
	for vid, ms := range s.memberships[repo] {
		if _, in := slices.BinarySearch(ms.members, other); !in {
			continue
		}
		if v, ok := s.byID(vid); ok && v.Format == format {
			return true
		}
	}
	return false
}

// MostSpecificClaims keeps the claims of equal, highest specificity from the
// result of [Routing.ClaimsFor].
func MostSpecificClaims(matches []ClaimMatch) []ClaimMatch {
	if len(matches) == 0 {
		return nil
	}
	top, err := ParseClaimPattern(matches[0].Pattern)
	if err != nil {
		return matches[:1]
	}
	n := 0
	for n < len(matches) {
		p, err := ParseClaimPattern(matches[n].Pattern)
		if err != nil || !p.sameRank(top) {
			break
		}
		n++
	}
	return matches[:n]
}

// Exposure is a pair of the exposure set of R-REPO-048: a virtual repository
// that contains the local repository, and a remote member of it that would be
// consulted for the name together with the local repository.
type Exposure struct {
	Virtual Repository
	Remote  Repository
}

// ShadowBasis is what the shadowing check of a first publish read (R-REPO-048) and what moves its exposure set: the virtual
// repositories that contained the local repository in the replica's snapshot, directly or through nested virtual repositories
// (R-REPO-018), each with its effective members and the virtual repositories nested below it; for each of them with a remote member,
// the configuration versions of the virtual repository and of those nested below it (their patterns, pin rules, members and
// switches), of the local repository (its patterns) and of every remote member (its patterns and its switch, R-REPO-068, placeholders
// included); and the claims of other repositories that decided the name in such a virtual repository and so kept it from the remote
// members. The check runs before the publish's transaction, so a change of any of these can commit in between, unseen by the check,
// while the change's own check (Q-REPO-502) does not see the uncommitted package. The pre-commit step of the publish therefore reads
// them again under the configuration locks and the repository's row (Routing.AutoClaim) and refuses the publish when one moved
// (Q-ARCH-1118, Q-REPO-589, Q-REPO-624). A version moves with every write of a repository's configuration, also one that changes nothing of the routing, which
// then refuses a publish that need not be. The zero value is a check that read no virtual repository, as one that never ran.
type ShadowBasis struct {
	virtuals map[int64]membership
	versions map[int64]int64
	claims   []basisClaim
}

// membership is a virtual repository that contains a repository, as a basis reads it: the ids of its effective members and of the
// virtual repositories nested below it, each in id order.
type membership struct {
	members []int64
	nested  []int64
}

// basisClaim is a claim of another repository that decided a name in a virtual repository with a remote member.
type basisClaim struct {
	repo    int64
	pattern string
	scope   string
}

// shadowBasisOf is the basis of a check of the local repository rid on the snapshot: its memberships and, for every virtual
// repository among them with a remote member, the versions of that repository, of those nested below it, of rid and of the remote
// members. A repository the snapshot lacks records no version, so the step refuses rather than confirm what the check could not
// read.
func shadowBasisOf(snap *snapshot, rid int64) ShadowBasis {
	b := ShadowBasis{virtuals: snap.memberships[rid]}
	for vid, ms := range b.virtuals {
		remotes := slices.DeleteFunc(slices.Clone(ms.members), func(id int64) bool {
			r, ok := snap.byID(id)
			return !ok || r.Class != Remote
		})
		if len(remotes) == 0 {
			continue
		}
		if b.versions == nil {
			b.versions = map[int64]int64{}
		}
		for _, id := range slices.Concat(remotes, ms.nested, []int64{vid, rid}) {
			if r, ok := snap.byID(id); ok {
				b.versions[id] = r.Version
			}
		}
	}
	return b
}

// versionIs reports whether the check read the repository id at the version v.
func (b ShadowBasis) versionIs(id, v int64) bool {
	got, ok := b.versions[id]
	return ok && got == v
}

// membershipsOf indexes the member rows of the virtual repositories by effective member (R-REPO-018): for each local or remote
// repository, the virtual repositories that contain it, directly or through nested virtual repositories, each with its effective
// members and the virtual repositories nested below it. The class of a member comes from rows; one the rows lack counts as local or
// remote, so a basis read across a create the snapshot missed differs from the rows read again and refuses (MembershipsOfMember).
func membershipsOf(rels map[int64]*virtualRel, rows []q.Repository) map[int64]map[int64]membership {
	virtual := map[int64]bool{}
	for _, r := range rows {
		virtual[r.ID] = Class(r.Class) == Virtual
	}
	out := map[int64]map[int64]membership{}
	for vid := range rels {
		var ms membership
		seen := map[int64]bool{vid: true}
		var walk func(id int64)
		walk = func(id int64) {
			rel := rels[id]
			if rel == nil {
				return
			}
			for _, m := range rel.members {
				if seen[m.id] {
					continue
				}
				seen[m.id] = true
				if virtual[m.id] {
					ms.nested = append(ms.nested, m.id)
					walk(m.id)
					continue
				}
				ms.members = append(ms.members, m.id)
			}
		}
		walk(vid)
		if len(ms.members) == 0 {
			continue
		}
		slices.Sort(ms.members)
		slices.Sort(ms.nested)
		for _, id := range ms.members {
			if out[id] == nil {
				out[id] = map[int64]membership{}
			}
			out[id][vid] = ms
		}
	}
	return out
}

// committedExposure is what the pre-commit step of a first publish reads under the configuration locks and the local repository's
// settings: the row's configuration version and the memberships; the versions of the remote members and the lifecycles of the
// repositories whose claims the bases record (owners) are read once, under the locks of their settings, when a basis needs them.
type committedExposure struct {
	tx          meta.Tx
	qs          *q.Queries
	local       int64
	own         int64
	memberships []q.MembershipsOfMemberRow
	owners      []int64
	remotes     map[int64]int64
	active      map[int64]bool
}

// claimOwners are the repositories whose claims the bases record, which the step holds together with the remote members.
func claimOwners(bases ...ShadowBasis) []int64 {
	var out []int64
	for _, b := range bases {
		for _, c := range b.claims {
			out = append(out, c.repo)
		}
	}
	return out
}

// confirms reports whether the committed state is the one b was read from, as far as it moves the exposure set: every virtual
// repository with a remote member that lists the repository now is one the check read, with the same members and version, and the
// repository, each remote member and each claim that decided the name are as the check read them, the claim's repository not being
// deleted. With no such virtual repository nothing is exposed, whatever the check read.
func (c *committedExposure) confirms(ctx context.Context, b ShadowBasis) (bool, error) {
	var remotes []int64
	for _, r := range c.memberships {
		if !r.HasRemote {
			continue
		}
		ms, ok := b.virtuals[r.VirtualID]
		if !ok || !slices.Equal(ms.members, r.Members) || !slices.Equal(ms.nested, r.Nested) || !b.versionIs(r.VirtualID, r.VirtualVersion) {
			return false, nil
		}
		for i, id := range r.Nested {
			if !b.versionIs(id, r.NestedVersions[i]) {
				return false, nil
			}
		}
		remotes = append(remotes, r.Remotes...)
	}
	if len(remotes) == 0 {
		return true, nil
	}
	if !b.versionIs(c.local, c.own) {
		return false, nil
	}
	if err := c.readRemotes(ctx, remotes); err != nil {
		return false, err
	}
	for _, id := range remotes {
		if v, ok := c.remotes[id]; !ok || !b.versionIs(id, v) {
			return false, nil
		}
	}
	return c.claimsHeld(ctx, b.claims)
}

// readRemotes shares the settings of the remote members and of the claims' repositories, in id order and once per step, then reads their
// rows and keeps their versions and whether each is active (HoldExposureRowsForPublish).
func (c *committedExposure) readRemotes(ctx context.Context, ids []int64) error {
	if c.remotes != nil {
		return nil
	}
	ids = append(slices.Clone(ids), c.owners...) // Compact clears the tail, and the caller compares every id it passed
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if err := cluster.LockSettings(ctx, c.tx, ids, false, settingsChanging); err != nil {
		return err
	}
	rows, err := c.qs.HoldExposureRowsForPublish(ctx, ids)
	if err != nil {
		return err
	}
	c.remotes, c.active = make(map[int64]int64, len(rows)), make(map[int64]bool, len(rows))
	for _, r := range rows {
		c.remotes[r.ID] = r.ConfigVersion
		c.active[r.ID] = Lifecycle(r.Lifecycle) == Active
	}
	return nil
}

// claimsHeld reports whether every claim that decided the name when the check read it is still stored with the same scope, by a
// repository that is not being deleted: the delete of that repository takes its settings exclusively, which the step shares
// (readRemotes), and its own check counts the claims as gone (Q-REPO-530). The caller holds the configuration lock (4, 5), shared or
// exclusive, which every write of manual claims takes exclusively first.
func (c *committedExposure) claimsHeld(ctx context.Context, claims []basisClaim) (bool, error) {
	if len(claims) == 0 {
		return true, nil
	}
	for _, cl := range claims {
		if !c.active[cl.repo] {
			return false, nil
		}
	}
	arg := q.ClaimsStillHeldParams{RepoIds: make([]int64, len(claims)), Patterns: make([]string, len(claims))}
	for i, cl := range claims {
		arg.RepoIds[i], arg.Patterns[i] = cl.repo, cl.pattern
	}
	rows, err := c.qs.ClaimsStillHeld(ctx, arg)
	if err != nil {
		return false, err
	}
	held := make(map[basisClaim]bool, len(rows))
	for _, r := range rows {
		held[basisClaim{repo: r.RepoID, pattern: r.Pattern, scope: r.Scope}] = true
	}
	for _, cl := range claims {
		if !held[cl] {
			return false, nil
		}
	}
	return true, nil
}

// ExposureSet returns the pairs (V, R) of R-REPO-048 for a first publish of name
// to the local repository: V is an active virtual repository that contains
// local, and R a remote member of V that steps 2 and 3 of R-REPO-019, evaluated
// for the name on stored configuration only, keep together with local. A pin
// rule of V that selects the name must name both, and where a claim in effect in
// V covers the name no remote member is consulted, so nothing is shadowed. An
// empty set lets the publish proceed without an upstream request. V is also a
// virtual repository that reaches local through nested virtual repositories, and
// its remote members are its effective ones (R-REPO-018). The basis is what the set was read
// from (ShadowBasis), which the publish hands to AutoClaim. The claims of a
// repository being deleted count as gone: routing keeps them until the deletion
// job removes the row (Q-REPO-106), and the set is what the name meets from then
// on (Q-REPO-530).
func (rt *Routing) ExposureSet(ctx context.Context, local Repository, name string) ([]Exposure, ShadowBasis, error) {
	snap, err := rt.src.snapshot(ctx)
	if err != nil {
		return nil, ShadowBasis{}, err
	}
	basis := shadowBasisOf(snap, local.rid)
	all, err := rt.index(ctx)
	if err != nil {
		return nil, ShadowBasis{}, err
	}
	out, claims := exposuresOf(rt.cat, all.without(deletingIn(snap)), rt.refusal(), snap, basis, local, name)
	basis.claims = claims
	return out, basis, nil
}

// ExposureWithoutClaim is the exposure set of the name once the local repository's own claim of exactly this name is removed: the pairs
// (V, R) in which V asks R for the name again (api-and-ui.md R-UI-087). Every other claim and pin rule counts as it stands, so a name
// that a prefix of the repository still covers is asked of nobody.
func (rt *Routing) ExposureWithoutClaim(ctx context.Context, local Repository, name string) ([]Exposure, error) {
	snap, err := rt.src.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	all, err := rt.index(ctx)
	if err != nil {
		return nil, err
	}
	n, ok := rt.cat.NormalizeName(local.Format, name)
	if !ok { // no claim is of what is no name
		return nil, nil
	}
	out, _ := exposuresOf(rt.cat, all.without(deletingIn(snap)).withoutClaim(local.rid, n), rt.refusal(), snap, ShadowBasis{}, local, n)
	return out, nil
}

// exposuresOf is the exposure set on a snapshot and an index, and the claims the basis records.
func exposuresOf(cat *catalog.Registry, idx *claimIndex, refusal bool, snap *snapshot, basis ShadowBasis, local Repository, name string) ([]Exposure, []basisClaim) {
	var out []Exposure
	var claims []basisClaim
	for _, v := range snap.containing[local.rid] {
		// A virtual repository of another format lists the repository as a member of any format (Q-REPO-543): it merges no
		// document and routes by no name of the repository's format, so a remote member of it shadows nothing there.
		if v.Disabled || v.Lifecycle != Active || v.Format != local.Format {
			continue
		}
		route := routeOf(cat, idx, refusal, snap.nameOf, v, RouteRequest{Name: name})
		if _, remote := basis.versions[v.rid]; remote {
			for _, h := range route.claims {
				claims = append(claims, basisClaim{repo: h.repoID, pattern: h.pattern.String(), scope: h.scope})
			}
		}
		if !route.Admitted || !slices.ContainsFunc(route.Members, func(m Repository) bool { return m.rid == local.rid }) {
			continue
		}
		for _, m := range route.Members {
			if m.Class == Remote {
				out = append(out, Exposure{Virtual: v, Remote: m})
			}
		}
	}
	return out, claims
}

// AutoClaimResult is the outcome of [Routing.AutoClaim].
type AutoClaimResult struct {
	// Created is true when the call inserted the claim.
	Created bool
	// Pattern is the claim that was created.
	Pattern string
	// Reason says why nothing was created: "disabled" (local.autoClaim is false or
	// the format has no claims), "covered" (a claim of the repository already
	// covers the name), "skipped" (another repository's claim is in effect in a
	// virtual repository that contains this one; the audit event of the deploy
	// records claim: skipped), "limit" (the repository holds MaxAutoClaims
	// automatic claims) or "fetched" (the name is the upstream's: FetchedName).
	// Empty when Created.
	Reason string
}

// The Reason values of AutoClaimResult.
const (
	AutoClaimDisabled = "disabled"
	AutoClaimCovered  = "covered"
	AutoClaimSkipped  = "skipped"
	AutoClaimLimit    = "limit"
	AutoClaimFetched  = "fetched"
)

// NameOrigin is whose name a first version brings into a local repository, which decides whether the repository claims it by itself
// (R-REPO-023, Q-REPO-5380).
type NameOrigin uint8

// The origins. OwnName is a name that is the repository's own: its version was published or uploaded, here or where it was copied from,
// or copied under another name or version than its source's. FetchedName is the name of a version a remote repository fetched from its
// upstream that a copy brought under its own name and version, however many copies lie between: the name is the upstream's.
const (
	OwnName NameOrigin = iota
	FetchedName
)

// AutoClaim creates the exact claim of a first publish (R-REPO-023), in the
// transaction of the publish: when local.autoClaim is on, no claim of the
// repository covers the name, and no claim of another repository that is in
// effect in a virtual repository containing this one covers it (an auto claim
// must not take a name from another repository). It writes the area claims once
// per name and repository, never for a later version: a name that is claimed
// already changes nothing. The deploy's audit event records the result.
//
// The decision is made here on the committed claims, with no lock; the claim is
// written in the publish's pre-commit step under the configuration locks of
// Q-REPO-285, which first checks that the decision still holds (Q-ARCH-1118), and
// the claims version is raised in the stage of the repository's rows, the last
// writes before the change log (Q-REPO-624). First publishes into one repository
// therefore wait for each other for that raise and the commit only, and not at
// all for each other's checks. A claim that committed in between and changes the
// decision (a sibling member claimed the name, the repository reached MaxAutoClaims,
// a manual claim covers the name) runs the transaction again, and the next
// attempt decides on it: two first publishes of one name into two members of a
// virtual repository insert one claim, and a repository does not pass MaxAutoClaims.
// A rolled-back publish leaves no claim.
//
// A name whose origin is FetchedName is not claimed where the claim would be created: the claim marks a name as the repository's own, and
// it would keep the remote members of the virtual repositories above from every other version of the name (Q-REPO-5380).
//
// A name whose exact claim no pattern holds is refused before any statement, also with local.autoClaim off (claimable).
//
// checked is what the publish's shadowing check read (ExposureSet). Every first publish confirms it in its pre-commit step, under the
// configuration locks and the repository's row (writeAutoClaim, confirmExposure), also with local.autoClaim off; one that does not hold
// any more still commits when a claim of the repository covers the name then.
func (rt *Routing) AutoClaim(ctx context.Context, tx meta.Tx, local Repository, name string, origin NameOrigin, by Caller, checked ShadowBasis) (AutoClaimResult, error) {
	info, ok := rt.cat.Lookup(local.Format)
	if !ok || local.Class != Local || !info.PinsAndClaims || !info.PackageNames {
		return AutoClaimResult{Reason: AutoClaimDisabled}, nil
	}
	if !local.autoClaim {
		norm, ok := rt.cat.NormalizeName(local.Format, name)
		if !ok {
			norm = name
		}
		if err := claimable(norm); err != nil {
			return AutoClaimResult{}, err
		}
		confirmExposure(tx, local, norm, checked)
		return AutoClaimResult{Reason: AutoClaimDisabled}, nil
	}
	norm, ok := rt.cat.NormalizeName(local.Format, name)
	if !ok || norm == "" {
		return AutoClaimResult{}, errs.E(errs.Invalid, errs.CodeInvalid, "the package name is not a name of the "+local.Format+" format")
	}
	if err := claimable(norm); err != nil {
		return AutoClaimResult{}, err
	}
	qs, err := queries(tx)
	if err != nil {
		return AutoClaimResult{}, err
	}
	st, err := qs.AutoClaimState(ctx, q.AutoClaimStateParams{RepoID: local.rid, Pattern: exactClaim(norm)})
	if err != nil {
		return AutoClaimResult{}, err
	}
	// The claims this transaction decided to create in the repository already count as the repository's own.
	pending, _ := tx.Value(pendingAutoClaimsKey{local.rid}).([]string)
	st.Held = st.Held || slices.Contains(pending, exactClaim(norm))
	st.AutoClaims += int64(len(pending))
	res, err := decideAutoClaim(ctx, qs, local, norm, st)
	if err != nil {
		return res, err
	}
	if res.Created && origin == FetchedName {
		res = AutoClaimResult{Reason: AutoClaimFetched}
	}
	if !res.Created {
		// Also a claim of the repository that covers the name now: it may be removed before the commit, which the step's
		// configuration lock of the claims orders.
		confirmExposure(tx, local, norm, checked)
		return res, nil
	}
	tx.SetValue(pendingAutoClaimsKey{local.rid}, append(slices.Clip(pending), res.Pattern))
	// The step decides against the claims of the other members of the virtual repositories above the repository, so it takes their
	// repository locks exclusively (Q-REPO-285, Q-REPO-624); every step of the transaction takes the locks all of them need.
	registerFirstPublish(tx, local, true)
	tx.Before(func(ctx context.Context, tx meta.Tx) error {
		return rt.writeAutoClaim(ctx, tx, local, norm, autoClaimCheck{member: st.IsMember, version: st.ClaimsVersion, checked: checked}, by)
	})
	return res, nil
}

// claimable refuses a normalized name whose exact claim is longer than a pattern may be (Q-REPO-746). Every format bounds its names
// below that, so no publish gets here; a name rule without a bound ends in this sentence and not in the check of namespace_claims, and
// no name's length ever skips its claim. It counts the claim: a `\`, `*` or `?` of the name is escaped there.
func claimable(norm string) error {
	n := len(exactClaim(norm))
	if n <= MaxClaimPatternLength {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeInvalid, "The package name is too long: its claim would have "+strconv.Itoa(n)+
		" bytes, and a claim has at most "+strconv.Itoa(MaxClaimPatternLength)+" bytes.")
}

// pendingAutoClaimsKey keys the patterns of the auto claims a transaction decided to create in a repository and writes in
// its pre-commit step.
type pendingAutoClaimsKey struct{ rid int64 }

// firstPublishLocksKey keys the locks the pre-commit steps of a transaction's first publishes take (lockFirstPublish).
type firstPublishLocksKey struct{}

// firstPublishLocks are the locks of a transaction's first publishes: the repositories they go to, each with whether the transaction
// writes an auto claim into it, which must see the claims of the other members of the virtual repositories above it with none in
// flight (Q-REPO-285), and whether the first step took them. A value of the slot, replaced and never changed in place, so a
// savepoint's discard puts it back.
type firstPublishLocks struct {
	repos map[int64]firstPublishInto
	taken bool
}

// firstPublishInto is one repository a transaction's first publishes go to.
type firstPublishInto struct {
	format string
	auto   bool
}

// registerFirstPublish records, in the body, that a first publish of the transaction goes to the repository, and whether it writes
// an auto claim into it, before any pre-commit step runs: the first step takes the locks of all of them.
func registerFirstPublish(tx meta.Tx, local Repository, auto bool) {
	l, _ := tx.Value(firstPublishLocksKey{}).(firstPublishLocks)
	if have, ok := l.repos[local.rid]; ok && (have.auto || !auto) {
		return
	}
	repos := maps.Clone(l.repos)
	if repos == nil {
		repos = map[int64]firstPublishInto{}
	}
	repos[local.rid] = firstPublishInto{format: local.Format, auto: auto}
	tx.SetValue(firstPublishLocksKey{}, firstPublishLocks{repos: repos})
}

// firstPublishLockRounds bounds how often the step reads the virtual repositories above its repositories again after it locked what
// it read: each further round means that a save of a virtual repository that adds one committed between the read and the lock.
const firstPublishLockRounds = 4

// lockFirstPublish takes, once per transaction and before any row the step reads, the configuration lock of the auto claims shared
// and the repository locks (cluster.LockRepositories): of every repository the transaction's first publishes go to and of every
// virtual repository above one, shared, and of the virtual repositories of the format above a repository the transaction writes an
// auto claim into, exclusively (Q-REPO-624). A save of a virtual repository takes the locks of the repository, of the virtual
// repositories above it and of the members it adds exclusively (lockVirtualSave, lockAddedMembers), and a write of manual claims
// takes (4, 5) exclusively first (PutClaims): such a change either committed before the step, whose statements then read it, or waits
// for the publish's commit, whose package and claim its own check then reads (R-REPO-048, R-REPO-023 "Configuration changes"). The
// virtual repositories above are read without a lock, then again under the locks of what the read found, until a read finds nothing
// it does not hold: a save that adds one waits for a lock the step holds by then. First publishes into repositories that share no
// virtual repository take no lock in common but (4, 5) shared, and first publishes that write no auto claim share every lock. The
// decisions of the body register the repositories before any step runs, so the first step takes every lock and no step raises one.
func lockFirstPublish(ctx context.Context, tx meta.Tx) error {
	l, _ := tx.Value(firstPublishLocksKey{}).(firstPublishLocks)
	if l.taken {
		return nil
	}
	if err := cluster.LockConfigObjectShared(ctx, tx, cluster.ConfigAutoClaims); err != nil {
		return err
	}
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	held := map[int64]bool{}
	for range firstPublishLockRounds {
		want, err := firstPublishRepositoryLocks(ctx, qs, l.repos)
		if err != nil {
			return err
		}
		var missing []cluster.RepositoryLock
		for _, w := range want {
			if ex, ok := held[w.ID]; !ok || w.Exclusive && !ex {
				missing = append(missing, w)
			}
		}
		if len(missing) == 0 {
			tx.SetValue(firstPublishLocksKey{}, firstPublishLocks{repos: l.repos, taken: true})
			return nil
		}
		if err := cluster.LockRepositories(ctx, tx, missing, repositoriesInUse); err != nil {
			return err
		}
		for _, m := range missing {
			held[m.ID] = held[m.ID] || m.Exclusive
		}
	}
	return errMembershipsChanging()
}

// firstPublishRepositoryLocks are the repository locks the step of first publishes into repos needs, as the virtual repositories
// above them are committed now.
func firstPublishRepositoryLocks(ctx context.Context, qs *q.Queries, repos map[int64]firstPublishInto) ([]cluster.RepositoryLock, error) {
	ids := slices.Sorted(maps.Keys(repos))
	out := make([]cluster.RepositoryLock, 0, len(ids))
	for _, id := range ids {
		out = append(out, cluster.RepositoryLock{ID: id})
	}
	above, err := qs.VirtualsAbove(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, a := range above {
		into := repos[a.MemberID]
		out = append(out, cluster.RepositoryLock{ID: a.VirtualID, Exclusive: into.auto && a.VirtualFormat == into.format})
	}
	return out, nil
}

// errMembershipsChanging is the step of a first publish whose repositories kept joining virtual repositories while it took their
// locks: the runner runs the publish again (meta.ErrConcurrentChange).
func errMembershipsChanging() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The virtual repositories that contain the repository kept changing while this publish committed; try again.",
		errs.WithRetryAfter(time.Second), errs.WithCause(meta.ErrConcurrentChange))
}

// PendingAutoClaims is the patterns of the auto claims tx decided to create in the repository and writes only in its
// pre-commit step (Q-ARCH-1118). A reader of the claims in the body of the same transaction counts them as written: the
// publish's vulnerability evaluation finds the name internal (R-VULN-010). A decision that the step finds overtaken runs the
// whole transaction again, its reads included.
func PendingAutoClaims(tx meta.Tx, repoID int64) []string {
	pending, _ := tx.Value(pendingAutoClaimsKey{repoID}).([]string)
	return pending
}

// decideAutoClaim is the decision of an auto claim on the claims of st and, for a member of a virtual repository, on the
// claims of the other repositories as they are committed now.
func decideAutoClaim(ctx context.Context, qs *q.Queries, local Repository, norm string, st q.AutoClaimStateRow) (AutoClaimResult, error) {
	reason, err := autoClaimCovered(ctx, qs, local.rid, local.Format, norm, st)
	if err != nil || reason != "" {
		return AutoClaimResult{Reason: reason}, err
	}
	if st.AutoClaims >= MaxAutoClaims {
		return AutoClaimResult{Reason: AutoClaimLimit}, nil
	}
	return AutoClaimResult{Created: true, Pattern: exactClaim(norm)}, nil
}

// autoClaimCovered says why the name gets no automatic claim in the repository, "" when nothing covers it: AutoClaimCovered for a claim
// of the repository (st, read for the name's exact claim), AutoClaimSkipped for one of another repository in effect together with it.
// norm is the name, never a pattern's text. The first publish and the replay of its journaled claim (R-REPO-061, Q-REPO-69030) both ask it.
func autoClaimCovered(ctx context.Context, qs *q.Queries, repoID int64, format, norm string, st q.AutoClaimStateRow) (reason string, err error) {
	if ownStateCovers(norm, st) {
		return AutoClaimCovered, nil
	}
	// A claim of another repository is in effect together with this one's only through a virtual repository that contains
	// both, so a repository outside every virtual repository reads none.
	if !st.IsMember {
		return "", nil
	}
	covered, err := otherClaimCoversNow(ctx, qs, repoID, format, norm)
	if err != nil || !covered {
		return "", err
	}
	return AutoClaimSkipped, nil
}

// ownStateCovers reports whether a claim of the repository covers the name: its exact claim, which every automatic one is, or a manual
// one.
func ownStateCovers(norm string, st q.AutoClaimStateRow) bool {
	return st.Held || ownClaimCovers(norm, st.Manual)
}

// exactClaim is the pattern of the exact claim of a normalized name. The SQL function claim_exact (00396) is its twin for a statement
// that reads the name itself.
func exactClaim(norm string) string { return ClaimPattern{literal: norm, kind: claimExact}.String() }

// autoClaimCheck is what the pre-commit step of an auto claim checks the decision against: whether the decision read the
// repository as a member of a virtual repository, the claims version it read, and what the publish's shadowing check read.
type autoClaimCheck struct {
	member  bool
	version int64
	checked ShadowBasis
}

// holdSettings shares the settings of the repository a first publish goes to, to the commit, and then reads its row: an update or a delete
// of the repository committed before and is read here, or waits for the publish (Q-ARCH-97070). The lock is a statement of its own,
// because a statement that waited for it would read the row as it was before the change it waited for. It is taken before any lock of
// the row but the key share the publish's inserts hold.
func holdSettings(ctx context.Context, tx meta.Tx, qs *q.Queries, rid int64) (q.HoldRepositoryForPublishRow, error) {
	if err := cluster.LockSettings(ctx, tx, []int64{rid}, false, settingsChanging); err != nil {
		return q.HoldRepositoryForPublishRow{}, err
	}
	return qs.HoldRepositoryForPublish(ctx, rid)
}

// writeAutoClaim is the pre-commit step of an auto claim that AutoClaim decided to create (Q-ARCH-1118, Q-REPO-285, Q-REPO-624). It
// takes the configuration locks (lockFirstPublish), the repository's settings shared (holdSettings), which only the repository's own
// update and delete wait for, and then reads what the decision and the publish's shadowing check read: the membership and the versions, which
// refuse the publish when they moved (committedExposure.confirms, errExposureChanged), the other repositories' claims when the
// repository is a member of a virtual repository, and, when the claims version is no longer the one the decision read, the
// repository's own claims. A decision that no longer holds is meta.ErrConcurrentChange, and the runner runs the publish again. A
// repository that became a member of a virtual repository without a remote member after a decision made as a non-member runs the
// publish again, which takes the exclusive lock as a member. The claim is inserted here; in a member of a virtual repository one read
// then asks whether another local repository stores the name (reachesStoredName).
//
// The claims version is raised by a hook of the stage of the repository's rows (raiseAutoClaims), which writes the audit event with
// the raised version and registers the note of the claim. The row that raise takes FOR NO KEY UPDATE, the one row every first
// publish into the repository writes, is so held from there to the commit only; the first publishes into the repository share
// everything this step takes.
func (rt *Routing) writeAutoClaim(ctx context.Context, tx meta.Tx, local Repository, norm string, chk autoClaimCheck, by Caller) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	if err := lockFirstPublish(ctx, tx); err != nil {
		return err
	}
	held, err := holdSettings(ctx, tx, qs, local.rid)
	if err != nil {
		return err
	}
	memberships, err := qs.MembershipsOfMember(ctx, local.rid)
	if err != nil {
		return err
	}
	committed := &committedExposure{
		tx: tx, qs: qs, local: local.rid, own: held.ConfigVersion, memberships: memberships, owners: claimOwners(chk.checked),
	}
	if ok, err := committed.confirms(ctx, chk.checked); err != nil || !ok {
		if err == nil {
			err = errExposureChanged()
		}
		return err
	}
	if err := checkOthersUnderLocks(ctx, qs, local, norm, chk.member, len(memberships) > 0); err != nil {
		return err
	}
	if held.ClaimsVersion != chk.version {
		own, err := qs.AutoClaimState(ctx, q.AutoClaimStateParams{RepoID: local.rid, Pattern: exactClaim(norm)})
		if err != nil {
			return err
		}
		if ownStateCovers(norm, own) || own.AutoClaims >= MaxAutoClaims {
			return errClaimsChanged()
		}
	}
	pattern := exactClaim(norm)
	n, err := qs.InsertAutoClaim(ctx, q.InsertAutoClaimParams{RepoID: local.rid, Pattern: pattern, Actor: by.principalID()})
	if err != nil {
		return err
	}
	if n == 0 { // a claim of the pattern that no read above saw, or one an open first publish of the name inserted and committed
		return errClaimsChanged()
	}
	reaches := false
	if len(memberships) > 0 {
		if reaches, err = rt.reachesStoredName(ctx, qs, local, norm); err != nil {
			return err
		}
	}
	r := rt.raiseAutoClaims(tx, local, by)
	r.add(pattern, held.ClaimsVersion, held.AutoClaims+1)
	if reaches {
		r.queue = append(r.queue, pattern)
	}
	return nil
}

// autoClaimRaisesKey keys the auto claims a transaction inserted into a repository, whose claims version its stage of the
// repository's rows raises.
type autoClaimRaisesKey struct{ rid int64 }

// autoClaimRaises are the auto claims a transaction inserted into one repository, in the order of its steps: the version the first
// step read, the most automatic claims a step counted after its insert, and the patterns. They live in the attempt's value slot and in the
// closure of the raise, so a retried attempt starts empty; only the pre-commit steps write them, after the body and its savepoints.
type autoClaimRaises struct {
	version  int64
	claims   int64
	patterns []string
	// queue are the patterns whose names another local repository stores, for the evaluation (queueAutoClaimed).
	queue []string
}

// add records an inserted auto claim with the claims version and the number of automatic claims its step read.
func (r *autoClaimRaises) add(pattern string, version, claims int64) {
	if len(r.patterns) == 0 {
		r.version = version
	}
	r.claims = max(r.claims, claims)
	r.patterns = append(r.patterns, pattern)
}

// raiseAutoClaims returns the raises of the transaction's auto claims into the repository, registering their hook at the stage of
// the repository's rows with the first.
func (rt *Routing) raiseAutoClaims(tx meta.Tx, local Repository, by Caller) *autoClaimRaises {
	if r, ok := tx.Value(autoClaimRaisesKey{local.rid}).(*autoClaimRaises); ok {
		return r
	}
	r := &autoClaimRaises{}
	tx.SetValue(autoClaimRaisesKey{local.rid}, r)
	tx.BeforeAt(meta.StageRepositoryRows, func(ctx context.Context, tx meta.Tx) error {
		return rt.raiseAtCommit(ctx, tx, local, by, r)
	})
	return r
}

// raiseAtCommit raises the claims version of the repository once per auto claim the transaction inserted, in one statement, enqueues
// the evaluation of the claimed names other local repositories store (queueAutoClaimed), and writes each claim's audit event with its version and its note (R-REPO-023, Q-REPO-624). The steps that inserted the claims shared
// the configuration lock of the claims until the commit, so no write of manual claims committed since; a raise between the first
// step's read and this one is another first publish's, which added one claim each. When the claims they and this transaction added
// may pass MaxAutoClaims, the automatic claims are counted: a count above it runs the publish again (meta.ErrConcurrentChange), and the next
// attempt decides on the limit, as two first publishes of different names into a repository one claim below the limit decide one
// after the other.
func (rt *Routing) raiseAtCommit(ctx context.Context, tx meta.Tx, local Repository, by Caller, r *autoClaimRaises) error {
	if len(r.patterns) == 0 {
		return nil
	}
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	k := int64(len(r.patterns))
	version, err := qs.RaiseClaimsVersion(ctx, q.RaiseClaimsVersionParams{ID: local.rid, Claims: k})
	if err != nil {
		return err
	}
	if others := version - r.version - k; others > 0 && r.claims+others > MaxAutoClaims {
		n, err := qs.CountAutoClaims(ctx, local.rid)
		if err != nil {
			return err
		}
		if n > MaxAutoClaims {
			return errClaimsChanged()
		}
	}
	if err := rt.queueAutoClaimed(ctx, tx, local, version, r.queue); err != nil {
		return err
	}
	for i, pattern := range r.patterns {
		auto := []claimChange{{Pattern: pattern, Scope: ScopeMembers}}
		ch := claimsRecord{source: SourceAuto, added: auto, journaled: auto, version: version - k + 1 + int64(i)}
		if err := recordClaims(ctx, tx, rt.rec, rt.notif, by, local, ch); err != nil {
			return err
		}
	}
	return nil
}

// checkOthersUnderLocks is the part of writeAutoClaim's check that reads under the configuration locks: whether a claim of another
// repository in effect together with it covers the name, when the repository is a member of a virtual repository now. member is
// what the decision read; a repository that became a member since runs the publish again.
func checkOthersUnderLocks(ctx context.Context, qs *q.Queries, local Repository, norm string, member, now bool) error {
	if !now {
		return nil
	}
	if !member {
		return errClaimsChanged()
	}
	covered, err := otherClaimCoversNow(ctx, qs, local.rid, local.Format, norm)
	if err != nil {
		return err
	}
	if covered {
		return errClaimsChanged()
	}
	return nil
}

// exposureChecksKey keys what the shadowing checks of a transaction's first publishes into a repository read, which the
// transaction confirms in one pre-commit step (confirmExposure).
type exposureChecksKey struct{ rid int64 }

// exposureChecks are the checks to confirm.
type exposureChecks struct {
	checks []exposureCheck
}

var _ meta.Rewindable = (*exposureChecks)(nil)

// Checkpoint implements meta.Rewindable: a check of work rolled back to a savepoint (a copy's refused unit, storage.md Q-STOR-763) is
// not confirmed at the commit, so a name the transaction no longer publishes cannot refuse it (Q-STOR-776).
func (ec *exposureChecks) Checkpoint() func() {
	n := len(ec.checks)
	return func() { ec.checks = ec.checks[:n] }
}

// exposureCheck is what the shadowing check of one name read, with the name as the format normalizes it.
type exposureCheck struct {
	norm  string
	basis ShadowBasis
}

// confirmExposure confirms, in the publish's pre-commit step, what the shadowing check of a first publish read whose auto claim
// writes nothing (R-REPO-048, Q-ARCH-1118, Q-REPO-624). The step takes the configuration locks (lockFirstPublish): a change of a
// virtual repository (it takes (4, 1) exclusively first) and a write of claims (it takes (4, 5) exclusively first) wait for the commit
// or have committed before. It then shares the repository's settings (holdSettings), which its own update and delete take exclusively,
// reads the memberships and the versions, and shares the settings of the remote members and of the claims' repositories in id order,
// which their updates and deletes wait for (Q-ARCH-97070). What moved refuses the publish
// (errExposureChanged), unless a claim of the repository covers the name now: that claim keeps every remote member from the name,
// and a write that removes it waits for the commit. Nothing is written, so no ETag moves, and no first publish into the repository
// waits for another here. The step runs once per transaction and repository, for all its names.
func confirmExposure(tx meta.Tx, local Repository, norm string, checked ShadowBasis) {
	registerFirstPublish(tx, local, false)
	check := exposureCheck{norm: norm, basis: checked}
	if ec, ok := tx.Value(exposureChecksKey{local.rid}).(*exposureChecks); ok {
		ec.checks = append(ec.checks, check)
		return
	}
	ec := &exposureChecks{checks: []exposureCheck{check}}
	tx.SetValue(exposureChecksKey{local.rid}, ec)
	tx.Before(func(ctx context.Context, tx meta.Tx) error {
		return confirmChecks(ctx, tx, local, ec)
	})
}

// confirmChecks is the pre-commit step of confirmExposure.
func confirmChecks(ctx context.Context, tx meta.Tx, local Repository, ec *exposureChecks) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	pending, _ := tx.Value(pendingAutoClaimsKey{local.rid}).([]string)
	if err := lockFirstPublish(ctx, tx); err != nil {
		return err
	}
	held, err := holdSettings(ctx, tx, qs, local.rid)
	if err != nil {
		return err
	}
	memberships, err := qs.MembershipsOfMember(ctx, local.rid)
	if err != nil {
		return err
	}
	bases := make([]ShadowBasis, len(ec.checks))
	for i, c := range ec.checks {
		bases[i] = c.basis
	}
	committed := &committedExposure{
		tx: tx, qs: qs, local: local.rid, own: held.ConfigVersion, memberships: memberships, owners: claimOwners(bases...),
	}
	for _, c := range ec.checks {
		ok, err := committed.confirms(ctx, c.basis)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if slices.Contains(pending, exactClaim(c.norm)) { // the transaction writes the claim of the name at this commit
			continue
		}
		own, err := qs.AutoClaimState(ctx, q.AutoClaimStateParams{RepoID: local.rid, Pattern: exactClaim(c.norm)})
		if err != nil {
			return err
		}
		if !ownStateCovers(c.norm, own) {
			return errExposureChanged()
		}
	}
	return nil
}

// errExposureChanged is the pre-commit step of a first publish whose shadowing check read another configuration than the
// repository's row now shows: other members of a virtual repository, a version of one of them or of the virtual repository, or a
// claim that decided the name. Running the transaction again would not run the check again (it runs before the transaction), so
// the publish answers 503 with Retry-After and the client's next attempt is checked on the new configuration (R-REPO-048).
func errExposureChanged() error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		"The configuration of a virtual repository that contains the repository, of one of its members or of a claim changed while this publish ran; try again.",
		errs.WithRetryAfter(time.Second))
}

// otherClaimCoversNow reads the claims of the other repositories of the format that can cover the name, their manual ones and its
// exact one, as they are committed and reports whether one that is in effect together with the repository covers it.
func otherClaimCoversNow(ctx context.Context, qs *q.Queries, repoID int64, format, norm string) (bool, error) {
	others, err := qs.ListOtherClaimsOfName(ctx, q.ListOtherClaimsOfNameParams{RepoID: repoID, Format: format, Name: norm})
	if err != nil {
		return false, err
	}
	return otherClaimCovers(norm, others), nil
}

// errClaimsChanged is the pre-commit step of an auto claim whose decision a claim committed since has overtaken: the runner
// runs the publish again (meta.ErrConcurrentChange), and only a publish that meets it on every attempt answers 503 with
// Retry-After.
func errClaimsChanged() error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The namespace claims of the repository kept changing while this publish committed; try again.",
		errs.WithRetryAfter(time.Second), errs.WithCause(meta.ErrConcurrentChange))
}

// ownClaimCovers reports whether one of the patterns covers the name: the manual claims of the repository, for the first of the two
// checks of the auto claim of a first publish (R-REPO-023).
func ownClaimCovers(norm string, patterns []string) bool {
	for _, pattern := range patterns {
		if p, err := ParseClaimPattern(pattern); err == nil && p.Match(norm) {
			return true
		}
	}
	return false
}

// patternsOf is the patterns of claim rows.
func patternsOf(rows []q.ListRepositoryClaimsRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Pattern
	}
	return out
}

// otherClaimCovers reports whether a claim of another repository that is in effect in a virtual repository containing this
// one covers the name: an auto claim must not take a name from another repository, so none is created.
func otherClaimCovers(norm string, others []q.ListOtherClaimsOfNameRow) bool {
	for _, o := range others {
		inEffect := o.SharesVirtual || (o.Scope == ScopeGlobal && o.InVirtual)
		if !inEffect {
			continue
		}
		if p, err := ParseClaimPattern(o.Pattern); err == nil && p.Match(norm) {
			return true
		}
	}
	return false
}

// String is the readable form of a result, for audit details and logs.
func (r AutoClaimResult) String() string {
	if r.Created {
		return "created " + strconv.Quote(r.Pattern)
	}
	return r.Reason
}
