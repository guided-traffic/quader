package principal

import (
	"context"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// Group is the group record of R-AUTH-018. The role bindings of the group
// ("roles") are the authorization area's to add.
type Group struct {
	ID          string
	Name        string
	Description string
	AutoJoin    bool
	// MembersExternal marks every member of the group external (R-AUTH-044).
	MembersExternal bool
	// SyncDetached is set by the replay of a rename and cleared by an administrator: group synchronization neither
	// fills nor creates the group (R-AUTH-008, R-AUTH-018).
	SyncDetached bool
	// Origin is admin, oidc or scim.
	Origin      string
	MemberCount int
	CreatedAt   time.Time
	// Revision is the ETag of the group (principal.revision, R-API-012); filled by GetGroup.
	Revision int64
	// Roles are the system roles bound to the group, read only (R-AUTH-018);
	// filled by GetGroup.
	Roles []string
	// DeclaredRoles are those of Roles that authz.role_bindings of the values file binds (R-AUTHZ-010): while one is
	// there, the group is neither renamed nor deleted through the API (Q-AUTHZ-235); filled by GetGroup.
	DeclaredRoles []string
}

// NewGroup is the request of CreateGroup.
type NewGroup struct {
	Name        string
	Description string
	AutoJoin    bool
	// Members are usernames and "sa:<name>" references; all are added with
	// source manual.
	Members []string
	// Origin is admin (default), oidc or scim.
	Origin string
}

type memberChange struct {
	id     string
	name   string
	kind   Kind
	add    bool
	source string
}

// MemberResult is one member after a PatchMembers call: its remaining sources
// show why a removed member is still in the group (R-AUTH-018).
type MemberResult struct {
	Member  string
	Kind    Kind
	Sources []string
}

// CreateGroup creates a group with origin admin (R-AUTH-018). An unknown member
// answers 404 and nothing is created.
func (m *Manager) CreateGroup(ctx context.Context, c Caller, in NewGroup) (Group, error) {
	if err := checkNewGroup(in); err != nil {
		return Group{}, err
	}
	var g Group
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		var err error
		g, err = m.createGroup(ctx, tx, c, in)
		return err
	})
	if err != nil {
		return Group{}, DBErr("principal.CreateGroup", err)
	}
	return g, nil
}

// CreateGroupTx is [Manager.CreateGroup] inside the caller's transaction, with the
// same rules as [Manager.CreateUserTx]: the group, its memberships, their
// changes, the audit event and the record it returns belong to tx.
func (m *Manager) CreateGroupTx(ctx context.Context, tx meta.Tx, c Caller, in NewGroup) (Group, error) {
	if err := checkNewGroup(in); err != nil {
		return Group{}, err
	}
	g, err := m.createGroup(ctx, tx, c, in)
	return g, DBErr("principal.CreateGroup", err)
}

func checkNewGroup(in NewGroup) error {
	if !ValidGroupName(in.Name) {
		return errs.RefusedField(errs.InvalidValue("/name", errs.ReasonSyntax, "The group name does not match ^[a-z0-9][a-z0-9._-]{0,127}$."))
	}
	return nil
}

// createGroup writes the group in tx and returns the record as tx sees it.
func (m *Manager) createGroup(ctx context.Context, tx meta.Tx, c Caller, in NewGroup) (Group, error) {
	origin := in.Origin
	if origin == "" {
		origin = "admin"
	}
	id := NewID()
	qs := Queries(tx)
	rows, err := qs.IdentityInsertPrincipal(ctx, q.IdentityInsertPrincipalParams{ID: id, Kind: string(KindGroup), Name: in.Name, CreatedBy: c.Actor.ID})
	if err != nil {
		return Group{}, err
	}
	if len(rows) == 0 {
		return Group{}, errs.E(errs.Conflict, errs.CodeAlreadyExists, "A group with this name exists.")
	}
	if err := qs.IdentityInsertGroup(ctx, q.IdentityInsertGroupParams{ID: id, Description: in.Description, AutoJoin: in.AutoJoin, Origin: origin}); err != nil {
		return Group{}, err
	}
	var changes []memberChange
	for _, ref := range in.Members {
		mid, kind, err := memberRef(ctx, qs, ref)
		if err != nil {
			return Group{}, err
		}
		changes = append(changes, memberChange{id: mid, name: ref, kind: kind, add: true, source: "manual"})
	}
	if err := m.changeMembers(ctx, tx, qs, c, groupInfo{id: id, name: in.Name}, changes); err != nil {
		return Group{}, err
	}
	if err := m.record(ctx, tx, audit.Event{
		Type: audit.EventGroupCreated, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "group", ID: id, Name: in.Name},
		Details: details(map[string]any{"origin": origin, "autoJoin": in.AutoJoin, "members": append([]string{}, in.Members...)}),
	}); err != nil {
		return Group{}, err
	}
	return loadGroup(ctx, qs, in.Name)
}

