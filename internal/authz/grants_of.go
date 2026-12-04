package authz

import (
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The grants of a principal (R-CI-036): what a principal holds on which repository, read from the grant index of the
// replica, never from a query per principal. The CI view asks it for every CI mapping, with the groups and the inline
// grants the mapping's tokens carry; an explanation of another principal's access can ask it the same way. It answers
// what the policies and the inline grants give on repositories, not a decision: a coordinate's packages and paths, the
// visibility levels and the exposure of an endpoint stay the decision point's (decide.go).

// GrantHolder is a principal whose grants are asked for, with what it holds besides the policies that name it: the groups
// whose grants it carries and its inline grants. A CI mapping is one: its principal, its groups (the system tier only,
// as ciGrantsAt reads a bundle) and its inline grants as the mapping stores them.
type GrantHolder struct {
	PrincipalID string
	// Groups are the principal IDs of the groups whose policy grants the holder carries.
	Groups []string
	// ProjectID bounds a CI mapping of a project's tier (Q-CI-26, R-AUTHZ-026): only that project's policies grant it,
	// and its inline grants reach only that project's repositories. "" for the system tier.
	ProjectID string
	// ProjectKey is the context the inline grants' selectors are read in: a project tier writes bare keys. "" reads them in
	// the instance context.
	ProjectKey string
	// Inline are the inline grants as stored: a selector that holds a template ({{ … }}) is decided per job, so such a
	// grant is answered with its selectors and no repository.
	Inline []claims.InlineGrant
}

// GrantSourceKind names how a holder holds a grant.
type GrantSourceKind string

// The kinds of grant source.
const (
	// SourcePolicy is a permission policy whose entry names the holder.
	SourcePolicy GrantSourceKind = "policy"
	// SourceGroup is a permission policy whose entry names one of the holder's groups.
	SourceGroup GrantSourceKind = "group"
	// SourceInline is one of the holder's inline grants.
	SourceInline GrantSourceKind = "inline"
)

// RepositoryFact is a repository as a grant names it: its name, format, class and the visibility level of its artifacts.
type RepositoryFact struct {
	Name      qname.Repo
	Format    string
	Class     repository.Class
	Artifacts Level
}

// HeldGrant is one way a holder holds actions on repositories: a policy that names it or one of its groups, or one of
// its inline grants, with the repositories it reaches with exactly these actions. A policy that covers a virtual
// repository gives it read alone (R-AUTHZ-009), so a source can stand twice, once per set of actions.
type HeldGrant struct {
	Kind GrantSourceKind
	// Policy is the policy's name for a policy or group source; Group the group's name for a group source.
	Policy string
	Group  string
	// Ordinal is the position of an inline grant in the holder's list, from 0.
	Ordinal int
	// Selectors are an inline grant's repositories as written.
	Selectors []string
	Actions   ActionSet
	// Narrowed: the grant admits only some packages or paths of its repositories.
	Narrowed bool
	// Templated: an inline grant whose repositories are a template of the job's claims; Repositories is empty.
	Templated bool
	// Repositories are sorted by project key and key.
	Repositories []RepositoryFact
}

// GrantsOf answers the grants of each holder from the installed index, in the holders' order: the policy grants first
// (by policy, then group), then the inline grants in their order. A holder whose grants reach nothing has an empty list.
// Before the first index exists every list is empty. One pass over the index's grants serves every holder, and each
// distinct selector of the inline grants is matched once per call, so a page of holders costs no more than one holder
// per repository.
func (e *Engine) GrantsOf(hs []GrantHolder) [][]HeldGrant {
	out := make([][]HeldGrant, len(hs))
	idx := e.Index()
	if idx == nil {
		return out
	}
	wanted := map[string][]holderRef{}
	for i, h := range hs {
		if h.PrincipalID != "" {
			wanted[h.PrincipalID] = append(wanted[h.PrincipalID], holderRef{at: i})
		}
		for _, g := range h.Groups {
			if g != "" {
				wanted[g] = append(wanted[g], holderRef{at: i, group: g})
			}
		}
	}
	acc := make([]map[heldKey]*HeldGrant, len(hs))
	for repoID, byPrincipal := range idx.grants {
		var r *repoInfo
		for pid, grants := range byPrincipal {
			refs := wanted[pid]
			if len(refs) == 0 {
				continue
			}
			if r == nil {
				r = idx.repoByID(repoID)
				if r == nil {
					break
				}
			}
			for _, ref := range refs {
				h := hs[ref.at]
				for _, gr := range grants {
					if h.ProjectID != "" && gr.project != h.ProjectID {
						continue // a project tier is granted by its project's policies only (Q-CI-26)
					}
					k := heldKey{policy: gr.policy, actions: gr.actions, narrowed: gr.res.narrowed()}
					if ref.group != "" {
						k.kind, k.group = SourceGroup, idx.groupNames[ref.group]
					} else {
						k.kind = SourcePolicy
					}
					add(&acc[ref.at], k, r)
				}
			}
		}
	}
	match := selectorMatches{e: e, idx: idx, seen: map[selKeyIn][]*repoInfo{}}
	for i, h := range hs {
		out[i] = sortedHeld(acc[i])
		for n, g := range h.Inline {
			out[i] = append(out[i], match.inline(h, n, g))
		}
	}
	return out
}

// holderRef is a holder that a principal ID of the index stands for: the holder itself, or one of its groups.
type holderRef struct {
	at    int
	group string
}

type heldKey struct {
	kind     GrantSourceKind
	policy   string
	group    string
	actions  ActionSet
	narrowed bool
}

func add(m *map[heldKey]*HeldGrant, k heldKey, r *repoInfo) {
	if *m == nil {
		*m = map[heldKey]*HeldGrant{}
	}
	g := (*m)[k]
	if g == nil {
		g = &HeldGrant{Kind: k.kind, Policy: k.policy, Group: k.group, Actions: k.actions, Narrowed: k.narrowed}
		(*m)[k] = g
	}
	if !slices.ContainsFunc(g.Repositories, func(f RepositoryFact) bool { return f.Name == r.Name }) {
		g.Repositories = append(g.Repositories, factOf(r))
	}
}

// sortedHeld orders the policy grants: policies before groups, by policy, group and the actions' text; each grant's
// repositories by name.
func sortedHeld(m map[heldKey]*HeldGrant) []HeldGrant {
	out := make([]HeldGrant, 0, len(m))
	for _, g := range m {
		sortFacts(g.Repositories)
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b HeldGrant) int {
		if a.Kind != b.Kind {
			return strings.Compare(string(b.Kind), string(a.Kind)) // policy before group
		}
		if c := strings.Compare(a.Policy, b.Policy); c != 0 {
			return c
		}
		if c := strings.Compare(a.Group, b.Group); c != 0 {
			return c
		}
		return strings.Compare(strings.Join(a.Actions.Strings(), ","), strings.Join(b.Actions.Strings(), ","))
	})
	return out
}

