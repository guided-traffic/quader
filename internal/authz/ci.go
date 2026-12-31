package authz

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// CI tokens in the evaluator (R-AUTHZ-014, R-CI-012, R-CI-013, R-CI-015), the seam of Q-CI-17, built by work
// package W5 of docs/developer/ci-federation.md.
//
// What a CI token carries is [claims.Frozen], read by the token validator from api_token.ci_context into the
// token cache entry (internal/auth/token.Info.CI) and handed down as Subject.CI. The evaluator never queries
// PostgreSQL for it (R-AUTHZ-015): the bundle is the subject's, the grants of policies and groups are the
// index's. The bundle is per contributing mapping (Q-CI-17 as amended): a token unites the match of the system
// tier with the matches of project tiers (R-CI-009, Q-CI-26). The rights of the subject are
//
//	⋃ over the contributions m of ((policy grants of m.Ref ∪ group grants of m.Groups ∪ m.Inline ∪ derived grants of m)
//	                                ∧ (m unbound ∨ the triggering user's own decision allows it))
//
// then the token scope as the ceiling it is for every token (R-AUTHZ-013). Only the contributions that still count
// are in the union (ciContributes, Q-CI-47, R-CI-017): those the bundle still carries (a mapping's end takes its
// contribution out, Q-CI-70), not one after its own ExpiresAt, and not one whose mapping an index at least as fresh as
// the bundle's AuthzEpoch no longer holds as enabled with an active principal at the contribution's grant version.
// Further,
//
//   - the policy grants of m are those of the policies whose entries name the mapping principal
//     "ci:<issuer>/<mapping>" (Index.ci resolves the name); for a project tier only the project's own policies
//     count (Q-CI-26);
//   - the group grants of m are those of the groups m lists, by principal ID (R-CI-013), because the stage resolves
//     no group membership for a mapping principal: a group deleted since holds no grant, and one created again under
//     its name is another principal (R-AUTHZ-002); a project tier lists no groups (Q-CI-26), and a bundle that names
//     some for one is not trusted with them;
//   - the inline grants of m are matched like the elements of a token scope (one matcher for policies, scopes
//     and CI grants, R-AUTHZ-014); for a project tier only against the repositories of m.Project, so `@any`
//     means "every repository of the project"; they name the project's repositories by bare key (R-AUTHZ-004),
//     and a repository is not moved out of the project while one of them names it (R-REPO-060);
//   - the derived grants of m (R-CI-024, system tier only) are the policy grants of its claim groups and of its
//     service accounts that are active, with their groups, and an account's actions on its own repository
//     (R-AUTHZ-039); never a role or a capability, and read only under m.DerivedReadOnly (Q-CI-100). The stage
//     read the accounts' status and groups at the request (Subject.CIPrincipals, Q-AUTH-666);
//   - m.TriggeringUser bounds m alone (Q-AUTHZ-421): what m gives counts only where the user's own decision on the
//     same coordinate allows the action too (Q-AUTHZ-422, userAllows), and a user who is no longer active or that
//     the stage did not find allows nothing. A read a public level admits is decided before the grants and is
//     never bound (R-AUTHZ-035 rule 3).
//
// A CI token never holds manage, never a system role (rolesOf) and never a project administration
// (mayAdminister); its only project role is the Owner role a project's provisioning choice gives while its writer is
// the project's Owner (RoleOn, ciProvisionedRole, R-CI-041). It has no user identity and no auto-join group
// (R-AUTHZ-002). A CI subject without a bundle
// holds nothing: the validator refuses such a token, so the case is a defect and fails closed.

// CIRepository is the repository identity of a CI token: the owner identity "ci:<issuer>:repo:<id>" of
// package ownership (R-CI-015, R-AUTHZ-018), the repository of the normalised identity (R-CI-031). Issuer is the
// issuer's name, IssuerID its immutable ID; the ownership store keeps the ID, the API shows the name. RepositoryPath
// is the display value.
type CIRepository struct {
	Issuer         string
	IssuerID       string
	RepositoryID   string
	RepositoryPath string
}

// Ref is the reference of the owner identity, "ci:<issuer>:repo:<repository id>".
func (p CIRepository) Ref() string { return "ci:" + p.Issuer + ":repo:" + p.RepositoryID }

