package token

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/bidi"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// RecentTokens is the throttle-exemption marker store of R-AUTH-038
// (kv.TokenSeen). A marker lets a throttled address validate a credential;
// it never authenticates anyone.
type RecentTokens interface {
	// Mark records a credential validated from PostgreSQL.
	Mark(ctx context.Context, secretSHA256 []byte) error
	// Seen reports whether a marker exists; any failure is false.
	Seen(ctx context.Context, secretSHA256 []byte) bool
}

// ServiceOptions configure [NewService].
type ServiceOptions struct {
	DB         principal.DB
	Notifier   principal.Notifier
	Recorder   audit.Recorder
	Principals principal.Store
	Settings   *SettingsStore
	Cache      *cache.Registry
	Gate       principal.Gate
	// Tokens is the token section of the configuration: the YAML lifetimes (the
	// ceilings), the limits per principal, the cache TTL and the retention.
	Tokens config.AuthTokens
	// Scope are the cross-area checks of scope validation.
	Scope scope.Options
	// Recent is the throttle-exemption marker store; nil disables markers.
	Recent  RecentTokens
	Metrics *principal.Metrics
	Log     *slog.Logger
	// Now overrides the clock, for tests.
	Now func() time.Time
}

// Service is the token domain: format, storage, validation with its cache,
// creation, rotation, revocation, listing and the scheduled tasks (R-AUTH-022 to
// R-AUTH-032). *Service implements [Validator].
type Service struct {
	o      ServiceOptions
	tokens *cache.Cache[[32]byte, cachedToken]
	// rejections remembers the tokens a lookup rejected (R-AUTH-038).
	rejections *cache.Cache[lookupKey, rejected]
	// flights shares the lookups while the freshness gate is closed, openFlights those while it is open, whose acceptance may come from
	// the cache.
	flights, openFlights principal.Flights[lookupKey, cachedToken]

	used lastUsed
	// lastUsedEvery is the interval of RunLastUsed; zero means LastUsedFlushInterval.
	lastUsedEvery time.Duration
	log           *slog.Logger
}

var _ Validator = (*Service)(nil)

