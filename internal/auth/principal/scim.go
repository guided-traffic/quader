package principal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/storedtext"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The writes of SCIM 2.0 provisioning (R-AUTH-039). The identity provider owns the users and groups of origin scim: it creates,
// renames, disables, enables and deletes them, and fills its groups fully, also one an administrator bound to a role (the owner's
// decision of 2026-12-06, Q-AUTHZ-380). The one account it never sees or changes is the local administrator; there is no "last
// administrator" rule (Q-AUTHZ-360). A user that signed in by JIT or an administrator created is adopted at the provider's first
// write of it (Q-AUTH-662); a group is never adopted. Every call is one transaction through the same rows, changes and events as
// an administrator's, with the caller's source scim.

// stateSCIMConnector is the SQLSTATE of the triggers that keep the SCIM connector out of groups, role bindings and permission policies
// (00215, 00358).
const stateSCIMConnector = "AI012"

// scimConnectorNotGroupable refuses the SCIM connector as a group member: a group's grants would reach the identity provider's
// token, which holds no grant by design (Q-AUTH-660).
func scimConnectorNotGroupable() error {
	return errs.E(errs.Conflict, errs.CodeManagedByConfig,
		"The service account is the SCIM connector, which auth.scim of the Helm configuration manages: it joins no group and holds no role.")
}

// guardSCIMUser refuses an administrator's change of what the identity provider owns of a user of origin scim: its name, e-mail
// address, display name and identity links answer 409 managed_by_scim (Q-AUTH-663; an enable is guardSCIMEnable's). Disable and
// delete stay, so that taking access away is never blocked; the SCIM caller passes.
func guardSCIMUser(ctx context.Context, qs *q.Queries, c Caller, id string) error {
	if c.SCIM {
		return nil
	}
	rows, err := qs.ScimUserState(ctx, id)
	if err != nil || len(rows) == 0 || rows[0].Origin != "scim" {
		return err
	}
	return errs.E(errs.Conflict, errs.CodeManagedBySCIM,
		"The user is provisioned by the identity provider through SCIM: its name, e-mail address, display name and identity links are changed there. Disabling and deleting stay possible here.")
}

// guardSCIMEnable refuses an administrator's enable of a user of origin scim unless an administrator disabled it (Q-AUTH-663):
// giving back what the identity provider or the dormancy took is the provider's (409 managed_by_scim), while an administrator's own
// disable is an administrator's to lift, since SCIM's active:true never lifts it. The SCIM caller passes.
func guardSCIMEnable(ctx context.Context, qs *q.Queries, c Caller, id string) error {
	if c.SCIM {
		return nil
	}
	rows, err := qs.ScimUserState(ctx, id)
	if err != nil || len(rows) == 0 || rows[0].Origin != "scim" || rows[0].DisabledReason == "admin" {
		return err
	}
	return errs.E(errs.Conflict, errs.CodeManagedBySCIM,
		"The user is provisioned by the identity provider through SCIM, which disabled it: the identity provider enables it again. An administrator enables only a user an administrator disabled.")
}

// SCIMFilter is the one filter of a SCIM list: an attribute (userName, externalId, id; for groups displayName, externalId, id)
// equal to a value, or none.
type SCIMFilter struct {
	Attr  string
	Value string
}

// SCIMRef is a user or group as a SCIM reference: its ID and name.
type SCIMRef struct {
	ID   string
	Name string
}

// SCIMUser is what the identity provider writes of a user (R-AUTH-039): the mapped username, its externalId, the primary e-mail
// address, the display name and, when given, whether it is active.
type SCIMUser struct {
	UserName    string
	ExternalID  string
	Email       string
	DisplayName string
	Active      *bool
}

// SCIMUserRecord is a user as SCIM shows it.
type SCIMUserRecord struct {
	ID             string
	Name           string
	Active         bool
	Email          string
	DisplayName    string
	ExternalID     string
	Origin         string
	DisabledReason string
	CreatedAt      time.Time
	Revision       int64
	Groups         []SCIMRef
}