func groupFrom(id, name, desc string, autoJoin, syncDetached, membersExternal bool, origin string, created time.Time, members, revision int64) Group { //nolint:revive // flag arguments mirror the row
	return Group{
		Revision: revision, ID: id, Name: name, Description: desc, AutoJoin: autoJoin, SyncDetached: syncDetached, MembersExternal: membersExternal,
		Origin: origin, CreatedAt: created, MemberCount: int(members),
	}
}

// GetGroup returns the group, or a 404.
func (m *Manager) GetGroup(ctx context.Context, name string) (Group, error) {
	var g Group
	err := m.db.Read(ctx, func(db q.DBTX) error {
		var err error
		g, err = loadGroup(ctx, q.New(db), name)
		return err
	})
	if err == ErrNotFound { //nolint:errorlint // sentinel returned unwrapped by loadGroup
		return Group{}, NotFound("The group")
	}
	return g, DBErr("principal.GetGroup", err)
}

// loadGroup reads the group and its roles; ErrNotFound when there is none.
func loadGroup(ctx context.Context, qs *q.Queries, name string) (Group, error) {
	rows, err := qs.IdentityGetGroup(ctx, name)
	if err != nil {
		return Group{}, err
	}
	if len(rows) == 0 {
		return Group{}, ErrNotFound
	}
	r := rows[0]
	g := groupFrom(r.ID, r.Name, r.Description, r.AutoJoin, r.SyncDetached, r.MembersExternal, r.Origin, r.CreatedAt.Time, r.MemberCount, r.Revision)
	roles, err := qs.IdentityGroupRoles(ctx, r.ID)
	if err != nil {
		return Group{}, err
	}
	g.Roles = orEmpty(roles)
	declared, err := qs.IdentityDeclaredRoles(ctx, r.ID)
	if err != nil {
		return Group{}, err
	}
	g.DeclaredRoles = orEmpty(declared)
	return g, nil
}

// GroupFilter filters ListGroups.
type GroupFilter struct {
	Query  string
	Origin string
	// After is the name of the last group of the previous page.
	After string
	// Desc lists the names backwards.
	Desc  bool
	Limit int
}

// ListGroups lists groups ordered by name, with member counts.
func (m *Manager) ListGroups(ctx context.Context, f GroupFilter) ([]Group, error) {
	var out []Group
	err := m.db.Read(ctx, func(db q.DBTX) error {
		rows, err := groupRows(ctx, q.New(db), f.Desc, q.IdentityListGroupsParams{
			After: f.After, Query: textfold.Pattern(f.Query), Origin: f.Origin, MaxRows: int32(clampLimit(f.Limit)), //nolint:gosec // bounded
		})
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rows {
			out = append(out, groupFrom(r.ID, r.Name, r.Description, r.AutoJoin, r.SyncDetached, r.MembersExternal, r.Origin, r.CreatedAt.Time, r.MemberCount, r.Revision))
		}
		return nil
	})
	return out, DBErr("principal.ListGroups", err)
}