// NewService creates the service and registers the cache auth_tokens.
func NewService(o ServiceOptions) *Service {
	if o.Recorder == nil {
		o.Recorder = audit.Nop{}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	s := &Service{o: o, log: o.Log}
	s.tokens = cache.Register(o.Cache, tokenCacheName, cache.Options[[32]byte, cachedToken]{
		MaxEntries: maxCachedTokens,
		SafetyTTL:  o.Tokens.CacheTTL,
		Areas:      []string{cluster.AreaAuth},
		OnChange:   s.onChange,
	})
	s.rejections = newRejections(o, []string{cluster.AreaAuth})
	return s
}

// Record is a token row as listings and inspections return it (R-AUTH-028). It
// carries neither the secret nor its hash.
type Record struct {
	ID               string
	Type             Type
	Hint             string
	Owner            Owner
	Description      string
	Scope            scope.Scope
	SelfRotatable    bool
	CreatedAt        time.Time
	CreatedBy        string
	CreatedVia       string
	ExpiresAt        *time.Time
	RevokedAt        *time.Time
	RevokedBy        string
	RevocationReason string
	RotatedFrom      string
	DerivedFrom      string
	LastUsedAt       *time.Time
	LastUsedAddr     string
	CIContext        json.RawMessage
	// State is active, expired or revoked.
	State string
	// TechnicalTokenID and TechnicalTokenName name the technical token a service-account token is a secret of (R-AUTH-045);
	// empty for every other type.
	TechnicalTokenID   string
	TechnicalTokenName string
	// PublicKey is the public key line of an Ollama key (type olk, R-AUTH-049); empty for every other type.
	PublicKey string
}

// Owner names the principal that owns a token.
type Owner struct {
	ID   string
	Kind principal.Kind
	Name string
}

// Ref renders the owner as the API's reference: the username, sa:<name> for an instance-wide service
// account and sa:<project>/<name> for a project's (the principal name is stored qualified, Q-AUTHZ-209).
func (o Owner) Ref() string {
	switch o.Kind {
	case principal.KindServiceAccount:
		return "sa:" + o.Name
	case principal.KindCI:
		return "ci:" + o.Name
	case principal.KindBastion:
		return "bastion:" + o.Name
	}
	return o.Name
}

// Created is the result of Create and Rotate: the record and the secret, which
// exists nowhere else and is never shown again (R-AUTH-022).
type Created struct {
	Record Record
	Secret string
}

// CreateRequest is a token creation (R-AUTH-027).
type CreateRequest struct {
	Caller principal.Caller
	// Type is pat, sat or olk. CI tokens are created by the CI exchange.
	Type Type
	// Key is the public key of an Ollama key (type olk, R-AUTH-049), which takes the place of a generated secret; nil for every
	// other type.
	Key *Key
	// OwnerID is the principal the token belongs to: the caller for a PAT, the
	// service account for a SAT.
	OwnerID     string
	Description string
	// Scope is the JSON document of R-AUTH-024; empty means the default scope.
	Scope         []byte
	TTL           TTLRequest
	SelfRotatable bool
	// Via is created_via: ui, api, npm-web-login, device-login, terraform-login, admin-cli, upload.
	Via string
	// Admin says the caller is an administrator (a session with recent
	// authentication, a token with admin: true, or the admin CLI): only an
	// administrator may create a non-expiring service-account token.
	Admin bool
	// Parent is the presenting token of a token-authenticated create: the
	// derivation rule of R-AUTH-027 applies.
	Parent *Info
	// Delegated says an Owner of the project, who holds no administrator capability, creates the
	// token of a project service account (Q-AUTHZ-177). The token then names no system item, has admin false and
	// is never non-expiring, whatever else the request says (422 invalid_scope).
	Delegated bool
	// Project and Repository are the project and, for a repository's account, the repository a service account belongs to;
	// [Service.CreateTechnicalTx] and [Service.NewSecretTx] set them from the account. A scope that names a repository outside
	// them is refused (422 invalid_scope), since the account's rights never reach there.
	Project, Repository string
	// TechnicalTokenID is the technical token a new service-account secret belongs to (R-AUTH-045): every SAT names one.
	// [Service.CreateTechnicalTx] creates the technical token and sets it; [Service.NewSecretTx] sets an existing one.
	TechnicalTokenID string
}

func forbidden(code, detail string) error { return errs.E(errs.Forbidden, code, detail) }

// ParseScope reads a scope a request carries by the rules of a create (R-AUTH-024): the bounds, the grammar and the cross-area checks
// of the service's configuration, 422 invalid_scope for one a create would refuse. A handler that judges a scope before the token
// exists reads it through this, so nothing it asks sees a text no token could hold; [ParseStoredScope] is for a stored scope alone.
func (s *Service) ParseScope(raw []byte) (scope.Scope, error) { return scope.Parse(raw, s.o.Scope) }

// Create creates a PAT or SAT (R-AUTH-027). The creating transaction locks the
// owner's principal row before it counts the owner's active tokens, so
// concurrent creates on different replicas cannot exceed the limit.
func (s *Service) Create(ctx context.Context, r CreateRequest) (Created, error) {
	if err := notTechnical(r); err != nil {
		return Created{}, err
	}
	sp, err := s.prepareCreate(ctx, r)
	if err != nil {
		return Created{}, err
	}
	return s.insert(ctx, sp)
}

// CreateTx is [Service.Create] inside the caller's transaction: the token row, its
// lineage locks, its audit event and the record it returns belong to tx and commit
// or roll back with it. The management API makes an idempotent create one
// transaction with its idempotency row that way (R-API-014). The checks before
// the write (the settings, the allowed groups) read the cached settings and
// principal stores, which no row of tx can change; the owner lock, the count and
// the lineage run on tx. The caller owns the transaction; a retry of it runs the
// call again from the start with a new secret.
func (s *Service) CreateTx(ctx context.Context, tx meta.Tx, r CreateRequest) (Created, error) {
	if err := notTechnical(r); err != nil {
		return Created{}, err
	}
	sp, err := s.prepareCreate(ctx, r)
	if err != nil {
		return Created{}, err
	}
	created, err := s.insertTx(ctx, tx, sp)
	return created, principal.DBErr("token.create", err)
}

// Precheck runs every check of a creation that needs no transaction (the description, the scope, the lifetime against the effective
// maximum, the groups a personal token is restricted to) and writes nothing. The approval of a command-line login asks it, so that a
// login the tool could not receive is refused on the approval page and not at the tool's poll (R-AUTH-034, R-AUTH-036).
func (s *Service) Precheck(ctx context.Context, r CreateRequest) error {
	if err := notTechnical(r); err != nil {
		return err
	}
	_, err := s.prepareCreate(ctx, r)
	return err
}

// PATMaxTTL is the effective maximum lifetime of a personal access token: the runtime setting, bounded by the YAML ceiling
// (R-AUTH-026, R-AUTH-040). A command-line login caps its token's lifetime at it (R-AUTH-034).
func (s *Service) PATMaxTTL(ctx context.Context) (time.Duration, error) {
	eff, err := s.o.Settings.Effective(ctx)
	if err != nil {
		return 0, err
	}
	return eff.PATMaxTTL, nil
}

// notTechnical refuses a service-account token through Create: every one is a secret of a technical token, which
// [Service.CreateTechnicalTx] and [Service.NewSecretTx] issue (R-AUTH-045).
func notTechnical(r CreateRequest) error {
	if r.Type == TypeSAT {
		return errs.RefusedField(errs.InvalidValue("/type", errs.ReasonNotForKind,
			"A service-account token is a secret of a technical token: create the technical token, or a new secret of it (R-AUTH-045)."))
	}
	return nil
}

// ViaNpmWebLogin is created_via of the token npm's web login mints (R-AUTH-034), ViaDeviceLogin of the token a command-line tool's
// browser login mints and ViaTerraformLogin of the token terraform login and tofu login mint (R-AUTH-036, Q-AUTH-688): all are stored
// without a description, which the screen words from this value and the token's creation time (R-UI-214, Q-UI-1653).
const (
	ViaNpmWebLogin    = "npm-web-login"
	ViaDeviceLogin    = "device-login"
	ViaTerraformLogin = "terraform-login"
)

// checkDescription refuses a description of more than 1024 characters, and an empty one except for a token the server makes for a
// purpose of its own, which has none: the token of an upload from the screen and the tokens of the npm web login, of the device login
// and of Terraform's login, which the screen words from created_via (R-UI-214, Q-UI-1653). The description is what a token list names the token by, so it
// holds no bidirectional control, which would show it in another order than its characters have (R-AUTH-022).
func checkDescription(r CreateRequest) error {
	n := utf8.RuneCountInString(r.Description)
	if (n < 1 && r.Via != ViaUpload && r.Via != ViaNpmWebLogin && r.Via != ViaDeviceLogin && r.Via != ViaTerraformLogin) || n > 1024 {
		return errs.E(errs.Invalid, errs.CodeDescriptionRequired, "A description of 1 to 1024 characters is required.")
	}
	if bidi.Contains(r.Description) {
		return errs.E(errs.Invalid, errs.CodeValidation, "The description holds a bidirectional control, which shows it in another order than its characters have.",
			errs.WithFields(errs.InvalidValue("/description", errs.ReasonPlainText, "no bidirectional control")))
	}
	return nil
}

// prepareCreate validates a creation and resolves its scope and lifetime; it
// writes nothing.
func (s *Service) prepareCreate(ctx context.Context, r CreateRequest) (insertSpec, error) {
	if r.Type != TypePAT && r.Type != TypeSAT && r.Type != TypeOLK {
		return insertSpec{}, errs.RefusedField(errs.InvalidValue("/type", errs.ReasonNotForKind,
			"Only personal and service-account tokens and Ollama keys are created here."))
	}
	if (r.Type == TypeOLK) != (r.Key != nil) {
		return insertSpec{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithOp("token.prepareCreate: an Ollama key needs its public key, and only it"))
	}
	if err := checkDescription(r); err != nil {
		return insertSpec{}, err
	}
	sc, err := s.ParseScope(r.Scope)
	if err != nil {
		return insertSpec{}, err
	}
	if r.Delegated {
		if r.Admin {
			return insertSpec{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithOp("token.prepareCreate"))
		}
		if err := checkDelegated(sc, r.SelfRotatable); err != nil {
			return insertSpec{}, err
		}
	}
	if err := checkAccountScope(sc, r.Project, r.Repository); err != nil {
		return insertSpec{}, err
	}
	// A binding to an endpoint that does not accept the token's type would work nowhere
	// (R-EP-011). The check is the service's, so the API, the command and every other
	// caller have it, and a caller who may not create the token is refused before it
	// (the handlers authorize first).
	if err := scope.RequireEndpointTypes(sc.Endpoints, string(r.Type), s.o.Scope); err != nil {
		return insertSpec{}, err
	}
	eff, err := s.o.Settings.Effective(ctx)
	if err != nil {
		return insertSpec{}, err
	}
	now := s.o.Now()
	def, maxTTL := eff.PATDefaultTTL, eff.PATMaxTTL
	if r.Type == TypeSAT {
		def, maxTTL = eff.SATDefaultTTL, eff.SATMaxTTL
	}
	var parentExpires *time.Time
	if r.Parent != nil {
		if err := checkDerivation(r, sc); err != nil {
			return insertSpec{}, err
		}
		parentExpires = r.Parent.ExpiresAt
	}
	life, err := resolveLifetime(r.Type, r.TTL, now, def, maxTTL, s.o.Tokens.SAT.AllowNonExpiring, r.Admin, r.Parent != nil, parentExpires)
	if err != nil {
		return insertSpec{}, err
	}
	if r.Parent != nil && parentExpires != nil && !life.nonExpiring && now.Add(life.ttl).After(*parentExpires) {
		return insertSpec{}, forbidden(errs.CodeDerivationExceedsParent, "The new token would outlive the presenting token.")
	}
	if r.Type == TypePAT || r.Type == TypeOLK {
		// An Ollama key acts with its owner's rights like a personal token and follows its policy (R-AUTH-049).
		if err := s.checkPATAllowed(ctx, r.OwnerID); err != nil {
			return insertSpec{}, err
		}
	}
	return insertSpec{
		req: r, scope: sc, life: life, maxActive: s.maxActive(r.Type), via: r.Via,
		derivedFrom: derivedID(r.Parent), capMicros: capMicros(parentExpires), presented: derivedID(r.Parent),
	}, nil
}

func derivedID(p *Info) string {
	if p == nil {
		return ""
	}
	return p.ID
}

func (s *Service) maxActive(t Type) int {
	if t == TypeSAT {
		return s.o.Tokens.MaxActive.SAT
	}
	return s.o.Tokens.MaxActive.PAT
}

// checkDelegated is the rule of Q-AUTHZ-177 for a token an Owner of the project
// issues: it mirrors the derivation rule (a token carries no more than its owner
// holds, and the account holds repository rights only), so the scope names no
// system item and does not exercise system roles. A lifetime of "never" is refused
// by the lifetime rules, because such a request is no Owner's. The token is
// not self-rotatable: each rotation gives the successor the original lifetime, so a
// token that rotates itself would outlive the cap the Owner issued
// it under, for as long as its holder keeps rotating (Q-AUTH-192).
func checkDelegated(sc scope.Scope, selfRotatable bool) error {
	if sc.Admin || len(sc.System) > 0 {
		return errs.E(errs.Unprocessable, errs.CodeInvalidScope,
			"The scope is invalid: a token of a project service account carries no system item and has admin false.")
	}
	if selfRotatable {
		return errs.E(errs.Invalid, errs.CodeValidation, "1 field is invalid.", errs.WithFields(errs.InvalidValue("/selfRotatable", errs.ReasonFixedValue,
			"a token an Owner of the project issues is not self-rotatable: it lives at most as long as it was issued for")))
	}
	return nil
}

// checkAccountScope refuses a scope of a project's or a repository's service account that names a repository outside the account:
// a class selector, which reaches every project, a key or key pattern whose project part is not the account's project literally,
// and, for a repository's account, one whose key part is not its repository (R-AUTH-024, Q-AUTHZ-179). The scope would read wider
// than the account's rights, which never reach outside. An instance-wide account (project "") is not checked.
func checkAccountScope(sc scope.Scope, project, repository string) error {
	if project == "" {
		return nil
	}
	for _, g := range sc.Repositories {
		for _, sel := range g.Repositories {
			bare := sel
			if i := strings.LastIndexByte(bare, ':'); i >= 0 {
				bare = bare[:i]
			}
			p, k, ok := strings.Cut(bare, "/")
			if ok && p == project && (repository == "" || k == repository) {
				continue
			}
			within := "project " + project
			if repository != "" {
				within = "repository " + project + "/" + repository
			}
			return errs.E(errs.Unprocessable, errs.CodeInvalidScope,
				"The scope is invalid: a token of this service account names its "+within+" only, and "+strconv.Quote(sel)+" reaches beyond it.")
		}
	}
	return nil
}

// checkDerivation applies the derivation rule of R-AUTH-027 that does not need
// the lifetime: type, owner and scope. A personal access token registers an Ollama
// key of its owner under the same rule (R-AUTH-049).
func checkDerivation(r CreateRequest, sc scope.Scope) error {
	p := r.Parent
	sameType := r.Type == p.Type || (r.Type == TypeOLK && p.Type == TypePAT)
	switch {
	case p.Type == TypeCIT:
		return forbidden(errs.CodeCITokenRestricted, "A CI token cannot create tokens.")
	case !sameType || r.OwnerID != p.Owner.ID:
		return forbidden(errs.CodeForbidden, "A token creates tokens of its own type and owner only.")
	case !sc.Within(p.Scope):
		return forbidden(errs.CodeDerivationExceedsParent, "The scope is broader than the presenting token's.")
	}
	return nil
}

// checkPATAllowed implements auth.tokens.pat.allowed_groups (R-AUTH-017).
func (s *Service) checkPATAllowed(ctx context.Context, ownerID string) error {
	allowed := s.o.Tokens.PAT.AllowedGroups
	if len(allowed) == 0 {
		return nil
	}
	groups, err := s.o.Principals.Groups(ctx, ownerID)
	if err != nil {
		return principal.DBErr("token.create", err)
	}
	for _, g := range groups {
		if slices.Contains(allowed, g.Name) {
			return nil
		}
	}
	return forbidden(errs.CodePATNotAllowed, "Personal tokens are restricted to members of the configured groups.")
}

type insertSpec struct {
	req       CreateRequest
	scope     scope.Scope
	life      lifetime
	maxActive int
	via       string
	// derivedFrom is the token the new one is derived from: the presenting token
	// of a create, or the lineage a rotation carries over (R-AUTH-027, R-AUTH-030).
	derivedFrom string
	// capMicros is the expiry of the presenting token in Unix microseconds, 0 for none.
	capMicros int64
	// presented is the ID of the presenting token, "" for none.
	presented   string
	rotatedFrom string
	// beforeInsert runs in the creating transaction after the owner is locked and the active tokens counted, before the row
	// is written, and returns the technical token the secret belongs to: the technical token of a create is inserted there,
	// and the one of a new secret is locked and checked, under the owner's lock (R-AUTH-045).
	beforeInsert func(ctx context.Context, tx meta.Tx, qs *q.Queries) (string, error)
	// afterInsert runs in the creating transaction (rotation ends the predecessor).
	afterInsert func(ctx context.Context, tx meta.Tx, qs *q.Queries, created Record) error
}

// lineageCheck locks the tokens the new one hangs on, derivedFrom and
// rotatedFrom with their derived_from chains, and decides on what it finds
// after the lock (R-AUTH-027, R-AUTH-029, R-AUTH-030): every one must still be
// live, the rotated token must not have a successor yet, a derived token may
// rotate itself only if its parent may, and the new token expires no later than
// any token it is derived from. It returns the expiry cap in Unix microseconds,
// 0 for none.
func (sp insertSpec) lineageCheck(ctx context.Context, qs *q.Queries) (int64, error) {
	var ids []string
	for _, id := range []string{sp.derivedFrom, sp.rotatedFrom} {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return sp.capMicros, nil
	}
	locked, err := qs.IdentityLockTokenLineage(ctx, ids)
	if err != nil {
		return 0, err
	}
	facts, err := qs.IdentityTokenLineageFacts(ctx, locked)
	if err != nil {
		return 0, err
	}
	gone := func(id string) error {
		if id == sp.presented {
			return errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The presenting token is no longer valid.")
		}
		return principal.NotFound("The token")
	}
	found := map[string]bool{}
	limit := sp.capMicros
	for _, f := range facts {
		found[f.ID] = true
		switch {
		case !f.Live && (f.ID == sp.rotatedFrom || f.ID == sp.derivedFrom):
			return 0, gone(f.ID)
		case !f.Live && sp.rotatedFrom != "":
			// An ancestor further up the rotated token's lineage.
			return 0, principal.NotFound("The token")
		case !f.Live:
			return 0, gone(sp.derivedFrom)
		case f.ID == sp.rotatedFrom && f.Rotated:
			return 0, principal.NotFound("The token")
		case f.ID == sp.derivedFrom && sp.presented != "" && sp.rotatedFrom == "" && sp.req.SelfRotatable && !f.SelfRotatable:
			return 0, forbidden(errs.CodeDerivationExceedsParent, "Only a token that may rotate itself creates one that may.")
		}
		if f.ID != sp.rotatedFrom && f.ExpiresUs > 0 && (limit == 0 || f.ExpiresUs < limit) {
			limit = f.ExpiresUs
		}
	}
	for _, id := range ids {
		if !found[id] {
			return 0, gone(id)
		}
	}
	return limit, nil
}

func (s *Service) insert(ctx context.Context, sp insertSpec) (Created, error) {
	var created Created
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		var err error
		created, err = s.insertTx(ctx, tx, sp)
		return err
	})
	if err != nil {
		return Created{}, principal.DBErr("token.create", err)
	}
	return created, nil
}