func sortFacts(fs []RepositoryFact) {
	slices.SortFunc(fs, func(a, b RepositoryFact) int {
		if c := strings.Compare(a.Name.Project, b.Name.Project); c != 0 {
			return c
		}
		return strings.Compare(a.Name.Key, b.Name.Key)
	})
}

func factOf(r *repoInfo) RepositoryFact {
	return RepositoryFact{Name: r.Name, Format: r.Format, Class: r.Class, Artifacts: r.artifacts}
}

// narrowed reports whether the set admits only some packages or paths.
func (s resourceSet) narrowed() bool {
	return len(s.packages.include)+len(s.packages.exclude)+len(s.paths.include)+len(s.paths.exclude) > 0
}

// selectorMatches matches the selectors of inline grants against the index, each distinct selector of a context once.
type selectorMatches struct {
	e    *Engine
	idx  *Index
	seen map[selKeyIn][]*repoInfo
}

// covered lists the repositories a selector text covers in the context; a key names one repository at most.
func (m selectorMatches) covered(text string, in qname.Context) []*repoInfo {
	k := selKeyIn{project: in.Project, text: text}
	if got, ok := m.seen[k]; ok {
		return got
	}
	var out []*repoInfo
	if sel, ok := m.e.compile.selector(text, in); ok {
		if sel.kind == selKey {
			if r := m.idx.repos[qname.Repo{Project: sel.project, Key: sel.key}]; r != nil && sel.matches(r.repoView) {
				out = append(out, r)
			}
		} else {
			for _, r := range m.idx.repos {
				if sel.matches(r.repoView) {
					out = append(out, r)
				}
			}
		}
	}
	m.seen[k] = out
	return out
}

// inline answers one inline grant of a holder: its selectors, its actions and the repositories they reach, bounded to
// the holder's project for a project tier (inlineFor). A virtual repository takes read alone, as the decision does
// (inlineAllows); the grant's actions are its own, and a repository it reaches without one of them is still listed.
func (m selectorMatches) inline(h GrantHolder, n int, g claims.InlineGrant) HeldGrant {
	out := HeldGrant{Kind: SourceInline, Ordinal: n, Selectors: slices.Clone(g.Repositories)}
	for _, a := range g.Actions {
		out.Actions |= Action(a).bit()
	}
	out.Narrowed = g.Packages != nil && len(g.Packages.Include)+len(g.Packages.Exclude) > 0 ||
		g.Paths != nil && len(g.Paths.Include)+len(g.Paths.Exclude) > 0
	in := instanceContext
	if h.ProjectKey != "" {
		in = projectContext(h.ProjectKey)
	}
	seen := map[qname.Repo]bool{}
	for _, text := range g.Repositories {
		if strings.Contains(text, "{{") {
			out.Templated = true
			continue
		}
		for _, r := range m.covered(text, in) {
			if h.ProjectID != "" && r.projectID != h.ProjectID {
				continue
			}
			if !seen[r.Name] {
				seen[r.Name] = true
				out.Repositories = append(out.Repositories, factOf(r))
			}
		}
	}
	sortFacts(out.Repositories)
	return out
}

// repoByID returns the repository of an ID the grants name, nil when the index holds none.
func (x *Index) repoByID(id int64) *repoInfo { return x.byID[id] }

// RepositoriesAt lists the repositories whose artifacts are at the level, sorted by name: the CI view names the `internal`
// ones every CI token reads (H-1052 of docs/security/visibility.md).
func (x *Index) RepositoriesAt(level Level) []RepositoryFact {
	var out []RepositoryFact
	for _, r := range x.repos {
		if r.artifacts == level {
			out = append(out, factOf(r))
		}
	}
	sortFacts(out)
	return out
}
