package oidc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/secrets"
)

// LoggedOutPath is where every logout ends; the post-logout redirect URI is the
// base URL plus this path (R-AUTH-003, R-AUTH-013). The browser routes that lead
// here live in internal/api/login.
const LoggedOutPath = "/ui/logged-out"

// flowTTL is the lifetime of a login flow, of its flow cookie and of its binding
// cookie (R-AUTH-005).
const flowTTL = 10 * time.Minute

// Limiter is the cluster-wide limiter auth.flow_starts of R-AUTH-038, counted per
// client address (R-ARCH-034); the identity area builds it on the api area's
// cluster limiter. Allow reports whether one more request of the bucket may
// proceed and, if not, when to retry.
type Limiter interface {
	Allow(ctx context.Context, bucket string) (ok bool, retryAfter time.Duration)
}

// Options configure a [Service].
type Options struct {
	DB *postgres.DB
	// Sessions creates and ends the sessions.
	Sessions *session.Store
	// Provisioner is the seam to the identity area: just-in-time users and group
	// sync. Its refusals are the errors of package principal ([refusalReason]).
	Provisioner principal.Provisioner
	// Clients returns the outbound client of a purpose.
	Clients HTTPClients
	Audit   audit.Recorder
	Log     *slog.Logger
	// Metrics are the identity metrics of R-AUTH-041 (attempts and rate-limited
	// requests are families the identity area owns); nil counts nothing.
	Metrics *principal.Metrics
	// BaseURL is server.base_url, from which every URL sent to a provider is
	// derived (R-AUTH-003).
	BaseURL string
	Auth    config.Auth
	// Limiter is auth.flow_starts; nil limits nothing.
	Limiter Limiter
	// CallbackLimiter is auth.flow_callbacks, the callback's own budget per address at the same rate, so a
	// callback never spends the count its start took (R-AUTH-038); nil limits nothing.
	CallbackLimiter Limiter
	// Getenv reads the variable of client_secret_env; nil is os.Getenv.
	Getenv func(string) string
	// KeyRing seals the flow cookies of the browser sign-in (Q-AUTH-611) and the key of the break-glass password
	// fingerprints (Q-AUTH-610); required.
	KeyRing *secrets.KeyRing
	// Now is the clock of the flow cookies' expiry; nil is time.Now.
	Now func() time.Time
}

// Service is the login of one replica that serves the client listener: the
// providers, the flow of the browser login and the break-glass sign-in. It takes
// plain inputs and returns plain outputs or errors; the browser routes that parse
// the request and write cookies, redirects and pages are in internal/api/login.
// A flow's state travels in its sealed cookie and every replica holds the key
// ring, so consecutive requests may reach any replica (R-AUTH-042).
type Service struct {
	o         Options
	log       *slog.Logger
	m         *principal.Metrics
	providers []*Provider // in login-page order
	byID      map[string]*Provider
	bg        *BreakGlass
	flow      *flowSealer

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// CheckBaseURL is the rule of R-AUTH-003 that spans two sections: a provider
// needs server.base_url, and the base URL is https except on a loopback host.
func CheckBaseURL(auth config.Auth, baseURL string) error {
	if len(auth.OIDC.Providers) == 0 {
		return nil
	}
	if baseURL == "" {
		return errors.New("server.base_url is required when auth.oidc.providers is not empty: every redirect URI is derived from it (R-AUTH-003)")
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" {
		return fmt.Errorf("server.base_url %q is not an absolute URL", baseURL)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !config.LoopbackHost(u.Hostname())) {
		return fmt.Errorf("server.base_url %q must be https for OIDC login (http only for a loopback host, R-AUTH-003)", baseURL)
	}
	return nil
}

// New builds the service: every provider (no network call yet) and the
// break-glass account. A configuration error stops the replica.
func New(ctx context.Context, o Options) (*Service, error) {
	if err := CheckBaseURL(o.Auth, o.BaseURL); err != nil {
		return nil, err
	}
	if o.DB == nil || o.Sessions == nil || o.KeyRing == nil {
		return nil, errors.New("oidc: the service needs the database, the session store and the key ring")
	}
	if o.Audit == nil {
		o.Audit = audit.Nop{}
	}
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	log := o.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	flow, err := newFlowSealer(o.KeyRing)
	if err != nil {
		return nil, err
	}
	s := &Service{o: o, log: log.With("component", "login"), m: o.Metrics, byID: map[string]*Provider{}, flow: flow}
	for id, raw := range o.Auth.OIDC.Providers {
		p, err := newProvider(id, raw, o.BaseURL, o.Clients, o.Getenv, s.log)
		if err != nil {
			return nil, err
		}
		if sc := o.Auth.SCIM; sc.Enabled && sc.LoginProvider == id && sc.LinkBy == config.SCIMLinkByExternalIDClaim {
			p.scimClaim = sc.ExternalIDClaim // the SCIM users' pending links are claimed by it (R-AUTH-039)
		}
		s.providers = append(s.providers, p)
		s.byID[id] = p
	}
	sortProviders(s.providers)
	bg, err := newBreakGlass(ctx, s)
	if err != nil {
		return nil, err
	}
	s.bg = bg
	return s, nil
}

// sortProviders puts the providers in login-page order: by order, then by ID
// (Q-AUTH-30).
func sortProviders(ps []*Provider) {
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].cfg.Order != ps[j].cfg.Order {
			return ps[i].cfg.Order < ps[j].cfg.Order
		}
		return ps[i].ID < ps[j].ID
	})
}

// Name implements the composition root's Component.
func (s *Service) Name() string { return "login" }