// insertTx writes the token in tx. The secret is generated here, so a retried
// transaction never reuses one.
func (s *Service) insertTx(ctx context.Context, tx meta.Tx, sp insertSpec) (Created, error) {
	r := sp.req
	secret, hash, hint, publicKey, err := sp.credential()
	if err != nil {
		return Created{}, err
	}
	id := principal.NewID()
	ttl := sp.life.ttl.Seconds()
	if sp.life.nonExpiring {
		ttl = -1
	}
	qs := principal.Queries(tx)
	owner, err := lockOwner(ctx, qs, r.OwnerID, r.Type)
	if err != nil {
		return Created{}, err
	}
	capAt, err := sp.lineageCheck(ctx, qs)
	if err != nil {
		return Created{}, err
	}
	var n int64
	if r.Type == TypeSAT {
		// A service account's limit counts its technical tokens with a live secret (R-AUTH-045): a rotation's predecessor
		// in its overlap is a secret of the same technical token.
		n, err = qs.IdentityCountLiveTechnicalTokens(ctx, r.OwnerID)
	} else {
		n, err = qs.IdentityCountActiveTokens(ctx, q.IdentityCountActiveTokensParams{PrincipalID: r.OwnerID, Type: string(r.Type)})
	}
	if err != nil {
		return Created{}, err
	}
	if sp.rotatedFrom != "" {
		// The predecessor is live (lineageCheck) and counted; its successor
		// replaces it, so a rotation goes over the limit by its own overlap
		// at most, never by a chain of overlapping rotations.
		n--
	}
	if int(n) >= sp.maxActive {
		return Created{}, errs.E(errs.Conflict, errs.CodeTokenLimitReached, "The principal holds the maximum number of active tokens.")
	}
	if sp.beforeInsert != nil {
		if r.TechnicalTokenID, err = sp.beforeInsert(ctx, tx, qs); err != nil {
			return Created{}, err
		}
	}
	if r.Type == TypeSAT && r.TechnicalTokenID == "" {
		return Created{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithOp("token.insert: a service-account token without its technical token"))
	}
	issuer, err := IssuerOf(ctx, qs, r.Caller.Actor)
	if err != nil {
		return Created{}, err
	}
	if r.Type == TypeOLK {
		if err := releaseKey(ctx, qs, hash); err != nil {
			return Created{}, err
		}
	}
	row, err := qs.IdentityInsertToken(ctx, q.IdentityInsertTokenParams{
		ID: id, Type: string(r.Type), SecretSha256: hash[:], Hint: hint, PrincipalID: r.OwnerID, PublicKey: publicKey,
		Description: r.Description, Scope: string(sp.scope.Marshal()), SelfRotatable: r.SelfRotatable,
		CreatedBy: r.Caller.Actor.ID, CreatedVia: sp.via, TtlSecs: ttl, CapMicros: capAt, RotatedFrom: sp.rotatedFrom, DerivedFrom: sp.derivedFrom,
		TechnicalTokenID: r.TechnicalTokenID, IssuerID: issuer.ID, IssuerWasExternal: issuer.WasExternal,
	})
	if err != nil {
		if r.Type == TypeOLK && postgres.IsState(err, "23505") {
			// A concurrent registration of the same key committed first (R-AUTH-049).
			return Created{}, keyTaken()
		}
		return Created{}, err
	}
	if r.Type == TypeOLK {
		// The server may have presented its key before it was registered: the change ends the remembered rejection (R-AUTH-038).
		if err := s.notifyValid(tx, id, hash); err != nil {
			return Created{}, err
		}
	}
	rec := Record{
		ID: id, Type: r.Type, Hint: hint, Owner: owner, PublicKey: publicKey, Description: r.Description, Scope: sp.scope,
		SelfRotatable: r.SelfRotatable, CreatedAt: row.CreatedAt.Time, CreatedBy: r.Caller.Actor.ID, CreatedVia: sp.via,
		RotatedFrom: sp.rotatedFrom, DerivedFrom: sp.derivedFrom, State: "active", TechnicalTokenID: r.TechnicalTokenID,
	}
	if row.ExpiresAt.Valid {
		t := row.ExpiresAt.Time
		rec.ExpiresAt = &t
	}
	if sp.afterInsert != nil {
		if err := sp.afterInsert(ctx, tx, qs, rec); err != nil {
			return Created{}, err
		}
	}
	var exp any
	if rec.ExpiresAt != nil {
		exp = rec.ExpiresAt.UTC().Format(time.RFC3339)
	}
	d := map[string]any{
		"type": string(r.Type), "owner": owner.Ref(), "scope": json.RawMessage(sp.scope.Marshal()),
		"expiresAt": exp, "createdVia": sp.via, "description": r.Description,
	}
	if projects, err := qs.IdentityIsProjectServiceAccount(ctx, r.OwnerID); err != nil {
		return Created{}, err
	} else if len(projects) > 0 {
		d["project"] = projects[0]
	}
	if sp.derivedFrom != "" {
		d["derivedFrom"] = sp.derivedFrom
	}
	if sp.rotatedFrom != "" {
		d["rotatedFrom"] = sp.rotatedFrom
	}
	if r.TechnicalTokenID != "" {
		d["technicalToken"] = r.TechnicalTokenID
	}
	subject := audit.Subject{Kind: "token", ID: id, Name: principal.TokenSubjectName(string(r.Type), rec.Hint, r.Description)}
	if r.Type == TypeOLK {
		d["fingerprint"] = rec.Hint
	}
	if r.Type == TypeBST {
		// A Bastion token's event has the resource type bastion (R-BAS-004); the registration is in the data.
		subject.Kind = "bastion"
		d["bastion"] = owner.Name
		d["tokenId"] = id
	}
	if err := s.o.Recorder.RecordTx(ctx, tx, audit.Event{
		Type: audit.EventTokenCreated, Outcome: audit.Success, Actor: r.Caller.Actor, Source: r.Caller.Source,
		Subject: subject, Details: mustJSON(d),
	}); err != nil {
		return Created{}, err
	}
	return Created{Record: rec, Secret: secret}, nil
}

