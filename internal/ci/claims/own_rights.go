package claims

import (
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/qname"
)

// Rights are what the caller of a project's mapping save holds itself, when it writes the mappings of the project as a
// Maintainer (R-CI-019, Q-CI-97, Q-CI-98): an Owner of the project and the holder of ci:write are bounded by the rules of the
// tier alone and pass no Rights. The values come from the authorization engine on the request's index; the check itself is pure.
type Rights struct {
	// Project is the key of the project whose tier the mapping is of; its selectors are read in that project's context.
	Project string
	// Wide are the actions the caller holds on every repository of the project, those of today and those created later: its
	// role's, under a credential that does not narrow it by repository (authz.Decider.ProjectWideOn).
	Wide []Action
	// Holds answers whether the caller holds the action on the project's repository of the bare key, as the caller's own check
	// answers it (R-AUTHZ-023, authz.Decider.CheckOn); nil holds nothing beyond Wide.
	Holds func(key string, a Action) bool
	// PolicyActions are the actions the mapping's entries in the project's policies give it (the entries it keeps, and read for
	// one it adds). The service fills them from the save's resolved grants.
	PolicyActions []Action
}

// CheckOwnRights applies the caller's own rights to a mapping of a project's tier (R-CI-019, Q-CI-98) and returns every member
// outside them, each an *Error with reason outside_own_rights and the pointer of the member, in the order of the body. A Maintainer
// grants nothing it does not hold itself:
//
//   - policies: a project's policy covers only the project's repositories, today's and later ones (R-AUTHZ-026), so the mapping
//     may name policies only when the caller holds every action their entries give it on every repository of the project (Wide);
//   - groups: a project's mapping names none (422 groups_not_allowed_in_project before this check); a group's grants reach beyond
//     the project, so one is always outside;
//   - an inline grant's action held on every repository of the project passes with any selector, a pattern, a class and a
//     template included: in a project's context they reach the project's repositories only (Q-AUTHZ-216);
//   - an action that is not: only a selector that names one repository by its key can be proven at the save, and the caller
//     must hold the action on it; a pattern, a class or a template could reach a repository it does not, and is refused.
func CheckOwnRights(r Rights, grants Spec) []*Error {
	var out []*Error
	add := func(ptr, detail string) { out = append(out, refuse(reason.OutsideOwnRights, ptr, detail)) }
	if missing := notIn(r.PolicyActions, r.Wide); len(grants.Policies) > 0 && len(missing) > 0 {
		add("/grants/policies", "a policy of the project gives "+joinActions(missing)+" on every repository it covers, and you do not hold "+
			pronounOf(missing)+" on every repository of the project; grant it inline on the repositories you hold it on")
	}
	if len(grants.Groups) > 0 {
		add("/grants/groups", "a group's grants reach beyond the project; a mapping you write grants within your own rights only")
	}
	for i, g := range grants.Inline {
		ptr := "/grants/inline/" + strconv.Itoa(i)
		missing := notIn(g.Actions, r.Wide)
		if len(missing) == 0 {
			continue
		}
		flagged := map[Action]bool{}
		for j, sel := range g.Repositories {
			key, literal := literalKey(r.Project, sel)
			if !literal {
				add(ptr+"/repositories/"+strconv.Itoa(j), "a pattern, a class or a template may reach a repository you do not hold "+
					joinActions(missing)+" on; name the repositories you hold "+pronounOf(missing)+" on by their keys")
				continue
			}
			for _, a := range missing {
				if flagged[a] || (r.Holds != nil && r.Holds(key, a)) {
					continue
				}
				flagged[a] = true
				add(ptr+"/actions/"+strconv.Itoa(slices.Index(g.Actions, a)), "you do not hold "+strconv.Quote(string(a))+" on "+key+
					", and a mapping you write grants only what you hold yourself")
			}
		}
	}
	return out
}

// literalKey returns the bare key of a selector that names one repository of the project, and false for a pattern, a class, a
// template and a selector that does not parse.
func literalKey(project, sel string) (string, bool) {
	if strings.Contains(sel, "{{") {
		return "", false
	}
	s, err := qname.ParseSelector(sel, qname.Context{Project: project})
	if err != nil || s.Kind != qname.SelectorKey {
		return "", false
	}
	return s.Key, true
}

// notIn are the actions of as that held does not list, in the order of as, each once.
func notIn(as, held []Action) []Action {
	var out []Action
	for _, a := range as {
		if !slices.Contains(held, a) && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

func pronounOf(as []Action) string {
	if len(as) == 1 {
		return "it"
	}
	return "them"
}