// CIRepository returns the repository identity of a CI subject; ok is false for every other subject and
// for a CI token whose identity names no repository.
func (s Subject) CIRepository() (CIRepository, bool) {
	if s.CI == nil || s.CI.RepositoryID == "" || s.CI.IssuerID == "" {
		return CIRepository{}, false
	}
	return CIRepository{Issuer: s.CI.Issuer, IssuerID: s.CI.IssuerID, RepositoryID: s.CI.RepositoryID, RepositoryPath: s.CI.RepositoryPath}, true
}

// ciContribution is one contributing mapping of a CI subject resolved against the index of the request.
type ciContribution struct {
	m claims.FrozenMapping
	// name is the mapping principal's name, "<issuer>/<mapping>"; pid its ID in the index, "" when no policy
	// entry names it (then it holds no policy grant).
	name, pid string
	// groups are the principal IDs of the listed groups (system tier only).
	groups []string
	// project is the quader project ID of a project tier, "" for the system tier. The inline grants of
	// every contribution are read in the instance context: Freeze wrote a project tier's bare keys as
	// instance selectors (Q-CI-67), and inlineFor bounds such a tier to its project (R-AUTHZ-026).
	project string
	// derived are the principals of the grant kinds of R-CI-024 whose policy grants the contribution carries (Q-CI-108): its
	// claim groups and its active service accounts with their groups; accounts are those active accounts alone, whose actions
	// on their own repository count as well (R-AUTHZ-039). Neither ever gives a role, a capability or manage; the system tier
	// only (Q-CI-99), and under DerivedReadOnly read only (derivedAdmits).
	derived, accounts []string
	// bound says the contribution is bound to the triggering user (R-CI-024, Q-AUTHZ-421); user is that user's own subject, nil
	// when the user allows nothing: not active, not a user, or unknown to the principal cache.
	bound bool
	user  *Subject
}

// CIGrantSet is the grants of one CI subject resolved against the index of a request: the contributions of
// its bundle with their principals and their bounds. It is built once per decision from the token's own data
// and the index, with no query.
type CIGrantSet struct {
	contributions []ciContribution
	// asked memoises the triggering users' own decisions for the decision or the listing the set was built for (Q-AUTHZ-422);
	// nil when no contribution is bound.
	asked *userAnswers
}

// CIPrincipal is a principal a CI token's bundle names besides its mappings (R-CI-024): the triggering user of a contribution or
// one of its service accounts, as the authentication stage read it from the principal cache at the request (Q-AUTH-666).
type CIPrincipal struct {
	ID       string
	Kind     principal.Kind
	Name     string
	Active   bool
	External bool
	Groups   []principal.GroupRef
}

// ciPrincipal is the principal of the subject's bundle with the ID, as the stage read it; ok is false for one it did not find.
func (s Subject) ciPrincipal(id string) (CIPrincipal, bool) {
	for _, p := range s.CIPrincipals {
		if p.ID == id {
			return p, true
		}
	}
	return CIPrincipal{}, false
}

// activeCIMappings maps the active CI mappings of a snapshot to their grant versions (Q-CI-47, R-CI-017).
func activeCIMappings(rows []q.CiMappingsActiveRow) map[string]int64 {
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.ID] = r.GrantVersion
	}
	return out
}

// ciContributes reports whether a contribution of the bundle still gives its grants (Q-CI-47, R-CI-017): not after its
// own expiry (claims.FrozenMapping.ExpiresAt, a project tier's maxTtlSeconds), and not once its mapping is no longer
// active or was narrowed since the exchange, which an index at least as fresh as the token's exchange decides. The
// first line is the bundle itself: a mapping's disable, delete or narrowing takes the contribution out of every token
// that carries it and the token cache reads the token again, within the revocation bound (internal/ci RevokeMappingTx,
// Q-CI-70). This check is the second line, for a bundle the restored database still holds until the journal's replay
// ends the contribution again: every such write also notifies the area authz, and the exchange read the epoch after the
// issuer row FOR SHARE, so an index at the bundle's epoch or later holds every contributing mapping that is still
// enabled with an active principal, at its current grant version. An older index cannot know a mapping created just
// before the exchange: the token's issuance is the newer evidence, and the contribution stays until the index catches
// up, within the bound of R-AUTHZ-028.
func (x *Index) ciContributes(f *claims.Frozen, m claims.FrozenMapping, now time.Time) bool {
	if m.ExpiredAt(now) {
		return false
	}
	if x.label.AuthzEpoch < f.AuthzEpoch {
		return true
	}
	v, ok := x.ciActive[m.ID]
	return ok && v == m.GrantVersion
}