// groupRows reads a page of [Manager.ListGroups] in its direction.
func groupRows(ctx context.Context, qs *q.Queries, desc bool, p q.IdentityListGroupsParams) ([]q.IdentityListGroupsRow, error) {
	if !desc {
		return qs.IdentityListGroups(ctx, p)
	}
	back, err := qs.IdentityListGroupsDesc(ctx, q.IdentityListGroupsDescParams(p))
	rows := make([]q.IdentityListGroupsRow, 0, len(back))
	for _, r := range back {
		rows = append(rows, q.IdentityListGroupsRow(r))
	}
	return rows, err
}

func managedBySCIM() error {
	return errs.E(errs.Conflict, errs.CodeManagedBySCIM, "The group is owned by the identity provider and cannot be changed here.")
}

// GroupPatch is the request of UpdateGroup; a nil field is unchanged.
type GroupPatch struct {
	Name        *string
	Description *string
	AutoJoin    *bool
	// SyncDetached attaches a detached group to group synchronization again when false; true is refused, because only
	// a journal replay detaches a group (R-AUTH-018, Q-AUTH-206).
	SyncDetached *bool
	// MembersExternal turns the switch that marks the group's members external on or off (R-AUTH-044). It is accepted on every
	// group, whatever its origin.
	MembersExternal *bool
	// Expected is the revision the caller loaded (If-Match) or errs.AnyRevision
	// for the deliberate blind write; the zero value matches no revision
	// (R-API-012).
	Expected int64
}

// UpdateGroup renames a group or changes its description or auto-join flag
// (R-AUTH-018, R-AUTH-019). A group with origin scim answers 409
// managed_by_scim; auto-join on a group with an administration role binding
// answers 409 auto_join_admin_conflict, and on a group that is a member of a
// project 409 auto_join_member_conflict (R-AUTHZ-026).
func (m *Manager) UpdateGroup(ctx context.Context, c Caller, name string, p GroupPatch) (Group, error) {
	if p.SyncDetached != nil && *p.SyncDetached {
		return Group{}, errs.E(errs.Invalid, errs.CodeValidation, "A group is detached from group synchronization by a restore only; it can be attached again.",
			errs.WithFields(errs.InvalidValue("/syncDetached", errs.ReasonFixedValue, "only false is accepted")))
	}
	final := name
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		rows, err := qs.IdentityGetGroup(ctx, name)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return NotFound("The group")
		}
		g := rows[0]
		if err := checkRevision(ctx, qs, g.ID, p.Expected, "The group"); err != nil {
			return err
		}
		if g.Origin == "scim" && !c.SCIM && (p.Name != nil || p.Description != nil) {
			return managedBySCIM()
		}
		// The lock that binding a role to the group takes too: the auto-join check
		// below and the binding's check of the flag cannot both pass (R-AUTH-019).
		locked, err := postgres.TakeRows(ctx, postgres.AccountWait(), func() ([]q.IdentityLockGroupRow, error) { return qs.IdentityLockGroup(ctx, g.ID) })
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return NotFound("The group")
		}
		autoJoinBefore := locked[0].AutoJoin
		// A rename of a group that carries a role lets the identity provider's group
		// sync fill it (R-AUTH-008), so every change of it needs roles:write.
		if err := guardRoleHolder(ctx, qs, c, g.ID); err != nil {
			return err
		}
		var fields []string
		var renamedFrom string
		if p.AutoJoin != nil && *p.AutoJoin {
			if err := checkAutoJoinTarget(ctx, qs, g.ID); err != nil {
				return err
			}
		}
		changed, err := updateGroupFields(ctx, qs, g.ID, p, p.SyncDetached != nil && locked[0].SyncDetached)
		if err != nil {
			return err
		}
		fields = append(fields, changed...)
		if p.MembersExternal != nil && *p.MembersExternal != locked[0].MembersExternal {
			if err := guardGroupExternal(ctx, qs, c, g.ID); err != nil {
				return err
			}
		}
		if err := m.recordMembersExternal(ctx, tx, c, p, g.ID, name, locked[0].MembersExternal); err != nil {
			return err
		}
		if p.Name != nil && *p.Name != name {
			if !ValidGroupName(*p.Name) {
				return errs.RefusedField(errs.InvalidValue("/name", errs.ReasonSyntax, "The group name does not match ^[a-z0-9][a-z0-9._-]{0,127}$."))
			}
			if err := guardDeclaredBinding(ctx, qs, g.ID, "renaming"); err != nil {
				return err
			}
			renamed, err := qs.IdentityRenamePrincipal(ctx, q.IdentityRenamePrincipalParams{ID: g.ID, Name: *p.Name})
			if err != nil {
				return err
			}
			if len(renamed) == 0 {
				return errs.E(errs.Conflict, errs.CodeAlreadyExists, "A group with this name exists.")
			}
			final, renamedFrom = *p.Name, name
			fields = append(fields, "name")
			if err := notifyAuthz(ctx, m.authz, tx, g.ID); err != nil {
				return err
			}
			if err := NotifyPrincipals(m.notify, tx, ChangeGroup, g.ID); err != nil {
				return err
			}
		}
		if len(fields) == 0 {
			return nil // a change of the switch alone is recorded by its own event, group.external_changed
		}
		autoJoinAfter := autoJoinBefore
		if p.AutoJoin != nil {
			autoJoinAfter = *p.AutoJoin
		}
		return m.record(ctx, tx, audit.Event{
			Type: audit.EventGroupUpdated, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "group", ID: g.ID, Name: final},
			Details: details(map[string]any{"fields": fields}),
			Journal: details(groupUpdatedEntry{
				PrincipalID: g.ID, Name: final, AutoJoin: boolChange{Before: autoJoinBefore, After: autoJoinAfter}, RenamedFrom: renamedFrom,
			}),
		})
	})
	if err != nil {
		return Group{}, DBErr("principal.UpdateGroup", err)
	}
	return m.GetGroup(ctx, final)
}

