package v1

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// The token operations of R-AUTH-027 to R-AUTH-030. The value of a token is in
// the answer that creates it and nowhere else: every answer that carries one is
// sent with Cache-Control: no-store (writeJSON sets it for every answer), and an
// idempotent replay of such a create answers 409 token_already_issued, because
// the value is not stored.

func toScope(sc scope.Scope) gen.TokenScope {
	grants := make([]gen.TokenScopeGrant, 0, len(sc.Repositories))
	for _, g := range sc.Repositories {
		out := gen.TokenScopeGrant{Repositories: orEmptyStrings(g.Repositories), Actions: []gen.TokenScopeGrantActions{}}
		for _, a := range g.Actions {
			out.Actions = append(out.Actions, gen.TokenScopeGrantActions(a))
		}
		if p := toPatterns(g.Packages); p != nil {
			out.Packages = p
		}
		if p := toPatterns(g.Paths); p != nil {
			out.Paths = p
		}
		grants = append(grants, out)
	}
	out := gen.TokenScope{Inherit: refTo(sc.Inherit), Admin: refTo(sc.Admin), Repositories: &grants, System: refTo(orEmptyStrings(sc.System))}
	if len(sc.Endpoints) > 0 {
		out.Endpoints = refTo(sc.Endpoints)
	}
	return out
}

func toPatterns(p scope.Patterns) *gen.TokenScopePatterns {
	if len(p.Include)+len(p.Exclude) == 0 {
		return nil
	}
	out := gen.TokenScopePatterns{}
	if len(p.Include) > 0 {
		out.Include = refTo(p.Include)
	}
	if len(p.Exclude) > 0 {
		out.Exclude = refTo(p.Exclude)
	}
	return &out
}

func toOwner(o token.Owner) gen.TokenOwner {
	return gen.TokenOwner{Kind: gen.TokenOwnerKind(o.Kind), Name: o.Name}
}

// toToken renders a token record. unknown is the endpoint predicate of the
// configuration (nil: every name is configured): the endpoint names the token is
// bound to that no configured endpoint carries are listed as unknownEndpoints,
// because the token is valid on none of them (R-EP-011).
// ownerIsAdmin is the owner's role, or nil where the caller may not learn it (ownerRoles).
func (s *Server) toToken(r token.Record, ownerIsAdmin *bool) gen.Token {
	out := gen.Token{
		UnknownEndpoints: s.unknownEndpoints(r.Scope.Endpoints), OwnerIsAdmin: ownerIsAdmin,
		Id: uuidOf(r.ID), Type: gen.TokenType(r.Type), Hint: r.Hint, Owner: toOwner(r.Owner), Description: r.Description,
		Scope: toScope(r.Scope), CreatedAt: utc(r.CreatedAt), CreatedBy: optString(r.CreatedBy), CreatedVia: r.CreatedVia,
		ExpiresAt: optTime(deref1(r.ExpiresAt)), LastUsedAt: optTime(deref1(r.LastUsedAt)), LastUsedAddr: optString(r.LastUsedAddr),
		State: gen.TokenState(r.State), RevokedAt: optTime(deref1(r.RevokedAt)), RevokedBy: optString(r.RevokedBy),
		RevocationReason: optString(r.RevocationReason), SelfRotatable: r.SelfRotatable,
	}
	if r.TechnicalTokenID != "" {
		out.TechnicalToken = &gen.TechnicalTokenRef{Id: uuidOf(r.TechnicalTokenID), Name: r.TechnicalTokenName}
	}
	if r.RotatedFrom != "" {
		u := uuidOf(r.RotatedFrom)
		out.RotatedFrom = &u
	}
	if len(r.CIContext) > 0 && string(r.CIContext) != "null" {
		var m map[string]any
		if json.Unmarshal(r.CIContext, &m) == nil {
			out.CiContext = &m
		}
	}
	return out
}

// seesAdminRole reports whether the caller may learn who holds the administrator role: a holder of identities:read, to whom
// the user list shows it anyway (R-AUTH-016, Q-AUTH-428). An authorization state that cannot answer counts as no, which
// leaves the fact out.
func (s *Server) seesAdminRole(ctx context.Context) bool {
	held, err := s.holds(ctx, "identities:read")
	return err == nil && held
}

// ownerRoles says, for each record, whether its owner holds the administrator role now (Q-AUTH-209), asked in one query.
// The answer is nil for a record whose owner's role the caller may not learn: the caller holds no identities:read and the
// token is not its own (Q-AUTH-428). It is the state at the time of the read; the token's own power is decided at every use
// (R-AUTHZ-010).
func (s *Server) ownerRoles(ctx context.Context, recs ...token.Record) (func(token.Record) *bool, error) {
	all := s.seesAdminRole(ctx)
	self := principal.IDOrEmpty(httpcaller.PrincipalFrom(ctx).ID)
	shown := func(r token.Record) bool { return r.Owner.ID != "" && (all || r.Owner.ID == self) }
	ids := make([]string, 0, len(recs))
	seen := make(map[string]bool, len(recs))
	for _, r := range recs {
		if shown(r) && !seen[r.Owner.ID] {
			seen[r.Owner.ID] = true
			ids = append(ids, r.Owner.ID)
		}
	}
	admins, err := s.o.Auth.Manager.AdminHolders(ctx, ids)
	if err != nil {
		return nil, err
	}
	return func(r token.Record) *bool {
		if !shown(r) {
			return nil
		}
		v := admins[r.Owner.ID]
		return &v
	}, nil
}

