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
// that repository (R-AUTHZ-039), never a role or a capability; under DerivedReadOnly they give read only (Q-CI-100), and all
// of them are under the contribution's caps. The triggering user is no term: its bound applies at use time, so what the
// exchange holds is a ceiling of what the token may do.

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
	// accounts maps each active service account of the bundle to its groups' principal IDs (the exchange reads them).
	accounts map[string][]string
}

// CIScopeOf resolves a bundle against the installed index; accounts maps the active service accounts of the bundle to their
// groups, and an account it lacks gives nothing. Before the first index exists (never on a replica that serves) the view holds
// nothing and knows no repository.
func (e *Engine) CIScopeOf(f *claims.Frozen, accounts map[string][]string) CIScope {
	idx := e.Index()
	if idx == nil || f == nil {
		return CIScope{e: e}
	}
	sub := Subject{Kind: principal.KindCI, Name: "ci-exchange", CI: f, Mappings: f.Mappings}
	return CIScope{e: e, idx: idx, g: idx.CIGrants(sub), accounts: accounts}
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
		ids := c.ownPrincipals()
		if derivedAdmits(c, act) {
			ids = append(ids, s.derivedPrincipals(c)...)
			for _, id := range s.activeAccounts(c) {
				if g, ok := s.idx.accounts[r.ID][id]; ok && g.actions.Has(act) {
					return true
				}
			}
		}
		for _, id := range ids {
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

// ownPrincipals are the mapping principal and the listed groups of the contribution.
func (c *ciContribution) ownPrincipals() []string {
	out := make([]string, 0, 1+len(c.groups))
	if c.pid != "" {
		out = append(out, c.pid)
	}
	return append(out, c.groups...)
}

// derivedPrincipals are the principals of the contribution's grant kinds of R-CI-024 whose policy grants it carries: its
// claim groups and its active service accounts with their groups.
func (s CIScope) derivedPrincipals(c *ciContribution) []string {
	out := slices.Clone(c.m.ClaimGroups)
	for _, id := range s.activeAccounts(c) {
		out = append(out, id)
		out = append(out, s.accounts[id]...)
	}
	return out
}

// activeAccounts are the contribution's service accounts that are active, those s.accounts holds.
func (s CIScope) activeAccounts(c *ciContribution) []string {
	var out []string
	for _, id := range c.m.ServiceAccounts {
		if _, active := s.accounts[id]; active {
			out = append(out, id)
		}
	}
	return out
}

// derivedAdmits reports whether the derived principals of a contribution may give the action: read only under DerivedReadOnly
// (Q-CI-100); a project tier carries none (Q-CI-99). The contribution's own caps are admits'.
func derivedAdmits(c *ciContribution, act Action) bool {
	return c.project == "" && (!c.m.DerivedReadOnly || act == Read)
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
		s.textItems(c, s.derivedPrincipals(c), func(a Action) bool { return c.admits(a) && derivedAdmits(c, a) }, add)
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
	accounts := s.activeAccounts(c)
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