// checkAutoJoinTarget refuses auto-join for a group with an administration role binding (409 auto_join_admin_conflict) and for
// a group that is a member of a project (409 auto_join_member_conflict, R-AUTHZ-026).
func checkAutoJoinTarget(ctx context.Context, qs *q.Queries, id string) error {
	admin, err := qs.IdentityGroupHasAdminRole(ctx, id)
	if err != nil {
		return err
	}
	if admin {
		return errs.E(errs.Conflict, errs.CodeAutoJoinAdminConflict, "A group with an administration role binding cannot be an auto-join group.")
	}
	projects, err := qs.IdentityGroupProjects(ctx, id)
	if err != nil {
		return err
	}
	if len(projects) > 0 {
		return errs.E(errs.Conflict, errs.CodeAutoJoinMemberConflict,
			"A group that is a member of a project cannot be an auto-join group: "+strings.Join(projects, ", ")+".")
	}
	return nil
}

// updateGroupFields writes the description, the auto-join flag and, when the group is detached and the patch asks, the clear
// of syncDetached, in one statement; it returns the names of the fields it wrote. The clear widens (the provider fills the
// group again), so it is no part of the journal entry (Q-AUTH-206).
func updateGroupFields(ctx context.Context, qs *q.Queries, id string, p GroupPatch, clearDetached bool) ([]string, error) {
	if p.Description == nil && p.AutoJoin == nil && p.MembersExternal == nil && !clearDetached {
		return nil, nil
	}
	var fields []string
	arg := q.IdentityUpdateGroupParams{ID: id}
	if clearDetached {
		arg.SetSyncDetached, arg.SyncDetached = true, false
		fields = append(fields, "syncDetached")
	}
	if p.Description != nil {
		arg.SetDescription, arg.Description = true, *p.Description
		fields = append(fields, "description")
	}
	if p.AutoJoin != nil {
		arg.SetAutoJoin, arg.AutoJoin = true, *p.AutoJoin
		fields = append(fields, "autoJoin")
	}
	if p.MembersExternal != nil {
		arg.SetMembersExternal, arg.MembersExternal = true, *p.MembersExternal
	}
	return fields, qs.IdentityUpdateGroup(ctx, arg)
}

