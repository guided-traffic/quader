package app

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"sync"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/scim"
)

// TokenScopeOptions are the cross-area checks of token scope validation
// (R-AUTH-024): the actions and system capabilities of the authorization area,
// its validators for the three pattern dimensions, and the configured endpoint
// names. The administration commands that mint tokens use them too.
func TokenScopeOptions(cfg *config.Config) scope.Options {
	items := map[string]bool{}
	for _, c := range authz.Capabilities() {
		items[string(c)] = true
	}
	acts := map[string]bool{}
	for _, a := range authz.Actions() {
		acts[string(a)] = true
	}
	endpoints := map[string]bool{}
	accepts := map[string][]string{}
	for _, e := range cfg.Server.ResolveEndpoints() {
		endpoints[e.Name] = true
		accepts[e.Name] = e.TokenTypes
	}
	return scope.Options{
		Action:          func(s string) bool { return acts[s] },
		SystemItem:      func(s string) bool { return items[s] },
		Endpoint:        func(n string) bool { return endpoints[n] },
		EndpointAccepts: func(n, tokenType string) bool { return slices.Contains(accepts[n], tokenType) },
		Pattern: func(dimension, p string) error {
			switch dimension {
			case "repositories":
				return authz.ValidateSelector(p)
			case "packages":
				return authz.ValidatePackagePattern(p)
			default:
				return authz.ValidatePathPattern(p)
			}
		},
	}
}

// wireIdentity is the identity area: the principal store, the settings store,
// the token service, the provisioner and the manager, on the metrics the session
// store and the login count into as well (R-AUTH-041). The authentication stage
// is the auth area, which also needs the sessions and the limiters of a
// replica with a client listener.
func (a *App) wireIdentity(ctx context.Context, in infra) (identityArea, error) {
	cfg := a.cfg.Auth
	metrics, err := principal.NewMetrics(a.tele.metrics.Registry())
	if err != nil {
		return identityArea{}, err
	}
	gate := principal.Gate{Fresh: in.changes, Bound: cfg.RevocationBound, Metrics: metrics}

	principals := principal.NewStore(principal.StoreOptions{DB: in.db, Cache: in.caches, Gate: gate, SafetyTTL: cfg.Tokens.CacheTTL})
	settings := token.NewSettingsStore(token.SettingsOptions{
		DB: in.db, Notifier: in.changes, Recorder: in.rec, Cache: in.caches, Gate: gate, Tokens: cfg.Tokens,
	})
	recent, err := kv.NewTokenSeen(in.vk, cfg.RateLimit.RecentTokenWindow)
	if err != nil {
		return identityArea{}, err
	}
	tokens := token.NewService(token.ServiceOptions{
		DB: in.db, Notifier: in.changes, Recorder: in.rec, Principals: principals, Settings: settings, Cache: in.caches, Gate: gate,
		Tokens: cfg.Tokens, Recent: recent, Metrics: metrics, Log: a.log.With("component", "tokens"),
		Scope: TokenScopeOptions(a.cfg),
	})
	breakGlass := cfg.BreakGlass.Username // reserved: no OIDC login and no user can take the name (R-AUTH-007)
	manager := principal.NewManager(principal.ManagerOptions{
		DB: in.db, Notifier: in.changes, Recorder: in.rec, BreakGlassName: breakGlass, Authz: authz.NewPrincipalHook(in.changes),
	})
	provisioner := principal.NewProvisioner(principal.ProvisionerOptions{
		DB: in.db, Notifier: in.changes, Recorder: in.rec, BreakGlassName: breakGlass, Metrics: metrics, Authz: authz.NewPrincipalHook(in.changes),
	})
	if err := a.startComponent(ctx, &lastUsedComponent{tokens: tokens}); err != nil {
		return identityArea{}, err
	}
	if err := a.startRemovedProviders(ctx, in); err != nil {
		return identityArea{}, err
	}
	links := newFileLinks(in, recent)
	if err := a.startComponent(ctx, &linkUsesComponent{links: links}); err != nil {
		return identityArea{}, err
	}
	a.tokenSvc.set(tokens)
	a.principals.set(manager)
	scimSvc, err := scim.New(scim.OptionsFrom(cfg, manager, a.tele.metrics.Registry()))
	if err != nil {
		return identityArea{}, err
	}
	return identityArea{
		metrics: metrics, principals: principals, manager: manager, provisioner: provisioner, tokens: tokens, settings: settings,
		recent: recent, links: links, scim: scimSvc,
	}, nil
}

