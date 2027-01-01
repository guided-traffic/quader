package principal

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// Caller is who acts and from where. It is the actor and source of the audit
// events a Manager call records.
type Caller struct {
	Actor  audit.Actor
	Source audit.Source
	// RoleHolders authorizes a change of a group that carries a system role, or
	// of a user or service account that holds one (R-AUTHZ-011, Q-AUTHZ-69): nil
	// when the caller holds roles:write, the refusal otherwise. The management
	// API sets it for every request; nil is a caller with full rights (the
	// admin command).
	RoleHolders func(context.Context) error
	// NewLogins authorizes another way to sign in on a user who has a linked identity already (Q-AUTHZ-550), whatever the user holds:
	// nil and the refusal as for RoleHolders, and nil for a caller with full rights.
	NewLogins func(context.Context) error
	// SCIM marks the SCIM connector (R-AUTH-039): the source of its events is scim, and it changes what the identity provider
	// owns (users and groups of origin scim), which every other caller answers 409 managed_by_scim. Its RoleHolders and NewLogins are nil: under
	// the owner's decision of 2026-12-06 (Q-AUTHZ-380) the identity provider reaches every user but the local administrator.
	SCIM bool
}

// AdminBinder binds the system role admin to a principal in the transaction that
// creates it (R-AUTH-015 `service-account create --admin`). The authorization
// area implements it, because the write belongs to its change area and
// completeness test (R-AUTHZ-028): it inserts the role binding and notifies
// the area authz in tx.
type AdminBinder interface {
	BindAdmin(ctx context.Context, tx meta.Tx, principalID, grantedBy string) error
}

// AuthzHook lets the authorization area follow a deleted or renamed principal in
// the transaction of the change (R-AUTHZ-028): the principal's policy entries and
// role bindings are inputs of the grant index and go with the row, and the
// representation of every policy that names it shows its name. The authorization
// area implements it; OnPrincipalChanged is called before the delete, while the
// entries still exist, and after a rename. Nil in the options calls nothing.
type AuthzHook interface {
	OnPrincipalChanged(ctx context.Context, tx meta.Tx, principalID string) error
}

func notifyAuthz(ctx context.Context, h AuthzHook, tx meta.Tx, principalID string) error {
	if h == nil {
		return nil
	}
	return h.OnPrincipalChanged(ctx, tx, principalID)
}

// ErrAdminBinding is returned when a service account is created with Admin and
// no [AdminBinder] is wired.
var ErrAdminBinding = errors.New("principal: administrator role binding is not available")

// ManagerOptions configure [NewManager].
type ManagerOptions struct {
	DB       DB
	Notifier Notifier
	// Recorder records the user.*, group.* and serviceaccount.* events in the
	// transaction of the change. Nil records nothing.
	Recorder audit.Recorder
	// BreakGlassName is auth.break_glass.username; it is a reserved username.
	BreakGlassName string
	// Admin binds the administrator role; nil disables the Admin option.
	Admin AdminBinder
	// Authz is told of every deleted and renamed principal; nil tells nobody.
	Authz AuthzHook
}

// Manager is the write side of the principal table: users, groups, memberships
// and service accounts (R-AUTH-016, R-AUTH-018, R-AUTH-020). Every call is one
// transaction that changes the rows, records the change in the change area auth
// and writes the audit event, so a change exists with its record and is in force
// on every replica within the revocation bound.
type Manager struct {
	db       DB
	notify   Notifier
	rec      audit.Recorder
	reserved []string
	admin    AdminBinder
	authz    AuthzHook
}

// NewManager creates the manager.
func NewManager(o ManagerOptions) *Manager {
	m := &Manager{db: o.DB, notify: o.Notifier, rec: o.Recorder, admin: o.Admin, authz: o.Authz}
	if m.rec == nil {
		m.rec = audit.Nop{}
	}
	if o.BreakGlassName != "" {
		m.reserved = []string{o.BreakGlassName}
	}
	return m
}

// Identity is an external identity link of a user.
type Identity struct {
	Provider string
	Linked   bool
}

// PendingIdentity pre-provisions a link: the user's first login at the provider
// completes it (R-AUTH-007). Issuer is that of the provider's configuration. A
// Subject links the identity at once; PublicIssuer is the provider's
// public_issuer, where a link without a subject needs the user's address
// (Q-AUTH-667).
type PendingIdentity struct {
	Provider     string
	Issuer       string
	Subject      string
	PublicIssuer bool
}

// Membership is one source of one group membership.
type Membership struct {
	Group  string
	Source string
}

// ClaimMissing is the stored state of an identity whose group claim is missing
// (R-AUTH-008): the provider, the reason, the time of the sign-in at which the
// state began, and the on_missing_claim policy the latest sign-in applied
// ("clear" or "keep"). It is a member of the identity's last_claims.
type ClaimMissing struct {
	Provider       string    `json:"provider"`
	Reason         string    `json:"reason"`
	Since          time.Time `json:"since"`
	OnMissingClaim string    `json:"onMissingClaim"`
}

// parseClaimMissing reads a stored state; a value without a reason or a time
// is no state (R-AUTH-008).
func parseClaimMissing(raw string) *ClaimMissing {
	if raw == "" || raw == "null" {
		return nil
	}
	var cm ClaimMissing
	if json.Unmarshal([]byte(raw), &cm) != nil || cm.Reason == "" || cm.Since.IsZero() {
		return nil
	}
	return &cm
}