// SCIMGroupRecord is a group of origin scim as SCIM shows it.
type SCIMGroupRecord struct {
	ID         string
	Name       string
	ExternalID string
	CreatedAt  time.Time
	Revision   int64
	// Members are the members SCIM gave it; nil when the caller asked without them.
	Members []SCIMRef
}

func scimFilterValue(f SCIMFilter, attr string) string {
	if f.Attr == attr {
		return f.Value
	}
	return ""
}

func scimUserFrom(r q.ScimUsersRow) SCIMUserRecord {
	return SCIMUserRecord{
		ID: r.ID, Name: r.Name, Active: r.Status == string(StatusActive), Email: r.Email, DisplayName: r.DisplayName,
		ExternalID: r.ExternalID, Origin: r.Origin, DisabledReason: r.DisabledReason, CreatedAt: r.CreatedAt.Time.UTC(), Revision: r.Revision,
	}
}

// SCIMListUsers lists the users SCIM sees from the position skip (0-based), at most limit of them, with the total that match.
func (m *Manager) SCIMListUsers(ctx context.Context, f SCIMFilter, skip, limit int) (int, []SCIMUserRecord, error) {
	var total int64
	var out []SCIMUserRecord
	err := m.db.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		var err error
		total, out, err = scimUsers(ctx, qs, f, skip, limit)
		return err
	})
	return int(total), out, DBErr("principal.SCIMListUsers", err)
}

func scimUsers(ctx context.Context, qs *q.Queries, f SCIMFilter, skip, limit int) (int64, []SCIMUserRecord, error) {
	if f.Attr == "id" && !IsID(f.Value) {
		return 0, nil, nil
	}
	userName, externalID, id := scimFilterValue(f, "userName"), scimFilterValue(f, "externalId"), scimFilterValue(f, "id")
	total, err := qs.ScimCountUsers(ctx, q.ScimCountUsersParams{UserName: userName, ExternalID: externalID, ID: id})
	if err != nil || limit <= 0 {
		return total, nil, err
	}
	rows, err := qs.ScimUsers(ctx, q.ScimUsersParams{
		UserName: userName, ExternalID: externalID, ID: id, MaxRows: int32(limit), Skip: int32(skip), //nolint:gosec // bounded by the handler
	})
	if err != nil {
		return 0, nil, err
	}
	out := make([]SCIMUserRecord, 0, len(rows))
	for _, r := range rows {
		u := scimUserFrom(r)
		groups, err := qs.ScimUserGroups(ctx, u.ID)
		if err != nil {
			return 0, nil, err
		}
		u.Groups = make([]SCIMRef, 0, len(groups))
		for _, g := range groups {
			u.Groups = append(u.Groups, SCIMRef{ID: g.ID, Name: g.Name})
		}
		out = append(out, u)
	}
	return total, out, nil
}

// SCIMGetUser reads one user SCIM sees; the local administrator, a system user and an unknown ID are a 404.
func (m *Manager) SCIMGetUser(ctx context.Context, id string) (SCIMUserRecord, error) {
	var out SCIMUserRecord
	err := m.db.Read(ctx, func(db q.DBTX) error {
		var err error
		out, err = scimUser(ctx, q.New(db), id)
		return err
	})
	if err != nil {
		return SCIMUserRecord{}, DBErr("principal.SCIMGetUser", err)
	}
	return out, nil
}

func scimUser(ctx context.Context, qs *q.Queries, id string) (SCIMUserRecord, error) {
	_, rows, err := scimUsers(ctx, qs, SCIMFilter{Attr: "id", Value: id}, 0, 1)
	if err != nil {
		return SCIMUserRecord{}, err
	}
	if len(rows) == 0 {
		return SCIMUserRecord{}, NotFound("The user")
	}
	return rows[0], nil
}

// MaxExternalIDBytes is the longest externalId of a user or a group (R-AUTH-039, Q-STOR-207270): a key of the database holds it.
const MaxExternalIDBytes = 1024