// recordMembersExternal writes group.external_changed when the patch turned the switch of R-AUTH-044, journaled with the group by
// ID and, when it was turned on, with its users: a restore to a point before turns it on again and marks who joined after that point
// (Q-AUTH-27980). The group's members change status, so the principal cache is flushed on every replica (ChangeGroup); the members are
// not each logged.
func (m *Manager) recordMembersExternal(ctx context.Context, tx meta.Tx, c Caller, p GroupPatch, id, name string, before bool) error {
	if p.MembersExternal == nil || *p.MembersExternal == before {
		return nil
	}
	if err := NotifyPrincipals(m.notify, tx, ChangeGroup, id); err != nil {
		return err
	}
	after := *p.MembersExternal
	entry := groupExternalEntry{PrincipalID: id, Name: name, Before: before, After: after}
	if after {
		rows, err := Queries(tx).IdentityGroupUsersNewest(ctx, q.IdentityGroupUsersNewestParams{GroupID: id, MaxRows: maxMarkedMembers})
		if err != nil {
			return err
		}
		entry.Members = map[string][]string{}
		for _, r := range rows {
			entry.Members[r.Source] = append(entry.Members[r.Source], r.MemberID)
		}
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventGroupExternalChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "group", ID: id, Name: name},
		Details: details(map[string]any{"before": before, "after": after}),
		Journal: details(entry),
	})
}

// DeleteGroup deletes a group with its memberships and bindings. A group with
// origin scim answers 409 managed_by_scim (R-AUTH-018).
func (m *Manager) DeleteGroup(ctx context.Context, c Caller, name string) error {
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		rows, err := qs.IdentityGetGroup(ctx, name)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return NotFound("The group")
		}
		g := rows[0]
		if g.Origin == "scim" && !c.SCIM {
			return managedBySCIM()
		}
		if err := guardRoleHolder(ctx, qs, c, g.ID); err != nil {
			return err
		}
		if g.MembersExternal {
			if err := guardGroupExternal(ctx, qs, c, g.ID); err != nil {
				return err
			}
		}
		if err := guardDeclaredBinding(ctx, qs, g.ID, "deleting"); err != nil {
			return err
		}
		if err := notifyAuthz(ctx, m.authz, tx, g.ID); err != nil {
			return err
		}
		if _, err := qs.IdentityDeletePrincipal(ctx, g.ID); err != nil {
			return err
		}
		if err := NotifyPrincipals(m.notify, tx, ChangeGroup, g.ID); err != nil {
			return err
		}
		d := map[string]any{"membershipsDeleted": g.MemberCount}
		if g.MembersExternal {
			d["membersExternal"] = true
		}
		return m.record(ctx, tx, audit.Event{
			Type: audit.EventGroupDeleted, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "group", ID: g.ID, Name: name},
			Details: details(d),
			Journal: details(map[string]string{"principalId": g.ID, "name": name}),
		})
	})
	return DBErr("principal.DeleteGroup", err)
}

// MemberPage is one member of a group with all its sources (R-AUTH-018).
type MemberPage struct {
	Member  string
	Kind    Kind
	Sources []string
	// ID is the member's principal ID, the seed of a user's generated avatar; DisplayName and AvatarSHA256 are a user's
	// display name and the digest of its uploaded avatar, empty for none and for a service account (R-UI-151). Only the read
	// of a page fills them.
	ID, DisplayName, AvatarSHA256 string
	// ListKey is the member's place among those of its kind, the cursor's value: a user's app_user.list_key, a service account's name.
	ListKey string
}

