package authz

import (
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The questions the token exchange asks the index about the bundle it is about to issue (R-CI-007, steps 8 and
// 10, work package W4 of docs/developer/ci-federation.md): whether the token's grants hold an item that the text of the
// inline grants cannot decide (a policy or group
// grant, a class or a format filter against a key), and which `<action>:<selector>` items the policy and group
// grants give, for the `scope` member of the answer. The answers are the index's, in memory: the exchange asks
// them inside its transaction, which calls no other service (R-ARCH-019).
//
// The grants derived from the job's subject (R-CI-024, Q-CI-108) count as principals of their contribution: its claim
// groups, and its service accounts that are active, with their groups and, for an account of a repository, its actions on
// that repository (R-AUTHZ-039), never a role or a capability; under DerivedReadOnly they give read only (Q-CI-100). The
// triggering user is no term: its bound applies at use time, so what the exchange holds is a ceiling of what the token may do.

// textGrant is one policy entry of a CI mapping principal, of a group or of a service account as the policy writes it: the
// policy's project ("" for a global policy), its selectors as text, and the actions the entry gives on at least one
// repository the selectors cover (a virtual repository keeps read and manage only, as for the grants).
type textGrant struct {
	project   string
	selectors []string
	actions   ActionSet
}

// CIScope is the view of one CI bundle on the index of the replica.
type CIScope struct {
	e   *Engine
	idx *Index
	g   CIGrantSet
	// sub is the bundle as a subject without a scope, which DeploysPackage decides as a request of the token would be.
	sub Subject
}

// CIScopeOf resolves a bundle against the installed index; accounts maps the active service accounts of the bundle to their
// groups, and an account it lacks gives nothing. The triggering user is no term (Q-CI-108). Before the first index exists (never on
// a replica that serves) the view holds nothing and knows no repository.
func (e *Engine) CIScopeOf(f *claims.Frozen, accounts map[string][]string) CIScope {
	idx := e.Index()
	if idx == nil || f == nil {
		return CIScope{e: e}
	}
	sub := Subject{Kind: principal.KindCI, Name: "ci-exchange", CI: f, Mappings: f.Mappings}
	for id, groups := range accounts {
		p := CIPrincipal{ID: id, Kind: principal.KindServiceAccount, Active: true}
		for _, g := range groups {
			p.Groups = append(p.Groups, principal.GroupRef{ID: g})
		}
		sub.CIPrincipals = append(sub.CIPrincipals, p)
	}
	return CIScope{e: e, idx: idx, g: idx.CIGrants(sub), sub: sub}
}

// DeploysPackage reports whether the token's grants allow deploy of the package in at least one local repository of the format,
// decided as a publish of the token would be decided on that repository (its grants with their package and path patterns, the
// caps and bounds of its contributions, the ownership of the package), with no scope: the question of npm's trusted publishing
// before it binds the token to the package (formats/npm.md R-NPM-022). Nothing is audited or counted.
func (s CIScope) DeploysPackage(format, name string) bool {
	if s.idx == nil || format == "" || name == "" {
		return false
	}
	for _, r := range s.idx.repos {
		if r.Class != repository.Local || r.Format != format {
			continue
		}
		c := s.e.atPackage(s.idx, Coordinate{
			Repository: r.Name, Class: repository.Local, Format: format, Kind: KindWrite, Package: name, Actions: []Action{Deploy},
		})
		if s.e.evaluate(s.idx, s.sub, c).Outcome == Allow {
			return true
		}
	}
	return false
}

// PublishesPackageIn reports whether the token's grants allow a publish of the package to the repository named ("<project>/<key>"),
// decided as a publish of the token would be decided there, with no scope (formats/vsx.md R-VSX-027, Q-CI-149): a local repository of
// the format decides deploy of the package; a virtual one of the format decides its gate's read and deploy in its deploy target, which
// must be a local repository of the format (authorization.md R-AUTHZ-009 rule 5). target is the repository the publish lands in. A name
// that names no such repository is false, as a publish that is not allowed: the exchange answers both alike. Nothing is audited or
// counted.
func (s CIScope) PublishesPackageIn(repo, format, name string) (target string, ok bool) {
	if s.idx == nil || format == "" || name == "" {
		return "", false
	}
	key, err := qname.ParseRepo(repo)
	if err != nil {
		return "", false
	}
	r := s.idx.repo(key)
	if r == nil || r.Format != format || r.disabled {
		return "", false
	}
	t := r
	if r.Class == repository.Virtual {
		t = s.idx.repo(r.deployTarget)
	}
	if t == nil || t.Class != repository.Local || t.Format != format || t.disabled {
		return "", false
	}
	c := s.e.atPackage(s.idx, Coordinate{Repository: r.Name, Class: r.Class, Format: format, Kind: KindWrite, Package: name, Actions: []Action{Deploy}})
	if s.e.evaluate(s.idx, s.sub, c).Outcome != Allow {
		return "", false
	}
	return t.Name.String(), true
}

// Held reports whether the token's grants hold the action on at least one repository the selector covers: the
// policy and group grants of every contribution, those of its derived principals and its inline grants, each under its
// contribution's cap and, for a project tier, its project's bound; never manage (R-CI-012, R-CI-013, Q-CI-26). Package and
// path patterns do not matter here: an item names a repository and an action, and the stored scope is the ceiling at use
// time (R-AUTHZ-013).
func (s CIScope) Held(a claims.Action, selector string) bool {
	if s.idx == nil {
		return false
	}
	sel, err := parseSelector(selector, instanceContext)
	if err != nil {
		return false
	}
	act := Action(a)
	for _, r := range s.idx.repos {
		if sel.matches(r.repoView) && s.holdsOn(act, r) {
			return true
		}
	}
	return false
}

// holdsOn is Held for one repository.
func (s CIScope) holdsOn(act Action, r *repoInfo) bool {
	if r.Class == repository.Virtual && act != Read {
		return false
	}
	for i := range s.g.contributions {
		c := &s.g.contributions[i]
		if !c.admits(act) {
			continue
		}
		if _, ok := c.accountGrant(s.idx, r, act); ok {
			return true
		}
		for _, id := range c.principalsFor(act) {
			for _, gr := range s.idx.grantsFor(r.ID, id) {
				if (c.project == "" || gr.project == c.project) && gr.actions.Has(act) {
					return true
				}
			}
		}
		for _, ig := range c.inlineFor(r) {
			if slices.Contains(ig.Actions, claims.Action(act)) && s.e.compile.selectorsMatch(ig.Repositories, qname.Context{}, r.repoView) {
				return true
			}
		}
	}
	return false
}

// PolicyItems lists the items of the token's policy and group grants in the grammar of the `scope` parameter,
// `<action>:<selector>`, the selectors as the policies write them, each once: per contribution, per policy entry
// of its mapping principal, of its groups and then of its derived principals, per selector, per action in the order read,
// annotate, deploy, overwrite, delete; then the repositories its service accounts act on as accounts of the repository. A
// contribution's cap and project bound apply, and DerivedReadOnly to the derived principals; manage never appears
// (R-CI-007, R-CI-013).
func (s CIScope) PolicyItems() []string {
	if s.idx == nil {
		return nil
	}
	var out []string
	add := func(item string) {
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	for i := range s.g.contributions {
		c := &s.g.contributions[i]
		s.textItems(c, c.ownPrincipals(), c.admits, add)
		s.textItems(c, c.derived, func(a Action) bool { return c.admits(a) && derivedAdmits(c, a) }, add)
		s.accountItems(c, add)
	}
	return out
}

// itemActions are the actions of the items, in their order; manage is never one.
func itemActions() [5]Action { return [...]Action{Read, Annotate, Deploy, Overwrite, Delete} }

// textItems adds the items of the policy entries of the principals that the contribution may give.
func (s CIScope) textItems(c *ciContribution, ids []string, gives func(Action) bool, add func(string)) {
	for _, id := range ids {
		for _, tg := range s.idx.ciTexts[id] {
			if c.project != "" && tg.project != c.project {
				continue
			}
			for _, sel := range tg.selectors {
				for _, a := range itemActions() {
					if tg.actions.Has(a) && gives(a) {
						add(string(a) + ":" + sel)
					}
				}
			}
		}
	}
}

// accountItems adds the items of the contribution's service accounts that are accounts of a repository (R-AUTHZ-039): each
// action the account holds there, on the repository's instance name, the repositories in the order of their names.
func (s CIScope) accountItems(c *ciContribution, add func(string)) {
	accounts := c.accounts
	if len(accounts) == 0 {
		return
	}
	var repos []*repoInfo
	for repoID, byAccount := range s.idx.accounts {
		r := s.idx.byID[repoID]
		if r != nil && slices.ContainsFunc(accounts, func(id string) bool { _, ok := byAccount[id]; return ok }) {
			repos = append(repos, r)
		}
	}
	slices.SortFunc(repos, func(a, b *repoInfo) int { return strings.Compare(a.Name.String(), b.Name.String()) })
	for _, r := range repos {
		for _, a := range itemActions() {
			if !c.admits(a) || !derivedAdmits(c, a) {
				continue
			}
			for _, id := range accounts {
				if g, ok := s.idx.accounts[r.ID][id]; ok && g.actions.Has(a) {
					add(string(a) + ":" + r.Name.String())
				}
			}
		}
	}
}