// CIGrants resolves the bundle of a CI subject against the index. A subject without Subject.CI yields an empty
// set that allows nothing. A contribution that ended or whose mapping is no longer active is left out
// (ciContributes).
func (x *Index) CIGrants(sub Subject) CIGrantSet { return x.ciGrantsAt(sub, time.Now()) }

func (x *Index) ciGrantsAt(sub Subject, now time.Time) CIGrantSet {
	if kindOf(sub) != kindCI || sub.CI == nil {
		return CIGrantSet{}
	}
	var out CIGrantSet
	for _, m := range sub.CI.Contributions {
		if !x.ciContributes(sub.CI, m, now) {
			continue
		}
		name := strings.TrimPrefix(m.Ref, "ci:")
		c := ciContribution{m: m, name: name, pid: x.ci[name]}
		if m.Project != nil {
			c.project = m.Project.ID
		} else {
			c.groups = m.Groups
			c.derive(sub)
		}
		if m.TriggeringUser != nil {
			c.bound, c.user = true, boundUser(sub, *m.TriggeringUser)
			if out.asked == nil {
				out.asked = &userAnswers{m: map[userAsk]bool{}}
			}
		}
		out.contributions = append(out.contributions, c)
	}
	return out
}

// derive sets the derived principals of a contribution of the system tier (Q-CI-108): its claim groups, and each of its service
// accounts the stage found active, with that account's groups. A disabled or deleted account gives nothing.
func (c *ciContribution) derive(sub Subject) {
	c.derived = slices.Clone(c.m.ClaimGroups)
	for _, id := range c.m.ServiceAccounts {
		p, ok := sub.ciPrincipal(id)
		if !ok || !p.Active || p.Kind != principal.KindServiceAccount {
			continue
		}
		c.accounts = append(c.accounts, id)
		c.derived = append(c.derived, id)
		for _, g := range p.Groups {
			c.derived = append(c.derived, g.ID)
		}
	}
}

// boundUser is the subject whose own decision bounds a contribution bound to the user id (Q-AUTHZ-422): the user with its groups
// and external flag as the stage read them, on the request's endpoint and through its Bastion, without a credential's ceiling and
// without any CI part. nil when the user allows nothing: not found, not active, or not a user.
func boundUser(sub Subject, id string) *Subject {
	p, ok := sub.ciPrincipal(id)
	if !ok || !p.Active || p.Kind != principal.KindUser {
		return nil
	}
	return &Subject{
		Kind: p.Kind, ID: p.ID, Name: p.Name, Groups: slices.Clone(p.Groups), External: p.External,
		Endpoint: sub.Endpoint, CacheFill: sub.CacheFill, ExposureRules: sub.ExposureRules, Bastion: sub.Bastion,
	}
}

// userAnswers memoises the triggering users' own decisions of one CI grant set (Q-AUTHZ-422): a listing asks the same user about
// many rows, a decision the same coordinate for every bound contribution.
type userAnswers struct {
	mu sync.Mutex
	m  map[userAsk]bool
}

// userAsk is one question to a triggering user's own decision: the user, the action and the coordinate without its actions and its
// version, which only the endpoint's exposure reads (Q-VULN-81): the request's own decision applied that ceiling before its grants.
type userAsk struct {
	user              string
	action            Action
	repo, addressed   qname.Repo
	class             repository.Class
	format, pkg, path string
	kind              RequestKind
	part              Part
	listing           bool
}

func askOf(user string, a Action, c Coordinate) userAsk {
	return userAsk{
		user: user, action: a, repo: c.Repository, addressed: c.Addressed, class: c.Class, format: c.Format,
		pkg: c.Package, path: c.Path, kind: c.Kind, part: c.Part, listing: c.Listing,
	}
}

