// Package clilogin is the browser login of command-line tools (identity-and-authentication.md R-AUTH-034, R-AUTH-035, R-AUTH-036):
// npm's web login, npm's legacy login and logout, the OAuth 2.0 device grant of RFC 8628, and terraform login and tofu login, the
// authorization code grant with PKCE and a loopback redirect. The three browser flows share one row of cli_login, one approval in a
// signed-in browser and one minting of a personal access token; npm's poll is bound to the network that started the login, the device
// grant to the user code the user types, and Terraform's code to the loopback of the machine that started it and to its verifier.
//
// Every step reads its state from PostgreSQL and changes it with a conditional statement, so the steps of one login may reach any
// replica and two polls of one approval mint one token (R-AUTH-042). No replica keeps a login's state, and Valkey holds only the count
// of wrong user codes. The package has no HTTP: the npm routes (internal/formats/npm), the poll route (internal/api/login) and the
// management API (internal/api/v1) call it with plain inputs.
package clilogin

import (
	"context"
	"errors"
	"net/netip"
	"net/url"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/clientnet"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The kinds of a command-line login, the client_kind of its row.
const (
	KindNpm       = "npm"
	KindDevice    = "device"
	KindTerraform = "terraform"
)

// The states of a login (cli_login.status).
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusDenied   = "denied"
	StatusConsumed = "consumed"
)

// HostOf is the host and port of a base URL, as the approval page names the host a login logs in to.
func HostOf(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return u.Host
}

// Interval is the pace of the device grant's polls (R-AUTH-036): a poll that follows the previous one of its device code by less is
// answered slow_down, on whichever replica it arrives.
const Interval = 5 * time.Second

// NpmRetryAfter is the Retry-After of a pending answer to npm's poll (R-AUTH-034).
const NpmRetryAfter = 2 * time.Second

// maxClientName bounds the client_id a device names; it is shown on the approval page and written into the audit event.
const maxClientName = 256

// Tokens is the part of the token service a login uses; *token.Service implements it.
type Tokens interface {
	CreateTx(ctx context.Context, tx meta.Tx, r token.CreateRequest) (token.Created, error)
	Precheck(ctx context.Context, r token.CreateRequest) error
	PATMaxTTL(ctx context.Context) (time.Duration, error)
	RevokeAtLogout(ctx context.Context, c principal.Caller, raw string) error
}

// FailureLimiter is the count-only limiter auth.device_code_failures (R-AUTH-036, R-AUTH-038): asked before a user code is looked up,
// counted after a wrong one. *kv.Limiter implements it.
type FailureLimiter interface {
	Exceeded(ctx context.Context, bucket string) bool
	Count(ctx context.Context, bucket string)
}

// StartLimiter takes one start of an address's bucket and says whether it may go on, and if not for how long to wait.
type StartLimiter interface {
	Allow(ctx context.Context, bucket string) (ok bool, retryAfter time.Duration)
}

// bucketOf is the bucket of a client address in the limits counted per address: an IPv6 address counts as its /64 (R-AUTH-038).
func bucketOf(addr netip.Addr) string {
	if n := clientnet.Of(addr); n.IsValid() {
		return clientnet.Text(n)
	}
	return addr.String()
}

// admitStart takes a start of the address from auth.flow_starts; a refusal answers 429 with Retry-After.
func (s *Service) admitStart(ctx context.Context, addr netip.Addr) error {
	if s.o.Starts == nil || !addr.IsValid() {
		return nil
	}
	ok, retry := s.o.Starts.Allow(ctx, bucketOf(addr))
	if ok {
		return nil
	}
	if s.o.AuthMetrics != nil {
		s.o.AuthMetrics.RateLimited("flow_starts")
	}
	return errs.E(errs.RateLimited, errs.CodeRateLimited, "Too many command-line logins were started from this address; retry later.",
		errs.WithRetryAfter(retry))
}