// tokenWithOwnerRole renders one record with the role of its owner where the caller may learn it.
func (s *Server) tokenWithOwnerRole(ctx context.Context, rec token.Record) (gen.Token, error) {
	role, err := s.ownerRoles(ctx, rec)
	if err != nil {
		return gen.Token{}, err
	}
	return s.toToken(rec, role(rec)), nil
}

func (s *Server) unknownEndpoints(bound []string) []string {
	out := []string{}
	if s.o.Auth.EndpointConfigured == nil {
		return out
	}
	for _, n := range bound {
		if !s.o.Auth.EndpointConfigured(n) {
			out = append(out, n)
		}
	}
	return out
}

func deref1(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func toCreated(c token.Created) gen.TokenCreated {
	r := c.Record
	out := gen.TokenCreated{
		Id: uuidOf(r.ID), Type: gen.TokenCreatedType(r.Type), Token: c.Secret, Hint: r.Hint, Owner: toOwner(r.Owner),
		Description: r.Description, Scope: toScope(r.Scope), CreatedAt: utc(r.CreatedAt), ExpiresAt: optTime(deref1(r.ExpiresAt)),
		SelfRotatable: r.SelfRotatable, Warnings: []gen.TokenWarning{},
	}
	if r.RotatedFrom != "" {
		u := uuidOf(r.RotatedFrom)
		out.RotatedFrom = &u
	}
	return out
}

// tokenAuthenticated reports whether the request was authenticated by a token
// (Bearer, or Basic with a token as the password).
func tokenAuthenticated(p httpcaller.Principal) bool {
	return p.Credential.TokenID != "" && (p.Credential.Method == httpcaller.MethodBearer || p.Credential.Method == httpcaller.MethodBasic)
}

// requireRecentAuth is the rule of R-AUTH-011: an action that mints a long-lived
// credential or widens permissions through a UI session needs an interactive
// authentication within auth.sessions.recent_auth_window (401
// reauthentication_required). The shared authorization step calls it for every
// operation that declares x-quader-recent-auth (R-API-007); no handler does. A
// caller that presents a token is not asked: the token has its own rules.
func (s *Server) requireRecentAuth(r *http.Request) error {
	p := httpcaller.PrincipalFrom(r.Context())
	if p.Credential.Method != httpcaller.MethodSession {
		return nil
	}
	if s.o.Auth.Sessions == nil {
		return unavailable("The session store")
	}
	info, err := s.o.Auth.Sessions.Validate(r.Context(), session.CookieValue(r, session.CookieSession))
	if err != nil {
		return session.Problem(err)
	}
	if !info.AuthenticatedWithin(s.o.Auth.Config.Sessions.RecentAuthWindow) {
		return session.ReauthenticationRequired()
	}
	return nil
}

// presenting returns the token that authenticates the request as the parent of
// a derived create (R-AUTH-027), or nil for a session.
func (s *Server) presenting(ctx context.Context, p httpcaller.Principal) (*token.Info, error) {
	if !tokenAuthenticated(p) {
		return nil, nil
	}
	rec, err := s.o.Auth.Tokens.Get(ctx, p.Credential.TokenID)
	if err != nil {
		return nil, err
	}
	if rec.State != "active" {
		// Revoked or expired since this replica's cache accepted it (the bound of
		// R-AUTH-023): it mints nothing. The creating transaction checks again
		// under a lock (R-AUTH-027).
		return nil, errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The presenting token is no longer valid.",
			errs.WithChallenge("Bearer"))
	}
	return &token.Info{
		ID: rec.ID, Type: rec.Type, Scope: rec.Scope, ExpiresAt: rec.ExpiresAt,
		Owner: principal.Principal{ID: rec.Owner.ID, Kind: rec.Owner.Kind, Name: rec.Owner.Name},
	}, nil
}

func via(p httpcaller.Principal) string {
	if p.Credential.Method == httpcaller.MethodSession {
		return "ui"
	}
	return "api"
}

// requestTTL turns the lifetime members of a create request into the service's
// form.
func requestTTL(in gen.CreateTokenRequest) token.TTLRequest {
	var out token.TTLRequest
	if in.TtlSeconds != nil {
		out.Seconds = refTo(int64(*in.TtlSeconds))
	}
	if in.ExpiresAt != nil {
		t := in.ExpiresAt.UTC()
		out.ExpiresAt = &t
	}
	return out
}

func scopeBytes(sc *gen.TokenScope) ([]byte, error) {
	if sc == nil {
		return nil, nil
	}
	return json.Marshal(sc)
}