// checkExternalID refuses an externalId the database does not hold.
func checkExternalID(externalID string) error {
	switch {
	case len(externalID) > MaxExternalIDBytes:
		return errs.E(errs.Invalid, errs.CodeValidation, "The externalId is longer than 1,024 bytes.",
			errs.WithFields(errs.AtMost("/externalId", MaxExternalIDBytes, errs.UnitBytes)))
	case !storedtext.Text(externalID):
		return errs.E(errs.Invalid, errs.CodeValidation, "The externalId holds the character U+0000 or bytes that are not UTF-8.",
			errs.WithFields(errs.InvalidValue("/externalId", errs.ReasonPlainText, "holds the character U+0000 or bytes that are not UTF-8")))
	}
	return nil
}

// SCIMCreateUser creates a user of origin scim with a pending link of the login provider (R-AUTH-039); auto-join applies as to
// every created user. A name or externalId another user holds is 409 already_exists. An inactive user is created disabled with
// reason scim.
func (m *Manager) SCIMCreateUser(ctx context.Context, c Caller, in SCIMUser, link PendingIdentity) (SCIMUserRecord, error) {
	if err := checkExternalID(in.ExternalID); err != nil {
		return SCIMUserRecord{}, err
	}
	nu := NewUser{Name: in.UserName, Email: in.Email, DisplayName: in.DisplayName, Origin: "scim", Identities: []PendingIdentity{link}}
	if err := m.checkNewUser(nu); err != nil {
		return SCIMUserRecord{}, err
	}
	var out SCIMUserRecord
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		if err := externalIDFree(ctx, qs, "user", "", in.ExternalID); err != nil {
			return err
		}
		u, err := m.createUser(ctx, tx, c, nu)
		if err != nil {
			return err
		}
		if err := qs.ScimSetUser(ctx, q.ScimSetUserParams{ID: u.ID, ExternalID: in.ExternalID}); err != nil {
			return err
		}
		if in.Active != nil && !*in.Active {
			if err := m.disableUserTx(ctx, tx, c, u.Name, DisableOptions{Reason: "scim", RevokeTokens: true}); err != nil {
				return err
			}
		}
		out, err = scimUser(ctx, qs, u.ID)
		return err
	})
	if err != nil {
		return SCIMUserRecord{}, DBErr("principal.SCIMCreateUser", err)
	}
	return out, nil
}

// externalIDFree answers 409 already_exists when another user (kind user) or group (kind group) than id holds the externalId.
func externalIDFree(ctx context.Context, qs *q.Queries, kind, id, externalID string) error {
	if externalID == "" {
		return nil
	}
	if id == "" {
		id = "00000000-0000-0000-0000-000000000000"
	}
	taken, err := qs.ScimExternalIDTaken(ctx, q.ScimExternalIDTakenParams{ExternalID: externalID, ID: id, Kind: kind})
	if err != nil || !taken {
		return err
	}
	return errs.E(errs.Conflict, errs.CodeAlreadyExists, "Another "+kind+" holds this externalId.")
}

// SCIMUpdateUser makes the user id what the identity provider sends (PUT, and PATCH after the handler applied its operations to
// the record): one transaction that adopts a user of another origin, renames it when userName changed (a free name, and not one a
// declared role binding names), sets the e-mail address, display name and externalId, and disables or enables it. active false
// disables with reason scim, revokes the tokens and ends the sessions; active true lifts a disable of SCIM or dormancy, never an
// administrator's (409 conflict). The local administrator and the system users are a 404.
func (m *Manager) SCIMUpdateUser(ctx context.Context, c Caller, id string, in SCIMUser) (SCIMUserRecord, error) {
	if err := checkExternalID(in.ExternalID); err != nil {
		return SCIMUserRecord{}, err
	}
	if !ValidUserName(in.UserName, m.reserved...) || ReservedUserName(in.UserName, m.reserved...) {
		return SCIMUserRecord{}, errs.E(errs.Invalid, errs.CodeUsernameInvalid, "The userName does not map to a valid username (R-AUTH-007).")
	}
	if err := checkDisplayName(in.DisplayName); err != nil {
		return SCIMUserRecord{}, err
	}
	var out SCIMUserRecord
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		cur, err := scimUser(ctx, qs, id)
		if err != nil {
			return err
		}
		if err := externalIDFree(ctx, qs, "user", id, in.ExternalID); err != nil {
			return err
		}
		if err := m.scimAdopt(ctx, tx, qs, c, cur, in.ExternalID); err != nil {
			return err
		}
		name := cur.Name
		if in.UserName != cur.Name {
			if err := m.scimRename(ctx, tx, qs, c, id, cur.Name, in.UserName); err != nil {
				return err
			}
			name = in.UserName
		}
		if err := m.scimProfile(ctx, tx, qs, c, cur, name, in); err != nil {
			return err
		}
		if err := m.scimActive(ctx, tx, c, cur, name, in.Active); err != nil {
			return err
		}
		out, err = scimUser(ctx, qs, id)
		return err
	})
	if err != nil {
		return SCIMUserRecord{}, DBErr("principal.SCIMUpdateUser", err)
	}
	return out, nil
}

