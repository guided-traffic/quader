package v1

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/meta"
)

// The user operations of R-AUTH-016 and R-AUTH-017. The handlers are thin: the
// authorization step has run, principal.Manager does the change, records the
// audit event and notifies the change area auth in one transaction.

func toUser(u principal.User) gen.User {
	out := gen.User{
		Id: uuidOf(u.ID), Username: u.Name, Email: optString(u.Email), EmailVerified: u.EmailVerified, DisplayName: optString(u.DisplayName),
		Origin: gen.UserOrigin(u.Origin), Status: gen.UserStatus(u.Status), DisabledReason: optString(u.DisabledReason),
		IsAdmin: u.IsAdmin, AdminVia: orEmptyStrings(u.AdminVia), Identities: []gen.UserIdentity{}, Groups: []gen.UserGroupMembership{},
		LockedUntil: optTime(u.LockedUntil), LastLoginAt: optTime(u.LastLoginAt), CreatedAt: utc(u.CreatedAt),
		AvatarUrl: avatarURL(u.AvatarSHA256), External: u.External, IsExternal: u.IsExternal, ExternalVia: orEmptyStrings(u.ExternalVia),
		DeclaredRoles: orEmptyStrings(u.DeclaredRoles),
	}
	for _, i := range u.Identities {
		out.Identities = append(out.Identities, gen.UserIdentity{Provider: i.Provider, Linked: i.Linked})
	}
	out.Groups = toMemberships(u.Groups)
	if u.GroupClaimMissing != nil {
		m := u.GroupClaimMissing
		out.GroupClaimMissing = &gen.GroupClaimMissing{
			Provider: m.Provider, Reason: gen.GroupClaimMissingReason(m.Reason), Since: utc(m.Since),
			OnMissingClaim: gen.GroupClaimMissingOnMissingClaim(m.OnMissingClaim),
		}
	}
	return out
}

func toMemberships(ms []principal.Membership) []gen.UserGroupMembership {
	out := make([]gen.UserGroupMembership, 0, len(ms))
	for _, m := range ms {
		out = append(out, gen.UserGroupMembership{Name: m.Group, Source: m.Source})
	}
	return out
}

func orEmptyStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ListUsers implements GET /api/v1/users (R-AUTH-016).
func (s *Server) ListUsers(w http.ResponseWriter, r *http.Request, _ gen.ListUsersParams) {
	if !s.identityReady(w, r) {
		return
	}
	lq, err := ParseList(r, ListSpec{
		Filters: []string{"q", "status", "origin", "group", "admin", "external"}, Sorts: []string{"username"}, DefaultSort: "username",
	}, s.o.API.Config)
	if err == nil {
		err = firstErr(ascending(lq), oneOf("status", lq.First("status"), "active", "disabled", "locked"),
			oneOf("origin", lq.First("origin"), "jit", "admin", "scim", "system"), oneOf("admin", lq.First("admin"), "true", "false"), oneOf("external", lq.First("external"), "true", "false"))
	}
	var after string
	if err == nil {
		after, err = afterName(lq)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	rows, err := s.o.Auth.Manager.ListUsers(r.Context(), principal.UserFilter{
		Query: lq.First("q"), Status: lq.First("status"), Origin: lq.First("origin"), Group: lq.First("group"), Admin: lq.First("admin"), External: lq.First("external"),
		After: after, Limit: lq.FetchLimit(),
	})
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	page := NewPage(lq, rows, func(u principal.User) []string { return []string{u.Name} })
	WritePage(w, r, MapPage(page, toUser))
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// maxSubject is the longest subject a link takes: OpenID Connect Core 1.0 §2 bounds sub to 255 ASCII characters.
const maxSubject = 255

// newIdentities turns the identities of a user create into links (R-AUTH-016). The provider must be configured, once: its issuer
// is part of the link (R-AUTH-007). A subject links the identity at once; without one the link is pending, and the provider's
// public_issuer goes with it, since a public issuer's link needs the user's address (Q-AUTH-667).
func (s *Server) newIdentities(list []gen.NewIdentity) ([]principal.PendingIdentity, error) {
	out := make([]principal.PendingIdentity, 0, len(list))
	for i, ni := range list {
		at := "/identities/" + itoa(i)
		subject := derefString(ni.Subject)
		if ni.Subject != nil && (subject == "" || len(subject) > maxSubject) {
			return nil, errs.E(errs.Invalid, errs.CodeValidation, "A subject has 1 to 255 characters.",
				errs.WithFields(errs.FieldError{Pointer: at + "/subject", Code: "invalid_value", Detail: "the identity's sub, 1 to 255 characters, or null for a pending link"}))
		}
		link, err := s.identityLink(out, at, ni.Provider)
		if err != nil {
			return nil, err
		}
		link.Subject = subject
		out = append(out, link)
	}
	return out, nil
}

// pendingIdentities turns the identities of a user patch into pending links. The subject is always null: a patch adds no linked
// identity, and the first login at the provider completes the link (R-AUTH-007).
func (s *Server) pendingIdentities(list []gen.PendingIdentity) ([]principal.PendingIdentity, error) {
	out := make([]principal.PendingIdentity, 0, len(list))
	for i, pi := range list {
		at := "/identities/" + itoa(i)
		if pi.Subject != nil {
			return nil, errs.E(errs.Invalid, errs.CodeValidation, "A pending identity link has no subject.",
				errs.WithFields(errs.FieldError{Pointer: at + "/subject", Code: "must_be_null", Detail: "the first login at the provider completes the link; a subject is given when the user is created"}))
		}
		link, err := s.identityLink(out, at, pi.Provider)
		if err != nil {
			return nil, err
		}
		out = append(out, link)
	}
	return out, nil
}

// identityLink is the link of a configured provider that the list so far does not name yet.
func (s *Server) identityLink(sofar []principal.PendingIdentity, at, provider string) (principal.PendingIdentity, error) {
	p, ok := s.o.Auth.Config.OIDC.Providers[provider]
	if !ok {
		return principal.PendingIdentity{}, errs.E(errs.Invalid, errs.CodeValidation, "The identity provider is not configured.",
			errs.WithFields(errs.FieldError{Pointer: at + "/provider", Code: "unknown_provider", Detail: "no provider with this ID is configured"}))
	}
	for _, l := range sofar {
		if l.Provider == provider {
			return principal.PendingIdentity{}, errs.E(errs.Invalid, errs.CodeValidation, "A user has one identity per provider.",
				errs.WithFields(errs.FieldError{Pointer: at + "/provider", Code: "duplicate", Detail: "the provider is listed twice"}))
		}
	}
	return principal.PendingIdentity{Provider: provider, Issuer: p.Issuer, PublicIssuer: p.Defaulted().PublicIssuer}, nil
}

// publicProviders are the configured providers with a public issuer (R-AUTH-007).
func (s *Server) publicProviders() []string {
	var out []string
	for id, p := range s.o.Auth.Config.OIDC.Providers {
		if p.Defaulted().PublicIssuer {
			out = append(out, id)
		}
	}
	return out
}

// CreateUser implements POST /api/v1/users (R-AUTH-016).
func (s *Server) CreateUser(w http.ResponseWriter, r *http.Request, _ gen.CreateUserParams) {
	if !s.identityReady(w, r) {
		return
	}
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	var in gen.NewUser
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	var pending []principal.PendingIdentity
	if err == nil {
		pending, err = s.newIdentities(deref(in.Identities))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	c := s.caller(r)
	err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		u, err := s.o.Auth.Manager.CreateUserTx(ctx, tx, c, principal.NewUser{
			Name: in.Username, Email: derefString(in.Email), DisplayName: derefString(in.DisplayName), Identities: pending, External: in.External != nil && *in.External,
		})
		if err != nil {
			return Outcome{}, identityErr(err)
		}
		return Outcome{Status: http.StatusCreated, Body: toUser(u), Header: map[string]string{"Location": location(r, "/api/v1/users/"+u.Name)}}, nil
	}})
	if err != nil {
		failIdentity(w, r, err)
	}
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// userPrincipalName is the username a user-record operation of the caller
// addresses: a user or the break-glass account has a record, any other kind of
// principal answers 403.
func userPrincipalName(r *http.Request) (string, error) {
	p := httpserver.PrincipalFrom(r.Context())
	if p.Kind != httpserver.KindUser && p.Kind != httpserver.KindBreakGlass {
		return "", errs.E(errs.Forbidden, errs.CodeForbidden, "Only a user has a user record, sessions and preferences.")
	}
	return p.Name, nil
}

// GetCurrentUser implements GET /api/v1/users/me (R-AUTH-016, R-AUTH-017).
func (s *Server) GetCurrentUser(w http.ResponseWriter, r *http.Request) {
	if !s.identityReady(w, r) {
		return
	}
	name, err := userPrincipalName(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	u, err := s.o.Auth.Manager.GetUser(r.Context(), name)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, toUser(u))
}

// GetUser implements GET /api/v1/users/{username} (R-AUTH-016).
func (s *Server) GetUser(w http.ResponseWriter, r *http.Request, username string, _ gen.GetUserParams) {
	if !s.identityReady(w, r) {
		return
	}
	u, err := s.o.Auth.Manager.GetUser(r.Context(), username)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	tag := ETag(u.Revision, "")
	if NotModified(w, r, tag) {
		return
	}
	SetETag(w, u.Revision, "")
	writeJSON(w, r, http.StatusOK, toUser(u))
}

// userPatchBody is a merge patch of a user. The members after Identities are the
// read-only ones of the user record: a body obtained by GET can be sent back and
// they are ignored (R-API-013).
type userPatchBody struct {
	Email       json.RawMessage `json:"email"`
	DisplayName json.RawMessage `json:"displayName"`
	Identities  json.RawMessage `json:"identities"`
	External    json.RawMessage `json:"external"`

	IsExternal        json.RawMessage `json:"isExternal"`
	ExternalVia       json.RawMessage `json:"externalVia"`
	ID                json.RawMessage `json:"id"`
	Username          json.RawMessage `json:"username"`
	EmailVerified     json.RawMessage `json:"emailVerified"`
	Origin            json.RawMessage `json:"origin"`
	Status            json.RawMessage `json:"status"`
	DisabledReason    json.RawMessage `json:"disabledReason"`
	IsAdmin           json.RawMessage `json:"isAdmin"`
	AdminVia          json.RawMessage `json:"adminVia"`
	DeclaredRoles     json.RawMessage `json:"declaredRoles"`
	Groups            json.RawMessage `json:"groups"`
	GroupClaimMissing json.RawMessage `json:"groupClaimMissing"`
	LockedUntil       json.RawMessage `json:"lockedUntil"`
	LastLoginAt       json.RawMessage `json:"lastLoginAt"`
	CreatedAt         json.RawMessage `json:"createdAt"`
	AvatarURL         json.RawMessage `json:"avatarUrl"`
}

// UpdateUser implements PATCH /api/v1/users/{username} (R-AUTH-016).
func (s *Server) UpdateUser(w http.ResponseWriter, r *http.Request, username string, _ gen.UpdateUserParams) {
	if !s.identityReady(w, r) {
		return
	}
	pre, err := ParseIfMatch(r)
	var raw []byte
	if err == nil {
		raw, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var in userPatchBody
	if err == nil {
		err = StrictUnmarshal(raw, &in)
	}
	p := principal.UserPatch{Expected: expectedRevision(pre), PublicProviders: s.publicProviders()}
	if err == nil {
		err = errorsFirst(
			func() (e error) { p.Email, e = patchString(in.Email, "/email"); return },
			func() (e error) { p.DisplayName, e = patchString(in.DisplayName, "/displayName"); return },
			func() (e error) { p.Identities, e = s.patchIdentities(in.Identities); return },
			func() (e error) { p.External, e = patchBool(in.External, "/external"); return },
			func() error { return immutableString(in.Username, "/username", username) },
		)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	u, err := s.o.Auth.Manager.UpdateUser(r.Context(), s.caller(r), username, p)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	SetETag(w, u.Revision, "")
	writeJSON(w, r, http.StatusOK, toUser(u))
}

// patchIdentities reads the identities member of a user patch: pending links
// replace the pending links, and an entry the user record shows as linked is
// kept as it is, so a body obtained by GET can be sent back.
func (s *Server) patchIdentities(raw json.RawMessage) (*[]principal.PendingIdentity, error) {
	if raw == nil {
		return nil, nil
	}
	var list []struct {
		Provider string `json:"provider"`
		Subject  any    `json:"subject"`
		Linked   bool   `json:"linked"`
	}
	if string(raw) != "null" {
		if err := StrictUnmarshal(raw, &list); err != nil {
			return nil, malformed("/identities", "type", "the value must be an array of identity links", err)
		}
	}
	pending := make([]gen.PendingIdentity, 0, len(list))
	for _, e := range list {
		if e.Linked {
			continue
		}
		pending = append(pending, gen.PendingIdentity{Provider: e.Provider, Subject: e.Subject})
	}
	out, err := s.pendingIdentities(pending)
	return &out, err
}

// DeleteUser implements DELETE /api/v1/users/{username} (R-AUTH-016).
func (s *Server) DeleteUser(w http.ResponseWriter, r *http.Request, username string) {
	if !s.identityReady(w, r) {
		return
	}
	if err := s.o.Auth.Manager.DeleteUser(r.Context(), s.caller(r), username); err != nil {
		failIdentity(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// readOptionalJSON decodes an optional JSON body; no body leaves dst as it is.
func (s *Server) readOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	body, err := readOptionalBody(w, r, s.bodyLimit())
	if err != nil || body == nil {
		return err
	}
	if err := requireJSON(r, MediaJSON); err != nil {
		return err
	}
	return StrictUnmarshal(body, dst)
}

// DisableUser implements POST /api/v1/users/{username}/disable (R-AUTH-016).
func (s *Server) DisableUser(w http.ResponseWriter, r *http.Request, username string) {
	if !s.identityReady(w, r) {
		return
	}
	var in gen.DisableRequest
	if err := s.readOptionalJSON(w, r, &in); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	revoke := in.RevokeTokens == nil || *in.RevokeTokens
	// The reason of the request is free text for the audit trail; the stored
	// disabled reason is the class (admin), which dormancy and SCIM also use.
	err := s.o.Auth.Manager.DisableUser(r.Context(), s.caller(r), username,
		principal.DisableOptions{Reason: "admin", Note: derefString(in.Reason), RevokeTokens: revoke})
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// EnableUser implements POST /api/v1/users/{username}/enable (R-AUTH-016).
func (s *Server) EnableUser(w http.ResponseWriter, r *http.Request, username string) {
	if !s.identityReady(w, r) {
		return
	}
	if err := s.o.Auth.Manager.EnableUser(r.Context(), s.caller(r), username); err != nil {
		failIdentity(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// PatchUserGroups implements PATCH /api/v1/users/{username}/groups (R-AUTH-016).
func (s *Server) PatchUserGroups(w http.ResponseWriter, r *http.Request, username string) {
	if !s.identityReady(w, r) {
		return
	}
	var in gen.MembershipChange
	if err := DecodeJSON(w, r, &in, s.bodyLimit()); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	ms, err := s.o.Auth.Manager.PatchUserGroups(r.Context(), s.caller(r), username, deref(in.Add), deref(in.Remove))
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, gen.UserGroups{Groups: toMemberships(ms)})
}

// UnlockBreakGlass implements POST /api/v1/users/{username}/unlock (R-AUTH-014,
// R-AUTH-038). Only the break-glass account has a lockout.
func (s *Server) UnlockBreakGlass(w http.ResponseWriter, r *http.Request, username string) {
	if s.o.API.Store == nil || s.o.Auth.Config.BreakGlass.Username == "" {
		httpserver.Problem(w, r, unavailable("The local administrator's unlock"))
		return
	}
	if username != s.o.Auth.Config.BreakGlass.Username {
		failIdentity(w, r, principal.NotFound("The local administrator"))
		return
	}
	c := s.caller(r)
	if _, err := oidc.Unlock(r.Context(), s.o.API.Store, s.recorder(), c.Actor, c.Source); err != nil {
		failIdentity(w, r, principal.DBErr("api.unlock", err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