// refusePathPatterns refuses a token scope with 422 invalid_scope when a path pattern of one of its elements cannot work on a
// repository the element's selectors cover (authz.Engine.PathPatternProblems: Q-AUTHZ-253, Q-AUTHZ-255, Q-AUTHZ-343), with the
// first such pattern's sentence. Only the repositories the token's owner or the caller may read count (Q-AUTHZ-466). A scope the
// token service would refuse is left to it: it names its own reason, and the engine is asked nothing.
func (s *Server) refusePathPatterns(ctx context.Context, owner token.Owner, raw []byte) error {
	if len(raw) == 0 || s.o.Authz.Engine == nil || s.o.Auth.Tokens == nil {
		return nil
	}
	sc, err := s.o.Auth.Tokens.ParseScope(raw)
	if err != nil {
		return nil //nolint:nilerr // the token service refuses a scope that does not parse
	}
	narrows := func(g scope.Grant) bool { return len(g.Paths.Include)+len(g.Paths.Exclude) > 0 }
	if !slices.ContainsFunc(sc.Repositories, narrows) {
		return nil
	}
	readers := s.scopeReaders(ctx, owner)
	for _, g := range sc.Repositories {
		if bad := s.o.Authz.Engine.PathPatternProblems(ctx, readers, qname.Context{}, g.Repositories, g.Paths.Include, g.Paths.Exclude); len(bad) > 0 {
			return errs.E(errs.Unprocessable, errs.CodeInvalidScope, bad[0].Detail)
		}
	}
	return nil
}

// scopeReaders are the subjects whose reads the refusal of a token's path pattern counts (Q-AUTHZ-468): the caller and, where
// another principal owns the token, that owner. A new service account reads nothing yet, and an Owner may issue for an account that
// reads more than it does; whoever may issue the account's tokens can act as it, so neither learns anything new.
func (s *Server) scopeReaders(ctx context.Context, o token.Owner) []authz.Subject {
	caller := SubjectFrom(ctx)
	readers := []authz.Subject{caller}
	if owner := s.tokenOwner(ctx, o); owner != nil && owner.ID != caller.ID {
		readers = append(readers, *owner)
	}
	return readers
}

// selfOwner is the caller as the owner of the token it makes for itself.
func selfOwner(p httpcaller.Principal) token.Owner {
	return token.Owner{ID: p.ID, Kind: principal.Kind(p.Kind), Name: p.Name}
}

// accountTokenOwner is a service account as the owner of its technical tokens.
func accountTokenOwner(sa principal.ServiceAccount) token.Owner {
	return token.Owner{ID: sa.ID, Kind: principal.KindServiceAccount, Name: sa.Name}
}

// indexHiddenDetail is the English sentence of a token's package_patterns_hide_index (R-AUTHZ-045) for a reader of the API.
const indexHiddenDetail = "The element narrows by package the read of a Debian, RPM or apk repository: APT, dnf and apk get no index of it " +
	"through this token and install nothing from it; a token that reads such a repository whole serves them."

// scopeWarnings are the findings of a token's scope that do not refuse the token (Q-AUTHZ-459): package_patterns_hide_index at each
// element that narrows by package the read of a repository whose clients need an index of the whole repository (R-AUTHZ-045), as
// the policy's validation decides it. The selectors are read in the instance context over the installed index, and only the
// repositories the token's owner may read count (Q-AUTHZ-461): owner is that subject, and without one (nil) nothing is warned, so
// no answer tells of a repository the caller may not read. Empty, never nil.
func (s *Server) scopeWarnings(ctx context.Context, owner *authz.Subject, sc scope.Scope) []gen.TokenWarning {
	out := []gen.TokenWarning{}
	if s.o.Authz.Engine == nil || owner == nil {
		return out
	}
	for i, g := range sc.Repositories {
		packages := authz.PatternLists{Include: g.Packages.Include, Exclude: g.Packages.Exclude}
		if s.o.Authz.Engine.HidesIndexFor(ctx, *owner, qname.Context{}, g.Repositories, packages, g.Actions) {
			out = append(out, gen.TokenWarning{
				Code: gen.TokenWarningCodePackagePatternsHideIndex, Pointer: "/scope/repositories/" + strconv.Itoa(i), Detail: indexHiddenDetail,
			})
		}
	}
	return out
}

// tokenOwner is the subject whose reads a token scope's warning counts (Q-AUTHZ-461): the caller where it owns the token, as a
// personal token's creator and every rotation of a personal token do, with its credential's scope, under which the new token is
// derived; any other owner, a service account whose token an administrator or an Owner of its project issues or rotates, as it would
// authenticate now. It is nil where the owner cannot be resolved: the warning is then left out, never shown for another's reads.
func (s *Server) tokenOwner(ctx context.Context, o token.Owner) *authz.Subject {
	if caller := SubjectFrom(ctx); !caller.Anonymous && caller.ID != "" && caller.ID == o.ID {
		return &caller
	}
	if s.o.Authz.Explain == nil {
		return nil
	}
	w, err := s.o.Authz.Explain.Principal(ctx, authz.Ref{Kind: o.Kind, Name: o.Name})
	if err != nil {
		return nil
	}
	owner := w.Subject()
	return &owner
}

// recordWarnings are scopeWarnings of a created or rotated token, counted for its owner.
func (s *Server) recordWarnings(ctx context.Context, rec token.Record) []gen.TokenWarning {
	return s.scopeWarnings(ctx, s.tokenOwner(ctx, rec.Owner), rec.Scope)
}