// repositoryAccountsHook ends the service accounts of a repository in the transaction that removes the repository's row
// (R-AUTH-046): their tokens are revoked, serviceaccount.deleted is recorded and every replica's caches learn it before the
// row's removal deletes the accounts and their principals (ON DELETE CASCADE and the trigger of 00080). The repository area
// runs it among its delete hooks; it builds on the same stores as the identity area's manager.
func repositoryAccountsHook(in infra) repository.Hooks {
	return accountsHook{m: principal.NewManager(principal.ManagerOptions{
		DB: in.db, Notifier: in.changes, Recorder: in.rec, Authz: authz.NewPrincipalHook(in.changes),
	})}
}

type accountsHook struct{ m *principal.Manager }

var _ repository.MarkHooks = accountsHook{}

// OnUpdated implements [repository.Hooks]: an update changes no account.
func (accountsHook) OnUpdated(context.Context, meta.Tx, repository.Caller, repository.Repository, repository.Repository) error {
	return nil
}

// OnMarkedDeleting implements [repository.MarkHooks]: the tokens of the repository's accounts stop authenticating when the
// repository is marked deleting, not when the deletion job removes the row (R-AUTH-046).
func (h accountsHook) OnMarkedDeleting(ctx context.Context, tx meta.Tx, c repository.Caller, r repository.Repository) error {
	id, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil {
		return fmt.Errorf("identity: the repository id %q is no number: %w", r.ID, err)
	}
	return h.m.RevokeRepositoryAccountsTx(ctx, tx, principal.Caller{Actor: c.Actor, Source: c.Source}, id)
}

// OnDelete implements [repository.Hooks].
func (h accountsHook) OnDelete(ctx context.Context, tx meta.Tx, c repository.Caller, r repository.Repository) error {
	id, err := strconv.ParseInt(r.ID, 10, 64)
	if err != nil {
		return fmt.Errorf("identity: the repository id %q is no number: %w", r.ID, err)
	}
	return h.m.EndRepositoryAccountsTx(ctx, tx, principal.Caller{Actor: c.Actor, Source: c.Source}, id)
}