// scimAdopt makes a user of origin jit or admin one the identity provider owns, at its first write of it (Q-AUTH-662): origin
// scim and the externalId, recorded as user.updated with the fields origin and externalId. A user of origin scim only takes a
// changed externalId.
func (m *Manager) scimAdopt(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, cur SCIMUserRecord, externalID string) error {
	if cur.Origin == "scim" && cur.ExternalID == externalID {
		return nil
	}
	if err := qs.ScimSetUser(ctx, q.ScimSetUserParams{ID: cur.ID, ExternalID: externalID}); err != nil {
		return err
	}
	fields := []string{"externalId"}
	if cur.Origin != "scim" {
		fields = []string{"origin", "externalId"}
	}
	if err := NotifyPrincipals(m.notify, tx, ChangePrincipal, cur.ID); err != nil {
		return err
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventUserUpdated, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "user", ID: cur.ID, Name: cur.Name},
		Details: details(map[string]any{"source": sourceOf(c), "fields": fields, "originBefore": cur.Origin}),
		Journal: details(userUpdatedEntry{PrincipalID: cur.ID, Name: cur.Name, PendingLinksRemoved: []string{}}),
	})
}

// scimRename renames a user to the userName the identity provider sends: a name another principal holds is 409 already_exists,
// and a user a declared role binding names keeps its name (409 role_binding_managed_by_configuration), as at a login with
// sync_username (Q-AUTHZ-235). Policies reference IDs, so a rename keeps every grant.
func (m *Manager) scimRename(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, id, from, to string) error {
	if err := guardDeclaredBinding(ctx, qs, id, "renaming"); err != nil {
		return err
	}
	rows, err := qs.IdentityRenamePrincipal(ctx, q.IdentityRenamePrincipalParams{ID: id, Name: to})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errs.E(errs.Conflict, errs.CodeAlreadyExists, "A user with this name exists.")
	}
	if err := notifyAuthz(ctx, m.authz, tx, id); err != nil {
		return err
	}
	if err := NotifyPrincipals(m.notify, tx, ChangePrincipal, id); err != nil {
		return err
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventUserRenamed, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "user", ID: id, Name: to},
		Details: details(map[string]string{"source": sourceOf(c), "from": from, "to": to}),
	})
}

// scimProfile sets the e-mail address and the display name when they differ, recorded as user.updated.
func (m *Manager) scimProfile(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, cur SCIMUserRecord, name string, in SCIMUser) error {
	arg := q.IdentityUpdateUserFieldsParams{ID: cur.ID}
	var fields []string
	if in.Email != cur.Email {
		arg.SetEmail, arg.Email = true, in.Email
		fields = append(fields, "email")
	}
	if in.DisplayName != cur.DisplayName {
		arg.SetDisplayName, arg.DisplayName, arg.DisplayFold = true, in.DisplayName, textfold.Fold(in.DisplayName)
		fields = append(fields, "displayName")
	}
	if len(fields) == 0 {
		return nil
	}
	if err := qs.IdentityUpdateUserFields(ctx, arg); err != nil {
		return err
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventUserUpdated, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "user", ID: cur.ID, Name: name},
		Details: details(map[string]any{"source": sourceOf(c), "fields": fields}),
		Journal: details(userUpdatedEntry{PrincipalID: cur.ID, Name: name, PendingLinksRemoved: []string{}}),
	})
}

