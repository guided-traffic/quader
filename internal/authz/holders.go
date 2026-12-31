package authz

import (
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The holders of a coordinate (R-AUTHZ-024, the effective read): every principal that holds actions on one coordinate of one
// repository, or on the names of one namespace of it, with the sources that give them. It is the inverse of a decision and read from
// the same index (R-AUTHZ-015): one pass over the repository's policy grants, its project's members, its service accounts and the
// system role bindings, plus the CI mappings' inline grants the caller reads from the database. It answers what the grants give, not
// a decision for one request: a token's scope, an endpoint's ceiling and a visibility level are no principal's (the read names the
// level once, Effective).

// HoldersQuery is the coordinate whose holders are asked for: a package, a path, the repository itself, or the names of a
// namespace.
type HoldersQuery struct {
	Repository qname.Repo
	// Package and Path name the coordinate as a decision takes it; both empty and Namespace empty ask the repository itself.
	Package, Path string
	// Namespace is the prefix every name of the namespace starts with, separator included ("@acme/", "acme.", "team/"); deep says
	// that a name may hold a "/" after it (catalog.NamespaceRule.Nested).
	Namespace string
	Deep      bool
}

// HolderSourceKind names how a principal holds actions on the coordinate.
type HolderSourceKind string

// The kinds of a holder's source (R-AUTHZ-024 `sources`).
const (
	// HolderPolicy is a permission policy whose entry names the principal.
	HolderPolicy HolderSourceKind = "policy"
	// HolderRole is a role in the repository's project (R-AUTHZ-026).
	HolderRole HolderSourceKind = "role"
	// HolderAccount is the repository's own service account (R-AUTHZ-039).
	HolderAccount HolderSourceKind = "account"
	// HolderSystemRole is a system role that holds content:bypass (R-AUTHZ-010).
	HolderSystemRole HolderSourceKind = "system-role"
	// HolderCIInline is an inline grant of a CI mapping (R-CI-013).
	HolderCIInline HolderSourceKind = "ci-inline"
)

// HolderSource is one way a principal holds actions on the coordinate.
type HolderSource struct {
	Kind HolderSourceKind
	// Policy is the policy's name within its project and Project its project's key, "" for a global policy; for a role, Project is
	// the repository's project and Role the project role.
	Policy, Project, Role string
	// SystemRole is the system role of a binding.
	SystemRole Role
	// Account is the stored name of the repository's service account.
	Account string
	// Ordinal is the position of a CI inline grant in its mapping, from 0; Template its repository selectors and patterns as
	// written, set for a grant that renders from a job's claims.
	Ordinal  int
	Template []string
}

// Holder is one principal that holds actions on the coordinate.
type Holder struct {
	PrincipalID string
	// Actions are what the sources give together.
	Actions ActionSet
	Sources []HolderSource
	// Covers is set for a namespace: [repository.CoversAll] when every action of Actions reaches every name of it,
	// [repository.CoversSome] when some reach only some names.
	Covers string
	// Conditional: some of the actions come from a CI inline grant whose selectors or patterns render from a job's claims, so a
	// token of the mapping holds them only for the jobs whose claims render to the coordinate (R-AUTHZ-024).
	Conditional bool
	// Bypass: a system role gives content:bypass, which passes every check of the coordinate (R-AUTHZ-018).
	Bypass bool
	// Binds: a CI inline grant with ownership bind_project gives deploy, so a job's publish is judged by the name's owners whatever the
	// repository's packageOwnership says (R-CI-015).
	Binds bool

	all ActionSet // the actions that reach every name of a namespace
}

// CIMappingGrants is a CI mapping as the effective read needs it: its principal, the project of a project's tier and its inline
// grants as stored, templates unrendered.
type CIMappingGrants struct {
	PrincipalID string
	ProjectID   string
	ProjectKey  string
	Inline      []claims.InlineGrant
}

// everyAction is the set content:bypass passes: every action of R-AUTHZ-006.
const everyAction = bitRead | bitAnnotate | bitDeploy | bitOverwrite | bitDelete | bitManage

// HoldersOn lists the holders of the coordinate on the index, ordered by principal ID; ok is false for a repository the index does
// not hold. A principal reached by no source is not listed; the built-in principal anonymous never is (no table grants it).
func (e *Engine) HoldersOn(idx *Index, hq HoldersQuery, mappings []CIMappingGrants) ([]Holder, bool) {
	r := idx.repo(hq.Repository)
	if r == nil {
		return nil, false
	}
	h := holders{e: e, r: r, hq: hq, by: map[string]*Holder{}}
	if hq.Namespace == "" && hq.Package != "" {
		h.hq = HoldersQuery{Repository: hq.Repository, Package: hq.Package, Path: e.atPackage(idx, Coordinate{Repository: hq.Repository, Package: hq.Package, Path: hq.Path}).Path}
	}
	h.repoLevel = h.hq.Namespace == "" && h.hq.Package == "" && h.hq.Path == ""
	h.accounts(idx.accounts[r.ID])
	h.policies(idx.grants[r.ID])
	h.roles()
	h.bypass(idx.bindings)
	for _, m := range mappings {
		h.inline(m)
	}
	out := make([]Holder, 0, len(h.by))
	for _, x := range h.by {
		if hq.Namespace != "" {
			x.Covers = repository.CoversSome
			if x.all.Contains(x.Actions) {
				x.Covers = repository.CoversAll
			}
		}
		out = append(out, *x)
	}
	slices.SortFunc(out, func(a, b Holder) int { return strings.Compare(a.PrincipalID, b.PrincipalID) })
	return out, true
}

// holders collects the holders of one query.
type holders struct {
	e         *Engine
	r         *repoInfo
	hq        HoldersQuery
	repoLevel bool
	by        map[string]*Holder
}

// accounts adds the repository's own service accounts (R-AUTHZ-039): their actions reach every coordinate of it.
func (h *holders) accounts(g map[string]accountGrant) {
	for pid, ag := range g {
		h.add(pid, ag.actions, ag.actions, HolderSource{Kind: HolderAccount, Account: strings.TrimPrefix(ag.source, "account:sa:")})
	}
}

// policies adds every policy grant of the repository whose resource set reaches the query.
func (h *holders) policies(byPrincipal map[string][]grant) {
	for pid, grants := range byPrincipal {
		if pid == AnonymousID {
			continue
		}
		for _, g := range grants {
			reach, all := h.reachOf(g.res)
			if reach == "" {
				continue
			}
			project, name := splitPolicyName(g.policy)
			src := HolderSource{Kind: HolderPolicy, Policy: name}
			if project != nil {
				src.Project = *project
			}
			h.add(pid, g.actions, all.of(g.actions), src)
		}
	}
}

// roles adds the members of the repository's project with the actions of their role there (R-AUTHZ-026): a role reaches every
// package and path of every repository of its project.
func (h *holders) roles() {
	p := h.r.proj
	if p == nil {
		return
	}
	for pid, role := range p.members {
		if acts := roleActions(role, h.r); acts != 0 {
			h.add(pid, acts, acts, HolderSource{Kind: HolderRole, Project: p.key, Role: role.String()})
		}
	}
}

// bypass adds the principals bound to a system role that holds content:bypass, which passes every check (R-AUTHZ-010).
func (h *holders) bypass(bindings map[string]roleSet) {
	for pid, roles := range bindings {
		for _, role := range Roles() {
			if roles.has(role) && roleCaps(role).has(ContentBypass) {
				h.add(pid, everyAction, everyAction, HolderSource{Kind: HolderSystemRole, SystemRole: role})
				h.by[pid].Bypass = true
			}
		}
	}
}

// coverage is whether a source reaches every name of a namespace; for a coordinate every source that reaches it reaches all of it.
type coverage bool

// of is the part of the actions that reach every name.
func (c coverage) of(acts ActionSet) ActionSet {
	if c {
		return acts
	}
	return 0
}

// add records a source of the principal: the actions it gives and those of them that reach every name of a namespace. A source is
// recorded once.
func (h *holders) add(pid string, acts, all ActionSet, src HolderSource) {
	if pid == "" || acts == 0 {
		return
	}
	x := h.by[pid]
	if x == nil {
		x = &Holder{PrincipalID: pid}
		h.by[pid] = x
	}
	x.Actions |= acts
	x.all |= all
	if !slices.ContainsFunc(x.Sources, func(s HolderSource) bool { return sameSource(s, src) }) {
		x.Sources = append(x.Sources, src)
	}
}

func sameSource(a, b HolderSource) bool {
	return a.Kind == b.Kind && a.Policy == b.Policy && a.Project == b.Project && a.Role == b.Role && a.SystemRole == b.SystemRole &&
		a.Account == b.Account && a.Ordinal == b.Ordinal && slices.Equal(a.Template, b.Template)
}

// reachOf says whether a resource set reaches the query: for a coordinate "all" when it matches (matchesIn, as a decision), "" when
// not; for a namespace how its patterns cover the namespace's names (within).
func (h *holders) reachOf(s resourceSet) (string, coverage) {
	if h.hq.Namespace == "" {
		if s.matchesIn(h.r, h.repoLevel, h.hq.Package, h.hq.Path) {
			return repository.CoversAll, true
		}
		return "", false
	}
	w := s.within(h.hq.Namespace, h.hq.Deep)
	return w, w == repository.CoversAll
}

// within says how a resource set covers the names that start with prefix (R-AUTHZ-005 on a namespace): [repository.CoversAll] only
// where it is proven, [repository.CoversSome] where some names may be inside it, "" where none can be. The package dimension asks each
// pattern ([repository.Pattern.Within]): an include list holds the namespace as its best pattern does, an exclude that covers it all
// takes it out, one that covers some of it leaves some. A path dimension with patterns proves nothing about names, so it leaves some.
func (s resourceSet) within(prefix string, deep bool) string {
	prefix = fold(s.packages.names, prefix)
	got := repository.CoversAll
	if len(s.packages.include) > 0 {
		got = ""
		for _, p := range s.packages.include {
			switch p.Within(prefix, deep) {
			case repository.CoversAll:
				got = repository.CoversAll
			case repository.CoversSome:
				if got == "" {
					got = repository.CoversSome
				}
			}
		}
	}
	for _, p := range s.packages.exclude {
		switch p.Within(prefix, deep) {
		case repository.CoversAll:
			return ""
		case repository.CoversSome:
			if got == repository.CoversAll {
				got = repository.CoversSome
			}
		}
	}
	if got == repository.CoversAll && len(s.paths.include)+len(s.paths.exclude) > 0 {
		got = repository.CoversSome
	}
	return got
}

// inline adds the inline grants of a CI mapping that may reach the query: bounded to its project for a project's tier, read in the
// tier's context, on a virtual repository read alone (inlineAllows). A grant whose selectors or patterns hold a template is
// conditional: its selectors that are templates are not matched, the others must cover the repository, and its patterns count as
// reaching some names.
func (h *holders) inline(m CIMappingGrants) {
	if m.ProjectID != "" && h.r.projectID != m.ProjectID {
		return
	}
	in := instanceContext
	if m.ProjectKey != "" {
		in = projectContext(m.ProjectKey)
	}
	for n, g := range m.Inline {
		var acts ActionSet
		for _, a := range g.Actions {
			if a != claims.Action(Manage) {
				acts |= Action(a).bit()
			}
		}
		if h.r.Class == repository.Virtual {
			acts &= bitRead
		}
		if acts == 0 {
			continue
		}
		templated := hasTemplate(g)
		if !h.inlineSelects(g, in, templated) {
			continue
		}
		reach, all := h.inlineReach(g, templated)
		if reach == "" {
			continue
		}
		src := HolderSource{Kind: HolderCIInline, Ordinal: n}
		if templated {
			src.Template = templateOf(g)
		}
		h.add(m.PrincipalID, acts, all.of(acts), src)
		x := h.by[m.PrincipalID]
		x.Conditional = x.Conditional || templated
		x.Binds = x.Binds || acts.Has(Deploy) && g.ResolvedOwnership() == claims.OwnershipBindProject
	}
}

// inlineSelects reports whether the grant's repository selectors may cover the repository: a selector without a template that
// covers it, or, for a conditional grant, a selector that is a template.
func (h *holders) inlineSelects(g claims.InlineGrant, in qname.Context, templated bool) bool {
	for _, text := range g.Repositories {
		if strings.Contains(text, "{{") {
			if templated {
				return true
			}
			continue
		}
		if h.e.compile.selectorsMatch([]string{text}, in, h.r.repoView) {
			return true
		}
	}
	return false
}

// inlineReach says how the grant's patterns reach the query; a pattern that does not compile reaches nothing, and a grant whose
// patterns are templates reaches some names, the ones its jobs render.
func (h *holders) inlineReach(g claims.InlineGrant, templated bool) (string, coverage) {
	var pInc, pExc, fInc, fExc []string
	if g.Packages != nil {
		pInc, pExc = g.Packages.Include, g.Packages.Exclude
	}
	if g.Paths != nil {
		fInc, fExc = g.Paths.Include, g.Paths.Exclude
	}
	if templated && slices.ContainsFunc(slices.Concat(pInc, pExc, fInc, fExc), isTemplate) {
		return repository.CoversSome, false
	}
	pkgs, err := h.e.compile.set(dimPackage, pInc, pExc, h.r.Format, h.e.namesOf(h.r.Format))
	if err != nil {
		return "", false
	}
	paths, err := h.e.compile.set(dimPath, fInc, fExc, h.r.Format, pathFoldIn(h.e.o.Formats, h.r.Format))
	if err != nil {
		return "", false
	}
	reach, all := h.reachOf(resourceSet{packages: pkgs, paths: paths})
	return reach, all && coverage(!templated)
}

func isTemplate(s string) bool { return strings.Contains(s, "{{") }

// hasTemplate reports whether a selector or a pattern of the grant renders from a job's claims.
func hasTemplate(g claims.InlineGrant) bool {
	return slices.ContainsFunc(templateOf(g), isTemplate)
}

// templateOf is the grant's selectors and patterns as written, in that order.
func templateOf(g claims.InlineGrant) []string {
	out := slices.Clone(g.Repositories)
	for _, set := range []*claims.PatternSet{g.Packages, g.Paths} {
		if set != nil {
			out = append(append(out, set.Include...), set.Exclude...)
		}
	}
	return out
}