// User is the record of R-AUTH-016. isAdmin and adminVia are derived from the
// role bindings by the caller.
type User struct {
	ID             string
	Name           string
	Status         Status
	Email          string
	EmailVerified  bool
	DisplayName    string
	Origin         string
	BreakGlass     bool
	DisabledReason string
	SCIMExternalID string
	LastLoginAt    time.Time
	CreatedAt      time.Time
	// Revision is the ETag of the user (principal.revision, R-API-012).
	Revision   int64
	Identities []Identity
	Groups     []Membership
	// GroupClaimMissing is the state of the identity whose group claim is missing, set while its last login carried no usable
	// group claim; with two such identities, the one whose state began last.
	GroupClaimMissing *ClaimMissing
	// IsAdmin and AdminVia are derived from the role bindings, never stored
	// (R-AUTH-016): the break-glass account is an administrator without a binding
	// ("break-glass"), any other user through a binding on itself ("direct") or on
	// one of its groups ("group:<name>").
	IsAdmin  bool
	AdminVia []string
	// LockedUntil is the end of the lockout of the break-glass account while it is
	// in force (R-AUTH-038); the zero time otherwise.
	LockedUntil time.Time
	// AvatarSHA256 is the lower-case hex SHA-256 of the user's avatar image
	// (R-API-055), empty for a user without one.
	AvatarSHA256 string
	// External is the user's own external flag (R-AUTH-044), the one an administrator sets.
	External bool
	// IsExternal and ExternalVia are derived, never stored (R-AUTH-044): the user is external through its own flag ("direct") or
	// a group that marks its members external ("group:<name>"). An external user reads only what it is a member of, what a grant
	// names and what is public.
	IsExternal  bool
	ExternalVia []string
	// DeclaredRoles are the system roles authz.role_bindings of the values file binds to the user itself (R-AUTHZ-010): while one
	// is there, the user is not deleted through the API (Q-AUTHZ-235). Filled by GetUser and GetUserByID.
	DeclaredRoles []string
	// ListKey is the user's place in ListUsers, the cursor's value (app_user.list_key). Filled by ListUsers.
	ListKey string
}

// setExternal fills the user's own flag and the derived status from its row.
func (u *User) setExternal(own bool, markedGroups []string) {
	u.External = own && !u.BreakGlass
	u.ExternalVia = ExternalVia(u.BreakGlass, own, markedGroups)
	u.IsExternal = len(u.ExternalVia) > 0
}

func (m *Manager) record(ctx context.Context, tx meta.Tx, ev audit.Event) error {
	return m.rec.RecordTx(ctx, tx, ev)
}

func details(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // the values are maps and structs of strings and numbers
	}
	return b
}

// disableSource is the source of a disable: the dormancy task's, or the caller's.
func disableSource(c Caller, o DisableOptions) string {
	if o.Reason == "dormant" {
		return "dormancy"
	}
	return sourceOf(c)
}

func sourceOf(c Caller) string {
	if c.SCIM {
		return "scim"
	}
	if c.Actor.Kind == "admin-cli" {
		return "admin-cli"
	}
	return "admin"
}

// NewUser is the request of CreateUser (R-AUTH-016).
type NewUser struct {
	Name          string
	Email         string
	DisplayName   string
	EmailVerified bool
	// Origin is admin (default), scim or system.
	Origin     string
	Identities []PendingIdentity
	// External is the new user's own external flag (R-AUTH-044); only an administrator's POST /users sets it, every other way
	// of creating a user leaves it false.
	External bool
}

// CreateUser creates a user with origin admin and pending identity links
// (R-AUTH-016). A reserved username answers 422 reserved_name, an invalid one
// 422 username_invalid at /username, an existing one 409.
func (m *Manager) CreateUser(ctx context.Context, c Caller, in NewUser) (User, error) {
	if err := m.checkNewUser(in); err != nil {
		return User{}, err
	}
	var u User
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		var err error
		u, err = m.createUser(ctx, tx, c, in)
		return err
	})
	if err != nil {
		return User{}, DBErr("principal.CreateUser", err)
	}
	return u, nil
}

// CreateUserTx is [Manager.CreateUser] inside the caller's transaction: the user,
// its change, its audit event and the record it returns belong to tx and commit
// or roll back with it. The management API makes an idempotent create one
// transaction with its idempotency row that way (R-API-014). The caller owns the
// transaction; a retry of it runs the call again from the start.
func (m *Manager) CreateUserTx(ctx context.Context, tx meta.Tx, c Caller, in NewUser) (User, error) {
	if err := m.checkNewUser(in); err != nil {
		return User{}, err
	}
	u, err := m.createUser(ctx, tx, c, in)
	return u, DBErr("principal.CreateUser", err)
}

func (m *Manager) checkNewUser(in NewUser) error {
	if ReservedUserName(in.Name, m.reserved...) {
		return errs.E(errs.Invalid, "reserved_name", "The username is reserved.",
			errs.WithFields(errs.InvalidValue("/username", errs.ReasonReserved, "reserved")))
	}
	if !ValidUserName(in.Name, m.reserved...) {
		const detail = "The username does not match ^[a-z0-9][a-z0-9._@+-]{0,127}$."
		return errs.E(errs.Invalid, errs.CodeUsernameInvalid, detail, errs.WithFields(errs.Refused("/username", errs.CodeUsernameInvalid, detail)))
	}
	if err := checkDisplayName(in.DisplayName); err != nil {
		return err
	}
	return checkPublicLinks(in.Email, in.Identities)
}

// checkStoredPublicLinks is checkPublicLinks of the user as the patch left it in the transaction.
func checkStoredPublicLinks(ctx context.Context, qs *q.Queries, name string, public []string) error {
	u, err := loadUser(ctx, qs, name)
	if err != nil {
		return err
	}
	pending := make([]PendingIdentity, 0, len(u.Identities))
	for _, i := range u.Identities {
		if !i.Linked {
			pending = append(pending, PendingIdentity{Provider: i.Provider, PublicIssuer: slices.Contains(public, i.Provider)})
		}
	}
	return checkPublicLinks(u.Email, pending)
}