// Start starts the background loops of a web replica (R-AUTH-042): the
// discovery refresh of every provider and the rotation check of the
// break-glass password file. It returns at once; a provider that cannot be
// reached does not hold start-up or readiness back (R-AUTH-004).
func (s *Service) Start(ctx context.Context) error {
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.cancel = cancel
	for _, p := range s.providers {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			p.run(lctx)
		}()
	}
	if s.bg != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.bg.watch(lctx)
		}()
	}
	return nil
}

// Stop ends the loops.
func (s *Service) Stop(ctx context.Context) error {
	if s.cancel != nil {
		s.cancel()
	}
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Providers returns the providers in login-page order.
func (s *Service) Providers() []*Provider { return slices.Clone(s.providers) }

// Provider returns a provider by ID.
func (s *Service) Provider(id string) (*Provider, bool) {
	p, ok := s.byID[id]
	return p, ok
}

// BreakGlass returns the break-glass account.
func (s *Service) BreakGlass() *BreakGlass { return s.bg }

// WaitDiscovered waits until every provider finished its first discovery
// attempt that succeeded, or ctx ends. Tests use it.
func (s *Service) WaitDiscovered(ctx context.Context) error {
	for _, p := range s.providers {
		if p.document() != nil {
			continue
		}
		select {
		case <-p.refreshed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// LoginOption is one button of the login page (R-AUTH-009). It holds no issuer,
// client ID or error detail.
type LoginOption struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	StartURL    string `json:"startUrl"`
	Available   bool   `json:"available"`
}

// LoginOptions is the response of GET /api/v1/auth/login-options (R-AUTH-009,
// wave 2). AutoRedirect is empty when the page shows buttons.
type LoginOptions struct {
	Providers  []LoginOption `json:"providers"`
	LocalLogin bool          `json:"localLogin"`
	// LocalLoginSecurityKey: the local sign-in needs a security key besides the password (R-AUTH-048), whether or not the form is
	// shown on the page.
	LocalLoginSecurityKey bool   `json:"localLoginSecurityKey"`
	PublicContent         bool   `json:"publicContent"`
	AutoRedirect          string `json:"autoRedirect,omitempty"`
}

// LoginOptions renders the login page's options: providers in configuration
// order (Q-AUTH-30), the local form when the break-glass account is enabled and
// shown, and whether an anonymous visitor reads anything (publicContent, the caller's fact).
func (s *Service) LoginOptions(publicContent bool) LoginOptions {
	out := LoginOptions{Providers: []LoginOption{}, PublicContent: publicContent}
	for _, p := range s.providers {
		out.Providers = append(out.Providers, LoginOption{
			ID: p.ID, DisplayName: p.cfg.DisplayName, StartURL: "/auth/oidc/" + p.ID + "/start", Available: p.document() != nil,
		})
	}
	if len(s.providers) == 1 && s.o.Auth.LoginPage.AutoRedirect {
		out.AutoRedirect = s.providers[0].ID
	}
	out.LocalLogin = s.bg != nil && s.bg.usable() && s.o.Auth.BreakGlass.ShowOnLoginPage
	out.LocalLoginSecurityKey = s.bg != nil && s.bg.usable() && s.bg.keys != nil
	return out
}

// BreakGlassRPID is the relying party ID the local administrator's security keys answer to (R-AUTH-048): the host of
// server.base_url, "" when it names none. The settings status shows it.
func (s *Service) BreakGlassRPID() string { return RPID(s.o.BaseURL) }

// SafeReturnTo is the open-redirect defense of R-AUTH-005: a relative path that
// starts with /ui/, without //, \, a dot segment, a scheme or control
// characters, of at most [MaxReturnTo] bytes; anything else becomes /ui/.
func SafeReturnTo(v string) string {
	const fallback = "/ui/"
	if !strings.HasPrefix(v, "/ui/") || len(v) > MaxReturnTo || strings.Contains(v, "//") || strings.Contains(v, `\`) {
		return fallback
	}
	for _, c := range v {
		if c < 0x20 || c == 0x7f {
			return fallback
		}
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || hasDotSegment(v) {
		return fallback
	}
	return v
}

// hasDotSegment reports whether the text of a redirect before its query holds the segment . or .., in a spelling the redirect or a
// browser resolves. A fragment counts: http.Redirect cleans everything before the first '?' as a path.
func hasDotSegment(v string) bool {
	path, _, _ := strings.Cut(v, "?")
	path = strings.ReplaceAll(strings.ReplaceAll(path, "%2e", "."), "%2E", ".")
	for seg := range strings.SplitSeq(path, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// allow applies auth.flow_starts to the client address the chain resolved
// (R-AUTH-038). Without a limiter every request proceeds.
func (s *Service) allow(ctx context.Context, clientAddr string) error {
	return s.take(ctx, s.o.Limiter, "flow_starts", clientAddr)
}

// allowCallback applies auth.flow_callbacks to the client address before the
// callback's flow lookup (R-AUTH-038).
func (s *Service) allowCallback(ctx context.Context, clientAddr string) error {
	return s.take(ctx, s.o.CallbackLimiter, "flow_callbacks", clientAddr)
}

// take counts one request of the client address in lim, an IPv6 address as its
// /64 (Q-AUTH-90), and answers 429 above it; a nil limiter admits every request.
func (s *Service) take(ctx context.Context, lim Limiter, name, clientAddr string) error {
	if lim == nil {
		return nil
	}
	ok, retry := lim.Allow(ctx, auth.AddressBucket(clientAddr))
	if ok {
		return nil
	}
	s.m.RateLimited(name)
	return errs.E(errs.RateLimited, errs.CodeRateLimited, "Too many login attempts from this address; retry later.", errs.WithRetryAfter(retry))
}

// now is the clock of the flow cookies.
func (s *Service) now() time.Time {
	if s.o.Now != nil {
		return s.o.Now()
	}
	return time.Now()
}