// ListMemberPage lists the members of a group ordered by kind and by the name a row shows (Q-UI-2610), each with
// all its sources, optionally only those that hold source. afterKind and afterKey
// are the kind and the ListKey of the last member of the previous page.
func (m *Manager) ListMemberPage(ctx context.Context, group, source, afterKind, afterKey string, limit int) ([]MemberPage, error) {
	var out []MemberPage
	err := m.db.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		g, err := qs.IdentityGetGroup(ctx, group)
		if err != nil {
			return err
		}
		if len(g) == 0 {
			return ErrNotFound
		}
		rows, err := qs.IdentityGroupMemberPage(ctx, q.IdentityGroupMemberPageParams{
			GroupID: g[0].ID, AfterKind: afterKind, AfterKey: afterKey, Source: source, MaxRows: int32(clampLimit(limit)), //nolint:gosec // bounded
		})
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rows {
			out = append(out, MemberPage{
				Member: memberName(r.MemberKind, r.MemberName), Kind: Kind(r.MemberKind), Sources: r.Sources,
				ID: r.MemberID, DisplayName: r.DisplayName, AvatarSHA256: r.AvatarSha256, ListKey: r.ListKey,
			})
		}
		return nil
	})
	if err == ErrNotFound { //nolint:errorlint // sentinel returned unwrapped above
		return nil, NotFound("The group")
	}
	return out, DBErr("principal.ListMemberPage", err)
}

// PatchMembers adds and removes memberships of one source (manual by default,
// auto from R-AUTH-019) in one transaction. An unknown member answers 404 and
// nothing is applied; a group with origin scim answers 409 managed_by_scim. The
// result names every touched member with its remaining sources.
func (m *Manager) PatchMembers(ctx context.Context, c Caller, group, source string, add, remove []string) ([]MemberResult, error) {
	if source == "" {
		source = "manual"
	}
	if source != "manual" && source != "auto" {
		return nil, errs.RefusedField(errs.NotOneOf("/source", "manual", "auto").Saying("Only manual and auto memberships can be changed through the API."))
	}
	var out []MemberResult
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		rows, err := qs.IdentityGetGroup(ctx, group)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return NotFound("The group")
		}
		g := groupInfo{id: rows[0].ID, name: rows[0].Name, origin: rows[0].Origin}
		var changes []memberChange
		for _, ref := range add {
			id, kind, err := memberRef(ctx, qs, ref)
			if err != nil {
				return err
			}
			changes = append(changes, memberChange{id: id, name: ref, kind: kind, add: true, source: source})
		}
		for _, ref := range remove {
			id, kind, err := memberRef(ctx, qs, ref)
			if err != nil {
				return err
			}
			changes = append(changes, memberChange{id: id, name: ref, kind: kind, add: false, source: source})
		}
		if err := m.changeMembers(ctx, tx, qs, c, g, changes); err != nil {
			return err
		}
		out = out[:0]
		for _, ch := range changes {
			srcs, err := qs.IdentityMemberSources(ctx, q.IdentityMemberSourcesParams{GroupID: g.id, MemberID: ch.id})
			if err != nil {
				return err
			}
			out = append(out, MemberResult{Member: ch.name, Kind: ch.kind, Sources: srcs})
		}
		return nil
	})
	return out, DBErr("principal.PatchMembers", err)
}

// memberRefJSON is a changed membership in the details of group.members.changed and, when it was removed, in its journal entry: the
// member's name for people, its ID for whoever acts on it, the feed of the Bastions (bastion.md R-BAS-015) and a restore's replay, so a
// principal created later under a reused name never matches (R-AUTHZ-031 "Identity by ID").
type memberRefJSON struct {
	Member   string `json:"member"`
	MemberID string `json:"memberId"`
	Source   string `json:"source"`
}

func (ch memberChange) ref() memberRefJSON {
	return memberRefJSON{Member: ch.name, MemberID: ch.id, Source: ch.source}
}