// credential is the secret of the new row and what is stored of it: a generated token for every type but an Ollama key, whose row
// holds the hash, the fingerprint and the line of the server's public key and which has no secret (R-AUTH-049).
func (sp insertSpec) credential() (secret string, hash [32]byte, hint, publicKey string, err error) {
	if k := sp.req.Key; sp.req.Type == TypeOLK && k != nil {
		return "", k.Hash, k.Fingerprint, k.Line, nil
	}
	secret, err = Generate(sp.req.Type)
	if err != nil {
		return "", hash, "", "", err
	}
	return secret, Hash(secret), Hint(secret), "", nil
}

// keyTaken is the 409 of an Ollama key that is active already; it names nobody, the caller included (R-AUTH-049).
func keyTaken() error {
	return errs.E(errs.Conflict, errs.CodeConflict, "This key is registered already: a server's key belongs to one user at a time.")
}

// releaseKey frees the hash of an Ollama key for its registration (R-AUTH-049): an active row that holds it refuses the key with 409,
// whoever owns it; an expired or revoked one is deleted in the same transaction, since the hash is unique.
func releaseKey(ctx context.Context, qs *q.Queries, hash [32]byte) error {
	rows, err := qs.IdentityKeyHolder(ctx, hash[:])
	if err != nil {
		return err
	}
	for _, h := range rows {
		if h.Active {
			return keyTaken()
		}
		if _, err := qs.IdentityDeleteReplacedKey(ctx, h.ID); err != nil {
			return err
		}
	}
	return nil
}

