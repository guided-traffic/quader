package authz

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Delegated policy management (R-AUTHZ-025), in the one form the planning round of 2026-12-06 chose: a caller whose
// principal set (its user and its groups) is named in an entry of a project's policy that lists manage is a delegated
// manager of that policy. It reads the policy and changes its entries, and nothing else of it; an entry it adds,
// changes or removes names no principal of its own set, and the actions it grants or takes away are actions it holds
// in that policy itself, never manage. There is no setting: instance-wide policies stay with the holders of
// policies:write, and only a project's Owner (or policies:write) names a manager, by giving it manage in an entry.
// A full writer, policies:write or an Owner of the project, is never treated as a delegate; the API decides which of
// the two a caller is and passes [AsDelegate] for the delegate.

// PolicyRef names a policy of a project as the API shows it: the project's key and the name within the project.
type PolicyRef struct {
	Project string `json:"project"`
	Name    string `json:"name"`
}

// MayDelegate reports whether the subject's credential can act as a delegated manager: a user through a UI session
// or a token with admin: true, as every administration of a project (Q-AUTHZ-215). A service account, a CI identity,
// anonymous and a narrower token never manage a policy.
func MayDelegate(sub Subject) bool { return mayAdminister(sub) }

// principalSet is the principal set a delegate acts with: its user ID and the IDs of its groups.
func principalSet(sub Subject) []string {
	ids := make([]string, 0, 1+len(sub.Groups))
	if sub.ID != "" {
		ids = append(ids, sub.ID)
	}
	for _, g := range sub.Groups {
		if g.ID != "" {
			ids = append(ids, g.ID)
		}
	}
	return ids
}

// DelegatedPolicies lists the project policies the subject manages as a delegated manager, by project and name;
// project "" lists those of every project. A credential that cannot delegate ([MayDelegate]) manages none. It is a
// question and audits nothing; the write checks again under the policy's lock.
func (s *Service) DelegatedPolicies(ctx context.Context, sub Subject, project string) ([]PolicyRef, error) {
	ids := principalSet(sub)
	if !MayDelegate(sub) || len(ids) == 0 {
		return []PolicyRef{}, nil
	}
	out := []PolicyRef{}
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		rows, err := qs.AuthzDelegatedPolicies(ctx, q.AuthzDelegatedPoliciesParams{Principals: ids, Project: project})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, PolicyRef{Project: r.ProjectKey, Name: strings.TrimPrefix(r.Name, r.ProjectKey+"/")})
		}
		return nil
	})
	return out, err
}

// Manages reports whether the subject manages the policy name of the project as a delegated manager; name "" asks
// whether it manages any policy of the project.
func (s *Service) Manages(ctx context.Context, sub Subject, project, name string) (bool, error) {
	refs, err := s.DelegatedPolicies(ctx, sub, project)
	if err != nil {
		return false, err
	}
	return name == "" && len(refs) > 0 || slices.ContainsFunc(refs, func(r PolicyRef) bool { return r.Name == name }), nil
}

// delegateRule is what the policy under the lock says about a delegated manager: the actions its principal set holds
// in the policy and the IDs of that set.
type delegateRule struct {
	held ActionSet
	own  map[string]bool
	// groups names the groups of the set by ID, for the refusal that names the group the caller is a member of.
	groups map[string]string
	// controls holds the principal IDs of the credentials the manager controls beyond its set: the CI mappings of the CI
	// delegations whose delegate is in its set (R-CI-023). An entry of one of them is its own as well.
	controls map[string]bool
}

// stored is one entry of the policy as it is stored: the principal's reference and its actions.
type stored struct {
	ref     string
	actions ActionSet
}