// ValidateTokenScope implements POST /api/v1/authz/validate-token-scope (Q-AUTHZ-459): the warnings a create with the scope would
// answer with, asked by the token form before the token exists. Nothing is stored. The owner is the caller, or with `account` the
// service account whose technical token the form issues; a caller who may not issue that account's tokens gets the 403 of the
// create, before the account is looked up (technicalIssuer). A scope the token service would refuse is answered without warnings,
// and the decision point is not asked of it: the create names its problem.
func (s *Server) ValidateTokenScope(w http.ResponseWriter, r *http.Request) {
	if !s.identityReady(w, r) {
		return
	}
	ctx := r.Context()
	var in gen.TokenScopeCheck
	err := DecodeJSON(w, r, &in, s.bodyLimit())
	var raw []byte
	if err == nil {
		raw, err = scopeBytes(&in.Scope)
	}
	caller := SubjectFrom(ctx)
	owner := &caller
	if err == nil && in.Account != nil {
		owner, err = s.accountOwner(ctx, *in.Account)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	out := gen.TokenScopeValidation{Warnings: []gen.TokenWarning{}}
	if sc, perr := s.o.Auth.Tokens.ParseScope(raw); perr == nil {
		out.Warnings = s.scopeWarnings(ctx, owner, sc)
	}
	writeJSON(w, r, http.StatusOK, out)
}

// accountOwner is the service account a token scope's check names, for a caller who may issue its technical tokens.
func (s *Server) accountOwner(ctx context.Context, in gen.TokenScopeAccount) (*authz.Subject, error) {
	a := instanceAccount(in.Name)
	switch {
	case in.Repository != nil && in.Project != nil:
		a = repositoryAccount(*in.Project, *in.Repository, in.Name)
	case in.Repository != nil:
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "An account of a repository names its project.",
			errs.WithFields(errs.Required("/account/project", "the project of the repository")))
	case in.Project != nil:
		a = projectAccount(*in.Project, in.Name)
	}
	if _, err := s.technicalIssuer(ctx, a); err != nil {
		return nil, err
	}
	sa, err := s.account(ctx, a)
	if err != nil {
		return nil, err
	}
	return s.tokenOwner(ctx, accountTokenOwner(sa)), nil
}

// tokenIssued is the answer to a replay of a create whose value was not stored.
func tokenIssued(id string) error {
	return errs.E(errs.Conflict, errs.CodeTokenAlreadyIssued,
		"The first request with this Idempotency-Key created a token whose value is shown once and not stored; create a new token with a new key.",
		errs.WithExtension("tokenId", id))
}

// issue runs a token creation behind the Idempotency-Key and answers 201 with the
// value. The secret never goes into the stored outcome.
func (s *Server) issue(w http.ResponseWriter, r *http.Request, body []byte, run func(ctx context.Context, tx meta.Tx) (token.Created, error)) {
	err := s.idem.Do(w, r, body, IdempotentOp{
		Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			created, err := run(ctx, tx)
			if err != nil {
				return Outcome{}, identityErr(err)
			}
			out := toCreated(created)
			out.Warnings = s.recordWarnings(ctx, created.Record)
			return Outcome{
				Status: http.StatusCreated, Body: out, SecretID: created.Record.ID,
				Header: map[string]string{"Location": location(r, "/api/v1/tokens/"+created.Record.ID)},
			}, nil
		},
		SecretReplay: tokenIssued,
	})
	if err != nil {
		failIdentity(w, r, err)
	}
}