// scimActive applies the active attribute: nil or the state the user is in changes nothing.
func (m *Manager) scimActive(ctx context.Context, tx meta.Tx, c Caller, cur SCIMUserRecord, name string, active *bool) error {
	switch {
	case active == nil || *active == cur.Active:
		return nil
	case !*active:
		return m.disableUserTx(ctx, tx, c, name, DisableOptions{Reason: "scim", RevokeTokens: true})
	case cur.DisabledReason == "admin":
		return errs.E(errs.Conflict, errs.CodeConflict,
			"An administrator of Quader disabled the user; only an administrator enables it again. SCIM enables a user that SCIM or the dormancy disabled.")
	}
	return m.enableUserTx(ctx, tx, c, name)
}

// SCIMDeleteUser deletes a user SCIM sees, as an administrator's delete does (R-AUTH-016); the local administrator and the
// system users are a 404.
func (m *Manager) SCIMDeleteUser(ctx context.Context, c Caller, id string) error {
	cur, err := m.SCIMGetUser(ctx, id)
	if err != nil {
		return err
	}
	return m.DeleteUser(ctx, c, cur.Name)
}

// SCIMListGroups lists the groups of origin scim from the position skip, at most limit, with the total that match; members
// says whether each record carries its members.
func (m *Manager) SCIMListGroups(ctx context.Context, f SCIMFilter, skip, limit int, members bool) (int, []SCIMGroupRecord, error) {
	var total int64
	var out []SCIMGroupRecord
	err := m.db.Read(ctx, func(db q.DBTX) error {
		var err error
		total, out, err = scimGroups(ctx, q.New(db), f, skip, limit, members)
		return err
	})
	return int(total), out, DBErr("principal.SCIMListGroups", err)
}

func scimGroups(ctx context.Context, qs *q.Queries, f SCIMFilter, skip, limit int, members bool) (int64, []SCIMGroupRecord, error) {
	if f.Attr == "id" && !IsID(f.Value) {
		return 0, nil, nil
	}
	name, externalID, id := scimFilterValue(f, "displayName"), scimFilterValue(f, "externalId"), scimFilterValue(f, "id")
	total, err := qs.ScimCountGroups(ctx, q.ScimCountGroupsParams{DisplayName: name, ExternalID: externalID, ID: id})
	if err != nil || limit <= 0 {
		return total, nil, err
	}
	rows, err := qs.ScimGroups(ctx, q.ScimGroupsParams{
		DisplayName: name, ExternalID: externalID, ID: id, MaxRows: int32(limit), Skip: int32(skip), //nolint:gosec // bounded by the handler
	})
	if err != nil {
		return 0, nil, err
	}
	out := make([]SCIMGroupRecord, 0, len(rows))
	for _, r := range rows {
		g := SCIMGroupRecord{ID: r.ID, Name: r.Name, ExternalID: r.ExternalID, CreatedAt: r.CreatedAt.Time.UTC(), Revision: r.Revision}
		if members {
			ms, err := qs.ScimGroupMembers(ctx, r.ID)
			if err != nil {
				return 0, nil, err
			}
			g.Members = make([]SCIMRef, 0, len(ms))
			for _, mr := range ms {
				g.Members = append(g.Members, SCIMRef{ID: mr.ID, Name: mr.Name})
			}
		}
		out = append(out, g)
	}
	return total, out, nil
}

// SCIMGetGroup reads one group of origin scim; any other group and an unknown ID are a 404.
func (m *Manager) SCIMGetGroup(ctx context.Context, id string, members bool) (SCIMGroupRecord, error) {
	var out SCIMGroupRecord
	err := m.db.Read(ctx, func(db q.DBTX) error {
		var err error
		out, err = scimGroup(ctx, q.New(db), id, members)
		return err
	})
	if err != nil {
		return SCIMGroupRecord{}, DBErr("principal.SCIMGetGroup", err)
	}
	return out, nil
}