// Options configure [New].
type Options struct {
	DB     principal.DB
	Tokens Tokens
	Audit  audit.Recorder
	// UIBaseURL is server.base_url, on which a Terraform login's approval page opens: the host a client logs in to may be a bound
	// host, which holds no session of the person (Q-AUTH-690). Empty (development) opens it on the request's base URL.
	UIBaseURL string
	// Config is auth.cli_login and Clients auth.clients (npm_legacy_login, npm_logout_revokes).
	Config  config.AuthCLILogin
	Clients config.AuthClients
	// Scope validates a scope a device requests (R-AUTH-024), with the rules the token service applies at the approval.
	Scope scope.Options
	// CodeFailures is the limiter auth.device_code_failures; nil counts nothing (a test).
	CodeFailures FailureLimiter
	// Starts is the limiter auth.flow_starts, which a start of npm's web login and a device authorization take per client address
	// (an IPv6 address per /64, R-AUTH-038): the starts write rows without a credential. Nil limits nothing (a test).
	Starts StartLimiter
	// Revocations is the limiter auth.token_revocations, which an npm logout takes per client address as a revocation by value does
	// (R-AUTH-029, R-AUTH-035). Nil limits nothing (a test).
	Revocations StartLimiter
	// AuthMetrics counts a refusal of the user-code limiter in quader_auth_ratelimited_total; nil counts nothing.
	AuthMetrics *principal.Metrics
	// Metrics registers the login's own counters; nil registers nothing.
	Metrics prometheus.Registerer
	// Now overrides the clock, for tests.
	Now func() time.Time
}

// Service is the command-line login.
type Service struct {
	o       Options
	binding Binding
	m       *metrics
}

// New builds the service and registers its metrics.
func New(o Options) (*Service, error) {
	switch {
	case o.DB == nil:
		return nil, errors.New("clilogin: no database")
	case o.Tokens == nil:
		return nil, errors.New("clilogin: no token service")
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	m, err := newMetrics(o.Metrics)
	if err != nil {
		return nil, err
	}
	return &Service{o: o, binding: NewBinding(o.Config.PollBinding), m: m}, nil
}

// Binding is the address binding of npm's poll, for the settings status (R-AUTH-040).
func (s *Service) Binding() Binding { return s.binding }

// Approver is the signed-in user who decides a login: the decision is bound to it (R-AUTH-034 step 2).
type Approver struct {
	// Caller is the actor and source of the audit events.
	Caller principal.Caller
	// ID is the user's principal ID, the owner of the token an approval mints.
	ID string
	// BreakGlass is the local administrator, who holds no tokens and approves nothing (R-AUTH-014).
	BreakGlass bool
	// Finds says whether the address "<projectKey>/<repoKey>" of an npm login names an enabled npm repository this user can see
	// (R-AUTH-034 step 2); one they cannot see is false like a missing one. Nil finds none.
	Finds func(ctx context.Context, registry string) (bool, error)
}

// Record is a login as the approval page reads it (R-AUTH-034 step 2, R-AUTH-036). It carries no secret: neither the poll secret nor
// a hash.
type Record struct {
	ID       string
	Kind     string
	Client   string
	Registry string
	// UserCode is the stored user code of a device login, without its hyphen.
	UserCode string
	// Host is the host npm or Terraform logs in to, with its port when it has one; empty for a device.
	Host          string
	RequestedAddr string
	RequestedUA   string
	Status        string
	DecidedBy     string
	// Scope is the scope the device requested before a decision and the decided one after an approval; nil for none.
	Scope []byte
	// SelfRotatable is what a device requested before a decision and the decided value after an approval.
	SelfRotatable bool
	// TokenTTL is the decided lifetime of an approved login, zero before.
	TokenTTL         time.Duration
	RefusedPolls     int
	LastRefusedAddr  string
	LastRefusedAt    *time.Time
	CreatedAt        time.Time
	ExpiresAt        time.Time
	OfferedTTL       time.Duration
	OfferedTTLCapped bool
}

// Record reads a login by the public ID of its approval page; an unknown or expired one answers 404.
func (s *Service) Record(ctx context.Context, publicID string) (Record, error) {
	if publicID == "" || len(publicID) > 64 {
		return Record{}, notFound()
	}
	var rec Record
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).CLILoginByPublicID(ctx, hashOf(publicID))
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound()
		}
		rec = recordOf(rows[0])
		return nil
	})
	if err != nil {
		return Record{}, principal.DBErr("clilogin.record", err)
	}
	rec.OfferedTTL, rec.OfferedTTLCapped, err = s.tokenTTL(ctx)
	return rec, err
}

