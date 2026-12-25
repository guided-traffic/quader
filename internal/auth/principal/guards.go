package principal

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The guards that keep the identity operations from reaching the role
// bindings, which belong to the authorization area (R-AUTHZ-011, R-AUTHZ-010).
// None of them keeps an administrator: an installation may run without one, and
// the local administrator switched on in the values is the way back (Q-AUTHZ-360).

// guardRoleHolder refuses a change of principal id when it holds a system role
// (a user or service account through a binding of its own or of a group, a
// group through its own binding, the break-glass account by its kind) and the
// caller may not change role bindings (Q-AUTHZ-69). Without it
// identities:write would reach every capability: a membership in an
// administrator group, an identity link on an administrator that the next login
// claims, a rename that lets the identity provider's group sync fill an
// administrator group. A caller without the check (the admin command) passes.
func guardRoleHolder(ctx context.Context, qs *q.Queries, c Caller, id string) error {
	if c.RoleHolders == nil {
		return nil
	}
	held, err := qs.IdentityHoldsRole(ctx, q.IdentityHoldsRoleParams{ID: id})
	if err != nil || !held {
		return err
	}
	return c.RoleHolders(ctx)
}

// guardExternalChange refuses a membership change of the users and service accounts ids in a group that marks its members external
// (R-AUTH-044) when a user among them holds a system role and the caller may not change role bindings: who holds a role becomes
// external or internal only by who may bind roles, through a group as through the user's own flag (Q-AUTHZ-1180). It is asked after the
// memberships are written: the insert waits for a change of the group that is under way, so the switch it reads is the one that applies.
func guardExternalChange(ctx context.Context, qs *q.Queries, c Caller, groupID string, ids []string) error {
	if c.RoleHolders == nil {
		return nil
	}
	held, err := qs.IdentityMarkedGroupChangeHoldsRole(ctx, q.IdentityMarkedGroupChangeHoldsRoleParams{GroupID: groupID, MemberIds: ids})
	if err != nil || !held {
		return err
	}
	return refuseExternalChange(ctx, c)
}

// guardGroupExternal is guardExternalChange for an act that changes the status of everybody in the group: the switch turned on or off,
// and the delete of a group that marks its members external.
func guardGroupExternal(ctx context.Context, qs *q.Queries, c Caller, groupID string) error {
	if c.RoleHolders == nil {
		return nil
	}
	held, err := qs.IdentityGroupUsersHoldRole(ctx, groupID)
	if err != nil || !held {
		return err
	}
	return refuseExternalChange(ctx, c)
}

// refuseExternalChange is RoleHolders with a sentence that says why: the caller named a group, and the role is a member's.
func refuseExternalChange(ctx context.Context, c Caller) error {
	refused := c.RoleHolders(ctx)
	if e, ok := errs.As(refused); ok && e.Code == errs.CodeForbidden {
		return errs.E(errs.Forbidden, errs.CodeForbidden,
			"A user concerned holds a system role: making it external or internal through a group needs the permission roles:write.")
	}
	return refused
}

// guardNewLogin refuses another way to sign in on a user who has a linked identity when the caller may not change role bindings
// (Q-AUTHZ-550): whoever adds it signs in as a person who already uses the account, whatever that person holds. A caller without the
// check (the admin command, SCIM) passes, and so does a user without a linked identity, whose first login is the caller's to give.
func guardNewLogin(ctx context.Context, qs *q.Queries, c Caller, id, name string, p UserPatch) error {
	if c.NewLogins == nil || (p.Identities == nil && p.Email == nil) {
		return nil
	}
	rows, err := qs.IdentityUserIdentities(ctx, id)
	if err != nil {
		return err
	}
	linked := make(map[string]bool, len(rows))
	inUse := false
	for _, r := range rows {
		linked[r.ProviderID] = r.Linked
		inUse = inUse || r.Linked
	}
	if !inUse {
		return nil
	}
	adds, waiting := addsLogin(linked, p.Identities)
	if !adds && waiting && p.Email != nil && *p.Email != "" {
		// A login claims a waiting link at a public issuer by the stored address (pendingClaimable).
		stored, err := qs.IdentityGetUser(ctx, name)
		if err != nil {
			return err
		}
		adds = len(stored) != 1 || (stored[0].Email != *p.Email && !SameAddress(stored[0].Email, *p.Email))
	}
	if !adds {
		return nil
	}
	return c.NewLogins(ctx)
}

// addsLogin says whether the identities of a patch, nil for a patch that names none, give the user a login at a provider where linked
// has no identity yet or only a pending link (false), and whether a pending link waits after the patch.
func addsLogin(linked map[string]bool, ids *[]PendingIdentity) (adds, waiting bool) {
	if ids == nil {
		for _, l := range linked {
			waiting = waiting || !l
		}
		return false, waiting
	}
	for _, pi := range *ids {
		l, known := linked[pi.Provider]
		adds = adds || !known || (!l && pi.Subject != "")
		waiting = waiting || !l
	}
	return adds, waiting
}

// guardDeclaredBinding refuses the delete of a principal that authz.role_bindings binds to a role, and the rename of such a
// group, with 409 role_binding_managed_by_configuration: the delete would remove the binding through the foreign key, the rename
// would move it away from the name the values file declares, and what the values file declares is not changed through the API
// (R-AUTHZ-010, Q-AUTHZ-170, Q-AUTHZ-235). The entry is removed from the configuration first; act names the refused change.
func guardDeclaredBinding(ctx context.Context, qs *q.Queries, id, act string) error {
	roles, err := qs.IdentityDeclaredRoles(ctx, id)
	if err != nil || len(roles) == 0 {
		return err
	}
	return errs.E(errs.Conflict, errs.CodeRoleBindingManagedByConfiguration,
		"The principal is bound to the role "+strings.Join(roles, ", ")+" in config.authz.role_bindings of the Helm configuration; remove the entry there and run the upgrade before "+act+" it.")
}