// checkPublicLinks refuses a pending link at a public issuer that nothing but the name could claim: without a subject the first
// login claims it only by a verified address equal to the user's stored one, so a user without an address could never sign in
// there (R-AUTH-016, Q-AUTH-667). The answer points at the address, which is the plain fix.
func checkPublicLinks(email string, ids []PendingIdentity) error {
	if email != "" {
		return nil
	}
	for _, pi := range ids {
		if pi.PublicIssuer && pi.Subject == "" {
			return errs.E(errs.Invalid, errs.CodeSubjectOrEmailRequired,
				"The provider "+pi.Provider+" has a public issuer: its first sign-in claims the link only by the subject or by a verified address equal to the user's.",
				errs.WithFields(errs.InvalidValue("/email", errs.ReasonOneOfTwo, "give the address, or the subject of the identity")))
		}
	}
	return nil
}

// checkDisplayName refuses a display name an administrator sets that holds a bidirectional control, which would show the person by
// another name than its characters spell (R-AUTH-016); the name an identity provider sends loses them instead (oidc claims).
func checkDisplayName(s string) error {
	if bidi.Contains(s) {
		return errs.E(errs.Invalid, errs.CodeValidation, "The display name holds a bidirectional control, which shows it in another order than its characters have.",
			errs.WithFields(errs.InvalidValue("/displayName", errs.ReasonPlainText, "no bidirectional control")))
	}
	return nil
}

// createUser writes the user in tx and returns the record as tx sees it.
func (m *Manager) createUser(ctx context.Context, tx meta.Tx, c Caller, in NewUser) (User, error) {
	origin := in.Origin
	if origin == "" {
		origin = "admin"
	}
	id := NewID()
	qs := Queries(tx)
	rows, err := qs.IdentityInsertPrincipal(ctx, q.IdentityInsertPrincipalParams{ID: id, Kind: string(KindUser), Name: in.Name, CreatedBy: c.Actor.ID})
	if err != nil {
		return User{}, err
	}
	if len(rows) == 0 {
		return User{}, errs.E(errs.Conflict, errs.CodeAlreadyExists, "A user with this name exists.")
	}
	if err := qs.IdentityInsertUser(ctx, q.IdentityInsertUserParams{
		ID: id, Email: in.Email, EmailVerified: in.EmailVerified, DisplayName: in.DisplayName, DisplayFold: textfold.Fold(in.DisplayName), Origin: origin,
		External: in.External,
	}); err != nil {
		return User{}, err
	}
	for i, pi := range in.Identities {
		rows, err := qs.IdentityInsertIdentity(ctx, q.IdentityInsertIdentityParams{UserID: id, ProviderID: pi.Provider, Issuer: pi.Issuer, Subject: pi.Subject})
		if err != nil {
			return User{}, err
		}
		if len(rows) == 0 && pi.Subject != "" {
			return User{}, errs.E(errs.Conflict, errs.CodeIdentityAlreadyLinked, "The subject is linked to another user at the provider's issuer.",
				errs.WithFields(errs.Refused("/identities/"+strconv.Itoa(i)+"/subject", errs.CodeIdentityAlreadyLinked, "linked to another user")))
		}
	}
	if err := m.applyAutoJoin(ctx, qs, id); err != nil {
		return User{}, err
	}
	if err := m.record(ctx, tx, audit.Event{
		Type: audit.EventUserCreated, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "user", ID: id, Name: in.Name},
		Details: details(map[string]string{"source": sourceOf(c)}),
	}); err != nil {
		return User{}, err
	}
	if in.External {
		if err := m.recordExternal(ctx, tx, qs, c, userExternalEntry{PrincipalID: id, Name: in.Name, After: true}); err != nil {
			return User{}, err
		}
	}
	return loadUser(ctx, qs, in.Name)
}

// applyAutoJoin gives a new user the auto memberships of R-AUTH-019.
func (m *Manager) applyAutoJoin(ctx context.Context, qs *q.Queries, userID string) error {
	groups, err := qs.IdentityAutoJoinGroups(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if _, err := qs.IdentityAddMembership(ctx, q.IdentityAddMembershipParams{GroupID: g.ID, MemberID: userID, Source: "auto"}); err != nil {
			return err
		}
	}
	return nil
}

// GetUser returns the user record, or a 404.
func (m *Manager) GetUser(ctx context.Context, name string) (User, error) {
	var u User
	err := m.db.Read(ctx, func(db q.DBTX) error {
		var err error
		u, err = loadUser(ctx, q.New(db), name)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return User{}, NotFound("The user")
	}
	return u, DBErr("principal.GetUser", err)
}

func userFrom(id, name, status, email string, emailVerified bool, displayName, origin string, bg bool, reason, scim string,
	lastLogin, created time.Time, revision int64, claim string,
) User {
	u := User{
		Revision: revision,
		ID:       id, Name: name, Status: Status(status), Email: email, EmailVerified: emailVerified, DisplayName: displayName,
		Origin: origin, BreakGlass: bg, DisabledReason: reason, SCIMExternalID: scim, LastLoginAt: lastLogin, CreatedAt: created,
	}
	u.GroupClaimMissing = parseClaimMissing(claim)
	return u
}

// GetUserByID returns the user record of a user ID, or a 404.
func (m *Manager) GetUserByID(ctx context.Context, id string) (User, error) {
	var u User
	err := m.db.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		rows, err := qs.IdentityGetUserByID(ctx, id)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return ErrNotFound
		}
		r := rows[0]
		u = userFrom(r.ID, r.Name, r.Status, r.Email, r.EmailVerified, r.DisplayName, r.Origin, r.IsBreakGlass, r.DisabledReason,
			r.ScimExternalID, r.LastLoginAt.Time, r.CreatedAt.Time, r.Revision, r.GroupClaimMissing)
		u.setExternal(r.External, r.ExternalGroups)
		return finishUser(ctx, qs, &u)
	})
	if errors.Is(err, ErrNotFound) {
		return User{}, NotFound("The user")
	}
	return u, DBErr("principal.GetUserByID", err)
}