func recordOf(r q.CLILoginByPublicIDRow) Record {
	rec := Record{
		ID: r.ID, Kind: r.ClientKind, Client: r.ClientName, Registry: r.RepositoryKey, UserCode: r.UserCode, Host: r.LoginHost,
		RequestedAddr: r.RequestedAddr, RequestedUA: r.RequestedUa, Status: r.Status, DecidedBy: r.DecidedByName,
		SelfRotatable: r.TokenSelfRotatable, TokenTTL: time.Duration(r.TokenTtlSecs) * time.Second,
		RefusedPolls: int(r.RefusedPollCount), LastRefusedAddr: r.LastRefusedAddr,
		CreatedAt: r.CreatedAt.Time, ExpiresAt: r.ExpiresAt.Time,
	}
	if r.TokenScope != "" {
		rec.Scope = []byte(r.TokenScope)
	}
	if r.LastRefusedAt.Valid {
		t := r.LastRefusedAt.Time
		rec.LastRefusedAt = &t
	}
	return rec
}

// tokenTTL is the lifetime a login's token gets unless the approver chooses a shorter one: auth.cli_login.token_ttl, capped by the
// effective maximum of a personal access token (R-AUTH-034); capped says the maximum cut it.
func (s *Service) tokenTTL(ctx context.Context) (ttl time.Duration, capped bool, err error) {
	maxTTL, err := s.o.Tokens.PATMaxTTL(ctx)
	if err != nil {
		return 0, false, err
	}
	if s.o.Config.TokenTTL > maxTTL {
		return maxTTL, true, nil
	}
	return s.o.Config.TokenTTL, false, nil
}

// RegistryScope is the scope "only this registry" the approval page offers for npm's login (R-AUTH-034 step 2, Q-AUTH-641): read
// and deploy on the repository the login started at, nothing else.
func RegistryScope(repository string) []byte {
	return scope.Scope{Repositories: []scope.Grant{{Repositories: []string{repository}, Actions: []string{"read", "deploy"}}}}.Marshal()
}

// via is the created_via of the token a login of the kind mints.
func via(kind string) string {
	switch kind {
	case KindNpm:
		return token.ViaNpmWebLogin
	case KindTerraform:
		return token.ViaTerraformLogin
	}
	return token.ViaDeviceLogin
}

func notFound() error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "No command-line login with this address is waiting: it was never started, has expired or was decided and collected.")
}

// parseAddr reads a stored or a request's address; an empty or unreadable one is the zero address.
func parseAddr(s string) netip.Addr {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap()
}

// mint consumes an approved login and creates its token in tx (R-AUTH-034 step 3): the conditional update finds the login approved
// exactly once, so two polls of one approval mint one token. A login that another poll consumed first answers consumed false.
func (s *Service) mint(ctx context.Context, tx meta.Tx, m mintSpec) (token.Created, bool, error) {
	qs := principal.Queries(tx)
	n, err := qs.CLILoginConsume(ctx, m.id)
	if err != nil || n == 0 {
		return token.Created{}, false, err
	}
	deciders, err := qs.CLILoginDecider(ctx, m.decidedBy)
	if err != nil {
		return token.Created{}, false, err
	}
	if len(deciders) == 0 {
		return token.Created{}, false, notFound()
	}
	d := deciders[0]
	secs := m.ttlSecs
	if maxTTL, err := s.o.Tokens.PATMaxTTL(ctx); err != nil {
		return token.Created{}, false, err
	} else if most := int64(maxTTL / time.Second); secs > most || secs < 60 {
		secs = most
	}
	created, err := s.o.Tokens.CreateTx(ctx, tx, token.CreateRequest{
		Caller: principal.Caller{Actor: audit.Actor{Kind: d.Kind, ID: d.ID, Name: d.Name}, Source: m.source},
		Type:   token.TypePAT, OwnerID: d.ID, Scope: m.scope, TTL: token.TTLRequest{Seconds: &secs},
		SelfRotatable: m.selfRotatable, Via: via(m.kind),
	})
	if err != nil {
		return token.Created{}, false, err
	}
	s.m.logins.WithLabelValues(m.kind, "issued").Inc()
	return created, true, nil
}

// mintSpec is what the poll read of an approved login.
type mintSpec struct {
	id, kind, decidedBy string
	scope               []byte
	ttlSecs             int64
	selfRotatable       bool
	source              audit.Source
}

func scopeBytes(s string) []byte {
	if s == "" {
		return nil
	}
	return []byte(s)
}