func scimGroup(ctx context.Context, qs *q.Queries, id string, members bool) (SCIMGroupRecord, error) {
	_, rows, err := scimGroups(ctx, qs, SCIMFilter{Attr: "id", Value: id}, 0, 1, members)
	if err != nil {
		return SCIMGroupRecord{}, err
	}
	if len(rows) == 0 {
		return SCIMGroupRecord{}, NotFound("The group")
	}
	return rows[0], nil
}

// SCIMMembers is a change of a SCIM group's members by user ID: Replace, when not nil, makes the scim memberships exactly that
// set; Add and Remove change them one by one.
type SCIMMembers struct {
	Replace *[]string
	Add     []string
	Remove  []string
}

// SCIMCreateGroup creates a group of origin scim with its members (source scim). A name another group holds is 409
// already_exists: SCIM never adopts a group, which carries an administrator's bindings (Q-AUTH-662).
func (m *Manager) SCIMCreateGroup(ctx context.Context, c Caller, name, externalID string, members []string) (SCIMGroupRecord, error) {
	if err := checkExternalID(externalID); err != nil {
		return SCIMGroupRecord{}, err
	}
	if err := checkNewGroup(NewGroup{Name: name}); err != nil {
		return SCIMGroupRecord{}, err
	}
	var out SCIMGroupRecord
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		if err := externalIDFree(ctx, qs, "group", "", externalID); err != nil {
			return err
		}
		g, err := m.createGroup(ctx, tx, c, NewGroup{Name: name, Origin: "scim"})
		if err != nil {
			return err
		}
		if err := qs.ScimSetGroupExternalID(ctx, q.ScimSetGroupExternalIDParams{ID: g.ID, ExternalID: externalID}); err != nil {
			return err
		}
		if err := m.scimChangeMembers(ctx, tx, qs, c, groupInfo{id: g.ID, name: name, origin: "scim"}, SCIMMembers{Add: members}); err != nil {
			return err
		}
		out, err = scimGroup(ctx, qs, g.ID, true)
		return err
	})
	if err != nil {
		return SCIMGroupRecord{}, DBErr("principal.SCIMCreateGroup", err)
	}
	return out, nil
}

// SCIMUpdateGroup changes a group of origin scim: its name when name is not nil (a free name, not one a declared role binding
// names), its externalId when externalID is not nil, and its members. Under the owner's decision of 2026-12-06 the provider fills
// a group an administrator bound to a role as any other (Q-AUTHZ-380): the binding is the administrator's consent.
func (m *Manager) SCIMUpdateGroup(ctx context.Context, c Caller, id string, name, externalID *string, members SCIMMembers) (SCIMGroupRecord, error) {
	if externalID != nil {
		if err := checkExternalID(*externalID); err != nil {
			return SCIMGroupRecord{}, err
		}
	}
	if name != nil {
		if err := checkNewGroup(NewGroup{Name: *name}); err != nil {
			return SCIMGroupRecord{}, err
		}
	}
	var out SCIMGroupRecord
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		cur, err := scimGroup(ctx, qs, id, false)
		if err != nil {
			return err
		}
		if externalID != nil && *externalID != cur.ExternalID {
			if err := externalIDFree(ctx, qs, "group", id, *externalID); err != nil {
				return err
			}
			if err := qs.ScimSetGroupExternalID(ctx, q.ScimSetGroupExternalIDParams{ID: id, ExternalID: *externalID}); err != nil {
				return err
			}
		}
		rows, err := qs.IdentityGetGroup(ctx, cur.Name)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return NotFound("The group")
		}
		g := groupInfo{id: id, name: cur.Name, origin: "scim"}
		if name != nil && *name != cur.Name {
			if err := m.scimRenameGroup(ctx, tx, qs, c, id, cur.Name, *name, rows[0].AutoJoin); err != nil {
				return err
			}
			g.name = *name
		}
		if err := m.scimChangeMembers(ctx, tx, qs, c, g, members); err != nil {
			return err
		}
		out, err = scimGroup(ctx, qs, id, true)
		return err
	})
	if err != nil {
		return SCIMGroupRecord{}, DBErr("principal.SCIMUpdateGroup", err)
	}
	return out, nil
}