// delegateOf reads the rule of the actor from the entries of the policy under the lock. A policy of no project, and
// one whose entries no longer give the actor's set manage, refuse the write: the declaration admitted the caller on
// an earlier state, and the lock decides.
func delegateOf(actor Subject, current Policy, entries map[string]stored) (delegateRule, error) {
	r := delegateRule{own: map[string]bool{}, groups: map[string]string{}}
	if current.Project == nil {
		return r, errs.E(errs.Forbidden, errs.CodeForbidden, "A global policy needs the capability policies:write.")
	}
	for _, id := range principalSet(actor) {
		r.own[id] = true
	}
	for _, g := range actor.Groups {
		r.groups[g.ID] = g.Name
	}
	for id, e := range entries {
		if r.own[id] {
			r.held |= e.actions
		}
	}
	if !MayDelegate(actor) || !r.held.Has(Manage) {
		return r, errs.E(errs.Forbidden, errs.CodeForbidden,
			"Only the project's Owners, and a manager of this policy (an entry of yours or of your group with manage), change its entries.")
	}
	return r, nil
}

// fixedUnchanged refuses a delegate's write that changes more than the entries (403 delegate_policy_fixed): the
// description, the resource type and the resources, compared as the API returns them, with the patterns as sets.
// The name and the project are fixed for everyone and checked before.
func fixedUnchanged(current Policy, in PolicyInput) error {
	rt := in.ResourceType
	if rt == "" {
		rt = "repository"
	}
	var changed []string
	if in.Description != current.Description {
		changed = append(changed, "description")
	}
	if rt != current.ResourceType {
		changed = append(changed, "resourceType")
	}
	if !sameSet(in.Resources.Repositories, current.Resources.Repositories) ||
		!sameSet(in.Resources.Packages.Include, current.Resources.Packages.Include) ||
		!sameSet(in.Resources.Packages.Exclude, current.Resources.Packages.Exclude) ||
		!sameSet(in.Resources.Paths.Include, current.Resources.Paths.Include) ||
		!sameSet(in.Resources.Paths.Exclude, current.Resources.Paths.Exclude) {
		changed = append(changed, "resources")
	}
	if len(changed) == 0 {
		return nil
	}
	return errs.E(errs.Forbidden, errs.CodeDelegatePolicyFixed,
		"As a manager of this policy you change who is in it, nothing else: its "+strings.Join(changed, " and ")+
			" stay as the project's Owners set them.")
}

func sameSet(a, b []string) bool {
	x, y := dedupSorted(a), dedupSorted(b)
	return slices.Equal(x, y)
}

func dedupSorted(l []string) []string {
	out := slices.Clone(l)
	sort.Strings(out)
	return slices.Compact(out)
}

// checkEntries applies the entry rule of a delegate to the difference between the stored entries and the resolved
// ones, by principal ID: an entry added, changed or removed names no principal of its own set (403
// delegate_own_entry), and the actions it grants or takes away are actions the delegate holds in the policy, never
// manage (403 delegate_action_not_held). An entry left as it is passes, whatever it holds.
func (r delegateRule) checkEntries(entries map[string]stored, next []resolvedEntry) error {
	after := make(map[string]resolvedEntry, len(next))
	for _, e := range next {
		after[e.id] = e
	}
	ids := make([]string, 0, len(entries)+len(next))
	for id := range entries {
		ids = append(ids, id)
	}
	for _, e := range next {
		if _, had := entries[e.id]; !had {
			ids = append(ids, e.id)
		}
	}
	sort.Strings(ids)
	grantable := r.held &^ SetOf(Manage)
	for _, id := range ids {
		before, had := entries[id]
		now, has := after[id]
		var was, will ActionSet
		ref := before.ref
		if had {
			was = before.actions
		}
		if has {
			will, ref = now.actions, now.ref.String()
		}
		touched := was ^ will
		if touched == 0 {
			continue
		}
		if r.own[id] || r.controls[id] {
			return r.ownEntry(id, ref)
		}
		if bad := touched &^ grantable; bad != 0 {
			return actionNotHeld(ref, bad)
		}
	}
	return nil
}

