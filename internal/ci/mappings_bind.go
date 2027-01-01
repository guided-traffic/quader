package ci

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// What the policies, the groups and the repositories of a mapping's grants resolve to: the existence
// rules, the project's bounds (Q-CI-26) and the binding of the mapping's principal in the policies'
// principal lists (R-CI-013, Q-CI-35).

// newBindingActions are the actions of the entry a save adds to a policy's principal list: `read`, the
// least a policy can give (Q-CI-35). The entry is the policy's: widening it is an edit of the policy, which
// the policy store refuses while it would give the mapping writes its save rules refuse (PolicyGuard). A
// function, not a package variable, so no caller can change the list another one reads (R-ARCH-032).
func newBindingActions() []string { return []string{"read"} }

// lockedPolicy is a policy a save names, read under its row lock.
type lockedPolicy struct {
	ID        string
	Name      string
	Project   string // the key of the policy's project, "" for a global policy
	ProjectID string
}

// binding is the entry of the mapping's principal in one policy.
type binding struct {
	PolicyID string
	Policy   string
	Actions  []string
}

// resolvedGrants is what a save's policies and groups come to.
type resolvedGrants struct {
	// locked are the policies of the save and of the current bindings, by name.
	locked map[string]lockedPolicy
	// current are the mapping's bindings before the write.
	current []binding
	// actions are the actions the listed policies and groups give the mapping, for claims.Check.
	actions []claims.Action
	// listed are the stored names of the policies the save lists, in the order of the grants: the name
	// within the project qualified by the project for a project's mapping (a project policy is stored as
	// <project>/<name>, Q-AUTHZ-209), as written for a system mapping.
	listed []string
	// groupIDs are the principal IDs of the groups the save lists, in the order of the grants (R-CI-013).
	groupIDs []string
	// accountIDs are the principal IDs of the service accounts the save lists, in the order of the grants (R-CI-024,
	// Q-CI-101).
	accountIDs []string
}

// storedPolicyName is the stored name of the policy a mapping of the project lists by name: a project's mapping
// names the policies of its own project, which the table keeps as <project>/<name>.
func storedPolicyName(project, name string) string {
	if project == "" {
		return name
	}
	return project + "/" + name
}

// resolveGrants reads and locks what the grants name: it answers the unknown policies and groups, a
// project mapping's policy that is not the project's, the groups' IDs, and the actions the policies' entries
// and the groups give, and, in the system tier, the service accounts' IDs (Q-CI-101; another tier refuses them in
// claims.Check). tr is the mapping's tier; principalID is the mapping's principal, "" for a mapping that is created. The
// principal rows of the mapping and of its groups are locked before the actions are read (CiPrincipalsLock), so a
// concurrent policy write that widens one of them is either counted here or sees the saved mapping in its own check
// (PolicyGuard).
func (s *MappingService) resolveGrants(ctx context.Context, qs *q.Queries, tr tierRef, principalID string, spec claims.Spec) (resolvedGrants, []errs.FieldError, error) {
	project, system := tr.project, tr.tier == TierSystem
	rg := resolvedGrants{locked: map[string]lockedPolicy{}}
	if principalID != "" {
		rows, err := qs.CiMappingPolicyBindings(ctx, []string{principalID})
		if err != nil {
			return rg, nil, err
		}
		for _, r := range rows {
			if project != "" && r.Project != project {
				continue // a project's save neither reads nor removes a binding of a policy that is not the project's
			}
			rg.current = append(rg.current, binding{PolicyID: r.PolicyID, Policy: r.Policy, Actions: r.Actions})
		}
	}
	for _, name := range spec.Policies {
		rg.listed = append(rg.listed, storedPolicyName(project, name))
	}
	names := slices.Clone(rg.listed)
	for _, b := range rg.current {
		names = append(names, b.Policy)
	}
	slices.Sort(names)
	names = slices.Compact(names)
	if len(names) > 0 {
		rows, err := postgres.TakeRows(ctx, postgres.PolicyWait(), func() ([]q.CiPoliciesLockRow, error) { return qs.CiPoliciesLock(ctx, names) })
		if err != nil {
			return rg, nil, err
		}
		for _, r := range rows {
			rg.locked[r.Name] = lockedPolicy{ID: r.ID, Name: r.Name, Project: r.Project, ProjectID: r.ProjectID}
		}
	}
	var fields []errs.FieldError
	for i, name := range spec.Policies {
		ptr := "/grants/policies/" + strconv.Itoa(i)
		p, ok := rg.locked[rg.listed[i]]
		switch {
		case !ok && project != "":
			// A project's administrator learns nothing about the policies of others: a name that does not exist
			// answers as one that is not the project's (Q-CI-37, Q-AUTHZ-197).
			fields = append(fields, named(ptr, errs.CodePolicyOutsideProject, fmt.Sprintf("The project %q has no policy named %q; a project's mapping names the project's own policies.", project, name)))
		case !ok:
			fields = append(fields, named(ptr, errs.CodeUnknownPolicy, fmt.Sprintf("No permission policy %q exists.", name)))
		case project != "" && p.Project != project:
			fields = append(fields, named(ptr, errs.CodePolicyOutsideProject, fmt.Sprintf("The project %q has no policy named %q; a project's mapping names the project's own policies.", project, name)))
		}
	}
	if project == "" && len(spec.Groups) > 0 {
		ids, fe, err := resolveGroups(ctx, qs, spec.Groups)
		if err != nil {
			return rg, nil, err
		}
		rg.groupIDs, fields = ids, append(fields, fe...)
	}
	if system && len(spec.ServiceAccounts) > 0 {
		ids, fe, err := resolveServiceAccounts(ctx, qs, spec.ServiceAccounts)
		if err != nil {
			return rg, nil, err
		}
		rg.accountIDs, fields = ids, append(fields, fe...)
	}
	if err := lockPrincipals(ctx, qs, principalID, rg.groupIDs); err != nil {
		return rg, nil, err
	}
	if len(rg.groupIDs) > 0 {
		acts, err := qs.CiGroupActions(ctx, rg.groupIDs)
		if err != nil {
			return rg, nil, err
		}
		for _, a := range acts {
			rg.actions = append(rg.actions, claims.Action(a))
		}
	}
	for _, name := range rg.listed {
		if _, ok := rg.locked[name]; !ok {
			continue
		}
		acts := newBindingActions()
		if i := slices.IndexFunc(rg.current, func(b binding) bool { return b.Policy == name }); i >= 0 {
			acts = rg.current[i].Actions
		}
		for _, a := range acts {
			rg.actions = append(rg.actions, claims.Action(a))
		}
	}
	return rg, fields, nil
}