// userAllows reports whether the bound of a contribution admits the action on the coordinate (Q-AUTHZ-421, Q-AUTHZ-422): true for an
// unbound contribution; for a bound one, the user's own decision of that action on the same coordinate: its grants, project roles,
// capabilities, levels and external flag, under the request's endpoint and Bastion, without a scope and without a CI part. It is only
// ever intersected with what the contribution gives, so what the user may do beyond the mapping's grant is never reached.
func (e *Engine) userAllows(g CIGrantSet, idx *Index, c *ciContribution, a Action, coord Coordinate) bool {
	switch {
	case !c.bound:
		return true
	case c.user == nil:
		return false
	}
	k := askOf(c.user.ID, a, coord)
	g.asked.mu.Lock()
	v, ok := g.asked.m[k]
	g.asked.mu.Unlock()
	if ok {
		return v
	}
	uc := coord
	uc.Actions = []Action{a}
	v = e.evaluate(idx, *c.user, uc).Outcome == Allow
	g.asked.mu.Lock()
	g.asked.m[k] = v
	g.asked.mu.Unlock()
	return v
}

// ciInlineSource names an inline grant in the sources of a decision (R-AUTHZ-029): "ci-inline:<issuer>/<mapping>#<n>",
// the counterpart of the explanation's {"kind": "ci-inline", "ordinal": n} (R-AUTHZ-014).
func ciInlineSource(name string, ordinal int) string {
	return "ci-inline:" + name + "#" + strconv.Itoa(ordinal)
}

// admits reports whether the contribution may give the action at all: never manage (R-CI-013). The bound of a
// project tier to its repositories is inlineFor's. A fork's pipeline has no token to bound (R-CI-012).
func (c *ciContribution) admits(a Action) bool {
	return a != Manage
}

// derivedAdmits reports whether the derived principals of a contribution may give the action: read only under DerivedReadOnly
// (Q-CI-100); a project tier carries none (Q-CI-99). That a CI token never holds manage is admits'.
func derivedAdmits(c *ciContribution, act Action) bool {
	return c.project == "" && (!c.m.DerivedReadOnly || act == Read)
}

// ownPrincipals are the mapping principal and the listed groups of the contribution.
func (c *ciContribution) ownPrincipals() []string {
	out := make([]string, 0, 1+len(c.groups))
	if c.pid != "" {
		out = append(out, c.pid)
	}
	return append(out, c.groups...)
}

// principalsFor are the principals whose policy grants the contribution carries for the action: its own, and its derived ones
// where derivedAdmits lets them give it.
func (c *ciContribution) principalsFor(a Action) []string {
	ids := c.ownPrincipals()
	if derivedAdmits(c, a) {
		ids = append(ids, c.derived...)
	}
	return ids
}

// accountGrant is the actions one of the contribution's active service accounts holds on its own repository r (R-AUTHZ-039) that
// give the action, the first such account; ok is false for none or where derivedAdmits refuses the action.
func (c *ciContribution) accountGrant(idx *Index, r *repoInfo, a Action) (accountGrant, bool) {
	if !derivedAdmits(c, a) {
		return accountGrant{}, false
	}
	for _, id := range c.accounts {
		if g, ok := idx.accounts[r.ID][id]; ok && g.actions.Has(a) {
			return g, true
		}
	}
	return accountGrant{}, false
}