// finishUser adds the identities, memberships, administrator flags, declared roles and avatar to a user row.
func finishUser(ctx context.Context, qs *q.Queries, u *User) error {
	if err := fillUser(ctx, qs, u); err != nil {
		return err
	}
	declared, err := qs.IdentityDeclaredRoles(ctx, u.ID)
	if err != nil {
		return err
	}
	u.DeclaredRoles = orEmpty(declared)
	one := []User{*u}
	if err := fillAdmin(ctx, qs, one); err != nil {
		return err
	}
	if err := fillAvatars(ctx, qs, one); err != nil {
		return err
	}
	*u = one[0]
	return nil
}

func loadUser(ctx context.Context, qs *q.Queries, name string) (User, error) {
	rows, err := qs.IdentityGetUser(ctx, name)
	if err != nil {
		return User{}, err
	}
	if len(rows) == 0 {
		return User{}, ErrNotFound
	}
	r := rows[0]
	u := userFrom(r.ID, r.Name, r.Status, r.Email, r.EmailVerified, r.DisplayName, r.Origin, r.IsBreakGlass, r.DisabledReason,
		r.ScimExternalID, r.LastLoginAt.Time, r.CreatedAt.Time, r.Revision, r.GroupClaimMissing)
	u.setExternal(r.External, r.ExternalGroups)
	err = finishUser(ctx, qs, &u)
	return u, err
}

// fillAvatars sets the avatar digest of a batch of users: one query however many users there are (R-API-055).
func fillAvatars(ctx context.Context, qs *q.Queries, users []User) error {
	if len(users) == 0 {
		return nil
	}
	ids := make([]string, 0, len(users))
	index := make(map[string]int, len(users))
	for i := range users {
		ids = append(ids, users[i].ID)
		index[users[i].ID] = i
	}
	rows, err := qs.AvatarDigests(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		users[index[r.UserID]].AvatarSHA256 = hex.EncodeToString(r.BlobSha256)
	}
	return nil
}

// fillAdmin derives isAdmin, adminVia and the lockout of a batch of users from the
// role bindings and the lockout row (R-AUTH-016, R-AUTH-038): two queries however
// many users there are.
func fillAdmin(ctx context.Context, qs *q.Queries, users []User) error {
	if len(users) == 0 {
		return nil
	}
	ids := make([]string, 0, len(users))
	index := make(map[string]int, len(users))
	for i := range users {
		ids = append(ids, users[i].ID)
		index[users[i].ID] = i
	}
	rows, err := qs.IdentityAdminVia(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		u := &users[index[r.UserID]]
		u.AdminVia = append(u.AdminVia, r.Via)
	}
	for i := range users {
		u := &users[i]
		if u.BreakGlass {
			u.AdminVia = append(u.AdminVia, "break-glass")
			locked, err := qs.IdentityBreakGlassLockedUntil(ctx)
			if err != nil {
				return err
			}
			if len(locked) == 1 && locked[0].Valid {
				u.LockedUntil = locked[0].Time.UTC()
			}
		}
		u.IsAdmin = len(u.AdminVia) > 0
		if u.AdminVia == nil {
			u.AdminVia = []string{}
		}
	}
	return nil
}

func fillUser(ctx context.Context, qs *q.Queries, u *User) error {
	ids, err := qs.IdentityUserIdentities(ctx, u.ID)
	if err != nil {
		return err
	}
	for _, i := range ids {
		u.Identities = append(u.Identities, Identity{Provider: i.ProviderID, Linked: i.Linked})
	}
	ms, err := qs.IdentityUserMemberships(ctx, u.ID)
	if err != nil {
		return err
	}
	for _, g := range ms {
		u.Groups = append(u.Groups, Membership{Group: g.GroupName, Source: g.Source})
	}
	return nil
}

// UserFilter filters ListUsers (R-AUTH-016). Empty fields match everything.
type UserFilter struct {
	Query string
	// Status is active, disabled or locked (the break-glass account while its
	// lockout is in force).
	Status string
	Origin string
	Group  string
	// External is "true" or "false" to keep the users that are external or are not, by their own flag or a group (R-AUTH-044).
	External string
	// Admin is "true" or "false" to keep the users that hold the role admin or do
	// not.
	Admin string
	// After is the ListKey of the last user of the previous page.
	After string
	// Desc lists the users backwards.
	Desc bool
	// Limit is the number of users to return at most; the caller asks for one
	// more than its page size to know whether another page follows.
	Limit int
}

// ListUsers lists users ordered by the name the list shows, the display name or else the username, without regard to case, then by
// the username (Q-UI-2610).
func (m *Manager) ListUsers(ctx context.Context, f UserFilter) ([]User, error) {
	var out []User
	err := m.db.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		rows, err := userRows(ctx, qs, f.Desc, q.IdentityListUsersParams{
			After: f.After, Query: textfold.Pattern(f.Query), Status: f.Status, Origin: f.Origin, GroupName: f.Group, ExternalFilter: f.External, Admin: f.Admin, MaxRows: int32(clampLimit(f.Limit)), //nolint:gosec // bounded
		})
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rows {
			u := userFrom(r.ID, r.Name, r.Status, r.Email, r.EmailVerified, r.DisplayName, r.Origin, r.IsBreakGlass, r.DisabledReason,
				r.ScimExternalID, r.LastLoginAt.Time, r.CreatedAt.Time, r.Revision, "")
			u.ListKey = r.ListKey
			u.setExternal(r.External, r.ExternalGroups)
			if err := fillUser(ctx, qs, &u); err != nil {
				return err
			}
			out = append(out, u)
		}
		if err := fillAdmin(ctx, qs, out); err != nil {
			return err
		}
		return fillAvatars(ctx, qs, out)
	})
	return out, DBErr("principal.ListUsers", err)
}