// lockOwner locks the owner's principal row and checks it can hold a token of
// the type (R-AUTH-027): a PAT belongs to a user, a SAT to a service account;
// the break-glass account holds none.
func lockOwner(ctx context.Context, qs *q.Queries, ownerID string, t Type) (Owner, error) {
	if !principal.IsID(ownerID) {
		return Owner{}, principal.NotFound("The owner")
	}
	if rows, err := qs.IdentityLockPrincipal(ctx, ownerID); err != nil {
		return Owner{}, err
	} else if len(rows) == 0 {
		return Owner{}, principal.NotFound("The owner")
	}
	rows, err := qs.IdentityPrincipalByID(ctx, ownerID)
	if err != nil {
		return Owner{}, err
	}
	p := rows[0]
	want := principal.KindUser
	switch t {
	case TypeSAT:
		want = principal.KindServiceAccount
	case TypeBST:
		want = principal.KindBastion
	}
	switch {
	case p.IsBreakGlass:
		return Owner{}, principal.ErrBreakGlass
	case principal.Kind(p.Kind) != want:
		return Owner{}, errs.RefusedField(errs.InvalidValue("/principal", errs.ReasonNotForKind,
			"A token of this type cannot belong to this principal."))
	case p.Status != string(principal.StatusActive):
		return Owner{}, forbidden(errs.CodeForbidden, "The principal is disabled.")
	}
	return Owner{ID: p.ID, Kind: want, Name: p.Name}, nil
}