func (m *Manager) scimRenameGroup(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, id, from, to string, autoJoin bool) error { //nolint:revive // the flag is the row's
	if err := guardDeclaredBinding(ctx, qs, id, "renaming"); err != nil {
		return err
	}
	rows, err := qs.IdentityRenamePrincipal(ctx, q.IdentityRenamePrincipalParams{ID: id, Name: to})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errs.E(errs.Conflict, errs.CodeAlreadyExists, "A group with this name exists.")
	}
	if err := notifyAuthz(ctx, m.authz, tx, id); err != nil {
		return err
	}
	if err := NotifyPrincipals(m.notify, tx, ChangeGroup, id); err != nil {
		return err
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventGroupUpdated, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "group", ID: id, Name: to},
		Details: details(map[string]any{"fields": []string{"name"}}),
		Journal: details(groupUpdatedEntry{PrincipalID: id, Name: to, AutoJoin: boolChange{Before: autoJoin, After: autoJoin}, RenamedFrom: from}),
	})
}

// scimChangeMembers applies a SCIMMembers change to the scim memberships of g through changeMembers. A member is a user SCIM sees,
// by ID; anything else is 400.
func (m *Manager) scimChangeMembers(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, g groupInfo, ch SCIMMembers) error {
	add, remove := ch.Add, ch.Remove
	if ch.Replace != nil {
		cur, err := qs.ScimGroupMembers(ctx, g.id)
		if err != nil {
			return err
		}
		have := make([]string, 0, len(cur))
		for _, r := range cur {
			have = append(have, r.ID)
			if !slices.Contains(*ch.Replace, r.ID) {
				remove = append(remove, r.ID)
			}
		}
		for _, id := range *ch.Replace {
			if !slices.Contains(have, id) {
				add = append(add, id)
			}
		}
	}
	var changes []memberChange
	for i, ids := range [][]string{add, remove} {
		for _, id := range ids {
			u, err := scimMember(ctx, qs, id)
			if err != nil {
				return err
			}
			changes = append(changes, memberChange{id: u.ID, name: u.Name, kind: KindUser, add: i == 0, source: "scim"})
		}
	}
	return m.changeMembers(ctx, tx, qs, c, g, changes)
}

// scimMember resolves a member ID to a user SCIM sees; another principal, the local administrator and an unknown ID are 400.
func scimMember(ctx context.Context, qs *q.Queries, id string) (SCIMRef, error) {
	if IsID(id) {
		_, rows, err := scimUsers(ctx, qs, SCIMFilter{Attr: "id", Value: id}, 0, 1)
		if err != nil {
			return SCIMRef{}, err
		}
		if len(rows) == 1 {
			return SCIMRef{ID: rows[0].ID, Name: rows[0].Name}, nil
		}
	}
	return SCIMRef{}, errs.E(errs.Invalid, errs.CodeValidation, "The member "+id+" is no user the SCIM endpoint knows.",
		errs.WithFields(errs.InvalidValue("/members", errs.ReasonUnknown, id)))
}

// SCIMDeleteGroup deletes a group of origin scim with its memberships and bindings; one a declared role binding names stays
// (409 role_binding_managed_by_configuration).
func (m *Manager) SCIMDeleteGroup(ctx context.Context, c Caller, id string) error {
	cur, err := m.SCIMGetGroup(ctx, id, false)
	if err != nil {
		return err
	}
	return m.DeleteGroup(ctx, c, cur.Name)
}

// SCIMConnectorName is the name of the SCIM connector's service account.
const SCIMConnectorName = "scim"

// SCIMConnectorTx returns the SCIM connector inside tx, and whether there is one.
func SCIMConnectorTx(ctx context.Context, tx meta.Tx) (ServiceAccount, bool, error) {
	qs := Queries(tx)
	rows, err := qs.ScimConnector(ctx)
	if err != nil || len(rows) == 0 {
		return ServiceAccount{}, false, err
	}
	sa, err := loadServiceAccount(ctx, qs, rows[0].Name)
	return sa, err == nil, err
}