// userRows reads a page of [Manager.ListUsers] in its direction.
func userRows(ctx context.Context, qs *q.Queries, desc bool, p q.IdentityListUsersParams) ([]q.IdentityListUsersRow, error) {
	if !desc {
		return qs.IdentityListUsers(ctx, p)
	}
	back, err := qs.IdentityListUsersDesc(ctx, q.IdentityListUsersDescParams(p))
	rows := make([]q.IdentityListUsersRow, 0, len(back))
	for _, r := range back {
		rows = append(rows, q.IdentityListUsersRow(r))
	}
	return rows, err
}

// checkRevision is the If-Match of an update (R-API-012): it locks the principal's
// row and compares the stored revision with the one the caller loaded. A mismatch
// is the 412 of errs.Stale; errs.AnyRevision is the deliberate blind write and
// takes no lock of its own.
func checkRevision(ctx context.Context, qs *q.Queries, id string, expected int64, what string) error {
	if expected == errs.AnyRevision {
		return nil
	}
	rows, err := postgres.TakeRows(ctx, postgres.AccountWait(), func() ([]int64, error) { return qs.IdentityLockRevision(ctx, id) })
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return NotFound(what)
	}
	if rows[0] != expected {
		return errs.Stale(what, rows[0])
	}
	return nil
}

func clampLimit(n int) int {
	switch {
	case n <= 0:
		return 100
	case n > 1001:
		return 1001
	}
	return n
}

// UserPatch is the request of UpdateUser; a nil field is unchanged.
type UserPatch struct {
	DisplayName *string
	Email       *string
	// Identities, when non-nil, replaces the pending links (a linked identity
	// stays); an entry with a Subject links its identity at once (Q-AUTH-671).
	Identities *[]PendingIdentity
	// PublicProviders are the configured providers with a public issuer: a
	// patch of the address or of the links must leave no pending link of one
	// without an address (Q-AUTH-667).
	PublicProviders []string
	// External, when non-nil, sets the external flag (R-AUTH-044). A value the user has changes nothing.
	External *bool
	// Expected is the revision the caller loaded (If-Match) or errs.AnyRevision
	// for the deliberate blind write; the zero value matches no revision
	// (R-API-012).
	Expected int64
}

// UpdateUser changes the profile data an administrator may correct (R-AUTH-016). The break-glass account cannot be changed here,
// by no caller: a login identity would sign in whoever holds the subject as the administrator (Q-AUTH-695).
func (m *Manager) UpdateUser(ctx context.Context, c Caller, name string, p UserPatch) (User, error) {
	if p.DisplayName != nil {
		if err := checkDisplayName(*p.DisplayName); err != nil {
			return User{}, err
		}
	}
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		pr, err := qs.IdentityPrincipalByName(ctx, q.IdentityPrincipalByNameParams{Kind: string(KindUser), Name: name})
		if err != nil {
			return err
		}
		if len(pr) == 0 {
			return NotFound("The user")
		}
		if pr[0].IsBreakGlass {
			return ErrBreakGlass
		}
		id := pr[0].ID
		if err := checkRevision(ctx, qs, id, p.Expected, "The user"); err != nil {
			return err
		}
		if p.Email != nil || p.DisplayName != nil || p.Identities != nil {
			if err := guardSCIMUser(ctx, qs, c, id); err != nil {
				return err
			}
		}
		if err := guardRoleHolder(ctx, qs, c, id); err != nil {
			return err
		}
		if err := guardNewLogin(ctx, qs, c, id, name, p); err != nil {
			return err
		}
		var fields []string
		removed := []string{}
		event := map[string]any{"source": sourceOf(c)}
		if p.Email != nil || p.DisplayName != nil {
			arg := q.IdentityUpdateUserFieldsParams{ID: id}
			if p.Email != nil {
				arg.SetEmail, arg.Email = true, *p.Email
				fields = append(fields, "email")
			}
			if p.DisplayName != nil {
				arg.SetDisplayName, arg.DisplayName, arg.DisplayFold = true, *p.DisplayName, textfold.Fold(*p.DisplayName)
				fields = append(fields, "displayName")
			}
			if err := qs.IdentityUpdateUserFields(ctx, arg); err != nil {
				return err
			}
		}
		if p.Identities != nil {
			added, gone, err := patchIdentities(ctx, qs, id, *p.Identities)
			if err != nil {
				return err
			}
			removed = append(removed, gone...)
			fields = append(fields, "identities")
			if len(added) > 0 {
				event["identitiesAdded"] = added
			}
		}
		if p.Identities != nil || p.Email != nil {
			if err := checkStoredPublicLinks(ctx, qs, name, p.PublicProviders); err != nil {
				return err
			}
		}
		if p.External != nil {
			changed, err := m.setExternal(ctx, tx, qs, c, p, id, name)
			if err != nil {
				return err
			}
			if changed && len(fields) == 0 {
				return nil // the flag has its own event
			}
		}
		if len(fields) == 0 {
			return nil
		}
		event["fields"] = fields
		return m.record(ctx, tx, audit.Event{
			Type: audit.EventUserUpdated, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "user", ID: id, Name: name},
			Details: details(event),
			Journal: details(userUpdatedEntry{PrincipalID: id, Name: name, PendingLinksRemoved: removed}),
		})
	})
	if err != nil {
		return User{}, DBErr("principal.UpdateUser", err)
	}
	return m.GetUser(ctx, name)
}

// addedIdentity is an identity a user patch added, as user.updated names it (Q-AUTHZ-550): the provider, and the subject when the
// patch gave one, which is who signs in as the user from now on.
type addedIdentity struct {
	Provider string `json:"provider"`
	Subject  string `json:"subject,omitempty"`
}