func recordFrom(id, typ, hint, ownerID, ownerKind, ownerName, desc string, rawScope []byte, selfRot bool, created time.Time,
	createdBy, via string, expires, revoked time.Time, expiresValid, revokedValid bool, revokedBy, reason, rotatedFrom, derivedFrom string,
	lastUsed time.Time, lastUsedValid bool, addr string, expired bool, ci []byte,
) Record {
	sc, err := scope.ParseStored(rawScope)
	if err != nil {
		sc = scope.Scope{}
	}
	r := Record{
		ID: id, Type: Type(typ), Hint: hint, Owner: Owner{ID: ownerID, Kind: principal.Kind(ownerKind), Name: ownerName},
		Description: desc, Scope: sc, SelfRotatable: selfRot, CreatedAt: created, CreatedBy: createdBy, CreatedVia: via,
		RevokedBy: revokedBy, RevocationReason: reason, RotatedFrom: rotatedFrom, DerivedFrom: derivedFrom, LastUsedAddr: addr,
		CIContext: ci, State: "active",
	}
	if ownerKind == "ci_mapping" {
		r.Owner.Kind = principal.KindCI
	}
	if expiresValid {
		r.ExpiresAt = &expires
	}
	if revokedValid {
		r.RevokedAt = &revoked
		r.State = "revoked"
	} else if expired {
		r.State = "expired"
	}
	if lastUsedValid {
		r.LastUsedAt = &lastUsed
	}
	return r
}