// ciGrantedBy is `granted` of R-AUTHZ-015 for a CI subject: the sources of every grant of every contribution that gives the
// action on the coordinate and whose bound admits it (Q-AUTHZ-421). bounded reports that a contribution gave the action and its
// triggering user's own decision took it away, the reason deny.triggering-user when nothing else gives it. t, when set, records
// each source that counts and that a CI token never holds manage (R-AUTHZ-024).
func (e *Engine) ciGrantedBy(g CIGrantSet, idx *Index, a Action, r *repoInfo, coord Coordinate, t *trace) (out []string, bounded bool) {
	repoLevel, pkg, path := coord.Package == "" && coord.Path == "", coord.Package, coord.Path
	for i := range g.contributions {
		c := &g.contributions[i]
		if !c.admits(a) {
			t.ciCaps(a)
			continue
		}
		mark := t.sourceMark()
		var claimer func(string, string)
		if t != nil {
			claimer = func(id, policy string) { t.source(policySource(policy, id)) }
		}
		by := c.principalGrants(idx, a, r, repoLevel, pkg, path, claimer)
		if ag, ok := c.accountGrant(idx, r, a); ok {
			by = append(by, ag.source)
			t.source(accountSource(ag.source))
		}
		for n, ig := range c.inlineFor(r) {
			if e.inlineAllows(qname.Context{}, ig, a, r, repoLevel, pkg, path) {
				by = append(by, ciInlineSource(c.name, n))
				if t != nil {
					t.source(inlineSource(c, n, ig))
				}
			}
		}
		if len(by) > 0 && !e.userAllows(g, idx, c, a, coord) {
			t.drop(mark) // the bound took this contribution's grants away: they are no source of the decision
			bounded = true
			continue
		}
		out = append(out, by...)
	}
	return out, bounded
}

// principalGrants lists the policies of the contribution's principals for the action (principalsFor) that give it; claimer, when
// set, is told the principal and the policy of each.
func (c *ciContribution) principalGrants(idx *Index, a Action, r *repoInfo, repoLevel bool, pkg, path string, claimer func(principalID, policy string)) []string {
	var out []string
	for _, id := range c.principalsFor(a) {
		for _, gr := range idx.grantsFor(r.ID, id) {
			if c.countsPolicy(gr) && gr.actions.Has(a) && gr.res.matchesIn(r, repoLevel, pkg, path) {
				out = append(out, gr.policy)
				if claimer != nil {
					claimer(id, gr.policy)
				}
			}
		}
	}
	return out
}

// countsPolicy reports whether a policy's grant to one of the contribution's principals counts for it: a project tier is granted by its
// project's policies only (Q-CI-26).
func (c *ciContribution) countsPolicy(g grant) bool { return c.project == "" || g.project == c.project }

// inlineFor returns the inline grants of the contribution that may cover the repository: all of them for the
// system tier, none for a repository outside the project of a project tier (R-AUTHZ-026). The index is the
// ordinal of the grant in the bundle.
func (c *ciContribution) inlineFor(r *repoInfo) []claims.InlineGrant {
	if c.project != "" && r.projectID != c.project {
		return nil
	}
	return c.m.Inline
}

// inlineAllows matches one inline grant like an element of a token scope (R-AUTHZ-013, R-AUTHZ-014): the action,
// the repository selectors, the package and path patterns with the name rule of the repository's format. A
// pattern that does not compile matches nothing. On a virtual repository only read has an effect, as for
// policy grants.
func (e *Engine) inlineAllows(in qname.Context, g claims.InlineGrant, a Action, r *repoInfo, repoLevel bool, pkg, path string) bool {
	res, ok := e.inlineSet(in, g, a, r)
	return ok && res.matchesIn(r, repoLevel, pkg, path)
}

// inlineSet is the packages and paths of the repository on which an inline grant gives the action; ok is false where it gives it on none.
func (e *Engine) inlineSet(in qname.Context, g claims.InlineGrant, a Action, r *repoInfo) (resourceSet, bool) {
	if !slices.Contains(g.Actions, claims.Action(a)) {
		return resourceSet{}, false
	}
	if r.Class == repository.Virtual && a != Read {
		return resourceSet{}, false
	}
	if !e.compile.selectorsMatch(g.Repositories, in, r.repoView) {
		return resourceSet{}, false
	}
	var pInc, pExc, fInc, fExc []string
	if g.Packages != nil {
		pInc, pExc = g.Packages.Include, g.Packages.Exclude
	}
	if g.Paths != nil {
		fInc, fExc = g.Paths.Include, g.Paths.Exclude
	}
	pkgs, err := e.compile.set(dimPackage, pInc, pExc, r.Format, e.namesOf(r.Format))
	if err != nil {
		return resourceSet{}, false
	}
	paths, err := e.compile.set(dimPath, fInc, fExc, r.Format, pathFoldIn(e.o.Formats, r.Format))
	if err != nil {
		return resourceSet{}, false
	}
	return resourceSet{packages: pkgs, paths: paths}, true
}