// patchIdentities replaces the user's pending links by those of the patch and links the identities with a subject. It returns the
// identities it added and the providers whose pending link it removed.
func patchIdentities(ctx context.Context, qs *q.Queries, userID string, ids []PendingIdentity) (added []addedIdentity, removed []string, err error) {
	providers := make([]string, 0, len(ids))
	for i, pi := range ids {
		providers = append(providers, pi.Provider)
		wrote, gone, err := patchIdentity(ctx, qs, userID, i, pi)
		if err != nil {
			return nil, nil, err
		}
		if wrote {
			added = append(added, addedIdentity{Provider: pi.Provider, Subject: pi.Subject})
		}
		removed = append(removed, gone...)
	}
	gone, err := qs.IdentityReplaceIdentities(ctx, q.IdentityReplaceIdentitiesParams{UserID: userID, Providers: providers})
	return added, append(removed, gone...), err
}

// patchIdentity writes the i-th identity of a user patch and reports whether it added one. Without a subject it is a pending link,
// added when the user has none at the provider. With one it links the identity at once (Q-AUTH-671): the pending link of the provider
// is replaced by the linked identity, and its provider is returned, since the journal entry of user.updated names the pending links the
// change removed and a replay must not bring back a link the administrator narrowed to one subject (Q-AUTH-205). A subject the user's
// identity has already changes nothing; one that is another user's, or a provider where the user is linked to another subject, answers
// 409.
func patchIdentity(ctx context.Context, qs *q.Queries, userID string, i int, pi PendingIdentity) (added bool, removed []string, err error) {
	if pi.Subject == "" {
		rows, err := qs.IdentityInsertIdentity(ctx, q.IdentityInsertIdentityParams{UserID: userID, ProviderID: pi.Provider, Issuer: pi.Issuer})
		return len(rows) > 0, nil, err
	}
	gone, err := qs.IdentityDeletePendingLinks(ctx, q.IdentityDeletePendingLinksParams{UserID: userID, Providers: []string{pi.Provider}})
	if err != nil {
		return false, nil, err
	}
	rows, err := qs.IdentityInsertIdentity(ctx, q.IdentityInsertIdentityParams{UserID: userID, ProviderID: pi.Provider, Issuer: pi.Issuer, Subject: pi.Subject})
	if err != nil || len(rows) > 0 {
		return err == nil, gone, err
	}
	holder, err := qs.IdentityUserByIdentity(ctx, q.IdentityUserByIdentityParams{Issuer: pi.Issuer, Subject: pi.Subject})
	if err != nil {
		return false, nil, err
	}
	if len(holder) > 0 && holder[0] == userID {
		return false, gone, nil
	}
	detail := "linked to another user"
	if len(holder) == 0 {
		detail = "the user's identity at this provider is linked to another subject"
	}
	return false, nil, errs.E(errs.Conflict, errs.CodeIdentityAlreadyLinked, "The identity is linked already.",
		errs.WithFields(errs.Refused("/identities/"+strconv.Itoa(i)+"/subject", errs.CodeIdentityAlreadyLinked, detail)))
}

// setExternal sets the external flag of the user (R-AUTH-044) and records the change. It reports whether the value changed. The
// principal cache of every replica drops the user within auth.revocation_bound through the change area auth.
func (m *Manager) setExternal(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, p UserPatch, id, name string) (bool, error) {
	cur, err := qs.IdentityPrincipalByID(ctx, id)
	if err != nil {
		return false, err
	}
	if len(cur) != 1 {
		return false, NotFound("The user")
	}
	before := cur[0].External
	if before == *p.External {
		return false, nil
	}
	if _, err := qs.IdentitySetUserExternal(ctx, q.IdentitySetUserExternalParams{ID: id, External: *p.External}); err != nil {
		return false, err
	}
	if err := NotifyPrincipals(m.notify, tx, ChangePrincipal, id); err != nil {
		return false, err
	}
	return true, m.recordExternal(ctx, tx, qs, c, userExternalEntry{PrincipalID: id, Name: name, Before: before, After: *p.External})
}

// recordExternal records user.external_changed, journaled with the user by ID, the value before and after and, when the flag was set, the
// user's account (Q-AUTH-72710).
func (m *Manager) recordExternal(ctx context.Context, tx meta.Tx, qs *q.Queries, c Caller, e userExternalEntry) error {
	if e.After {
		account, err := entryAccountOf(ctx, qs, e.PrincipalID)
		if err != nil {
			return err
		}
		e.accountEntry = account
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventUserExternalChanged, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "user", ID: e.PrincipalID, Name: e.Name},
		Details: details(map[string]any{"source": sourceOf(c), "before": e.Before, "after": e.After}),
		Journal: details(e),
	})
}

// DisableOptions are the options of the disable operations.
type DisableOptions struct {
	// Reason is admin (default), dormant or scim.
	Reason string
	// Note is the free text of the administrator who disables (R-AUTH-016
	// `reason`); it goes into the audit event only.
	Note string
	// RevokeTokens revokes the principal's tokens with reason principal_disabled
	// (R-AUTH-016 default true for the API; the caller decides).
	RevokeTokens bool
	// DormantFor, when set, is the dormancy period the user must still exceed inside the transaction (R-AUTH-021): a user who
	// signed in since the task listed it is left as it is and the call answers ErrNotDormant.
	DormantFor time.Duration
}

// ErrNotDormant is the answer of DisableUser with DormantFor for a user that is no longer dormant.
var ErrNotDormant = errors.New("principal: the user is no longer dormant")

// DisableUser disables a user: it ends the sessions and the approved
// command-line logins nobody collected, makes every token of the user fail with
// principal_disabled and, with RevokeTokens, revokes them
// (R-AUTH-016). The break-glass account cannot be disabled here.
func (m *Manager) DisableUser(ctx context.Context, c Caller, name string, o DisableOptions) error {
	err := m.db.InTx(ctx, func(tx meta.Tx) error { return m.disableUserTx(ctx, tx, c, name, o) })
	if errors.Is(err, ErrNotDormant) {
		return err
	}
	return DBErr("principal.DisableUser", err)
}

