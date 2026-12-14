package repository

import (
	"context"
	"errors"
	"log/slog"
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
		run: o.Runner, src: o.Reader, cat: catalog.Or(o.Catalog), notif: o.Notifier, rec: o.Recorder,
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

// RouteDecision says what narrowed the members of a request.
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
	// Decision is the pin rule or claim that narrowed the members.
	Decision RouteDecision
	// Placeholders are the members of the project upstream that are not active and that steps 2 and 3 would have kept, in
	// list order: their patterns admit the request, no pin rule leaves them out and no claim takes the name elsewhere
	// (R-REPO-072, Q-REPO-382). They take no part and are in Dropped as disabled; the virtual engine names the first one the
	// caller would read in a 404.
	Placeholders []Repository

	// claims are the claims that decided the name (Decision of kind claim), which the shadowing check of a first publish records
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
	return routeOf(rt.cat, idx, snap.nameOf, virtual, req), nil
}

// routeOf is Route on explicit inputs.
func routeOf(cat *catalog.Registry, idx *claimIndex, nameOf func(int64) qname.Repo, virtual Repository, req RouteRequest) Route {
	out := Route{Dropped: map[qname.Repo]string{}}
	info, known := cat.Lookup(virtual.Format)
	if !known || virtual.virt == nil {
		return out
	}
	if AnyFormatMembers(info.Facts) {
		return routeAnyFormat(cat, info, virtual, req)
	}
	name := req.Name
	// A name the format cannot fold is no name of the format. Looking up the spelling as
	// written would miss a claim or a pin rule on its folded form, so such a name takes no
	// lookup at all: the virtual repository admits nothing under it and no remote member is
	// asked (fail closed). A format whose folding is no validation never gets here.
	unfoldable := false
	if n, ok := cat.NormalizeName(virtual.Format, name); ok {
		name = n
	} else {
		unfoldable = name != ""
	}
	out.Admitted = !unfoldable && admits(virtual, info, req)

	var pin pinMatch
	var claimed []claimHit
	pinned := false
	if name != "" && !unfoldable {
		if pin, pinned = virtual.virt.pins.best(name); pinned {
			out.Decision = RouteDecision{Kind: DecidedByPin, Pattern: pin.pattern.String()}
		} else if hits := mostSpecific(inEffect(idx.lookup(virtual.Format, name), virtual.virt)); len(hits) > 0 {
			out.Decision = RouteDecision{Kind: DecidedByClaim, Pattern: hits[0].pattern.String()}
			for _, h := range hits {
				out.Decision.ClaimedBy = append(out.Decision.ClaimedBy, nameOf(h.repoID))
			}
			claimed = hits
			out.claims = hits
		}
	}
	for _, m := range virtual.virt.members {
		// A placeholder is dropped as disabled (R-REPO-072); the reason it would have had besides says whether it would have
		// been asked for the request had it been active.
		chain := virtual.virt.chainOf(m.Name)
		why := ""
		switch {
		case !admits(m, info, req), unfoldable && m.Class == Remote, !chainAdmits(chain, info, req):
			why = DropNotAdmitted
		case pinned && !pin.names(MemberRef(virtual.Name.Project, nextOnChain(chain, m))) && !pin.names(MemberRef(virtual.Name.Project, m.Name)):
			why = DropPinnedOut
		case !unfoldable && chainPinsOut(chain, m, name):
			why = DropPinnedOut
		case claimed != nil && !claimedBy(claimed, m.rid):
			why = DropClaimedElsewhere
		}
		out.place(m, why)
	}
	if info.PriorityMembers {
		// Stable: within the priority members and within the others the list order
		// stays (R-REPO-019 step 5).
		sort.SliceStable(out.Members, func(i, j int) bool { return out.Members[i].PriorityMember && !out.Members[j].PriorityMember })
	}
	return out
}