// lastUsedComponent owns the flush loop of the token last-used buffer
// (R-AUTH-031). The loop lives until Stop, not until the context of the start-up
// ends, because the first act of a shutdown ends that context while requests are
// still being served; Flush writes what is left after the last request
// (R-ARCH-024 step 6).
type lastUsedComponent struct {
	tokens *token.Service

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

var (
	_ Component = (*lastUsedComponent)(nil)
	_ Flusher   = (*lastUsedComponent)(nil)
)

func (c *lastUsedComponent) Name() string { return "token-last-used" }

func (c *lastUsedComponent) Start(context.Context) error {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.mu.Lock()
	c.cancel, c.done = cancel, done
	c.mu.Unlock()
	go func() {
		defer close(done)
		c.tokens.RunLastUsed(ctx)
	}()
	return nil
}

func (c *lastUsedComponent) Stop(ctx context.Context) error {
	c.mu.Lock()
	cancel, done := c.cancel, c.done
	c.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

// Flush is the flush of the shutdown (R-ARCH-024 step 6): it ends the loop and
// waits for the batch the loop may be writing, then writes what is left, so a
// slow periodic flush neither loses its batch nor races the final one. The
// shutdown calls Flush before Stop, and Stop may be called again.
func (c *lastUsedComponent) Flush(ctx context.Context) error {
	if err := c.Stop(ctx); err != nil {
		return err
	}
	return c.tokens.FlushLastUsed(ctx)
}

// Sync is Flush for a running replica (App.Flush).
func (c *lastUsedComponent) Sync(ctx context.Context) error { return c.tokens.FlushLastUsed(ctx) }

// wireAuth is the auth area: the authentication stage of the client listeners'
// chains, on the stores of the identity area, the session store and the
// cluster-wide failure throttle (R-AUTH-001, R-AUTH-038).
//
// The session store is an optional input of the step (withOptional, Q-ARCH-300): a role
// that enables the sessions area (api, web, all) gets the stage with the session
// credential; the role packages does not enable it, gets the zero value, and builds a
// stage over tokens only, which ignores a session cookie as absent (R-EP-010 rule 1,
// auth.Options.Sessions nil). Whether the store must be there is decided by the role's
// areas, not by a nil check: a role that enables the area and gets no store stops the
// start-up.
func (a *App) wireAuth(_ context.Context, id identityArea, lim limitsArea, ss sessionsArea) (authArea, error) {
	ins := []input{given("token service", id.tokens), given("failure limiter", lim.failures)}
	if a.sub.Has(AreaSessions) {
		ins = append(ins, given("session store", ss.store))
	}
	if err := requireInputs(AreaAuth, ins...); err != nil {
		return authArea{}, err
	}
	cfg := a.cfg.Auth
	publicOps, ignoredOps, err := a.publicOperations()
	if err != nil {
		return authArea{}, err
	}
	// A nil *session.Store must not become a non-nil session.Validator.
	var sessions session.Validator
	if ss.store != nil {
		sessions = ss.store
	}
	// The registry tokens of the OCI token service are signed with keys derived from the key ring and the incarnation the
	// postgres area read at start-up (R-OCI-005, R-ARCH-021, Q-OCI-282). A replica always has its ring (wireKeys stops the
	// start-up without one); an area built alone in a test has none, and its stage refuses every registry token.
	var signer *registrytoken.Signer
	if ring := part[keysArea](a.parts).ring; ring != nil {
		incarnation := part[postgresArea](a.parts).facts.Incarnation
		if signer, err = registrytoken.NewSigner(ring, incarnation, a.cfg.OCI.TokenLifetime); err != nil {
			return authArea{}, err
		}
		// The scan listener verifies the worker's scan tokens, which live as long as the scanner's pull may take (R-OCI-037), and its
		// blob tokens, which live as long as the malware scanner's work on one blob may take (R-MAL-006).
		if signer, err = signer.ForScans(a.cfg.Vulnerabilities.Images.PullTimeout, a.imageTool()); err != nil {
			return authArea{}, err
		}
		if signer, err = signer.ForBlobs(blobTokenLifetime(a.cfg.Malware)); err != nil {
			return authArea{}, err
		}
	}
	opts := auth.Options{
		Tokens: id.tokens, Sessions: sessions, Principals: id.principals, Limiter: lim.failures,
		ExemptCIDRs: cfg.RateLimit.ExemptPrefixes(), ClientAddr: clientAddr, Page: pageOf, BasicEnabled: cfg.Clients.Basic.Enabled,
		APIKeyHeader: cfg.Clients.NuGetAPIKeyHeader,
		// The token service validates and records the last use; it is checked above.
		Uses:    id.tokens,
		Metrics: id.metrics, Log: a.log.With("component", "auth"),
		// The scope of a route's challenge below /v2/ is the endpoint's enforcement point's (wire_registry.go).
		Registry: signer, RegistryRealm: registryRealm, RegistryScope: a.registryScope, SignedOrigin: signedOrigin,
		// A link to one stored file is the credential of its route's path (storage.md R-STOR-113).
		Links: linkResolver{links: id.links},
		// The grant of a download URL is checked against the host of the request's response base URL (R-EP-021).
		GrantHost: grantHost,
		// A Bastion's token on an ordinary route is a sign on its registration (wire_bastion.go, R-BAS-9350).
		BastionToken: a.bastionTokenPresented,
	}
	grants, err := a.downloadGrants()
	if err != nil {
		return authArea{}, err
	}
	// A nil signer must not become a non-nil verifier: a stage without one refuses every grant.
	if grants != nil {
		opts.Grants = grants
	}
	uploadGrants, err := a.uploadGrants()
	if err != nil {
		return authArea{}, err
	}
	if uploadGrants != nil {
		opts.UploadGrants = uploadGrants
	}
	stage := auth.New(opts)
	return authArea{stage: stage, publicOps: publicOps, ignoredOps: ignoredOps, registry: signer}, nil
}

// credentialRules are the rules the authentication stage applies on an endpoint (R-EP-010): the endpoint's own and the
// answers of the router and the dispatcher it asks. The chain's stage and the token service of the registry
// (auth.Stage.AuthenticateTokenRequest, wired with the mount of /v2/) take the same rules.
func (a *App) credentialRules(rt *endpointRuntime) auth.EndpointRules {
	rules := endpointRules(rt)
	rules.PublicRoute = a.publicRoute(rt)
	rules.CredentialsIgnored = a.credentialsIgnoredRoute(rt)
	// A route of a family this process does not serve is not always open: it is decided like an unknown path (Q-ARCH-302).
	rules.Served = func(r *http.Request) bool { return rt.ep.ServesRequest(r.URL.Path) }
	rules.APIKeyRoute = a.apiKeyRoute()
	rules.SchemeRoute = a.schemeRoute()
	rules.HubTokenSpellingRoute = a.hubTokenSpellingRoute()
	rules.DownloadGrantRoute = a.downloadGrantRoute()
	rules.XetTokenRoute = a.xetTokenRoute()
	rules.UploadGrantRoute = a.uploadGrantRoute()
	rules.QueryCredentialRefused = a.queryCredentialRefused()
	rules.Refused = a.credentialRefused(rt)
	if isScanListener(rt) {
		rules.MalwareScanner = a.malwareScannerPeer()   // the blob route admits the malware scanner's name (Q-MAL-61)
		rules.MalwareDatabase = a.malwareDatabasePeer() // the database routes the malware scanner's and the updater's (R-MAL-032)
		rules.TrivyDatabase = a.trivyDatabasePeer()     // the image scanning's database routes the image scanner's (R-VULN-049)
		rules.ScannerKind = a.scannerKindOf()           // the route of the scanner replicas admits a kind of scanner (R-OPS-048)
	}
	return rules
}

// registryRealm is the realm and the service of the registry's challenge for a request (R-OCI-004 step 1): the token
// service under the request's response base URL, which the chain resolved from the endpoint and the host (R-EP-003).
func registryRealm(r *http.Request) (realm, service string) {
	return registrytoken.Realm(httpserver.InfoFrom(r.Context()).BaseURL)
}

// signedOrigin is the origin Ollama's signed token request is verified over (R-AUTH-050 step 3): the base URL registryRealm names,
// while it comes from the configuration. Without server.base_url it follows the request's Host header, which its sender chooses.
func signedOrigin(r *http.Request) (origin string, ok bool) {
	info := httpserver.InfoFrom(r.Context())
	return info.BaseURL, info.BaseURL != "" && info.BaseURLSource == "config"
}

// wireShell is the shell area: the same stage over an empty token store, so the
// HTTP shell of the tests has one authentication code path.
func (a *App) wireShell(context.Context) (shellArea, error) {
	publicOps, ignoredOps, err := a.publicOperations()
	if err != nil {
		return shellArea{}, err
	}
	stage := auth.New(auth.Options{
		Tokens: emptyTokens{}, BasicEnabled: a.cfg.Auth.Clients.Basic.Enabled, ClientAddr: clientAddr, Log: a.log,
		APIKeyHeader: a.cfg.Auth.Clients.NuGetAPIKeyHeader,
	})
	return shellArea{auth: authArea{stage: stage, publicOps: publicOps, ignoredOps: ignoredOps}}, nil
}

// publicOperations lists the patterns of the management API operations whose declaration is public, or public by a switch, and of
// those among them that ignore credentials (x-quader-credentials: ignored, R-API-087).
func (a *App) publicOperations() (public, ignored map[string]bool, err error) {
	doc, err := a.apiDocument()
	if err != nil {
		return nil, nil, err
	}
	public, ignored = map[string]bool{}, map[string]bool{}
	for pattern, op := range doc.Operations() {
		if op.Requirement.Public || op.Requirement.PublicSwitch != "" {
			public[pattern] = true
		}
		if op.CredentialsIgnored {
			ignored[pattern] = true
		}
	}
	return public, ignored, nil
}

// authStage is the authentication stage of this replica: the auth area's, or the
// shell's.
func (a *App) authStage() authArea {
	if au := part[authArea](a.parts); au.stage != nil {
		return au
	}
	return part[shellArea](a.parts).auth
}

// pageOf is a page of the web interface on the origin that serves it for the request's endpoint (Q-EP-111), which the authentication
// stage's refusals name (R-AUTH-021, R-AUTH-049).
func pageOf(r *http.Request, route string) string {
	return httpserver.InfoFrom(r.Context()).Page(route)
}

// clientAddr is the client address after the trusted-proxy rule, resolved by the
// chain before the authentication stage (R-ARCH-005 step 5).
func clientAddr(r *http.Request) netip.Addr { return httpserver.InfoFrom(r.Context()).Client }

// publicRoute tells the stage which requests match a management API operation
// that is declared public.
func (a *App) publicRoute(rt *endpointRuntime) func(*http.Request) bool {
	return func(r *http.Request) bool {
		if rt.router == nil {
			return false
		}
		return a.authStage().publicOps[rt.router.Pattern(r)]
	}
}

// credentialsIgnoredRoute tells the stage which requests reach an operation that answers every caller as the anonymous one: a status
// badge (R-API-087) or the browser's start of terraform login (R-AUTH-036), by the router's own match as for the public operations, and a format route that declares a constant answer
// (Q-ARCH-1500, Q-REPO-723), by the dispatcher's own match as for the API-key header. A replica without the format host serves no
// format route.
func (a *App) credentialsIgnoredRoute(rt *endpointRuntime) func(*http.Request) bool {
	disp := part[formatHostArea](a.parts).disp
	return func(r *http.Request) bool {
		if disp != nil && disp.ConstantRoute(r) {
			return true
		}
		if rt.router == nil {
			return false
		}
		return a.authStage().ignoredOps[rt.router.Pattern(r)]
	}
}

// queryCredentialRefused tells the stage which requests carry, in their query below a format's prefix, the parameter in which that
// format's clients have carried a credential (formats.Descriptor.QueryCredential, formats/vsx.md Q-VSX-112): the dispatcher's reading of
// the request line. A request a Bastion forwards is left out: a replica of a Bastion refuses api/version of a VS Code extension repository
// before its first handshake and where the default endpoint admits no request without a credential (R-BAS-019), so ovsx behind it can add
// its token to the query beside the header, and the forward is decided by the header (H-4685). A replica without the format host serves no format
// route, so no request is one.
func (a *App) queryCredentialRefused() func(*http.Request) bool {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	return func(r *http.Request) bool {
		if _, forwarded := bastionmain.RecognitionFrom(r.Context()); forwarded {
			return false
		}
		return disp.QueryCredentialRefused(r)
	}
}

// apiKeyRoute tells the stage which requests reach a format route that declares
// the API-key header (R-AUTH-001 item 1, Q-AUTH-186): the dispatcher's own match,
// asked before the dispatcher runs. A replica without the format host (the shell
// profile) serves no format route, so no request is one.
func (a *App) apiKeyRoute() func(*http.Request) bool {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	return disp.APIKeyRoute
}

// schemeRoute tells the stage which authorization scheme the format route a request reaches declares (R-AUTH-001, ADR-693): the
// dispatcher's own match, as for the API-key header. The stage links no format code, so the scheme is mapped here; a value it does not
// name is none, which fails closed.
func (a *App) schemeRoute() func(*http.Request) auth.Scheme {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	return func(r *http.Request) auth.Scheme {
		switch disp.AuthSchemeRoute(r) {
		case formats.AuthSchemeToken:
			return auth.SchemeToken
		case formats.AuthSchemeBare:
			return auth.SchemeBare
		}
		return auth.SchemeNone
	}
}

// hubTokenSpellingRoute tells the stage which requests reach a format route that reads a token in the Hugging Face Hub's spelling
// (R-HF-009, ADR-368): the dispatcher's own match, as for the API-key header.
func (a *App) hubTokenSpellingRoute() func(*http.Request) bool {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	return disp.HubTokenSpellingRoute
}

// emptyTokens is the token store of a replica without a database: no token is
// known.
type emptyTokens struct{}

func (emptyTokens) Validate(context.Context, string) (token.Info, error) {
	return token.Info{}, token.ErrUnknown
}

// registerIdentityJobs registers the kinds and tasks of the identity area
// (R-AUTH-043): token-cleanup, token-expiry-notice and user-dormancy (R-AUTH-021).
// All are maintenance queue jobs, exclusive per task; the handlers find the token
// service and the identity manager at run time, because the kinds are registered
// before the components are wired. The schedule of maintenance.tasks wins over the
// fallback here.
func (a *App) registerIdentityJobs(r *jobs.Registry) {
	users := a.cfg.Auth.Users
	dormancy := a.principals.handler("identity manager", func(ctx context.Context, m *principal.Manager, run *jobs.Run) error {
		res, err := m.RunDormancy(ctx, users.DormancyPeriod, users.DormancyWarning)
		if err == nil {
			err = run.SetResult(res)
		}
		return err
	})
	r.RegisterKind(principal.TaskUserDormancy, jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3, Handler: dormancy})
	spec := jobs.TaskSpec{Schedule: principal.DefaultDormancySchedule}
	if c, ok := a.cfg.Maintenance.Tasks[principal.TaskUserDormancy]; ok && c.Schedule != "" {
		spec.Schedule, spec.Disabled = c.Schedule, !c.Enabled
	}
	r.RegisterTask(principal.TaskUserDormancy, spec)

	run := func(fn func(context.Context, *token.Service) (any, error)) jobs.Handler {
		return a.tokenSvc.handler("token service", func(ctx context.Context, svc *token.Service, run *jobs.Run) error {
			res, err := fn(ctx, svc)
			if err == nil {
				err = run.SetResult(res)
			}
			return err
		})
	}
	tasks := []struct {
		name, schedule string
		fn             func(context.Context, *token.Service) (any, error)
	}{
		{token.TaskCleanup, token.DefaultCleanupSchedule, func(ctx context.Context, s *token.Service) (any, error) {
			n, err := s.Cleanup(ctx)
			return map[string]int64{"deleted": n}, err
		}},
		{token.TaskExpiryNotice, token.DefaultExpiryNoticeSchedule, func(ctx context.Context, s *token.Service) (any, error) {
			n, err := s.NoticeExpiring(ctx)
			return map[string]int{"notified": n}, err
		}},
	}
	for _, t := range tasks {
		r.RegisterKind(t.name, jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3, Handler: run(t.fn)})
		spec := jobs.TaskSpec{Schedule: t.schedule}
		if c, ok := a.cfg.Maintenance.Tasks[t.name]; ok && c.Schedule != "" {
			spec.Schedule, spec.Disabled = c.Schedule, !c.Enabled
		}
		r.RegisterTask(t.name, spec)
	}
}