// disableUserTx is [Manager.DisableUser] inside tx.
func (m *Manager) disableUserTx(ctx context.Context, tx meta.Tx, c Caller, name string, o DisableOptions) error {
	if o.Reason == "" {
		o.Reason = "admin"
	}
	qs := Queries(tx)
	pr, err := qs.IdentityPrincipalByName(ctx, q.IdentityPrincipalByNameParams{Kind: string(KindUser), Name: name})
	if err != nil {
		return err
	}
	if len(pr) == 0 {
		return NotFound("The user")
	}
	if pr[0].IsBreakGlass {
		return ErrBreakGlass
	}
	id := pr[0].ID
	if err := guardRoleHolder(ctx, qs, c, id); err != nil {
		return err
	}
	if o.DormantFor > 0 {
		dormant, err := qs.IdentityUserStillDormant(ctx, q.IdentityUserStillDormantParams{ID: id, PeriodSecs: o.DormantFor.Seconds()})
		if err != nil {
			return err
		}
		if !dormant {
			return ErrNotDormant
		}
	}
	// Whether or not the tokens are revoked: an enable must not bring back a login approved before (Q-AUTH-701).
	if err := qs.CLILoginWithdraw(ctx, id); err != nil {
		return err
	}
	if _, err := qs.IdentitySetPrincipalStatus(ctx, q.IdentitySetPrincipalStatusParams{ID: id, Status: string(StatusDisabled)}); err != nil {
		return err
	}
	if err := qs.IdentitySetUserDisabled(ctx, q.IdentitySetUserDisabledParams{ID: id, Reason: o.Reason}); err != nil {
		return err
	}
	ended, err := qs.IdentityEndSessions(ctx, q.IdentityEndSessionsParams{ID: id, Reason: "principal_disabled"})
	if err != nil {
		return err
	}
	// The sessions that had ended already are withdrawn too, in a statement of their own that sees one that ended while the
	// first waited for it (Q-AUTHZ-262).
	if _, err := qs.WithdrawEndedSessionsOfPrincipal(ctx, id); err != nil {
		return err
	}
	revoked := 0
	if o.RevokeTokens {
		// One token.revoked with its journal entry per token (Q-AUTH-198): the replay of user.disabled disables
		// the user, and only these entries keep the tokens revoked when an administrator enables the user again
		// after a restore.
		ids, err := RevokeAllTokensTx(ctx, tx, m.rec, c, id, "principal_disabled", false)
		if err != nil {
			return err
		}
		revoked = len(ids)
	}
	if err := NotifyPrincipals(m.notify, tx, ChangePrincipal, id); err != nil {
		return err
	}
	entry := userDisabledEntry{PrincipalID: id, Username: name, Reason: o.Reason}
	if keepsOut(o.Reason) {
		if entry.accountEntry, err = entryAccountOf(ctx, qs, id); err != nil {
			return err
		}
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventUserDisabled, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "user", ID: id, Name: name}, Reason: o.Reason,
		Details: details(map[string]any{"source": disableSource(c, o), "reason": o.Reason, "note": o.Note, "tokensRevoked": revoked, "sessionsEnded": len(ended)}),
		Journal: details(entry),
	})
}

// EnableUser enables a user (R-AUTH-016). It does not resurrect revoked tokens. The break-glass account, which nothing disables here,
// cannot be enabled here either.
func (m *Manager) EnableUser(ctx context.Context, c Caller, name string) error {
	err := m.db.InTx(ctx, func(tx meta.Tx) error { return m.enableUserTx(ctx, tx, c, name) })
	return DBErr("principal.EnableUser", err)
}

// enableUserTx is [Manager.EnableUser] inside tx. A user of origin scim that SCIM or the dormancy disabled is enabled by the
// identity provider alone (409 managed_by_scim): an administrator's enable would give access back that the provider took. One an
// administrator disabled is an administrator's to enable, since SCIM never lifts that disable (R-AUTH-039, Q-AUTH-663).
func (m *Manager) enableUserTx(ctx context.Context, tx meta.Tx, c Caller, name string) error {
	qs := Queries(tx)
	pr, err := qs.IdentityPrincipalByName(ctx, q.IdentityPrincipalByNameParams{Kind: string(KindUser), Name: name})
	if err != nil {
		return err
	}
	if len(pr) == 0 {
		return NotFound("The user")
	}
	if pr[0].IsBreakGlass {
		return ErrBreakGlass
	}
	id := pr[0].ID
	if err := guardSCIMEnable(ctx, qs, c, id); err != nil {
		return err
	}
	if err := guardRoleHolder(ctx, qs, c, id); err != nil {
		return err
	}
	rows, err := qs.IdentitySetPrincipalStatus(ctx, q.IdentitySetPrincipalStatusParams{ID: id, Status: string(StatusActive)})
	if err != nil {
		return err
	}
	if err := qs.IdentitySetUserDisabled(ctx, q.IdentitySetUserDisabledParams{ID: id, Reason: ""}); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil // already active
	}
	if err := NotifyPrincipals(m.notify, tx, ChangePrincipal, id); err != nil {
		return err
	}
	return m.record(ctx, tx, audit.Event{
		Type: audit.EventUserEnabled, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
		Subject: audit.Subject{Kind: "user", ID: id, Name: name},
		Details: details(map[string]string{"source": sourceOf(c)}),
	})
}