func (r delegateRule) ownEntry(id, ref string) error {
	if r.controls[id] && !r.own[id] {
		return errs.E(errs.Forbidden, errs.CodeDelegateOwnEntry, fmt.Sprintf(
			"The entry of %s is your own: it is a mapping of your CI delegation, and a manager does not change the rights of a credential it controls.", ref))
	}
	if name, group := r.groups[id]; group {
		return errs.E(errs.Forbidden, errs.CodeDelegateOwnEntry, fmt.Sprintf(
			"The entry of %s is your own: you are a member of %s, and a manager does not change its own rights.", ref, name))
	}
	return errs.E(errs.Forbidden, errs.CodeDelegateOwnEntry, fmt.Sprintf(
		"The entry of %s is your own: a manager does not change its own rights.", ref))
}

func actionNotHeld(ref string, bad ActionSet) error {
	names := bad.Strings()
	if bad.Has(Manage) {
		return errs.E(errs.Forbidden, errs.CodeDelegateActionNotHeld, fmt.Sprintf(
			"The entry of %s: manage is given and taken by the project's Owners only, never by a manager.", ref))
	}
	return errs.E(errs.Forbidden, errs.CodeDelegateActionNotHeld, fmt.Sprintf(
		"The entry of %s: you do not hold %s in this policy, so you cannot grant or take it away.", ref, strings.Join(names, ", ")))
}

// storedEntries reads the entries of a policy under the lock, by principal ID.
func storedEntries(ctx context.Context, qs *q.Queries, policyID string) (map[string]stored, error) {
	rows, err := qs.AuthzPolicyEntries(ctx, policyID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]stored, len(rows))
	for _, r := range rows {
		acts, err := actionsFromStored(r.Actions)
		if err != nil {
			return nil, err
		}
		out[r.PrincipalID] = stored{ref: refOfRow(r.PrincipalKind, r.PrincipalName), actions: acts}
	}
	return out, nil
}

// AsDelegatedManager is the value of the member "as" of the audit event of a delegated manager's write.
const AsDelegatedManager = "delegated-manager"

// delegatedEvent marks the audit event of a delegated manager's write: authz.policy.updated gains "as":
// "delegated-manager" in its details (R-AUTHZ-025); the journal entry is the one of every write (R-AUTHZ-031).
func delegatedEvent(ev audit.Event) audit.Event {
	var d map[string]any
	if json.Unmarshal(ev.Details, &d) != nil || d == nil {
		d = map[string]any{}
	}
	d["as"] = AsDelegatedManager
	ev.Details = mustJSON(d)
	return ev
}

// delegateWrite reads the delegate's rule from the policy under the lock, refuses a write that changes more than the
// entries, and sets the fixed members of in to the stored ones, so that the write keeps them exactly as they are (the
// order of the selectors too).
func delegateWrite(ctx context.Context, qs *q.Queries, actor Subject, current Policy, in *PolicyInput) (*delegateRule, map[string]stored, error) {
	had, err := storedEntries(ctx, qs, current.ID)
	if err != nil {
		return nil, nil, err
	}
	rule, err := delegateOf(actor, current, had)
	if err != nil {
		return nil, nil, err
	}
	// The credentials the manager controls (R-AUTHZ-025): the mappings of its CI delegations (R-CI-023). Service-account
	// owners (R-AUTH-020) are not built.
	controlled, err := qs.CiDelegatedMappingPrincipals(ctx, principalSet(actor))
	if err != nil {
		return nil, nil, err
	}
	rule.controls = make(map[string]bool, len(controlled))
	for _, id := range controlled {
		rule.controls[id] = true
	}
	if err := fixedUnchanged(current, *in); err != nil {
		return nil, nil, err
	}
	in.Description, in.ResourceType, in.Resources = current.Description, current.ResourceType, current.Resources
	return &rule, had, nil
}