// authServices hands the identity and login components to the management API
// (internal/api/v1). A component a replica does not have stays nil, and the
// operations that need it answer 503 unavailable.
func (a *App) authServices() v1.AuthServices {
	id, ss, lg, lim := part[identityArea](a.parts), part[sessionsArea](a.parts), part[loginArea](a.parts), part[limitsArea](a.parts)
	svc := v1.AuthServices{
		Manager: id.manager, Tokens: id.tokens, Settings: id.settings, SCIM: id.scim, Config: a.cfg.Auth, PublicContent: a.publicContent,
		EndpointConfigured: TokenScopeOptions(a.cfg).Endpoint,
	}
	// A nil *session.Store or *oidc.Service must not become a non-nil interface.
	if ss.store != nil {
		svc.Sessions = ss.store
	}
	if lg.service != nil {
		svc.Login = lg.service
	}
	svc.Accounts = lg.accounts
	// The device grant and the approval of command-line logins (R-AUTH-034, R-AUTH-036, wire_clilogin.go).
	svc.CLILogin = a.cliLoginService()
	svc.TrustedProxies = len(a.cfg.Server.TrustedProxies) > 0
	if lim.tokenRevocations != nil {
		svc.TokenRevocations = takeLimiter{lim.tokenRevocations}
	}
	return svc
}