// DeleteUser deletes a user with its sessions, tokens, identity links and
// memberships; policy bindings go with the foreign keys (R-AUTH-016). The audit
// event records the counts. A later login of the same identity creates a new
// principal with a new ID.
func (m *Manager) DeleteUser(ctx context.Context, c Caller, name string) error {
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		pr, err := qs.IdentityPrincipalByName(ctx, q.IdentityPrincipalByNameParams{Kind: string(KindUser), Name: name})
		if err != nil {
			return err
		}
		if len(pr) == 0 {
			return NotFound("The user")
		}
		if pr[0].IsBreakGlass {
			return ErrBreakGlass
		}
		id := pr[0].ID
		if err := guardRoleHolder(ctx, qs, c, id); err != nil {
			return err
		}
		if err := guardDeclaredBinding(ctx, qs, id, "deleting"); err != nil {
			return err
		}
		tokens, err := qs.IdentityCountTokensOfPrincipal(ctx, id)
		if err != nil {
			return err
		}
		sessions, err := qs.IdentityCountSessions(ctx, id)
		if err != nil {
			return err
		}
		memberships, err := qs.IdentityCountMembershipsOfMember(ctx, id)
		if err != nil {
			return err
		}
		idents, err := qs.IdentityUserIdentities(ctx, id)
		if err != nil {
			return err
		}
		// The tokens go with the row; they are revoked first so that each has its token.revoked and journal entry:
		// the replay of user.deleted disables the user, and these entries keep the tokens revoked when an
		// administrator enables the restored user again (Q-AUTH-198).
		if _, err := RevokeAllTokensTx(ctx, tx, m.rec, c, id, "principal_disabled", false); err != nil {
			return err
		}
		if err := notifyAuthz(ctx, m.authz, tx, id); err != nil {
			return err
		}
		if _, err := qs.IdentityDeletePrincipal(ctx, id); err != nil {
			return err
		}
		if err := NotifyPrincipals(m.notify, tx, ChangePrincipal, id); err != nil {
			return err
		}
		return m.record(ctx, tx, audit.Event{
			Type: audit.EventUserDeleted, Outcome: audit.Success, Actor: c.Actor, Source: c.Source,
			Subject: audit.Subject{Kind: "user", ID: id, Name: name},
			Details: details(map[string]any{
				"source": sourceOf(c), "tokensDeleted": tokens, "sessionsEnded": sessions,
				"membershipsDeleted": memberships, "identitiesDeleted": len(idents),
			}),
			Journal: details(map[string]string{"principalId": id, "username": name}),
		})
	})
	return DBErr("principal.DeleteUser", err)
}

// memberRef resolves a member reference of R-AUTH-018: a username, or
// "sa:<name>" for a service account. The built-in principals and unknown names
// resolve to nothing, and the break-glass account is refused: it is
// administrator by its kind and joins and leaves no group (Q-AUTH-695).
func memberRef(ctx context.Context, qs *q.Queries, ref string) (id string, kind Kind, err error) {
	kind, name := KindUser, ref
	if strings.HasPrefix(ref, "bastion:") {
		return "", "", BastionNotAllowed("a member of a group")
	}
	if rest, ok := strings.CutPrefix(ref, "sa:"); ok {
		kind, name = KindServiceAccount, rest
	}
	rows, err := qs.IdentityPrincipalByName(ctx, q.IdentityPrincipalByNameParams{Kind: string(kind), Name: name})
	if err != nil {
		return "", "", err
	}
	if len(rows) == 0 {
		return "", "", NotFound("The member " + ref)
	}
	if rows[0].IsBreakGlass {
		return "", "", ErrBreakGlass
	}
	return rows[0].ID, kind, nil
}

// memberName renders a member for lists and events.
func memberName(kind, name string) string {
	if kind == string(KindServiceAccount) {
		return "sa:" + name
	}
	return name
}

// PatchUserGroups adds and removes manual memberships of a user
// (R-AUTH-016 PATCH /users/{username}/groups). An unknown user or group answers
// 404 and nothing is applied; the break-glass account joins and leaves no
// group. The result is the user's memberships afterwards.
func (m *Manager) PatchUserGroups(ctx context.Context, c Caller, name string, add, remove []string) ([]Membership, error) {
	var out []Membership
	err := m.db.InTx(ctx, func(tx meta.Tx) error {
		qs := Queries(tx)
		pr, err := qs.IdentityPrincipalByName(ctx, q.IdentityPrincipalByNameParams{Kind: string(KindUser), Name: name})
		if err != nil {
			return err
		}
		if len(pr) == 0 {
			return NotFound("The user")
		}
		if pr[0].IsBreakGlass {
			return ErrBreakGlass
		}
		id := pr[0].ID
		groups, err := resolveGroups(ctx, qs, append(slices.Clone(add), remove...))
		if err != nil {
			return err
		}
		for _, g := range add {
			if err := m.changeMembers(ctx, tx, qs, c, groups[g], []memberChange{{id: id, name: name, kind: KindUser, add: true, source: "manual"}}); err != nil {
				return err
			}
		}
		for _, g := range remove {
			if err := m.changeMembers(ctx, tx, qs, c, groups[g], []memberChange{{id: id, name: name, kind: KindUser, add: false, source: "manual"}}); err != nil {
				return err
			}
		}
		ms, err := qs.IdentityUserMemberships(ctx, id)
		if err != nil {
			return err
		}
		out = out[:0]
		for _, g := range ms {
			out = append(out, Membership{Group: g.GroupName, Source: g.Source})
		}
		return nil
	})
	return out, DBErr("principal.PatchUserGroups", err)
}

type groupInfo struct {
	id, name, origin string
}

// resolveGroups looks up the named groups; an unknown one is a 404.
func resolveGroups(ctx context.Context, qs *q.Queries, names []string) (map[string]groupInfo, error) {
	out := map[string]groupInfo{}
	for _, n := range names {
		if _, ok := out[n]; ok {
			continue
		}
		rows, err := qs.IdentityGetGroup(ctx, n)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, NotFound("The group " + n)
		}
		out[n] = groupInfo{id: rows[0].ID, name: rows[0].Name, origin: rows[0].Origin}
	}
	return out, nil
}