// A member reached through nested virtual repositories (R-REPO-018) takes part only if each of them does (Q-REPO-588): a nested one
// that is disabled or being deleted is not expanded at all (virtualState.link), each one's patterns admit the request, and the pin
// rule each one has for the name, if any, lists the next repository on the chain or the member itself. A pin rule restricts the
// subtree of its own virtual repository only; the claims are those in effect in the requested one, over its effective members.

// chainAdmits reports whether the patterns of every virtual repository on a member's chain admit the request.
func chainAdmits(chain []Repository, info catalog.Entry, req RouteRequest) bool {
	for _, c := range chain {
		if !admits(c, info, req) {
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

// chainPinsOut reports whether the pin rule a nested virtual repository on the chain has for the folded name leaves the member out:
// it lists neither the next repository on the chain nor the member.
func chainPinsOut(chain []Repository, m Repository, name string) bool {
	if name == "" {
		return false
	}
	for i, c := range chain {
		if c.virt == nil {
			continue
		}
		pin, ok := c.virt.pins.best(name)
		if !ok {
			continue
		}
		if !pin.names(MemberRef(c.Name.Project, nextOnChain(chain[i+1:], m))) && !pin.names(MemberRef(c.Name.Project, m.Name)) {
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
// and no claim acts in it (formats/generic.md Q-GENERIC-33); a member's global claims hold at the member itself (RemoteRefused).
func routeAnyFormat(cat *catalog.Registry, info catalog.Entry, virtual Repository, req RouteRequest) Route {
	out := Route{Dropped: map[qname.Repo]string{}, Admitted: admits(virtual, info, req)}
	for _, m := range virtual.virt.members {
		// A nested virtual repository is of the requested one's format (R-REPO-018), so its patterns decide the request as the
		// requested one's do.
		chain := virtual.virt.chainOf(m.Name)
		why := ""
		if !memberAdmits(cat, m, req) || !chainAdmits(chain, info, req) {
			why = DropNotAdmitted
		}
		out.place(m, why)
	}
	return out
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
		return req.Name == "" || r.adm.Admits(req.Name)
	}
	return req.Path == "" || r.adm.Admits(req.Path)
}

// RemoteRefused reports whether a remote repository must answer 404 for a name
// without asking its upstream or serving a cached copy: a global claim covers the
// name and proxy.claims.remote_refusal is on, unless the request comes through a
// virtual repository (via) whose pin rule for the name lists the remote
// repository (R-REPO-023 "Remote refusal").
func (rt *Routing) RemoteRefused(ctx context.Context, remote Repository, name string, via *Repository) (bool, error) {
	if remote.Class != Remote || name == "" {
		return false, nil
	}
	// A name the format cannot fold is no name of the format: no upstream is asked for it,
	// whatever the switch says, because no claim can be looked up for it.
	if _, ok := rt.cat.NormalizeName(remote.Format, name); !ok {
		return true, nil
	}
	if !rt.refusal() {
		return false, nil
	}
	idx, err := rt.index(ctx)
	if err != nil {
		return false, err
	}
	return remoteRefused(rt.cat, idx, remote, name, via), nil
}

// remoteRefused is RemoteRefused on an explicit index, with the switch on.
func remoteRefused(cat *catalog.Registry, idx *claimIndex, remote Repository, name string, via *Repository) bool {
	n, ok := cat.NormalizeName(remote.Format, name)
	if !ok {
		return true
	}
	name = n
	// A name with two spellings in the remote (an official image of Docker Hub, formats/oci.md Q-OCI-279) is one package: a claim on
	// either refuses it, and a pin rule names it in the spelling the client used at the virtual repository.
	canonical, other := remote.Spellings(name)
	if !globallyClaimed(idx, remote.Format, canonical) && (other == "" || !globallyClaimed(idx, remote.Format, other)) {
		return false
	}
	if via != nil && via.virt != nil {
		// A pin rule that lists the remote repository itself, of the requested virtual repository or of a nested one on the remote's
		// chain (R-REPO-018), lifts the refusal; one that lists a nested virtual repository does not name the remote.
		for _, w := range slices.Concat([]Repository{*via}, via.virt.chainOf(remote.Name)) {
			if w.virt == nil {
				continue
			}
			if pin, ok := w.virt.pins.best(name); ok && pin.names(MemberRef(w.Name.Project, remote.Name)) {
				return false
			}
		}
	}
	return true
}

// globallyClaimed reports whether a global claim covers the folded name.
func globallyClaimed(idx *claimIndex, format, name string) bool {
	for _, h := range idx.lookup(format, name) {
		if h.scope == ScopeGlobal {
			return true
		}
	}
	return false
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
	Pattern    string
	Scope      string
	Source     string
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
		out = append(out, ClaimMatch{Repository: snap.nameOf(h.repoID).String(), Pattern: h.pattern.String(), Scope: h.scope, Source: h.source})
	}
	return out, nil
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
// them again after it holds the repository's row (Routing.AutoClaim) and refuses the publish when one moved (Q-ARCH-1118,
// Q-REPO-589). A version moves with every write of a repository's configuration, also one that changes nothing of the routing, which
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

// committedExposure is what the pre-commit step of a first publish reads after it holds the local repository's row: the row's
// configuration version and the memberships; the versions of the remote members and the lifecycles of the repositories whose
// claims the bases record (owners) are read once, under their row locks, when a basis needs them.
type committedExposure struct {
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

// readRemotes takes the rows of the remote members and of the claims' repositories FOR KEY SHARE, in one statement in id order,
// once per step, and keeps their versions and whether each is active (HoldExposureRowsForPublish).
func (c *committedExposure) readRemotes(ctx context.Context, ids []int64) error {
	if c.remotes != nil {
		return nil
	}
	ids = append(slices.Clone(ids), c.owners...) // Compact clears the tail, and the caller compares every id it passed
	slices.Sort(ids)
	rows, err := c.qs.HoldExposureRowsForPublish(ctx, slices.Compact(ids))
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
// repository that is not being deleted: the delete of that repository takes its row FOR UPDATE, which the step holds FOR KEY SHARE
// (readRemotes), and its own check counts the claims as gone (Q-REPO-530). The caller holds the configuration lock (4, 5), which
// every write of manual claims takes first.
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
	idx := all.without(deletingIn(snap))
	var out []Exposure
	for _, v := range snap.containing[local.rid] {
		// A virtual repository of another format lists the repository as a member of any format (Q-REPO-543): it merges no
		// document and routes by no name of the repository's format, so a remote member of it shadows nothing there.
		if v.Disabled || v.Lifecycle != Active || v.Format != local.Format {
			continue
		}
		route := routeOf(rt.cat, idx, snap.nameOf, v, RouteRequest{Name: name})
		if _, remote := basis.versions[v.rid]; remote {
			for _, h := range route.claims {
				basis.claims = append(basis.claims, basisClaim{repo: h.repoID, pattern: h.pattern.String(), scope: h.scope})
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
	return out, basis, nil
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
	// records autoClaim: skipped) or "limit" (the repository holds MaxClaims
	// claims). Empty when Created.
	Reason string
}

// The Reason values of AutoClaimResult.
const (
	AutoClaimDisabled = "disabled"
	AutoClaimCovered  = "covered"
	AutoClaimSkipped  = "skipped"
	AutoClaimLimit    = "limit"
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
// written in the publish's pre-commit step under the locks of Q-REPO-285, which
// first checks that the decision still holds (Q-ARCH-1118). The locks are
// therefore held for the commit only: first publishes into one repository wait
// for each other's commit, not for each other's whole transaction. A claim that
// committed in between and changes the decision (a sibling member claimed the
// name, the repository reached MaxClaims, a manual claim covers the name) runs
// the transaction again, and the next attempt decides on it: two first
// publishes of one name into two members of a virtual repository insert one
// claim, and a repository does not pass MaxClaims. A rolled-back publish leaves
// no claim.
//
// checked is what the publish's shadowing check read (ExposureSet). Every first publish confirms it in its pre-commit step, after
// it holds the repository's row (writeAutoClaim, confirmExposure), also with local.autoClaim off; one that does not hold any more
// still commits when a claim of the repository covers the name then.
func (rt *Routing) AutoClaim(ctx context.Context, tx meta.Tx, local Repository, name string, by Caller, checked ShadowBasis) (AutoClaimResult, error) {
	info, ok := rt.cat.Lookup(local.Format)
	if !ok || local.Class != Local || !info.PinsAndClaims || !info.PackageNames {
		return AutoClaimResult{Reason: AutoClaimDisabled}, nil
	}
	if len(checked.claims) > 0 {
		// The step confirms claims of other repositories, so it takes the configuration lock of the claims first (Q-REPO-285).
		tx.SetValue(claimsLockKey{local.rid}, true)
	}
	if !local.autoClaim {
		norm, ok := rt.cat.NormalizeName(local.Format, name)
		if !ok {
			norm = name
		}
		confirmExposure(tx, local, norm, checked, false)
		return AutoClaimResult{Reason: AutoClaimDisabled}, nil
	}
	norm, ok := rt.cat.NormalizeName(local.Format, name)
	if !ok || norm == "" {
		return AutoClaimResult{}, errs.E(errs.Invalid, errs.CodeInvalid, "the package name is not a name of the "+local.Format+" format")
	}
	qs, err := queries(tx)
	if err != nil {
		return AutoClaimResult{}, err
	}
	st, err := qs.AutoClaimState(ctx, local.rid)
	if err != nil {
		return AutoClaimResult{}, err
	}
	// The claims this transaction decided to create in the repository already count as the repository's own.
	pending, _ := tx.Value(pendingAutoClaimsKey{local.rid}).([]string)
	st.Patterns = append(slices.Clip(st.Patterns), pending...)
	res, err := decideAutoClaim(ctx, qs, local, norm, st)
	if err != nil {
		return res, err
	}
	if !res.Created {
		// Also a claim of the repository that covers the name now: it may be removed before the commit, which the step's row
		// lock orders.
		confirmExposure(tx, local, norm, checked, st.IsMember)
		return res, nil
	}
	tx.SetValue(pendingAutoClaimsKey{local.rid}, append(slices.Clip(pending), res.Pattern))
	want := st.ClaimsVersion + int64(len(pending)) + 1
	tx.Before(func(ctx context.Context, tx meta.Tx) error {
		return rt.writeAutoClaim(ctx, tx, local, norm, autoClaimCheck{member: st.IsMember, want: want, checked: checked}, by)
	})
	return res, nil
}

// pendingAutoClaimsKey keys the patterns of the auto claims a transaction decided to create in a repository and writes in
// its pre-commit step.
type pendingAutoClaimsKey struct{ rid int64 }

// claimsLockKey marks a transaction whose pre-commit steps for a repository confirm claims of other repositories: each of them
// takes the configuration lock of the claims before the repository's row.
type claimsLockKey struct{ rid int64 }

// claimsLocked reports whether the steps of tx for the repository take the configuration lock of the claims.
func claimsLocked(tx meta.Tx, rid int64) bool {
	on, _ := tx.Value(claimsLockKey{rid}).(bool)
	return on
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
	if ownClaimCovers(norm, st.Patterns) {
		return AutoClaimResult{Reason: AutoClaimCovered}, nil
	}
	// A claim of another repository is in effect together with this one's only through a virtual repository that contains
	// both, so a repository outside every virtual repository reads none.
	if st.IsMember {
		covered, err := otherClaimCoversNow(ctx, qs, local, norm)
		if err != nil {
			return AutoClaimResult{}, err
		}
		if covered {
			return AutoClaimResult{Reason: AutoClaimSkipped}, nil
		}
	}
	if len(st.Patterns) >= MaxClaims {
		return AutoClaimResult{Reason: AutoClaimLimit}, nil
	}
	return AutoClaimResult{Created: true, Pattern: exactClaim(norm)}, nil
}

// exactClaim is the pattern of the exact claim of a normalized name.
func exactClaim(norm string) string { return ClaimPattern{literal: norm, kind: claimExact}.String() }

// autoClaimCheck is what the pre-commit step of an auto claim checks the decision against: whether the decision read the
// repository as a member of a virtual repository, the claims version it expects to raise to, and what the publish's shadowing
// check read.
type autoClaimCheck struct {
	member  bool
	want    int64
	checked ShadowBasis
}

// writeAutoClaim is the pre-commit step of an auto claim that AutoClaim decided to create (Q-ARCH-1118, Q-REPO-285). For a
// member of a virtual repository it takes the configuration lock of the auto claims. Then it raises the claims version,
// which takes the row of the repository: every write of a repository's claims raises the version under that row, so the
// version want (one above the decision's, and one more for each claim this transaction wrote before) says that no other
// transaction changed them; another says one did, and they are read again and decided on again.
//
// The membership and the other repositories' claims are read after the row, each by a statement of its own: a change of a
// member list locks every member's row FOR SHARE before it writes it (lockMembers), so it either committed before the raise,
// which waited for it and which a later statement sees past, or it waits for this commit and its shadowing check sees the
// package and the claim (R-REPO-048). What moved since the publish's shadowing check read it refuses the publish
// (committedExposure.confirms, errExposureChanged). A repository that became a member of a virtual repository without a remote
// member after a decision made without the configuration lock runs the publish again, which takes the lock as a member. Both
// locks end with the commit that follows. A decision that no longer holds is meta.ErrConcurrentChange, and the runner runs the
// publish again.
//
// The configuration lock comes before the repository row, as in a write of the manual claims (PutClaims). The note of the
// claim is registered here, so the change log's own pre-commit step runs after this one.
func (rt *Routing) writeAutoClaim(ctx context.Context, tx meta.Tx, local Repository, norm string, chk autoClaimCheck, by Caller) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	if chk.member || claimsLocked(tx, local.rid) {
		if err := cluster.LockConfigObject(ctx, tx, cluster.ConfigAutoClaims); err != nil {
			return err
		}
	}
	bumped, err := qs.BumpClaimsVersion(ctx, local.rid)
	if err != nil {
		return err
	}
	version := bumped.ClaimsVersion
	memberships, err := qs.MembershipsOfMember(ctx, local.rid)
	if err != nil {
		return err
	}
	committed := &committedExposure{
		qs: qs, local: local.rid, own: bumped.ConfigVersion, memberships: memberships, owners: claimOwners(chk.checked),
	}
	if ok, err := committed.confirms(ctx, chk.checked); err != nil || !ok {
		if err == nil {
			err = errExposureChanged()
		}
		return err
	}
	if err := checkOthersAfterRow(ctx, qs, local, norm, chk.member, len(memberships) > 0); err != nil {
		return err
	}
	if version != chk.want {
		own, err := qs.ListRepositoryClaims(ctx, local.rid)
		if err != nil {
			return err
		}
		if ownClaimCovers(norm, patternsOf(own)) || len(own) >= MaxClaims {
			return errClaimsChanged()
		}
	}
	pattern := exactClaim(norm)
	n, err := qs.InsertAutoClaim(ctx, q.InsertAutoClaimParams{RepoID: local.rid, Pattern: pattern, Actor: by.principalID()})
	if err != nil {
		return err
	}
	if n == 0 { // a claim of the pattern that no read above saw; no writer of claims leaves one
		return errClaimsChanged()
	}
	auto := []claimChange{{Pattern: pattern, Scope: ScopeMembers}}
	return recordClaims(ctx, tx, rt.rec, rt.notif, by, local, claimsRecord{source: SourceAuto, added: auto, journaled: auto, version: version})
}

// checkOthersAfterRow is the part of writeAutoClaim's check that reads past the repository's row: whether a claim of another
// repository in effect together with it covers the name, when the repository is a member of a virtual repository now. member is
// what the decision read; a repository that became a member since runs the publish again.
func checkOthersAfterRow(ctx context.Context, qs *q.Queries, local Repository, norm string, member, now bool) error {
	if !now {
		return nil
	}
	if !member {
		return errClaimsChanged()
	}
	covered, err := otherClaimCoversNow(ctx, qs, local, norm)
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

// exposureChecks are the checks to confirm, and whether a decision of the transaction read the repository as a member.
type exposureChecks struct {
	member bool
	checks []exposureCheck
}

var _ meta.Rewindable = (*exposureChecks)(nil)

// Checkpoint implements meta.Rewindable: a check of work rolled back to a savepoint (a copy's refused unit, storage.md Q-STOR-763) is
// not confirmed at the commit, so a name the transaction no longer publishes cannot refuse it (Q-STOR-776).
func (ec *exposureChecks) Checkpoint() func() {
	n, member := len(ec.checks), ec.member
	return func() { ec.checks, ec.member = ec.checks[:n], member }
}

// exposureCheck is what the shadowing check of one name read, with the name as the format normalizes it.
type exposureCheck struct {
	norm  string
	basis ShadowBasis
}

// confirmExposure confirms, in the publish's pre-commit step, what the shadowing check of a first publish read whose auto claim
// writes nothing (R-REPO-048, Q-ARCH-1118). The step takes the repository's row FOR NO KEY UPDATE (HoldRepositoryForPublish): a
// change of a member list that lists the repository or of a virtual repository that lists it (both lock it FOR SHARE), its own
// update (FOR UPDATE) and a write of its claims (FOR NO KEY UPDATE) wait for it or have committed before. After it the step reads the
// memberships and the versions, takes the rows of the remote members and of the claims' repositories FOR KEY SHARE in id order,
// which their updates and deletes wait for, and, where the check read claims of other repositories, reads them after the
// configuration lock (4, 5), which every write of manual claims takes first. What moved refuses the publish (errExposureChanged), unless a claim of the repository covers the name now: that claim
// keeps every remote member from the name, and a write that removes it waits for the row. Nothing is written, so no ETag moves. The
// step runs once per transaction and repository, for all its names. member is what the decision read; with an auto claim of this
// transaction still to be written, the step takes (4, 5) first, in the order of Q-REPO-285.
func confirmExposure(tx meta.Tx, local Repository, norm string, checked ShadowBasis, member bool) {
	check := exposureCheck{norm: norm, basis: checked}
	if ec, ok := tx.Value(exposureChecksKey{local.rid}).(*exposureChecks); ok {
		ec.checks = append(ec.checks, check)
		ec.member = ec.member || member
		return
	}
	ec := &exposureChecks{member: member, checks: []exposureCheck{check}}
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
	if (ec.member && len(pending) > 0) || claimsLocked(tx, local.rid) {
		if err := cluster.LockConfigObject(ctx, tx, cluster.ConfigAutoClaims); err != nil {
			return err
		}
	}
	held, err := qs.HoldRepositoryForPublish(ctx, local.rid)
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
		qs: qs, local: local.rid, own: held.ConfigVersion, memberships: memberships, owners: claimOwners(bases...),
	}
	var own []string
	for _, c := range ec.checks {
		ok, err := committed.confirms(ctx, c.basis)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if own == nil {
			rows, err := qs.ListRepositoryClaims(ctx, local.rid)
			if err != nil {
				return err
			}
			own = append(patternsOf(rows), pending...)
		}
		if !ownClaimCovers(c.norm, own) {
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

// otherClaimCoversNow reads the claims of the other repositories of the format as they are committed and reports whether
// one that is in effect together with the repository covers the name.
func otherClaimCoversNow(ctx context.Context, qs *q.Queries, local Repository, norm string) (bool, error) {
	others, err := qs.ListOtherClaims(ctx, q.ListOtherClaimsParams{RepoID: local.rid, Format: local.Format})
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

// ownClaimCovers reports whether a claim of the repository itself covers the name: the first of the two checks of the auto
// claim of a first publish (R-REPO-023).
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
// one covers the name: an auto claim must not take a name from another repository, so none is created. The replay of a
// journaled auto claim applies the same two checks to the restored claims (R-REPO-061, Q-REPO-250).
func otherClaimCovers(norm string, others []q.ListOtherClaimsRow) bool {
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