// Get returns one token, or a 404 (R-AUTH-028). Whether the caller may see it is
// the caller's decision; a token the caller may not see is answered with the
// same 404.
func (s *Service) Get(ctx context.Context, id string) (Record, error) {
	if !principal.IsID(id) {
		return Record{}, principal.NotFound("The token")
	}
	var rec Record
	found := false
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		var err error
		rec, found, err = getOn(ctx, q.New(db), id)
		return err
	})
	if err != nil {
		return Record{}, principal.DBErr("token.get", err)
	}
	if !found {
		return Record{}, principal.NotFound("The token")
	}
	return rec, nil
}

// getTx is [Service.Get] on the caller's transaction.
func (s *Service) getTx(ctx context.Context, tx meta.Tx, id string) (Record, error) {
	if !principal.IsID(id) {
		return Record{}, principal.NotFound("The token")
	}
	rec, found, err := getOn(ctx, principal.Queries(tx), id)
	if err != nil {
		return Record{}, principal.DBErr("token.get", err)
	}
	if !found {
		return Record{}, principal.NotFound("The token")
	}
	return rec, nil
}

func getOn(ctx context.Context, qs *q.Queries, id string) (Record, bool, error) {
	rows, err := qs.IdentityTokenRow(ctx, id)
	if err != nil || len(rows) == 0 {
		return Record{}, false, err
	}
	r := rows[0]
	rec := recordFrom(r.ID, r.Type, r.Hint, r.OwnerID, r.OwnerKind, r.OwnerName, r.Description, r.Scope, r.SelfRotatable,
		r.CreatedAt.Time, r.CreatedBy, r.CreatedVia, r.ExpiresAt.Time, r.RevokedAt.Time, r.ExpiresAt.Valid, r.RevokedAt.Valid,
		r.RevokedBy, r.RevocationReason, r.RotatedFrom, r.DerivedFrom, r.LastUsedAt.Time, r.LastUsedAt.Valid, r.LastUsedAddr, r.Expired, r.CiContext)
	rec.TechnicalTokenID, rec.TechnicalTokenName, rec.PublicKey = r.TechnicalTokenID, r.TechnicalTokenName, r.PublicKey
	return rec, true, nil
}

