package ci

import (
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// TraceEntry is one mapping in the decision trace of an evaluation (R-CI-019): the first failed leaf
// as the spec's sketch shows it, and every leaf for the claim tester (R-UI-036).
type TraceEntry struct {
	Tier    string
	Mapping string
	Matched bool
	// Contributes is false for a mapping that did not match and for a matched one whose grants did not
	// render (Detail names the failure; a project tier's is Selection.Dropped, Q-CI-47).
	Contributes bool
	FailedLeaf  string
	Detail      string
	Leaves      []claims.LeafResult
}

// Contribution is what one contributing mapping gives a token (R-CI-009): the mapping and what its grants
// render to for the claims. The contributions stay separate because an inline grant is compiled against its
// own tier's project (Q-CI-17 as amended); [Contribution.Frozen] builds the entry of the token's bundle.
type Contribution struct {
	Mapping  Mapping
	Rendered claims.Rendered
	// ClaimGroupNames are the names groups_from_claim rendered from the claims, one per element (R-CI-014, R-CI-024),
	// unchecked: which of them count is the exchange's question (resolveDerived) and the dry run's display.
	ClaimGroupNames []string
	// Derived is what the exchange resolved of the mapping's grant kinds of R-CI-024 in its transaction; the selection
	// leaves it empty, and so does the dry run, which resolves neither the user nor the accounts (Q-CI-108).
	Derived Derived
	// Writer is the user who last created or replaced the mapping, as the exchange re-read it under its lock (authorization.md
	// Q-AUTHZ-430): the contribution reads as internal only while that user is not external. The selection and the dry run leave it
	// empty.
	Writer token.Issuer
	// WriterOwns is whether Writer is an active Owner of the mapping's project, as the exchange read it under its lock: a project's
	// provisioning choice contributes only while it is (R-CI-041, Q-CI-141). The selection and the dry run leave it false.
	WriterOwns bool
}

// Derived is what one contribution's grant kinds of R-CI-024 give its token, as the exchange resolved them (Q-CI-105,
// Q-CI-106): the principal IDs the bundle freezes and the read cap of Q-CI-100.
type Derived struct {
	// TriggeringUser is the user who triggered the job; nil when the mapping sets no triggering_user, or when its
	// if_unknown is mapping_only and no user was found.
	TriggeringUser *string
	// ServiceAccounts are the mapping's service accounts; ClaimGroups the groups groups_from_claim named that exist.
	ServiceAccounts, ClaimGroups []string
	// ReadOnly caps the grants of ServiceAccounts and ClaimGroups to read: the mapping fails the write rules as if it wrote.
	ReadOnly bool
	// Ignored are the rendered names that gave no group, each with its reason, in the order of the claim.
	Ignored []IgnoredClaimGroup
}

// Frozen is the contribution as the token's bundle carries it: the inline grants, the groups by principal
// ID, the mapping's grant version (claims.Freeze), for a project tier the project, and what the exchange
// resolved of the kinds of R-CI-024 (Derived).
func (c Contribution) Frozen() claims.FrozenMapping {
	m := claims.FrozenMapping{
		Ref: c.Mapping.Ref, ID: c.Mapping.ID, Tier: c.Mapping.Tier, GrantVersion: c.Mapping.GrantVersion, Groups: c.Mapping.GroupIDs,
		TriggeringUser: c.Derived.TriggeringUser, ServiceAccounts: c.Derived.ServiceAccounts, ClaimGroups: c.Derived.ClaimGroups,
		DerivedReadOnly: c.Derived.ReadOnly, Writer: c.Writer.ID, WriterWasExternal: c.Writer.WasExternal,
		Provisioning: c.Mapping.Options.Provisioning,
	}
	if c.Mapping.Project != "" {
		m.Project = &claims.FrozenProject{Key: c.Mapping.Project, ID: c.Mapping.ProjectID}
	}
	return claims.Freeze(m, c.Rendered)
}

// Dropped is a matched mapping of a project tier whose grants did not render (R-CI-009 step 6, Q-CI-47): its tier
// gives the token nothing and does not fall through to its next mapping, and the other tiers still give what they
// give. Detail names the pattern and the claim, never a claim value.
type Dropped struct {
	Mapping Mapping
	Reason  Reason
	Detail  string
}

// Selection is the result of steps 4 to 7 of the exchange on one mapping set (R-CI-007): the trace and
// the contributing mappings with their rendered grants, one contribution each. It is a pure function of
// the mapping set and the claims, so the dry run and the exchange share it.
type Selection struct {
	// Trace is the dry run's ([SelectTraced]); the exchange's selection has none ([Select], Q-CI-49).
	Trace []TraceEntry
	// Contributions are the contributing mappings in evaluation order, at most one per tier. There is no
	// union of their grants here: the bundle keeps them apart.
	Contributions []Contribution
	// Dropped are the project tiers whose match did not render (Q-CI-47), in evaluation order.
	Dropped []Dropped
	// Failure is fork_pipeline_refused, no_matching_mapping or grant_render_failed, "" on a success;
	// Detail names the mapping or the claim and holds no claim value.
	Failure Reason
	Detail  string
}

// Mappings returns the contributing mappings, in evaluation order.
func (s Selection) Mappings() []Mapping {
	out := make([]Mapping, 0, len(s.Contributions))
	for _, c := range s.Contributions {
		out = append(out, c.Mapping)
	}
	return out
}

// tierLess orders the tiers of one evaluation: the administrators' tier first, then the projects' by
// key. The order only fixes the trace and the order of the bundle; tiers combine by union.
func tierLess(a, b string) bool {
	if (a == TierSystem) != (b == TierSystem) {
		return a == TierSystem
	}
	return a < b
}

// Select evaluates the mapping set for a verified ID token (R-CI-009): first the guard of R-CI-012, which
// refuses a fork's pipeline (the profile's fork claims differ, or its event is one of the profile's fork
// events) with fork_pipeline_refused before any mapping is looked at, whatever the mappings are; then the
// enabled mappings that are not suspended (R-CI-035), per tier in ascending priority, the first match per
// tier, and the rendering of the matched mappings' grants (R-CI-013, R-CI-014) without falling through on a
// render failure. It is the exchange's: the conditions the set holds compiled, evaluated with short-circuit
// and without a trace (Q-CI-49). [SelectTraced] is the same decision with the trace of every mapping it
// looked at, for the dry run. The set's own order is not relied on.
//
// A render failure never falls through to the tier's next mapping (R-CI-009 step 6). What it fails is the
// tier's (Q-CI-47): a failure of the system tier, the administrators', fails the selection with
// grant_render_failed whatever the projects' tiers give, so a broken administrators' mapping is never
// silently replaced by what a project grants; a failure of a project's tier drops that tier's contribution
// (Selection.Dropped) and the selection fails with grant_render_failed only when no tier contributes.
//
// Select leaves the provisioning choices out (R-CI-040, R-CI-041): a provisioning choice contributes only to an exchange that
// asks for admin, which [SelectFor] evaluates.
func Select(set MappingSet, roles claims.Roles, c claims.Claims) Selection {
	return selectOn(set, roles, c, false, false)
}

// SelectFor is [Select] of an exchange whose scope asks for admin or does not (R-CI-040, Q-CI-121): with admin the
// provisioning choices are evaluated as every other tier, without it a provisioning choice is never looked at. A project's
// choices (R-CI-041) are first-match among themselves, beside the project's other mappings: a project mapping that matches
// first never hides the project's choice, and a choice never hides the mapping (Q-CI-142). Where the installation's choice
// contributes, a project's choice does not (Q-CI-142): the installation's bundle holds capabilities for every operation its
// projects name, and a project's choice beside it would carry them into a project the installation's choice does not cover.
func SelectFor(set MappingSet, roles claims.Roles, c claims.Claims, admin bool) Selection {
	return selectOn(set, roles, c, false, admin)
}

// SelectTraced is [Select] with the trace of the dry run (R-CI-019, R-UI-036): every leaf of every mapping it
// looked at.
func SelectTraced(set MappingSet, roles claims.Roles, c claims.Claims) Selection {
	return selectOn(set, roles, c, true, false)
}

// SelectTracedFor is [SelectFor] with the trace of the dry run.
func SelectTracedFor(set MappingSet, roles claims.Roles, c claims.Claims, admin bool) Selection {
	return selectOn(set, roles, c, true, admin)
}

func selectOn(set MappingSet, roles claims.Roles, c claims.Claims, traced, admin bool) Selection {
	var sel Selection
	if roles.ForkPipeline(c) {
		sel.Failure, sel.Detail = reason.ForkPipelineRefused, "a fork's pipeline gets no token, whatever the mappings say"
		return sel
	}
	decided := map[string]bool{}
	trace := func(e TraceEntry) {
		if traced {
			sel.Trace = append(sel.Trace, e)
		}
	}
	for _, m := range set.ordered() {
		group := decisionGroup(m)
		if !m.Enabled || m.Suspended || decided[group] || (m.Choice() && !admin) {
			continue
		}
		entry := TraceEntry{Tier: m.Tier, Mapping: m.Name}
		if traced {
			ev := m.Match.Evaluate(c)
			entry.Matched, entry.FailedLeaf, entry.Detail, entry.Leaves = ev.Matched, ev.FailedLeaf, ev.Detail, ev.Leaves
		} else {
			entry.Matched = set.condition(m).Matches(c)
		}
		if !entry.Matched {
			trace(entry)
			continue
		}
		decided[group] = true
		rendered, names, err := renderGrants(m, c)
		if err != nil {
			entry.Detail = renderDetail(err)
			trace(entry)
			if m.Tier == TierSystem {
				sel.Contributions, sel.Dropped = nil, nil
				sel.Failure, sel.Detail = reason.GrantRenderFailed, "the grants of the mapping "+m.Name+" cannot be rendered: "+entry.Detail
				return sel
			}
			sel.Dropped = append(sel.Dropped, Dropped{Mapping: m, Reason: reason.GrantRenderFailed, Detail: entry.Detail})
			continue
		}
		entry.Contributes = true
		trace(entry)
		sel.Contributions = append(sel.Contributions, Contribution{Mapping: m, Rendered: rendered, ClaimGroupNames: names})
	}
	sel.Contributions = withoutProjectChoices(sel.Contributions)
	switch {
	case len(sel.Contributions) > 0:
	case len(sel.Dropped) > 0:
		d := sel.Dropped[0]
		sel.Failure, sel.Detail = reason.GrantRenderFailed, "the grants of the mapping "+d.Mapping.Name+" cannot be rendered: "+d.Detail
	default:
		sel.Failure, sel.Detail = reason.NoMatchingMapping, "no enabled mapping of the issuer matches the claims"
	}
	return sel
}

// decisionGroup is what one first match decides (R-CI-009): a tier, and in a project's tier its provisioning choices apart from
// its other mappings (R-CI-041, Q-CI-142).
func decisionGroup(m Mapping) string {
	if m.ProjectChoice() {
		return m.Tier + " " + TierProvisioning
	}
	return m.Tier
}

// withoutProjectChoices drops the contributions of projects' provisioning choices where the installation's choice contributes
// (Q-CI-142); otherwise it returns cs as it is.
func withoutProjectChoices(cs []Contribution) []Contribution {
	if !slices.ContainsFunc(cs, func(c Contribution) bool { return c.Mapping.Tier == TierProvisioning }) {
		return cs
	}
	return slices.DeleteFunc(cs, func(c Contribution) bool { return c.Mapping.ProjectChoice() })
}

// renderGrants renders a matched mapping's grants (R-CI-013, R-CI-014) and the names of its groups_from_claim (R-CI-024):
// a render failure of either is the mapping's, with no partial outcome (Q-CI-102).
func renderGrants(m Mapping, c claims.Claims) (claims.Rendered, []string, error) {
	rendered, err := m.Grants.Render(c)
	if err != nil || m.Grants.GroupsFromClaim == nil {
		return rendered, nil, err
	}
	names, err := m.Grants.GroupsFromClaim.Render(c)
	if err != nil {
		return claims.Rendered{}, nil, err
	}
	return rendered, names, nil
}

// sortMappings orders mappings in evaluation order: the tiers by tierLess, each by ascending priority.
func sortMappings(ms []Mapping) {
	sort.SliceStable(ms, func(i, j int) bool {
		if ms[i].Tier != ms[j].Tier {
			return tierLess(ms[i].Tier, ms[j].Tier)
		}
		return ms[i].Priority < ms[j].Priority
	})
}

// renderDetail is the sentence of a render failure: the pointer of the pattern, then the claim it names.
func renderDetail(err error) string {
	var e *claims.Error
	if errors.As(err, &e) {
		if e.Pointer != "" {
			return "grants" + e.Pointer + ": " + e.Detail
		}
		return e.Detail
	}
	return strings.TrimSpace(err.Error())
}

// unionRendered is the display of a selection: the rendered grants of every contribution, policies and
// groups once each, in evaluation order. The token's bundle never uses it.
func unionRendered(contributions []Contribution) claims.Rendered {
	var out claims.Rendered
	for _, c := range contributions {
		r := c.Rendered
		for _, p := range r.Policies {
			if !slices.Contains(out.Policies, p) {
				out.Policies = append(out.Policies, p)
			}
		}
		for _, g := range r.Groups {
			if !slices.Contains(out.Groups, g) {
				out.Groups = append(out.Groups, g)
			}
		}
		out.Inline = append(out.Inline, r.Inline...)
	}
	return out
}