// SCIMConnector returns the SCIM connector, and whether there is one: the account whose tokens the SCIM routes accept.
func (m *Manager) SCIMConnector(ctx context.Context) (ServiceAccount, bool, error) {
	var sa ServiceAccount
	var ok bool
	err := m.db.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		rows, err := qs.ScimConnector(ctx)
		if err != nil || len(rows) == 0 {
			return err
		}
		sa, err = loadServiceAccount(ctx, qs, rows[0].Name)
		ok = err == nil
		return err
	})
	return sa, ok, DBErr("principal.SCIMConnector", err)
}

// EnsureSCIMConnectorTx creates the service account scim and marks it as the SCIM connector inside tx, unless the connector exists
// (quader migrate while auth.scim.enabled, Q-AUTH-660); created reports a new account. An unmarked instance account of that name is
// marked when it holds no role, no membership, no entry of a permission policy and no technical token; one that does stops the run,
// because its grants would reach the identity provider's token, and its tokens the SCIM routes.
func (m *Manager) EnsureSCIMConnectorTx(ctx context.Context, tx meta.Tx, c Caller) (sa ServiceAccount, created bool, err error) {
	if sa, ok, err := SCIMConnectorTx(ctx, tx); err != nil || ok {
		return sa, false, err
	}
	qs := Queries(tx)
	sa, err = loadServiceAccount(ctx, qs, SCIMConnectorName)
	switch {
	case errors.Is(err, ErrNotFound):
		sa, err = m.createServiceAccount(ctx, tx, c, "", NewServiceAccount{
			Name: SCIMConnectorName, Description: "The SCIM connector: the identity provider provisions users and groups with its token (R-AUTH-039).",
		})
		if err != nil {
			return ServiceAccount{}, false, err
		}
		created = true
	case err != nil:
		return ServiceAccount{}, false, err
	default:
		holds, err := qs.ScimHoldsGrants(ctx, sa.ID)
		if err != nil {
			return ServiceAccount{}, false, err
		}
		var what []string
		for _, h := range []struct {
			holds bool
			what  string
		}{{holds.RolesOrGroups, "its roles and group memberships"}, {holds.Policies, "its entries in permission policies"}, {holds.Tokens, "its technical tokens"}} {
			if h.holds {
				what = append(what, h.what)
			}
		}
		if len(what) > 0 {
			return ServiceAccount{}, false, fmt.Errorf("the service account %s holds grants or tokens and cannot become the SCIM connector; remove %s, or delete the account",
				SCIMConnectorName, strings.Join(what, ", "))
		}
	}
	marked, err := qs.ScimMarkConnector(ctx, sa.ID)
	if err != nil {
		return ServiceAccount{}, false, err
	}
	if len(marked) == 0 {
		return ServiceAccount{}, false, fmt.Errorf("the service account %s is no instance account and cannot become the SCIM connector", SCIMConnectorName)
	}
	return sa, created, nil
}

// IsSCIMConnector reports whether the principal id is the SCIM connector: the one account whose tokens the SCIM routes accept.
func (m *Manager) IsSCIMConnector(ctx context.Context, id string) (bool, error) {
	if !IsID(id) {
		return false, nil
	}
	var ok bool
	err := m.db.Read(ctx, func(db q.DBTX) error {
		var err error
		ok, err = q.New(db).ScimIsConnector(ctx, id)
		return err
	})
	return ok, DBErr("principal.IsSCIMConnector", err)
}

// SCIMStatus is what the settings status shows of SCIM: the users and groups it provisioned, and the identity provider's last
// request (the last use of a connector token, R-AUTH-031), zero for never.
type SCIMStatus struct {
	Users, Groups int64
	LastRequestAt time.Time
}

// SCIMStatus reads the figures of the settings status.
func (m *Manager) SCIMStatus(ctx context.Context) (SCIMStatus, error) {
	var out SCIMStatus
	err := m.db.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		n, err := qs.ScimCounts(ctx)
		if err != nil {
			return err
		}
		out.Users, out.Groups = n.Users, n.Groups
		last, err := qs.ScimLastRequest(ctx)
		if err != nil {
			return err
		}
		if last.Valid {
			out.LastRequestAt = last.Time.UTC()
		}
		return nil
	})
	return out, DBErr("principal.SCIMStatus", err)
}