// authenticate returns the authentication stage of an endpoint's chain: the
// stage of the auth area (or the shell's) behind the conversion to
// caller.Principal. The chain is built after every step has run, so the stage
// is there.
func (a *App) authenticate(rt *endpointRuntime) func(*http.Request) (caller.Principal, error) {
	stage := a.credentialStage(rt)
	return v1.BastionRouteAuth(func(r *http.Request) (caller.Principal, error) {
		p, err := stage(r)
		if err == nil {
			recordPrincipal(r, p)
		}
		return p, err
	}, recordPrincipal)
}

// credentialStage is the authentication stage of an endpoint as a function of the request: the stage of the
// auth area behind the conversion to caller.Principal. It records nothing in the request log: the chain's
// authentication (authenticate) does, and the check of the Bastion interface runs a caller's credential through
// it on behalf of the registration, whose request the log line stays (R-BAS-008, R-BAS-011, Q-BAS-119).
func (a *App) credentialStage(rt *endpointRuntime) func(*http.Request) (caller.Principal, error) {
	rules := a.credentialRules(rt)
	// A Bastion's forward is offered no login (hostLogins.CodeLogin, R-BAS-003), so a refused token stays a 401 there.
	forwarded := rules
	forwarded.CodeLogin = false
	stage := a.authStage().stage
	return withMinEpoch(func(r *http.Request) (caller.Principal, error) {
		ep := rules
		if _, ok := bastionmain.RecognitionFrom(r.Context()); ok {
			ep = forwarded
		}
		res, err := stage.Authenticate(r, ep)
		if err != nil {
			return caller.Principal{}, err
		}
		return principalFromResult(res), nil
	})
}