// ListFilter filters List (R-AUTH-028).
type ListFilter struct {
	// OwnerID restricts the list to one principal; a non-administrator's list is
	// forced to the caller by the caller of List.
	OwnerID string
	// Line restricts the list to one token and its line, the tokens whose
	// derived_from chain leads to it or to one of its rotation predecessors
	// ([Service.DescendsFrom]): the list of a token whose scope does not inherit
	// its owner's rights (R-AUTH-028, Q-AUTH-199). Empty lists every token of the filter.
	Line string
	Type Type
	// State is active (default), expired, revoked or all.
	State          string
	ExpiresBefore  time.Time
	ExpiresAfter   time.Time
	LastUsedBefore time.Time
	// After is the ID of the last token of the previous page; the order is the
	// ID descending, which is newest first (UUIDv7).
	After string
	// Limit is the maximum number of rows; ask for one more than the page size.
	Limit int
}

// List lists tokens, newest first.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Record, error) {
	state := f.State
	if state == "" {
		state = "active"
	}
	unix := func(t time.Time) int64 {
		if t.IsZero() {
			return 0
		}
		return t.Unix()
	}
	limit := f.Limit
	if limit <= 0 || limit > 1001 {
		limit = 101
	}
	var out []Record
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).IdentityListTokens(ctx, q.IdentityListTokensParams{
			After: f.After, OwnerID: f.OwnerID, LineRoot: f.Line, Type: string(f.Type), State: state,
			ExpiresBeforeUnix: unix(f.ExpiresBefore), ExpiresAfterUnix: unix(f.ExpiresAfter), LastUsedBeforeUnix: unix(f.LastUsedBefore),
			MaxRows: int32(limit), //nolint:gosec // bounded above
		})
		if err != nil {
			return err
		}
		out = out[:0]
		for _, r := range rows {
			rec := recordFrom(r.ID, r.Type, r.Hint, r.OwnerID, r.OwnerKind, r.OwnerName, r.Description, r.Scope, r.SelfRotatable,
				r.CreatedAt.Time, r.CreatedBy, r.CreatedVia, r.ExpiresAt.Time, r.RevokedAt.Time, r.ExpiresAt.Valid, r.RevokedAt.Valid,
				r.RevokedBy, r.RevocationReason, r.RotatedFrom, r.DerivedFrom, r.LastUsedAt.Time, r.LastUsedAt.Valid, r.LastUsedAddr, r.Expired, r.CiContext)
			rec.TechnicalTokenID, rec.TechnicalTokenName, rec.PublicKey = r.TechnicalTokenID, r.TechnicalTokenName, r.PublicKey
			out = append(out, rec)
		}
		return nil
	})
	return out, principal.DBErr("token.list", err)
}

func capMicros(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return t.UnixMicro()
}