// inlineNarrowed reports whether an inline grant holds a package or a path pattern.
func inlineNarrowed(ig claims.InlineGrant) (packages, paths bool) {
	return ig.Packages != nil && len(ig.Packages.Include)+len(ig.Packages.Exclude) > 0,
		ig.Paths != nil && len(ig.Paths.Include)+len(ig.Paths.Exclude) > 0
}

// ciReadShape is readShape's grant part for a CI subject: whether any grant gives read on the repository, and whether one of them
// admits every package of it. A contribution bound to the triggering user never admits every package (Q-AUTHZ-424): the user's own
// decision is asked row by row.
func (e *Engine) ciReadShape(g CIGrantSet, idx *Index, r *repoInfo) (anyRead, unrestricted bool) {
	for i := range g.contributions {
		c := &g.contributions[i]
		every := false
		for _, id := range c.principalsFor(Read) {
			for _, gr := range idx.grantsFor(r.ID, id) {
				if gr.actions.Has(Read) && c.countsPolicy(gr) {
					anyRead = true
					every = every || gr.res.unrestrictedPackages()
				}
			}
		}
		if _, ok := c.accountGrant(idx, r, Read); ok {
			anyRead, every = true, true // an account's actions cover every package of its repository (R-AUTHZ-039)
		}
		for _, ig := range c.inlineFor(r) {
			if !slices.Contains(ig.Actions, claims.Read) || !e.compile.selectorsMatch(ig.Repositories, qname.Context{}, r.repoView) {
				continue
			}
			anyRead = true
			if pkgs, paths := inlineNarrowed(ig); !pkgs && !paths {
				every = true
			}
		}
		unrestricted = unrestricted || (every && !c.bound)
	}
	return anyRead, unrestricted
}

// ciActsEverywhere is actsEverywhere's grant part for a CI subject: a contribution that admits the action and a grant of its
// principals, its account's actions on its repository, or an inline grant, that gives it on the repository without a pattern. A
// contribution bound to the triggering user never acts everywhere (Q-AUTHZ-424).
func (e *Engine) ciActsEverywhere(g CIGrantSet, idx *Index, r *repoInfo, a Action) bool {
	for i := range g.contributions {
		c := &g.contributions[i]
		if !c.admits(a) || c.bound {
			continue
		}
		for _, id := range c.principalsFor(a) {
			for _, gr := range idx.grantsFor(r.ID, id) {
				if gr.actions.Has(a) && c.countsPolicy(gr) && gr.res.unrestrictedPackages() {
					return true
				}
			}
		}
		if _, ok := c.accountGrant(idx, r, a); ok {
			return true
		}
		for _, ig := range c.inlineFor(r) {
			pkgs, paths := inlineNarrowed(ig)
			if !pkgs && !paths && e.inlineAllows(qname.Context{}, ig, a, r, true, "", "") {
				return true
			}
		}
	}
	return false
}

// ciReadsByPath is readsByPath for a CI subject: a contribution's grant or inline grant that gives read on the repository and
// narrows paths, or any read of a contribution bound to the triggering user, whose own grants may tell paths apart (Q-AUTHZ-424);
// unless an unbound contribution reads every package and path of it.
func (e *Engine) ciReadsByPath(g CIGrantSet, idx *Index, r *repoInfo) bool {
	byPath := false
	for i := range g.contributions {
		c := &g.contributions[i]
		reads, every, paths := false, false, false
		for _, id := range c.principalsFor(Read) {
			for _, gr := range idx.grantsFor(r.ID, id) {
				if !gr.actions.Has(Read) || !c.countsPolicy(gr) {
					continue
				}
				reads, every, paths = true, every || gr.res.unrestrictedPackages(), paths || gr.res.narrowsPaths()
			}
		}
		if _, ok := c.accountGrant(idx, r, Read); ok {
			reads, every = true, true
		}
		for _, ig := range c.inlineFor(r) {
			if !slices.Contains(ig.Actions, claims.Read) || !e.compile.selectorsMatch(ig.Repositories, qname.Context{}, r.repoView) {
				continue
			}
			pkgs, ps := inlineNarrowed(ig)
			reads, every, paths = true, every || (!pkgs && !ps), paths || ps
		}
		switch {
		case !reads:
		case c.bound:
			byPath = true
		case every:
			return false
		default:
			byPath = byPath || paths
		}
	}
	return byPath
}