// CreateToken implements POST /api/v1/tokens (R-AUTH-027): a personal access
// token for the caller.
func (s *Server) CreateToken(w http.ResponseWriter, r *http.Request, _ gen.CreateTokenParams) {
	if !s.identityReady(w, r) {
		return
	}
	ctx := r.Context()
	p := httpcaller.PrincipalFrom(ctx)
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	var in gen.CreateTokenRequest
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	var scope []byte
	if err == nil {
		scope, err = scopeBytes(in.Scope)
	}
	if err == nil {
		err = firstErr(refuseBreakGlass(p), refuseOtherOwner(in.Owner, p))
	}
	if err == nil {
		err = s.refusePathPatterns(ctx, selfOwner(p), scope)
	}
	var parent *token.Info
	if err == nil {
		parent, err = s.presenting(ctx, p)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	req := token.CreateRequest{
		Caller: s.caller(r), Type: token.TypePAT, OwnerID: p.ID, Description: in.Description, Scope: scope, TTL: requestTTL(in),
		SelfRotatable: in.SelfRotatable != nil && *in.SelfRotatable, Via: via(p), Parent: parent,
	}
	s.issue(w, r, body, func(ctx context.Context, tx meta.Tx) (token.Created, error) {
		return s.o.Auth.Tokens.CreateTx(ctx, tx, req)
	})
}

func refuseBreakGlass(p httpcaller.Principal) error {
	if p.Kind == httpcaller.KindBreakGlass {
		return errs.E(errs.Forbidden, errs.CodeBreakGlassRestricted, "The local administrator holds no tokens.")
	}
	return nil
}

// refuseOtherOwner is the rule of R-AUTH-027: there is no impersonation, so an
// owner other than the caller is refused, administrators included.
func refuseOtherOwner(owner *string, p httpcaller.Principal) error {
	if owner == nil || *owner == p.Name || (p.Kind == httpcaller.KindServiceAccount && *owner == "sa:"+p.Name) {
		return nil
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "A personal access token can be created for the caller only; there is no impersonation.")
}

// holdsCapability reports whether the caller holds a capability, as the
// authorization step would decide it.
func (s *Server) holdsCapability(ctx context.Context, c string) (bool, error) { return s.holds(ctx, c) }

// ListTokens implements GET /api/v1/tokens (R-AUTH-028).
func (s *Server) ListTokens(w http.ResponseWriter, r *http.Request, _ gen.ListTokensParams) {
	if !s.identityReady(w, r) {
		return
	}
	ctx := r.Context()
	p := httpcaller.PrincipalFrom(ctx)
	lq, err := ParseList(r, ListSpec{Filters: []string{"owner", "type", "state", "expiresBefore", "expiresAfter", "lastUsedBefore"}}, s.o.API.Config)
	if err == nil {
		err = firstErr(oneOf("type", lq.First("type"), "pat", "sat", "cit", "olk"), oneOf("state", lq.First("state"), "active", "expired", "revoked", "all"))
	}
	f := token.ListFilter{Type: token.Type(lq.First("type")), State: lq.First("state"), Limit: lq.FetchLimit()}
	for name, dst := range map[string]*time.Time{"expiresBefore": &f.ExpiresBefore, "expiresAfter": &f.ExpiresAfter, "lastUsedBefore": &f.LastUsedBefore} {
		if err != nil || lq.First(name) == "" {
			continue
		}
		t, perr := time.Parse(time.RFC3339, lq.First(name))
		if perr != nil {
			err = unreadParam(name, errs.ReasonTime, "must be an RFC 3339 time")
			continue
		}
		*dst = t
	}
	if err == nil && len(lq.After) > 0 {
		if len(lq.After) != 1 || !principal.IsID(lq.After[0]) {
			err = invalidCursor()
		} else {
			f.After = lq.After[0]
		}
	}
	var all bool
	if err == nil {
		all, err = s.holdsCapability(ctx, "tokens:read")
	}
	empty := false
	if err == nil {
		f.OwnerID, empty, err = s.listOwner(ctx, p, all, lq.First("owner"))
	}
	if err == nil && !all && f.OwnerID == p.ID && narrowedToken(p) {
		// A token whose scope does not inherit lists of its owner's tokens only itself and the
		// tokens derived from it, the ones it may see (Q-AUTH-199).
		f.Line = p.Credential.TokenID
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	var rows []token.Record
	if !empty {
		rows, err = s.o.Auth.Tokens.List(ctx, f)
		if err != nil {
			failIdentity(w, r, err)
			return
		}
	}
	role, err := s.ownerRoles(ctx, rows...)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	page := NewPage(lq, rows, func(t token.Record) []string { return []string{t.ID} })
	WritePage(w, r, MapPage(page, func(t token.Record) gen.Token { return s.toToken(t, role(t)) }))
}

// listOwner resolves the owner filter of the token list. A caller without
// tokens:read sees its own tokens and the filter is forced to the caller, also
// for a service account that does not exist, so that the answer does not tell a
// foreign account from a missing one (R-AUTH-028, Q-AUTH-699); one who holds it
// may name a user or a service account, and empty is true for an owner that does
// not exist.
func (s *Server) listOwner(ctx context.Context, p httpcaller.Principal, all bool, owner string) (id string, empty bool, err error) {
	if owner == "me" || (owner == "" && !all) {
		return p.ID, false, nil
	}
	switch {
	case owner == "":
		return "", false, nil
	case strings.HasPrefix(owner, "sa:"):
		sa, err := s.o.Auth.Manager.ServiceAccountByRef(ctx, strings.TrimPrefix(owner, "sa:"))
		if err != nil {
			if !all && isNotFound(err) {
				return p.ID, false, nil
			}
			return "", isNotFound(err), ignoreNotFound(err)
		}
		if !all {
			// An Owner of the account's project lists the tokens of the project's accounts (Q-AUTHZ-177);
			// anyone else is held to its own tokens, whatever account it names.
			if owns, err := s.ownsAccountProject(ctx, sa); err != nil || !owns {
				return p.ID, false, err
			}
		}
		return sa.ID, false, nil
	case !all:
		return p.ID, false, nil
	}
	u, err := s.o.Auth.Manager.GetUser(ctx, owner)
	return u.ID, isNotFound(err), ignoreNotFound(err)
}

// ownsAccountProject reports whether the caller is an Owner of the project of a service account; an
// instance-wide account has none.
func (s *Server) ownsAccountProject(ctx context.Context, sa principal.ServiceAccount) (bool, error) {
	if sa.Project == "" {
		return false, nil
	}
	pa, ok := s.o.Access.(ProjectAccess)
	if !ok {
		return false, nil
	}
	return pa.Owns(ctx, sa.Project)
}

func isNotFound(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Kind == errs.NotFound
}

func ignoreNotFound(err error) error {
	if isNotFound(err) {
		return nil
	}
	return err
}

// visible reports whether the caller may see a token: its owner, or a holder of tokens:read. A token it
// may not see is a 404, so that IDs cannot be enumerated (R-AUTH-028). The owner sees it through a session
// or an inheriting token; through a token whose scope does not inherit, only that token and the tokens
// derived from it (inLine, Q-AUTH-199), and any other token of the owner only as a holder of the capability.
func (s *Server) visible(ctx context.Context, p httpcaller.Principal, rec token.Record, capability string, ownerSees bool) (bool, error) {
	if rec.Owner.ID == p.ID && p.ID != "" {
		if in, err := s.inLine(ctx, p, rec); err != nil || in {
			return in, err
		}
	}
	if held, err := s.holdsCapability(ctx, capability); err != nil || held {
		return held, err
	}
	// An Owner of a project sees and revokes the tokens of the service accounts of its project (Q-AUTHZ-177),
	// but does not rotate them: a rotation copies the scope of a token an administrator may have issued.
	if !ownerSees || rec.Owner.Kind != "service_account" {
		return false, nil
	}
	sa, err := s.o.Auth.Manager.ServiceAccountByRef(ctx, rec.Owner.Name)
	if err != nil {
		return false, ignoreNotFound(err)
	}
	return s.ownsAccountProject(ctx, sa)
}

// loadVisible reads a token and answers 404 when it is missing or hidden.
func (s *Server) loadVisible(ctx context.Context, p httpcaller.Principal, id, capability string, ownerSees bool) (token.Record, error) {
	rec, err := s.o.Auth.Tokens.Get(ctx, id)
	if err != nil {
		return token.Record{}, err
	}
	ok, err := s.visible(ctx, p, rec, capability, ownerSees)
	if err != nil {
		return token.Record{}, err
	}
	if !ok {
		s.recordHidden(ctx, capability, rec)
		return token.Record{}, principal.NotFound("The token")
	}
	return rec, nil
}

// recordHidden records the refusal behind the 404 of a hidden token as the shared step records one: authz.denied of the capability,
// naming the project of the token's service account (R-AUTHZ-029). The answer stays the 404 that keeps IDs from being enumerated.
func (s *Server) recordHidden(ctx context.Context, capability string, rec token.Record) {
	if s.o.Access == nil {
		return
	}
	project := ""
	if rec.Owner.Kind == "service_account" {
		if sa, err := s.o.Auth.Manager.ServiceAccountByRef(ctx, rec.Owner.Name); err == nil {
			project = sa.Project
		}
	}
	_ = s.o.Access.Require(authz.WithRequestProject(ctx, project), capability)
}

// GetToken implements GET /api/v1/tokens/{id} (R-AUTH-028).
func (s *Server) GetToken(w http.ResponseWriter, r *http.Request, id string) {
	if !s.identityReady(w, r) {
		return
	}
	rec, err := s.loadVisible(r.Context(), httpcaller.PrincipalFrom(r.Context()), id, "tokens:read", true)
	var out gen.Token
	if err == nil {
		out, err = s.tokenWithOwnerRole(r.Context(), rec)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

func notAToken() error {
	return errs.E(errs.NotFound, errs.CodeNotAToken, "The request is not authenticated by a token.")
}

// GetCurrentToken implements GET /api/v1/tokens/current (R-AUTH-028).
func (s *Server) GetCurrentToken(w http.ResponseWriter, r *http.Request) {
	if !s.identityReady(w, r) {
		return
	}
	p := httpcaller.PrincipalFrom(r.Context())
	if !tokenAuthenticated(p) {
		failIdentity(w, r, notAToken())
		return
	}
	rec, err := s.o.Auth.Tokens.Get(r.Context(), p.Credential.TokenID)
	var out gen.Token
	if err == nil {
		out, err = s.tokenWithOwnerRole(r.Context(), rec)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

func noContent(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// inLine reports whether a token of the caller's own principal is within the caller's reach by ownership
// (R-AUTH-028 to R-AUTH-030, Q-AUTH-199): every token of the owner for a session and an inheriting token; for a
// token whose scope does not inherit its owner's rights, only that token and the tokens whose derived_from chain
// leads to it or to one of its rotation predecessors (token.Service.DescendsFrom): what it and the token it replaced
// created.
func (s *Server) inLine(ctx context.Context, p httpcaller.Principal, rec token.Record) (bool, error) {
	if !narrowedToken(p) || rec.ID == p.Credential.TokenID {
		return true, nil
	}
	return s.o.Auth.Tokens.DescendsFrom(ctx, rec.ID, p.Credential.TokenID)
}

// lineageRefusal is the refusal of a rotation through a token whose scope does not inherit, of a token of its
// owner outside its line that it sees through tokens:read; one it does not see is a 404 (Q-AUTH-199).
func lineageRefusal() error {
	return errs.E(errs.Forbidden, errs.CodeForbidden, "A token limited to part of its owner's rights rotates only itself and the tokens derived from it; sign in or use a token that inherits the owner's rights.")
}

// RevokeToken implements DELETE /api/v1/tokens/{id} (R-AUTH-029): the owner, an
// administrator or a holder of tokens:revoke. A token of the owner whose scope does
// not inherit the owner's rights reaches only itself and its derived tokens; any
// other token of the owner is a 404 to it unless it holds tokens:revoke (visible).
func (s *Server) RevokeToken(w http.ResponseWriter, r *http.Request, id string) {
	if !s.identityReady(w, r) {
		return
	}
	ctx := r.Context()
	p := httpcaller.PrincipalFrom(ctx)
	rec, err := s.loadVisible(ctx, p, id, "tokens:revoke", true)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	reason := token.ReasonAdmin
	if rec.Owner.ID == p.ID {
		reason = token.ReasonOwner
	}
	if _, err := s.o.Auth.Tokens.Revoke(ctx, s.caller(r), rec.ID, reason); err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// RevokeCurrentToken implements DELETE /api/v1/tokens/current (R-AUTH-029).
func (s *Server) RevokeCurrentToken(w http.ResponseWriter, r *http.Request) {
	if !s.identityReady(w, r) {
		return
	}
	p := httpcaller.PrincipalFrom(r.Context())
	if !tokenAuthenticated(p) {
		failIdentity(w, r, notAToken())
		return
	}
	if _, err := s.o.Auth.Tokens.Revoke(r.Context(), s.caller(r), p.Credential.TokenID, token.ReasonOwner); err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// RevokeOwnTokens implements DELETE /api/v1/users/me/tokens (R-AUTH-029).
func (s *Server) RevokeOwnTokens(w http.ResponseWriter, r *http.Request) {
	if !s.identityReady(w, r) {
		return
	}
	p := httpcaller.PrincipalFrom(r.Context())
	if p.Kind != httpcaller.KindUser {
		failIdentity(w, r, errs.E(errs.Forbidden, errs.CodeForbidden, "Only a user holds personal tokens."))
		return
	}
	if _, err := s.o.Auth.Tokens.RevokeAll(r.Context(), s.caller(r), p.ID, token.ReasonOwner); err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// RevokeUserTokens implements DELETE /api/v1/users/{username}/tokens.
func (s *Server) RevokeUserTokens(w http.ResponseWriter, r *http.Request, username string) {
	if !s.identityReady(w, r) {
		return
	}
	u, err := s.o.Auth.Manager.GetUser(r.Context(), username)
	if err == nil {
		_, err = s.o.Auth.Tokens.RevokeAll(r.Context(), s.caller(r), u.ID, token.ReasonAdmin)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// RevokeServiceAccountTokens implements DELETE /api/v1/service-accounts/{name}/tokens.
func (s *Server) RevokeServiceAccountTokens(w http.ResponseWriter, r *http.Request, name string) {
	if !s.identityReady(w, r) {
		return
	}
	sa, err := s.globalAccount(r.Context(), name)
	if err == nil {
		_, err = s.o.Auth.Tokens.RevokeAll(r.Context(), s.caller(r), sa.ID, token.ReasonAdmin)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// RevokeTokenByValue implements POST /api/v1/tokens/revoke (R-AUTH-029,
// Q-AUTH-6). It is open to unauthenticated callers; the answer reveals nothing
// about the token except to an administrator.
func (s *Server) RevokeTokenByValue(w http.ResponseWriter, r *http.Request) {
	if l := s.o.Auth.TokenRevocations; l != nil {
		if ok, retry := l.Allow(r.Context(), auth.AddressBucket(httpserver.InfoFrom(r.Context()).Client.String())); !ok {
			httpserver.Problem(w, r, errs.E(errs.RateLimited, errs.CodeRateLimited,
				"Too many requests from this address; retry later.", errs.WithRetryAfter(retry)))
			return
		}
	}
	var in gen.RevokeByValueRequest
	if err := DecodeJSON(w, r, &in, s.bodyLimit()); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	ctx := r.Context()
	value := "" // writeOnly makes the generated member a pointer
	if in.Token != nil {
		value = *in.Token
	}
	if typ, err := token.Check(value); err == nil && typ == token.TypeLNK {
		s.revokeLeakedLink(w, r, value)
		return
	}
	if s.o.Auth.Tokens == nil {
		httpserver.Problem(w, r, unavailable("The token service"))
		return
	}
	res, err := s.o.Auth.Tokens.RevokeByValue(ctx, s.caller(r), value)
	if errors.Is(err, token.ErrMalformed) {
		httpserver.Problem(w, r, errs.E(errs.Invalid, errs.CodeValidation, "The value is not a Quader token.",
			errs.WithFields(errs.InvalidValue("/token", errs.ReasonSyntax, "the value is not a Quader token"))))
		return
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	if res.Found {
		if admin, err := s.holds(ctx, "role:admin"); err == nil && admin {
			if res.Declared {
				// Only an administrator learns that the value is a declared Bastion token, which is not revoked (Q-BAS-517).
				httpserver.Problem(w, r, errs.E(errs.Conflict, errs.CodeManagedByConfig, "The value is the token of "+res.Owner+
					" declared in bastions.declared of the Helm configuration: put a new value into its Secret and roll out; the migration then revokes this one."))
				return
			}
			writeJSON(w, r, http.StatusOK, gen.RevokedToken{Id: uuidOf(res.ID), Owner: res.Owner})
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
}

// revokeLeakedLink is the revocation by value of a link to one stored file (R-AUTH-029, storage.md R-STOR-112): whoever found it
// somewhere hands it in as a leaked token, and the link is revoked for good with file.link.revoked of the reason leaked, journaled, so a
// Bastion drops it within one feed poll. The answer is a token's: 202 to everyone, 200 with the link's ID and its creator to an
// administrator, and the 202 of an unknown value to everyone but an administrator, who learns that nothing was revoked by a 202 too.
func (s *Server) revokeLeakedLink(w http.ResponseWriter, r *http.Request, raw string) {
	if s.o.FileLinks == nil {
		httpserver.Problem(w, r, unavailable("The links of files"))
		return
	}
	ctx := r.Context()
	c := filelinks.Caller{Actor: edge.ActorFrom(httpcaller.PrincipalFrom(ctx)), Source: auditSource(r), Endpoint: edge.SubjectFrom(r).Endpoint}
	l, found, err := s.o.FileLinks.RevokeLeaked(ctx, c, raw)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if found {
		if admin, err := s.holds(ctx, "role:admin"); err == nil && admin {
			owner := token.Owner{Kind: l.Creator, Name: l.CreatorName}.Ref()
			writeJSON(w, r, http.StatusOK, gen.RevokedToken{Id: uuidOf(l.ID), Owner: owner})
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
}

// rotateOverlap reads the optional body of a rotation and returns it for the
// idempotency check.
func (s *Server) rotateOverlap(w http.ResponseWriter, r *http.Request) (overlap int64, body []byte, err error) {
	body, err = readOptionalBody(w, r, s.bodyLimit())
	if err != nil || body == nil {
		return 0, nil, err
	}
	if err = requireJSON(r, MediaJSON); err != nil {
		return 0, nil, err
	}
	var in gen.RotateRequest
	if err = StrictUnmarshal(body, &in); err != nil || in.OverlapSeconds == nil {
		return 0, body, err
	}
	n := int64(*in.OverlapSeconds)
	if n < 0 || n > 86400 {
		return 0, body, errs.E(errs.Invalid, errs.CodeValidation, "overlapSeconds must be between 0 and 86400.",
			errs.WithFields(errs.Between("/overlapSeconds", 0, 86400, errs.UnitSeconds)))
	}
	return n, body, nil
}

// RotateToken implements POST /api/v1/tokens/{id}/rotate (R-AUTH-030). A PAT is
// rotated by its owner only; a service-account token by an administrator or
// under the derivation rule by a token of the same account.
func (s *Server) RotateToken(w http.ResponseWriter, r *http.Request, id string, _ gen.RotateTokenParams) {
	if !s.identityReady(w, r) {
		return
	}
	ctx := r.Context()
	p := httpcaller.PrincipalFrom(ctx)
	overlap, body, err := s.rotateOverlap(w, r)
	var rec token.Record
	if err == nil {
		err = refuseBreakGlass(p)
	}
	if err == nil {
		rec, err = s.loadVisible(ctx, p, id, "tokens:read", false)
	}
	var parent *token.Info
	if err == nil {
		parent, err = s.rotationParent(ctx, p, rec)
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	req := token.RotateRequest{Caller: s.caller(r), ID: rec.ID, OverlapSeconds: overlap, Parent: parent}
	s.issue(w, r, body, func(ctx context.Context, tx meta.Tx) (token.Created, error) {
		return s.o.Auth.Tokens.RotateTx(ctx, tx, req)
	})
}

// rotationParent decides who may rotate a token and returns the presenting token
// whose limits then apply (R-AUTH-030). Nobody rotates a token for another user:
// the new value would act as that user (Q-AUTH-7). A token of the owner whose scope
// does not inherit the owner's rights rotates only itself and its derived tokens
// (inLine, Q-AUTH-199); tokens:read lets it see the others, not rotate them.
func (s *Server) rotationParent(ctx context.Context, p httpcaller.Principal, rec token.Record) (*token.Info, error) {
	forbidden := errs.E(errs.Forbidden, errs.CodeForbidden, "Only the owner rotates a personal token; an administrator can revoke it.")
	switch rec.Type {
	case token.TypeCIT:
		return nil, errs.E(errs.Forbidden, errs.CodeCITokenRestricted, "A CI token cannot be rotated.")
	case token.TypePAT:
		if rec.Owner.ID != p.ID {
			return nil, forbidden
		}
		if in, err := s.inLine(ctx, p, rec); err != nil || !in {
			return nil, firstErr(err, lineageRefusal())
		}
		return s.presenting(ctx, p)
	}
	// A service-account token: its own token under the derivation rule (a narrowed one only itself and its
	// derived tokens), or an administrator who is not external (Q-AUTHZ-428).
	own := p.Kind == httpcaller.KindServiceAccount && p.ID == rec.Owner.ID && tokenAuthenticated(p)
	if own {
		in, err := s.inLine(ctx, p, rec)
		if err != nil {
			return nil, err
		}
		if in {
			return s.presenting(ctx, p)
		}
	}
	admin, err := s.holds(ctx, "role:admin")
	switch {
	case err != nil:
		return nil, err
	case admin:
		return nil, refuseExternalIssuer(ctx)
	case own:
		return nil, lineageRefusal()
	}
	return nil, errs.E(errs.Forbidden, errs.CodeForbidden, "Only an administrator, or a token of the account itself, rotates a service-account token.")
}

// RotateCurrentToken implements POST /api/v1/tokens/current/rotate (R-AUTH-030):
// the token rotates itself, only if it was created with selfRotatable.
func (s *Server) RotateCurrentToken(w http.ResponseWriter, r *http.Request) {
	if !s.identityReady(w, r) {
		return
	}
	p := httpcaller.PrincipalFrom(r.Context())
	if !tokenAuthenticated(p) {
		failIdentity(w, r, notAToken())
		return
	}
	overlap, body, err := s.rotateOverlap(w, r)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	req := token.RotateRequest{Caller: s.caller(r), ID: p.Credential.TokenID, OverlapSeconds: overlap, Self: true}
	s.issue(w, r, body, func(ctx context.Context, tx meta.Tx) (token.Created, error) {
		return s.o.Auth.Tokens.RotateTx(ctx, tx, req)
	})
}