// resolveGroups resolves the names of a mapping's groups to their principal IDs, in the order of the grants, and answers
// unknown_group for each name no group has.
func resolveGroups(ctx context.Context, qs *q.Queries, names []string) ([]string, []errs.FieldError, error) {
	found, err := qs.CiGroupsByName(ctx, names)
	if err != nil {
		return nil, nil, err
	}
	byName := make(map[string]string, len(found))
	for _, g := range found {
		byName[g.Name] = g.ID
	}
	var ids []string
	var fields []errs.FieldError
	for i, name := range names {
		id, ok := byName[name]
		if !ok {
			fields = append(fields, named("/grants/groups/"+strconv.Itoa(i), errs.CodeUnknownGroup, fmt.Sprintf("No group %q exists.", name)))
			continue
		}
		ids = append(ids, id)
	}
	return ids, fields, nil
}

// resolveServiceAccounts resolves the names of a system mapping's service accounts (R-CI-024) to their principal IDs, in the
// order of the grants, and answers unknown_service_account for each name no account has (Q-CI-101). The accounts' grants are
// not counted by the write rules: they are capped at the exchange instead (Q-CI-100), so no principal row is locked here.
func resolveServiceAccounts(ctx context.Context, qs *q.Queries, names []string) ([]string, []errs.FieldError, error) {
	found, err := qs.CiServiceAccountsByName(ctx, names)
	if err != nil {
		return nil, nil, err
	}
	byName := make(map[string]string, len(found))
	for _, a := range found {
		byName[a.Name] = a.ID
	}
	var ids []string
	var fields []errs.FieldError
	for i, name := range names {
		id, ok := byName[name]
		if !ok {
			fields = append(fields, named("/grants/serviceAccounts/"+strconv.Itoa(i), errs.CodeUnknownServiceAccount,
				fmt.Sprintf("No service account %q exists; name it without the sa: prefix.", name)))
			continue
		}
		ids = append(ids, id)
	}
	return ids, fields, nil
}

// waitMappingPrincipals is the wait for the rows of mappings and of the groups they list.
var waitMappingPrincipals = postgres.ChangeWait(postgres.WaitedForCIMapping, "A CI mapping, a group it lists or a policy for one of them is being changed")