// ciWrite is what the ownership check needs to know of a CI subject's write on the index (R-CI-015,
// R-AUTHZ-018): whether an inline grant with ownership bind_project allows one of the coordinate's write actions
// (then ownership is checked whatever the repository's packageOwnership says), and the owners a claim by a
// publish records under rule 2: the project identity only when a bind_project grant allows deploy, otherwise
// the principals of every grant that allows deploy (a mapping's policy entry or its inline grant with
// ownership none makes the mapping the owner, a listed group's grant the group, a derived principal's grant that
// principal). Only the contributions whose bound admits the action count (Q-AUTHZ-424).
type ciWrite struct {
	binds       bool
	bindsDeploy bool
	// principals are the principal IDs of the grants that allow deploy; mappings the names (<issuer>/<mapping>)
	// of the mappings whose inline grant with ownership none allows it and whose principal the index does not
	// know (the claim resolves them in its transaction).
	principals []string
	mappings   []string
}

// ciWriteOf derives ciWrite for the write target r and the coordinate.
func (e *Engine) ciWriteOf(g CIGrantSet, idx *Index, r *repoInfo, c Coordinate) ciWrite {
	var w ciWrite
	repoLevel := c.Package == "" && c.Path == ""
	writes := c.Actions
	if len(writes) == 0 {
		writes = []Action{Deploy}
	}
	for i := range g.contributions {
		cb := &g.contributions[i]
		for _, ig := range cb.inlineFor(r) {
			if ig.ResolvedOwnership() != claims.OwnershipBindProject {
				continue
			}
			for _, a := range writes {
				if a != Read && cb.admits(a) && e.inlineAllows(qname.Context{}, ig, a, r, repoLevel, c.Package, c.Path) && e.userAllows(g, idx, cb, a, c) {
					w.binds = true
				}
			}
			if cb.admits(Deploy) && e.inlineAllows(qname.Context{}, ig, Deploy, r, repoLevel, c.Package, c.Path) && e.userAllows(g, idx, cb, Deploy, c) {
				w.bindsDeploy = true
			}
		}
	}
	if w.bindsDeploy {
		return w
	}
	add := func(id string) {
		if !slices.Contains(w.principals, id) {
			w.principals = append(w.principals, id)
		}
	}
	for i := range g.contributions {
		cb := &g.contributions[i]
		if !cb.admits(Deploy) || !e.userAllows(g, idx, cb, Deploy, c) {
			continue
		}
		cb.principalGrants(idx, Deploy, r, repoLevel, c.Package, c.Path, func(id, _ string) { add(id) })
		for _, id := range cb.accounts {
			if ag, ok := idx.accounts[r.ID][id]; ok && ag.actions.Has(Deploy) && derivedAdmits(cb, Deploy) {
				add(id) // an account that holds deploy on its repository owns what it claims there (R-AUTHZ-039)
			}
		}
		for _, ig := range cb.inlineFor(r) {
			if ig.ResolvedOwnership() != claims.OwnershipNone || !e.inlineAllows(qname.Context{}, ig, Deploy, r, repoLevel, c.Package, c.Path) {
				continue
			}
			switch {
			case cb.pid != "":
				add(cb.pid)
			case !slices.Contains(w.mappings, cb.name):
				w.mappings = append(w.mappings, cb.name)
			}
		}
	}
	return w
}

// ciIdentities are the owner identities of a CI subject other than its project (R-AUTHZ-018 rule 1, R-CI-015):
// the principal IDs of its listed groups, of its derived principals (claim groups, active service accounts and their
// groups) and the IDs the index knows for its mappings, and the references of its mappings by name, which match an owner
// row whose principal the index does not know (a mapping that no policy names). The triggering user is never one
// (Q-AUTHZ-424): the bound only narrows.
func (g CIGrantSet) ciIdentities() (ids []string, refs []string) {
	for _, c := range g.contributions {
		if c.pid != "" {
			ids = append(ids, c.pid)
		}
		ids = append(ids, c.groups...)
		ids = append(ids, c.derived...)
		refs = append(refs, "ci:"+c.name)
	}
	return ids, refs
}