// changeMembers applies membership changes of one group, records the change in
// the change area auth and writes group.members.changed with the journal entry
// of the removed memberships and of the users a marked group made external
// (R-AUTH-041, R-AUTH-044). It writes nothing when no row changed.
func (m *Manager) changeMembers(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, g groupInfo, changes []memberChange) error {
	if len(changes) == 0 {
		return nil
	}
	if g.origin == "scim" && !c.SCIM {
		return managedBySCIM()
	}
	// A membership of a group that carries a role is a role binding in effect
	// (R-AUTHZ-011).
	if err := guardRoleHolder(ctx, qs, c, g.id); err != nil {
		return err
	}
	var added, removed []memberRefJSON
	var ids []string
	var applied []memberChange // those that changed a row
	for _, ch := range changes {
		if ch.add {
			if err := refuseProjectAccount(ctx, qs, ch); err != nil {
				return err
			}
			rows, err := qs.IdentityAddMembership(ctx, q.IdentityAddMembershipParams{GroupID: g.id, MemberID: ch.id, Source: ch.source})
			if postgres.IsState(err, "AI002") { // the trigger behind refuseProjectAccount
				return projectAccountNotGroupable(ch.name)
			}
			if postgres.IsState(err, stateSCIMConnector) { // the trigger behind refuseProjectAccount's check of the connector
				return scimConnectorNotGroupable()
			}
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				added = append(added, ch.ref())
				ids = append(ids, ch.id)
				applied = append(applied, ch)
			}
			continue
		}
		rows, err := qs.IdentityRemoveMembership(ctx, q.IdentityRemoveMembershipParams{GroupID: g.id, MemberID: ch.id, Source: ch.source})
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			applied = append(applied, ch)
			removed = append(removed, ch.ref())
			ids = append(ids, ch.id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := guardExternalChange(ctx, qs, c, g.id, ids); err != nil {
		return err
	}
	if err := NotifyPrincipals(m.notify, tx, ChangeMembership, ids...); err != nil {
		return err
	}
	type entry struct {
		Group   string          `json:"group"`
		GroupID string          `json:"groupId"`
		Removed []memberRefJSON `json:"removed"`
		// ExternalAdded are the users the group made external by joining it, by source: a restore to a point before does not bring
		// the membership back and marks them themselves (Q-AUTH-27980).
		ExternalAdded map[string][]string `json:"externalAdded,omitempty"`
	}
	d := map[string]any{"added": orEmpty(added), "removed": orEmpty(removed)}
	e := entry{Group: g.name, GroupID: g.id, Removed: orEmpty(removed)}
	marks, err := qs.IdentityGroupMarksExternal(ctx, g.id)
	if err != nil {
		return err
	}
	if marks {
		// An addition to a group that marks its members external narrows what the member reads (R-AUTH-044): a Bastion drops what
		// it keeps for the added members too.
		d["membersExternal"] = true
		e.ExternalAdded = usersJoined(applied)
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventGroupMembersChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "group", ID: g.id, Name: g.name},
		Details: details(d),
		Journal: details(e),
	})
}

// usersJoined returns the users that hold a membership after the applied changes which they did not hold before, by source.
func usersJoined(applied []memberChange) map[string][]string {
	type key struct{ id, source string }
	stays := map[key]bool{}
	for _, ch := range applied {
		stays[key{ch.id, ch.source}] = ch.add && ch.kind == KindUser
	}
	out := map[string][]string{}
	for _, ch := range applied {
		if k := (key{ch.id, ch.source}); stays[k] {
			out[ch.source] = append(out[ch.source], ch.id)
			stays[k] = false // once
		}
	}
	return out
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// refuseProjectAccount refuses a project service account as a group member with
// 422 project_account_not_groupable (Q-AUTHZ-175): the grants of a global group
// would reach an account that only its project's policies grant to. The trigger
// AI002 of the schema is the backstop.
func refuseProjectAccount(ctx context.Context, qs *q.Queries, ch memberChange) error {
	if ch.kind != KindServiceAccount {
		return nil
	}
	projects, err := qs.IdentityIsProjectServiceAccount(ctx, ch.id)
	if err != nil {
		return err
	}
	if len(projects) > 0 {
		return projectAccountNotGroupable(ch.name)
	}
	connector, err := qs.ScimIsConnector(ctx, ch.id)
	if err != nil {
		return err
	}
	if connector {
		return scimConnectorNotGroupable()
	}
	return nil
}

func projectAccountNotGroupable(member string) error {
	return errs.E(errs.Invalid, errs.CodeProjectAccountNotGroupable,
		"The service account is the account of a project and joins no group; the policies of its project grant to it.",
		errs.WithFields(errs.InvalidValue("/members", errs.ReasonProjectAccount, member+" is the service account of a project")))
}