// lockPrincipals locks the principal rows of a mapping ("" for one that is created) and of its groups, so that a
// policy write that adds or widens an entry of one of them waits for the caller's transaction or the caller for it
// (CiPrincipalsLock).
func lockPrincipals(ctx context.Context, qs *q.Queries, principalID string, groupIDs []string) error {
	ids := slices.Clone(groupIDs)
	if principalID != "" {
		ids = append(ids, principalID)
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := postgres.TakeRows(ctx, waitMappingPrincipals, func() ([]string, error) { return qs.CiPrincipalsLock(ctx, ids) })
	return err
}

// applyBindings brings the policies' principal lists in step with the policies the mapping lists
// (R-CI-013): an entry with the actions of newBindingActions is added where the mapping is not yet a
// principal of a listed policy, and the entry of a policy the mapping no longer lists is removed. An
// entry that stays keeps its actions. A policy whose list changed moves its version and notifies the
// change area authz, so the authorization index rebuilds (R-AUTHZ-028), and records the policy's own event
// with its journal entry (R-AUTHZ-031) for actor; a replay of the journal passes no actor and records none. It
// returns the names of the policies added and removed, for the event.
func (s *MappingService) applyBindings(ctx context.Context, tx meta.Tx, qs *q.Queries, actor *audit.Actor, principalID string, rg resolvedGrants) (added, removed []string, err error) {
	listed := rg.listed
	for _, name := range listed {
		p := rg.locked[name]
		if slices.ContainsFunc(rg.current, func(b binding) bool { return b.PolicyID == p.ID }) {
			continue
		}
		change, err := beginListChange(ctx, tx, actor, name)
		if err != nil {
			return nil, nil, err
		}
		if p.ProjectID == "" {
			err = qs.AuthzInsertEntry(ctx, q.AuthzInsertEntryParams{PolicyID: p.ID, PrincipalID: principalID, Actions: newBindingActions()})
		} else {
			err = qs.AuthzInsertProjectEntry(ctx, q.AuthzInsertProjectEntryParams{PolicyID: p.ID, ProjectID: p.ProjectID, PrincipalID: principalID, Actions: newBindingActions()})
		}
		if err != nil {
			return nil, nil, err
		}
		if err := s.touchPolicy(ctx, tx, qs, p.ID); err != nil {
			return nil, nil, err
		}
		s.recordListChange(tx, actor, change)
		added = append(added, name)
	}
	for _, b := range rg.current {
		if slices.Contains(listed, b.Policy) {
			continue
		}
		change, err := beginListChange(ctx, tx, actor, b.Policy)
		if err != nil {
			return nil, nil, err
		}
		if err := qs.CiPolicyEntryDelete(ctx, q.CiPolicyEntryDeleteParams{PolicyID: b.PolicyID, PrincipalID: principalID}); err != nil {
			return nil, nil, err
		}
		if err := s.touchPolicy(ctx, tx, qs, b.PolicyID); err != nil {
			return nil, nil, err
		}
		s.recordListChange(tx, actor, change)
		removed = append(removed, b.Policy)
	}
	return added, removed, nil
}

// beginListChange reads a policy's state before the mapping's write changes its principal list; without an actor (a replay) there
// is nothing to record.
func beginListChange(ctx context.Context, tx meta.Tx, actor *audit.Actor, policy string) (*authz.PolicyListChange, error) {
	if actor == nil {
		return nil, nil
	}
	return authz.BeginPolicyListChange(ctx, tx, policy)
}

// recordListChange records the policy's event of a change beginListChange began, behind the change log's note.
func (s *MappingService) recordListChange(tx meta.Tx, actor *audit.Actor, c *authz.PolicyListChange) {
	if c != nil {
		c.Record(tx, s.o.Recorder, *actor)
	}
}

func (s *MappingService) touchPolicy(ctx context.Context, tx meta.Tx, qs *q.Queries, id string) error {
	if err := qs.CiPolicyTouch(ctx, id); err != nil {
		return err
	}
	return s.notifyAuthz(tx, id)
}

// releaseBindings moves the version of every policy that names the principal and notifies the change area
// authz, before the principal row (and with it its entries) is deleted (R-AUTHZ-002, R-AUTHZ-028); each
// policy records its own event with the state after the delete (R-AUTHZ-031).
func (s *MappingService) releaseBindings(ctx context.Context, tx meta.Tx, qs *q.Queries, actor audit.Actor, principalID string) error {
	bound, err := qs.CiMappingPolicyBindings(ctx, []string{principalID})
	if err != nil {
		return err
	}
	changes := make([]*authz.PolicyListChange, 0, len(bound))
	for _, b := range bound {
		c, err := authz.BeginPolicyListChange(ctx, tx, b.Policy)
		if err != nil {
			return err
		}
		changes = append(changes, c)
	}
	ids, err := qs.AuthzTouchPoliciesOfPrincipal(ctx, principalID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.notifyAuthz(tx, id); err != nil {
			return err
		}
	}
	for _, c := range changes {
		c.Record(tx, s.o.Recorder, actor)
	}
	return nil
}

// outsideFields are the key selectors of a project mapping's inline grants that name no repository of the
// project (R-CI-019, Q-CI-26): 422 repository_outside_project, and a key that does not exist answers the
// same, so the answer never tells whether a repository of another project exists. A pattern or a class
// selector means the project's repositories, and a template is bounded by the evaluator (the token's
// contribution names the project), so neither is checked here.
func outsideFields(ctx context.Context, qs *q.Queries, project, projectID string, spec claims.Spec) ([]errs.FieldError, error) {
	type use struct{ ptr, key string }
	var uses []use
	var keys []string
	for i, g := range spec.Inline {
		for j, sel := range g.Repositories {
			if strings.Contains(sel, "{{") || !qname.ValidKey(sel) {
				continue
			}
			uses = append(uses, use{"/grants/inline/" + strconv.Itoa(i) + "/repositories/" + strconv.Itoa(j), sel})
			keys = append(keys, sel)
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	own, err := qs.CiProjectRepositories(ctx, q.CiProjectRepositoriesParams{ProjectID: projectID, Keys: keys})
	if err != nil {
		return nil, err
	}
	var fields []errs.FieldError
	for _, u := range uses {
		if !slices.Contains(own, u.key) {
			fields = append(fields, named(u.ptr, errs.CodeRepositoryOutsideProject, fmt.Sprintf("The repository %q is not a repository of the project %q.", u.key, project)))
		}
	}
	return fields, nil
}
