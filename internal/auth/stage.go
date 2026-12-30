package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/downloadgrant"
	"github.com/guided-traffic/quader/internal/auth/ollamakey"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// SessionCookie is the name of the UI session cookie (Q-AUTH-2).
const SessionCookie = "__Host-qdr_session"

// failureWindow is the window of the failed-credential limiter: one minute
// (R-AUTH-038). A throttled answer carries it as Retry-After.
const failureWindow = time.Minute

// TokenValidator is what the stage needs of the token package: the contract
// validator, and the form that takes the request's throttle and source. A
// validator that only implements [token.Validator] is called without a throttle.
type TokenValidator interface {
	token.Validator
	Check(ctx context.Context, raw string, req token.Request) (token.Info, error)
}

// HashValidator is what the stage needs of the token package to verify a registry token (R-OCI-005): the state of the
// quader token it names by the SHA-256 of its secret, from the token cache under the freshness gate (R-AUTH-023).
// *token.Service implements it. A validator without it refuses every registry token as unknown.
type HashValidator interface {
	CheckSecretHash(ctx context.Context, hash [32]byte, typ token.Type, req token.Request) (token.Info, error)
}

// UseNoter records that a token authenticated a request (R-AUTH-031). The stage
// calls it only when the whole authentication succeeded.
type UseNoter interface {
	NoteUse(tokenID, clientAddr string)
}

// Options configure [New].
type Options struct {
	// Tokens validates Bearer, Basic and API-key credentials.
	Tokens token.Validator
	// Uses records the last use of a token once the whole authentication has
	// succeeded (R-AUTH-031). It is an explicit input and not found on Tokens, so
	// a validator that wraps the token service cannot silently stop the recording;
	// nil records nothing (a replica without a database).
	Uses UseNoter
	// Sessions resolves the session cookie; nil means the replica has no
	// sessions and a cookie is ignored (login area absent).
	Sessions session.Validator
	// Principals resolves the groups of the authenticated principal at request
	// time (R-AUTHZ-002).
	Principals principal.Store
	// Limiter is the failed-credential limiter; nil disables the throttle.
	Limiter FailureLimiter
	// ExemptCIDRs are auth.rate_limit.exempt_cidrs: never throttled.
	ExemptCIDRs []netip.Prefix
	// ClientAddr returns the client address after the trusted-proxy rule
	// (httpserver.RequestInfo.Client); nil disables the throttle.
	ClientAddr func(*http.Request) netip.Addr
	// Page returns the address of a page of the web interface for the request, route below a locale ("" the start page), on the
	// origin that serves it (httpserver.RequestInfo.Page, endpoints.md Q-EP-111): the sign-in the refusal of a dormant user's token
	// names (R-AUTH-021) and the page an unknown Ollama key is added on (R-AUTH-049); nil names none.
	Page func(r *http.Request, route string) string
	// BasicEnabled is auth.clients.basic.enabled.
	BasicEnabled bool
	// APIKeyHeader is auth.clients.nuget_api_key_header: the stage examines
	// [HeaderAPIKey] on the routes of [EndpointRules.APIKeyRoute]. Off, the header
	// is never read and only Authorization applies there (R-AUTH-033).
	APIKeyHeader bool
	// BastionToken is told of every well-formed Bastion token presented as a credential (R-BAS-9350). It must not wait: the stage answers
	// the request as it answers any unknown token, whatever the token is. Nil tells nobody.
	BastionToken func(r *http.Request, raw string)
	// Registry verifies the registry tokens of the OCI token service (R-OCI-005): a Bearer value with the prefix qdr_rgt_
	// on a route below /v2/ is one. Nil refuses every registry token as a malformed credential.
	Registry *registrytoken.Signer
	// RegistryRealm names the realm and the service of the challenge below /v2/ for a request (R-OCI-004 step 1): the
	// token service under the request's response base URL (R-EP-003). Nil answers the plain Bearer challenge of R-AUTH-002.
	RegistryRealm func(*http.Request) (realm, service string)
	// SignedOrigin is the configured origin (scheme, host and port) a request was made to, over which Ollama's signed token request is
	// verified (R-AUTH-050 step 3); ok is false where the configuration names none. Nil verifies no signed request.
	SignedOrigin func(*http.Request) (origin string, ok bool)
	// RegistryScope names the scope entry of the challenge of a request below /v2/ (R-OCI-004 step 1): the action the
	// request's route needs on its image name, "" for a route that names none. The registry root learns it from the
	// dispatcher's match of the request, as APIKeyRoute does; nil adds no scope.
	RegistryScope func(*http.Request) string
	// Links resolves the link of a request on the link route (storage.md R-STOR-113); nil opens no link.
	Links LinkResolver
	// Grants verifies the download grant in a request's query (endpoints.md R-EP-021); nil refuses every grant.
	Grants GrantVerifier
	// UploadGrants verifies the upload grant in the query of a request on a route that declares it (ADR-486); nil refuses every
	// upload grant.
	UploadGrants GrantVerifier
	// GrantHost is the host name a grant of the request is checked against: the host of the request's response base URL, which
	// the URLs a format hands out are built on (R-EP-003). Nil is the request's own Host header without its port.
	GrantHost func(*http.Request) string
	Metrics   *principal.Metrics
	Log       *slog.Logger
	// Now is the clock a registry token's expiry is checked against; nil is time.Now.
	Now func() time.Time
}

// Stage is the authentication stage (R-AUTH-001, R-AUTH-002): it selects the one
// credential of a request in the order of R-AUTH-001, validates it, applies the
// rules of the endpoint, and yields the principal, the anonymous principal or a
// rejection. A credential that is present but invalid is a rejection; it never
// falls through to a lower source or to anonymous, but at the start of a login
// that replaces it ([replacingLogin]).
type Stage struct {
	o   Options
	log *slog.Logger
}

var _ Authenticator = (*Stage)(nil)

// New creates the stage.
func New(o Options) *Stage {
	l := o.Log
	if l == nil {
		l = slog.New(slog.DiscardHandler)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Stage{o: o, log: l}
}

// Authenticate implements [Authenticator].
func (s *Stage) Authenticate(r *http.Request, ep EndpointRules) (Result, error) {
	if ep.ScanOnly {
		return s.byScanToken(r, ep)
	}
	p, raw := rulePaths(r, ep)
	if p != "" && ep.Anonymous && ep.QueryCredentialRefused != nil && ep.QueryCredentialRefused(r) {
		// A credential in the query (ovsx's ?token=, Q-VSX-112) is refused before anything is read: the 401 of a missing credential,
		// whatever the header holds, so it never authenticates and a client that sends one fails where its user sees it. Only where the
		// endpoint admits anonymous requests: on a closed one the constant answer that tells ovsx to use the header is a 401 too
		// (Q-REPO-724), so ovsx adds the parameter there whatever it is told, and the request is decided by its header (H-4685).
		return s.fail(MethodNone, "query_credential", s.unauthenticated(r, p, errs.CodeCredentialsRequired,
			"A credential in the query of the address is not accepted: send it in the Authorization header.", false))
	}
	if isExchangeRoute(r.Method, raw) || raw == registrytoken.TokenPath {
		// The ID token in the Authorization header of an exchange is not a
		// credential for this stage (R-AUTH-001). Neither is the credential of a
		// token request of the registry: the token service presents it to
		// [Stage.AuthenticateTokenRequest] itself, from the header or from the form
		// of the OAuth 2.0 request (R-OCI-004).
		return anonymousResult(), nil
	}
	if p != "" && isLinkRoute(raw) {
		// The link route's credential is the link in its path and nothing else (R-STOR-113).
		return s.byLink(r, ep, raw)
	}
	if p != "" && ep.CredentialsIgnored != nil && ep.CredentialsIgnored(r) {
		// An operation that answers every caller as the anonymous one (R-API-087): its credentials are not read, so they are not
		// checked either; the endpoint's anonymous switch decides it as for a request without any.
		return s.noCredential(r, p, raw, ep)
	}
	if p != "" && ownCredential(r.Method, raw) {
		// A step of npm's login carries its credential itself, in its body or its path, so the token line the client keeps for the
		// registry decides nothing: a login replaces one that no longer authenticates (R-AUTH-034, R-AUTH-035).
		return s.loginStep(r, p, raw, ep)
	}
	route := routeAnswer{ask: ep.APIKeyRoute, r: r}
	if raw, ok := s.apiKey(r, &route); ok {
		return s.byToken(r, p, ep, raw, MethodAPIKey, "")
	}
	scheme := schemeAnswer{ask: ep.SchemeRoute, r: r}
	if secret, method, user, present := credentialHeader(r, &scheme); present {
		res, err := s.byHeader(r, p, raw, ep, fromHubSpelling(r, ep, secret), method, user)
		if p != "" && errs.KindOf(err) == errs.Unauthenticated && ep.offers(replacingLogin(r.Method, raw)) {
			// The refusal is counted; a login is not stopped by the token it replaces (R-AUTH-036, Q-AUTH-13850).
			return s.noCredential(r, p, raw, ep)
		}
		return res, err
	}
	if downloadgrant.Present(r.URL.RawQuery) {
		// A grant in the query of a request without Authorization (R-EP-021): the credential on a route that declares it, a 401
		// everywhere else, never a fall-through to the cookie or to anonymous.
		return s.byGrant(r, p, ep)
	}
	if ep.AcceptsSession && s.o.Sessions != nil && sessionAllowed(r.Method, p) {
		// The cookie is never a credential on an API-key route, whatever the
		// method (R-NUGET-012, Q-AUTH-187).
		if c, err := r.Cookie(SessionCookie); err == nil && c.Value != "" && !route.is() {
			return s.bySession(r, p, c.Value)
		}
	}
	if ep.ClientCertificates {
		// R-AUTH-001 item 4: a request without a token on an endpoint that takes the certificate its listener verified as a credential
		// (R-EP-010 item 5). The listener requires a verified chain, so a request here without one is no certificate subject.
		if res, ok := byClientCertificate(r); ok {
			s.o.Metrics.Attempt(string(MethodClientCertificate), "success", "")
			return res, nil
		}
	}
	return s.noCredential(r, p, raw, ep)
}

// byHeader authenticates the credential of the Authorization header: a registry token on the routes that take one, a Quader token
// everywhere else. path and raw are the readings of [rulePaths].
func (s *Stage) byHeader(r *http.Request, path, raw string, ep EndpointRules, secret string, method Method, user string) (Result, error) {
	if method == MethodBearer && registrytoken.Is(secret) {
		// A rule that opens something reads the escaped path too: /v2%2Fx is no registry route.
		if isRegistryPath(path) && isRegistryPath(raw) {
			return s.byRegistryToken(r, path, ep, secret, false)
		}
		if path != "" && ep.XetTokenRoute != nil && ep.XetTokenRoute(r) {
			// A Xet token on a route that declares it (R-HF-029, ADR-486); everywhere else outside /v2/ no Quader token.
			return s.byRegistryToken(r, path, ep, secret, true)
		}
	}
	return s.byToken(r, path, ep, secret, method, user)
}

// rulePaths are the two readings of the request path the stage's path rules take, where the process serves the route
// family of the request on its endpoint ([EndpointRules.Served]), and "" for both where it does not, which no rule
// matches. A request of an unserved family is so decided like an unknown path by every rule at once - the exchange
// routes, the path rule of the session cookie, the routes that are always open, the public operations, the hard limit on
// an unsafe anonymous request to /api/v1 and the challenge - and its answer, before and after authentication, is the one
// of GET /does-not-exist (R-EP-005, Q-ARCH-302, Q-ARCH-306).
//
// path is the unescaped path, the one ServeMux routes by (it unescapes each segment): the rules that limit a request -
// the hard limit of /api/v1, the session cookie's path rule and the challenge - read it, so an escape in the path
// (/api/v%31/…) cannot step around a limit of the family the router sends the request to. raw is the escaped path as
// received: the rules that open a route read it - the always-open routes, the npm login start and the exchange routes,
// whose repository address qname.ParseAddress reads as the dispatcher does (a "%" in a named segment is no address) -
// so an escape never opens a route (R-AUTH-037).
func rulePaths(r *http.Request, ep EndpointRules) (path, raw string) {
	if ep.Served != nil && !ep.Served(r) {
		return "", ""
	}
	return r.URL.Path, r.URL.EscapedPath()
}

// routeAnswer asks [EndpointRules.APIKeyRoute] at most once per request, and only
// when a credential depends on the answer: a well-formed token in the API-key
// header, or a session cookie the path rule would accept. A request with neither,
// which is nearly every request, costs no route match.
type routeAnswer struct {
	ask   func(*http.Request) bool
	r     *http.Request
	asked bool
	yes   bool
}

func (q *routeAnswer) is() bool {
	if !q.asked {
		q.asked = true
		q.yes = q.ask != nil && q.ask(q.r)
	}
	return q.yes
}

// apiKey returns the token of the API-key header (R-AUTH-001 item 1, R-AUTH-033)
// on a route that declares the header. A value that holds no token - the
// placeholder "az" some setups pass where no key is configured - is ignored and
// the Authorization header applies; so is the header on every other route,
// and everywhere while auth.clients.nuget_api_key_header is off. Only the first
// header line is read, as for Authorization.
func (s *Stage) apiKey(r *http.Request, route *routeAnswer) (string, bool) {
	if !s.o.APIKeyHeader {
		return "", false
	}
	raw := apiKeyToken(r.Header.Get(HeaderAPIKey))
	if raw == "" || !route.is() {
		return "", false
	}
	return raw, true
}

// apiKeyToken is the quader token an API-key header value carries: the whole value,
// or its part after the last ':' (the "<user>:<token>" convention of older setup
// templates, whose username is ignored), when that passes the syntax step of
// R-AUTH-023 (prefix, length, alphabet, checksum). A value in Quader's token form
// (either part begins with qdr_) that fails the step is returned as it is, so that
// validation rejects it: a damaged key is never read as a placeholder that lets
// another credential decide (R-AUTH-033). "" when the value carries no token.
func apiKeyToken(v string) string {
	v = strings.TrimSpace(v)
	if _, err := token.Check(v); err == nil {
		return v
	}
	after := ""
	if i := strings.LastIndexByte(v, ':'); i >= 0 {
		after = v[i+1:]
		if _, err := token.Check(after); err == nil {
			return after
		}
	}
	switch {
	case strings.HasPrefix(after, "qdr_"):
		return after
	case strings.HasPrefix(v, "qdr_"):
		return v
	}
	return ""
}

// fromHubSpelling is the Quader token a secret of the Authorization header spells in the Hugging Face Hub's form, hf_qdr<type><rest>
// (R-AUTH-022, ADR-368), on a route that declares that spelling ([EndpointRules.HubTokenSpellingRoute], asked only for a secret in
// that form); every other secret, and that form on every other route, is returned as it is, which the syntax step refuses as no
// Quader token without a lookup.
func fromHubSpelling(r *http.Request, ep EndpointRules, secret string) string {
	if !strings.HasPrefix(secret, token.HubPrefix) || ep.HubTokenSpellingRoute == nil {
		return secret
	}
	raw, ok := token.FromHubSpelling(secret)
	if !ok || !ep.HubTokenSpellingRoute(r) {
		return secret
	}
	return raw
}

// metricMethod is the method label of quader_auth_attempts_total, in the vocabulary
// of the request log (R-OPS-015): the API key is nuget_apikey.
func metricMethod(m Method) string {
	if m == MethodAPIKey {
		return "nuget_apikey"
	}
	return string(m)
}

func anonymousResult() Result {
	return Result{
		Anonymous: true,
		Principal: principal.Principal{ID: principal.AnonymousID, Kind: principal.KindAnonymous, Name: "anonymous", Status: principal.StatusActive},
	}
}

func (s *Stage) fail(method Method, reason string, err error) (Result, error) {
	s.o.Metrics.Attempt(metricMethod(method), "failure", reason)
	return Result{}, err
}

// challenge renders the WWW-Authenticate value of the request (R-AUTH-002) for the
// unescaped path of [rulePaths]. A rejected token adds error="invalid_token" on the management
// API. Basic is offered only to package clients on the package and raw-file routes,
// which answer it with configured credentials, and on the registry's token service, which
// takes the quader token as the Basic password (R-OCI-004 step 3); a browser, recognised by its Fetch
// Metadata headers, would answer it with its native login dialog instead of quader's
// sign-in screen, so it gets the Bearer challenge, as does every other route
// (Q-AUTH-173), a route of a family the process does not serve included (Q-ARCH-306).
// Every other route below /v2/ gets the registry's challenge, which names the token
// service (R-OCI-004 step 1).
func (s *Stage) challenge(r *http.Request, path string, tokenRejected bool) string {
	if isManagementAPI(path) {
		if tokenRejected {
			return `Bearer realm="quader", error="invalid_token"`
		}
		return `Bearer realm="quader"`
	}
	if path == registrytoken.TokenPath {
		if fromBrowser(r) {
			return `Bearer realm="quader"`
		}
		return `Basic realm="quader"`
	}
	if isRegistryPath(path) {
		return s.registryChallenge(r, tokenRejected)
	}
	if (strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/files/")) && !fromBrowser(r) {
		return `Basic realm="quader"`
	}
	return `Bearer realm="quader"`
}

// registryChallenge is the challenge of R-OCI-004 step 1 for a request below /v2/:
// the realm and the service of the request's base URL, the scope its route needs,
// and error="invalid_token" for a rejected credential.
func (s *Stage) registryChallenge(r *http.Request, tokenRejected bool) string {
	if s.o.RegistryRealm == nil {
		return `Bearer realm="quader"`
	}
	realm, service := s.o.RegistryRealm(r)
	var scope, code string
	if s.o.RegistryScope != nil {
		scope = s.o.RegistryScope(r)
	}
	if tokenRejected {
		code = registrytoken.ErrorInvalidToken
	}
	return registrytoken.Challenge(realm, service, scope, code)
}

// isRegistryPath reports whether the unescaped path lies below the registry root
// (R-OCI-001, R-HA-041): /v2 or below /v2/.
func isRegistryPath(p string) bool { return p == "/v2" || strings.HasPrefix(p, "/v2/") }

// fromBrowser reports whether a request carries Fetch Metadata request headers,
// which browsers send and package clients do not.
func fromBrowser(r *http.Request) bool {
	return r.Header.Get("Sec-Fetch-Mode") != "" || r.Header.Get("Sec-Fetch-Dest") != ""
}

// unauthenticated is the 401 of the request whose path rules read path ([rulePaths]).
func (s *Stage) unauthenticated(r *http.Request, path, code, detail string, tokenRejected bool, opts ...errs.Option) error {
	return errs.E(errs.Unauthenticated, code, detail, append([]errs.Option{errs.WithChallenge(s.challenge(r, path, tokenRejected))}, opts...)...)
}

// whoamiPath is the route the UI asks at load who is signed in (R-UI-004).
const whoamiPath = "/api/v1/auth/whoami"

// forgetEndedParam is the query parameter of whoami with which the UI asks, for the person who chose to go on without a session,
// that a refused session cookie be taken away (Q-AUTH-410).
const forgetEndedParam = "forgetEnded"

// endedSessionAnswer is what the 401 session_expired adds on the one request that takes an ended session's cookie away
// (Q-AUTH-410): GET or HEAD of whoami with forgetEnded=true, which the UI sends only once the person has chosen to go on without a
// session, clears __Host-qdr_session and __Host-qdr_csrf with the attributes of the sign-out (R-AUTH-013) and is not stored
// (no-store). Every other request, the whoami of a page's load included, answers session_expired and leaves the cookies alone, so
// a request in flight with an old cookie cannot clear the one a sign-in in another tab has just set (Q-AUTH-177). The answer is
// the same for every cookie the validator refuses - malformed, unknown, ended, revoked, of a disabled user (Q-AUTH-412). p is the
// unescaped path of [rulePaths]: the route the router serves the request on, "" on a process that does not serve /api/v1.
func endedSessionAnswer(r *http.Request, p string) []errs.Option {
	if p != whoamiPath || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return nil
	}
	// Read as the route's parameter binding reads a boolean, so the stage and the API document agree on what asks.
	if forget, err := strconv.ParseBool(r.URL.Query().Get(forgetEndedParam)); err != nil || !forget {
		return nil
	}
	return []errs.Option{errs.WithCookies(session.ClearingCookies()...), errs.WithHeader("Cache-Control", "no-store")}
}

// schemeAnswer asks [EndpointRules.SchemeRoute] at most once per request, and only for a header whose form a declared scheme reads:
// the scheme Token or no scheme at all. A request with Bearer, Basic or no header, which is nearly every request, costs no route match.
type schemeAnswer struct {
	ask   func(*http.Request) Scheme
	r     *http.Request
	asked bool
	got   Scheme
}

func (q *schemeAnswer) is(s Scheme) bool {
	if !q.asked {
		q.asked = true
		if q.ask != nil {
			q.got = q.ask(q.r)
		}
	}
	return q.got == s
}

// credentialHeader extracts the token of an Authorization header. present is
// true when the header carries any value, so that a header the stage cannot read
// is a rejection and not a fall-through to anonymous. user is the Basic username.
// The scheme "Token" of the Galaxy clients, and a value without a scheme as Cargo
// and RubyGems send it, are a quader token on a route that declares that form (route
// asks [EndpointRules.SchemeRoute], at most once and only for a header of either
// form); on every other route they are "not a quader token" (R-AUTH-001, Q-ANS-4,
// Q-CARGO-5, R-GEMS-008).
// A value without a scheme is the token as it stands, so its syntax step comes
// before any lookup as for every token (Q-AUTH-693).
func credentialHeader(r *http.Request, route *schemeAnswer) (raw string, method Method, user string, present bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if h == "" {
		return "", MethodNone, "", false
	}
	scheme, rest, spaced := strings.Cut(h, " ")
	rest = strings.TrimSpace(rest)
	switch {
	case strings.EqualFold(scheme, "Bearer"):
		return rest, MethodBearer, "", true
	case strings.EqualFold(scheme, "Token") && route.is(SchemeToken):
		return rest, MethodGalaxyToken, "", true
	case !spaced && !strings.EqualFold(scheme, "Basic") && route.is(SchemeBare):
		return h, MethodBareToken, "", true
	case strings.EqualFold(scheme, "Basic"):
		dec, err := base64.StdEncoding.DecodeString(rest)
		if err != nil {
			return "", MethodBasic, "", true
		}
		u, pw, ok := strings.Cut(string(dec), ":")
		if !ok {
			return "", MethodBasic, "", true
		}
		return pw, MethodBasic, u, true
	}
	return "", MethodNone, "", true
}

func (s *Stage) byToken(r *http.Request, path string, ep EndpointRules, raw string, method Method, user string) (Result, error) {
	ctx := r.Context()
	reject := func(reason string) (Result, error) {
		return s.fail(method, reason, s.unauthenticated(r, path, errs.CodeInvalidToken, "The token is not valid.", true))
	}
	if method == MethodNone {
		return reject("unsupported_scheme") // not a quader token: rejected without a lookup
	}
	if method == MethodBasic && !s.o.BasicEnabled {
		return reject("basic_disabled")
	}
	typ, err := token.Check(raw)
	if err != nil {
		return reject("malformed") // refused by its form, without a lookup: it counts nothing on the throttle (R-AUTH-038)
	}
	if typ == token.TypeBST && s.o.BastionToken != nil {
		s.o.BastionToken(r, raw)
	}
	if len(ep.TokenTypes) > 0 && !slices.Contains(ep.TokenTypes, typ) {
		ep.refused(r, Refusal{Reason: RefusedTokenType, TokenType: typ})
		return reject("type_not_accepted") // refused without a database lookup (R-EP-010)
	}
	info, err := s.validate(ctx, r, raw)
	if err != nil {
		return s.mapTokenErr(r, path, method, err)
	}
	return s.accept(r, ep, info, Credential{Method: method, BasicUsername: user, ExpiresAt: info.ExpiresAt, SecretSHA256: token.Hash(raw)}, reject)
}

// accept is what the stage does with a valid quader token, presented itself or bound to a registry token: the endpoint
// bindings of its scope (R-EP-011) and the endpoint's rule for unbound tokens, the principal's groups at request time
// (R-AUTHZ-002), the last use (R-AUTH-031) and the metric. cred carries the method and what the presentation adds (the
// Basic user name, the expiry, a registry token's grant); the token's ID, type and scope come from info. Both paths call
// it, so "as if the token were presented itself" (R-OCI-005) holds by construction.
func (s *Stage) accept(r *http.Request, ep EndpointRules, info token.Info, cred Credential, reject func(string) (Result, error)) (Result, error) {
	if len(info.Scope.Endpoints) > 0 && !slices.Contains(info.Scope.Endpoints, ep.Name) {
		ep.refused(r, Refusal{Reason: RefusedTokenBinding, TokenType: info.Type, TokenID: info.ID})
		return reject("bound_elsewhere")
	}
	if ep.BoundTokensOnly && len(info.Scope.Endpoints) == 0 {
		ep.refused(r, Refusal{Reason: RefusedTokenBinding, TokenType: info.Type, TokenID: info.ID})
		return reject("unbound")
	}
	groups, err := s.groups(r.Context(), info.Owner.ID)
	if err != nil {
		return Result{}, err
	}
	if info.Owner.External, err = s.external(r.Context(), info.Owner.ID); err != nil {
		return Result{}, err
	}
	// A technical token reads as external while the user who issued it is (Q-AUTHZ-430).
	if info.Owner.External, err = tokenExternal(r.Context(), s.o.Principals, info.Owner.External, info); err != nil {
		return Result{}, err
	}
	// The triggering users, the service accounts and the writers a CI token's bundle names, read now like the owner's groups
	// (Q-AUTH-666, Q-AUTHZ-430).
	cps, err := ciPrincipals(r.Context(), s.o.Principals, info.CI)
	if err != nil {
		return Result{}, err
	}
	sc := info.Scope
	if s.o.Uses != nil {
		s.o.Uses.NoteUse(info.ID, sourceOf(r, s.clientAddr(r)).ClientAddr)
	}
	s.o.Metrics.Attempt(metricMethod(cred.Method), "success", "")
	cred.TokenID, cred.TokenType, cred.Scope, cred.TechnicalTokenID = info.ID, info.Type, &sc, info.TechnicalTokenID
	return Result{Principal: info.Owner, Groups: groups, CI: info.CI, CIPrincipals: cps, Credential: cred}, nil
}

func (s *Stage) validate(ctx context.Context, r *http.Request, raw string) (token.Info, error) {
	tv, ok := s.o.Tokens.(TokenValidator)
	if !ok {
		return s.o.Tokens.Validate(ctx, raw)
	}
	return tv.Check(ctx, raw, s.tokenRequest(r))
}

func (s *Stage) clientAddr(r *http.Request) netip.Addr {
	if s.o.ClientAddr == nil {
		return netip.Addr{}
	}
	return s.o.ClientAddr(r)
}

func sourceOf(r *http.Request, addr netip.Addr) audit.Source {
	src := audit.Source{UserAgent: r.UserAgent()}
	if addr.IsValid() {
		src.ClientAddr = addr.String()
	}
	return src
}

// throttled refuses a credential of an address in throttled mode (R-AUTH-038).
func (s *Stage) throttled(method Method, retry time.Duration) (Result, error) {
	s.o.Metrics.RateLimited("credential_failures")
	return s.fail(method, "throttled", errs.E(errs.RateLimited, errs.CodeRateLimited, "Too many rejected credentials from this address.", errs.WithRetryAfter(retry)))
}

func (s *Stage) mapTokenErr(r *http.Request, path string, method Method, err error) (Result, error) {
	var throttled *token.ThrottledError
	switch {
	case errors.As(err, &throttled):
		retry := throttled.RetryAfter
		if retry <= 0 {
			retry = failureWindow
		}
		return s.throttled(method, retry)
	case errors.Is(err, token.ErrOwnerDormant):
		// The dormancy hint of R-AUTH-021: the problem detail, which npm prints from its error and message fields.
		where := "in the web interface"
		if s.o.Page != nil {
			if p := s.o.Page(r, ""); p != "" {
				where = "at " + p
			}
		}
		return s.fail(method, "principal_disabled", s.unauthenticated(r, path, errs.CodePrincipalDisabled,
			"The owner of the token was disabled after a long time without signing in; one sign-in "+where+" enables the account again.", false))
	case errors.Is(err, token.ErrOwner):
		return s.fail(method, "principal_disabled", s.unauthenticated(r, path, errs.CodePrincipalDisabled, "The owner of the token is disabled.", false))
	case errors.Is(err, token.ErrMalformed), errors.Is(err, token.ErrUnknown), errors.Is(err, token.ErrRevoked), errors.Is(err, token.ErrExpired):
		// The response does not say which; the audit event does (R-AUTH-002).
		return s.fail(method, rejectionReason(err), s.unauthenticated(r, path, errs.CodeInvalidToken, "The token is not valid.", true))
	}
	if _, ok := errs.As(err); ok {
		return s.fail(method, "unavailable", err)
	}
	// A storage failure is 503, never 401, so clients keep their working credentials.
	s.log.Warn("token validation failed", "err", err)
	return s.fail(method, "unavailable", errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "The credential cannot be checked right now.", errs.WithCause(err)))
}

func rejectionReason(err error) string {
	switch {
	case errors.Is(err, token.ErrRevoked):
		return "revoked"
	case errors.Is(err, token.ErrExpired):
		return "expired"
	case errors.Is(err, token.ErrUnknown):
		return "unknown"
	}
	return "malformed"
}

// groups resolves the principal's groups at request time from the principal
// cache (R-AUTHZ-002); a token carries no group list.
func (s *Stage) groups(ctx context.Context, id string) ([]principal.GroupRef, error) {
	g, err := s.o.Principals.Groups(ctx, id)
	if err != nil {
		if errors.Is(err, principal.ErrNotFound) {
			return nil, nil
		}
		if _, ok := errs.As(err); ok {
			return nil, err
		}
		return nil, errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "The principal cannot be resolved right now.", errs.WithCause(err))
	}
	return g, nil
}

// external is the user's status as the principal cache derives it (R-AUTH-044): its own flag or a group that marks its members
// external, read with the status and the groups of the same entry, so a change of the flag, of a membership or of a group's switch
// reaches the next request of a session or a personal access token within auth.revocation_bound (R-AUTH-023). A principal the
// cache does not know is not external; the kinds that carry no status read false.
func (s *Stage) external(ctx context.Context, id string) (bool, error) {
	p, err := s.o.Principals.ByID(ctx, id)
	switch {
	case err == nil:
		return p.External, nil
	case errors.Is(err, principal.ErrNotFound):
		return false, nil
	}
	if _, ok := errs.As(err); ok {
		return false, err
	}
	return false, errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "The principal cannot be resolved right now.", errs.WithCause(err))
}

// BackgroundHeader marks a request the UI makes by itself while nobody acts on the page: its views read what the server changes again
// (R-UI-213), and such a read must not keep the session of a person who has left alive (R-AUTH-010, Q-AUTH-20121).
const BackgroundHeader = "Quader-Background"

// background reports whether the request says that no person made it. Only a read may say so; a client that sets the header shortens
// its own session and nothing else.
func background(r *http.Request) bool {
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.Header.Get(BackgroundHeader) == "true"
}

func (s *Stage) bySession(r *http.Request, path, cookie string) (Result, error) {
	ctx := r.Context()
	info, err := s.o.Sessions.Check(ctx, cookie, session.Request{Background: background(r), Throttle: s.throttle(r)})
	if err != nil {
		if errors.Is(err, session.ErrThrottled) {
			return s.throttled(MethodSession, failureWindow)
		}
		if errors.Is(err, session.ErrInvalid) {
			return s.fail(MethodSession, "invalid", s.unauthenticated(r, path, errs.CodeSessionExpired, "The session has ended. Sign in again.", false,
				endedSessionAnswer(r, path)...))
		}
		if _, ok := errs.As(err); ok {
			return s.fail(MethodSession, "unavailable", err)
		}
		return s.fail(MethodSession, "unavailable", errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "The session cannot be checked right now.", errs.WithCause(err)))
	}
	if err := s.o.Sessions.CheckCSRF(r, info); err != nil {
		if errors.Is(err, session.ErrCSRF) {
			return s.fail(MethodSession, "csrf", errs.E(errs.Forbidden, "csrf_failed", "The request failed the CSRF check."))
		}
		return s.fail(MethodSession, "csrf", err)
	}
	groups, err := s.groups(ctx, info.Principal.ID)
	if err != nil {
		return Result{}, err
	}
	if info.Principal.External, err = s.external(ctx, info.Principal.ID); err != nil {
		return Result{}, err
	}
	s.o.Metrics.Attempt(string(MethodSession), "success", "")
	// The session's end without another request, for whoami (R-UI-002's warning, Q-AUTH-686).
	expires := info.ExpiresAt
	return Result{Principal: info.Principal, Groups: groups, Credential: Credential{
		Method: MethodSession, SessionID: info.ID, SecurityKey: info.BreakGlassKey, ExpiresAt: &expires,
	}}, nil
}

// noCredential is the last source of R-AUTH-001: the request becomes anonymous where the endpoint admits requests without a
// credential (R-AUTH-037). An endpoint that admits none answers 401, with two exceptions (R-EP-010 item 4): where its surface holds ui
// ([EndpointRules.SignIn]), the routes of [alwaysOpen] stay open, so that people can still sign in; where it offers a command-line
// login that ends in the browser, the routes of [loginStart] do, because such a login begins without a credential. The operations
// declared public are not asked there: the reads of projects, packages and search are among them, the decision point does not see
// the endpoint's door, and a level left public would be read. An endpoint with neither has no exception, so an outside audience
// learns nothing from the answer about which routes it serves (R-EP-005). path and raw are the readings of [rulePaths]: a route of
// a family the process does not serve is neither always open nor public, and the hard limit of /api/v1 does not apply to it, so it
// is decided like an unknown path (Q-ARCH-302). The always-open routes read raw, the hard limit reads path.
func (s *Stage) noCredential(r *http.Request, path, raw string, ep EndpointRules) (Result, error) {
	if !ep.Anonymous {
		if path != "" && (ep.SignIn && alwaysOpen(r.Method, raw) || ep.offers(loginStart(r.Method, raw))) {
			return anonymousResult(), nil
		}
		ep.refused(r, Refusal{Reason: RefusedAnonymous})
		return s.fail(MethodNone, "no_credential", s.unauthenticated(r, path, errs.CodeCredentialsRequired, "This endpoint requires a credential.", false))
	}
	if path != "" && (alwaysOpen(r.Method, raw) || loginStart(r.Method, raw) != noLogin || ep.PublicRoute != nil && ep.PublicRoute(r)) {
		return anonymousResult(), nil
	}
	// Anonymous never passes an unsafe method on /api/v1 (R-AUTH-037 hard limit). Whether it reads anything is the
	// decision point's, by the visibility levels (R-AUTHZ-003).
	if !unsafeMethod(r.Method) || !isManagementAPI(path) {
		return anonymousResult(), nil
	}
	return s.fail(MethodNone, "no_credential", s.unauthenticated(r, path, errs.CodeCredentialsRequired, "This endpoint requires a credential.", false))
}

// loginStep decides a request of [ownCredential] as one without a credential. Two things still open an endpoint that admits none: the
// client certificate its listener verified, and at the logout the token in its path, under every rule of the endpoint. Neither is a
// caller of the request: the route's own credential is all it acts on.
func (s *Stage) loginStep(r *http.Request, path, raw string, ep EndpointRules) (Result, error) {
	if !ep.Anonymous && (!ep.SignIn || !alwaysOpen(r.Method, raw)) {
		if ep.ClientCertificates {
			if _, ok := byClientCertificate(r); ok {
				return anonymousResult(), nil
			}
		}
		if tok, ok := npmLogout(r.Method, raw); ok {
			_, err := s.byToken(r, path, ep, tok, MethodBearer, "")
			if err == nil {
				return anonymousResult(), nil
			}
			if e, ok := errs.As(err); ok && e.Kind == errs.Unauthenticated {
				// The answer of a request without a credential, so that it does not tell the route from an unknown path (R-EP-005).
				err = s.unauthenticated(r, path, errs.CodeCredentialsRequired, "This endpoint requires a credential.", false)
			}
			return Result{}, err
		}
	}
	return s.noCredential(r, path, raw, ep)
}

// byRegistryToken authenticates a registry token on a route below /v2/ (R-OCI-005), or with xet a Xet token on a route that declares
// it (formats/huggingface.md R-HF-029, ADR-486): the MAC with the named key, the expiry and the endpoint first, without any lookup, so a
// forged or tampered token costs no query and counts nothing on the throttle (R-AUTH-038); then its kind, so that a Xet token is
// refused below /v2/ and every other registry token on a Xet route; then the state of the quader token it names through the token cache of R-AUTH-023 and the rules of the endpoint, as for
// that token presented itself. The grant travels with the result as a further ceiling; the decision point decides the request as for
// every other (R-AUTHZ-015). An anonymous registry token stands for a request without a credential: it passes while the endpoint allows
// anonymous requests (R-AUTH-037).
func (s *Stage) byRegistryToken(r *http.Request, path string, ep EndpointRules, raw string, xet bool) (Result, error) {
	ctx := r.Context()
	reject := func(reason string) (Result, error) {
		return s.fail(MethodBearer, reason, s.unauthenticated(r, path, errs.CodeInvalidToken, "The token is not valid.", true))
	}
	if s.o.Registry == nil {
		return reject("malformed")
	}
	c, err := s.o.Registry.Verify(raw, ep.Name, s.o.Now())
	if err != nil {
		return reject(registryRejection(err))
	}
	if c.Xet != xet {
		return reject("kind")
	}
	grant := c.Grant
	expires := c.ExpiresAt
	if c.Anonymous {
		return s.anonymousRegistry(r, path, ep, &grant, &expires)
	}
	typ := token.Type(c.Binding.TokenType)
	if len(ep.TokenTypes) > 0 && !slices.Contains(ep.TokenTypes, typ) {
		ep.refused(r, Refusal{Reason: RefusedTokenType, TokenType: typ})
		return reject("type_not_accepted")
	}
	hv, ok := s.o.Tokens.(HashValidator)
	if !ok {
		return reject("unknown")
	}
	info, err := hv.CheckSecretHash(ctx, c.Binding.SecretSHA256, typ, s.tokenRequest(r))
	if err != nil {
		return s.mapTokenErr(r, path, MethodBearer, err)
	}
	if info.ID != c.Binding.TokenID || info.Type != typ || info.Owner.ID != c.PrincipalID {
		// Only a holder of the key ring can sign claims whose parts disagree with the token they name (H-579); the type is
		// compared too, because a cache hit does not compare it and the endpoint's token types were decided on the claim.
		return reject("binding_mismatch")
	}
	return s.accept(r, ep, info, Credential{
		Method: MethodBearer, ExpiresAt: &expires, Registry: &grant, NarrowedExpiresAt: info.ExpiresAt, SecretSHA256: c.Binding.SecretSHA256,
	}, reject)
}

// tokenRequest is the request's source and failed-credential throttle as the token service's validation takes them.
func (s *Stage) tokenRequest(r *http.Request) token.Request {
	return token.Request{Source: sourceOf(r, s.clientAddr(r)), Throttle: s.throttle(r), RetryAfter: failureWindow}
}

// throttle is the failed-credential throttle of the request's client address, nil for none. Every place of the stage that asks or
// counts takes it from here, so they agree on the bucket (R-AUTH-038).
func (s *Stage) throttle(r *http.Request) token.Throttle {
	return NewAddressThrottle(s.o.Limiter, s.clientAddr(r), s.o.ExemptCIDRs, "")
}

// byOllamaKey authenticates Ollama's signed token request (R-AUTH-050) in the order of its steps: the value parses, ts lies within
// five minutes and the signature verifies over the URL the client built, none of which needs a database, so a forged request costs
// no read; only then the key is looked up by the hash of its public key through the token cache of R-AUTH-023, and the endpoint's
// rules apply as for a personal token presented itself. Every refusal is a 401; only a key the lookup rejects counts as a failed
// credential of the address (R-AUTH-038). A request on an address the configuration does not name is verified over none (Q-AUTH-811).
func (s *Stage) byOllamaKey(r *http.Request, path string, ep EndpointRules, value string) (Result, error) {
	ctx := r.Context()
	rejectWith := func(reason, detail string) (Result, error) {
		return s.fail(MethodOllamaKey, reason, s.unauthenticated(r, path, errs.CodeInvalidToken, detail, true))
	}
	reject := func(reason string) (Result, error) { return rejectWith(reason, "The token is not valid.") }
	origin, ok := s.signedOrigin(r)
	if !ok {
		return rejectWith("no_base_url", "This installation has no server.base_url; an Ollama key's request is verified only against a configured address.")
	}
	key, err := ollamakey.VerifyRequest(value, signedURL(origin, r), r.URL.Query().Get("ts"), s.o.Now())
	if err != nil {
		return rejectWith(ollamaRejection(err), "The signed token request is not valid.")
	}
	if len(ep.TokenTypes) > 0 && !slices.Contains(ep.TokenTypes, token.TypeOLK) {
		ep.refused(r, Refusal{Reason: RefusedTokenType, TokenType: token.TypeOLK})
		return reject("type_not_accepted")
	}
	hv, ok := s.o.Tokens.(HashValidator)
	if !ok {
		return reject("unknown")
	}
	info, err := hv.CheckSecretHash(ctx, key.Hash(), token.TypeOLK, s.tokenRequest(r))
	if errors.Is(err, token.ErrUnknown) {
		const route = "user-settings/ollama-keys"
		page := qname.Page("", route)
		if s.o.Page != nil {
			page = s.o.Page(r, route)
		}
		where := "in the web interface"
		if page != "" {
			where = "at " + page
		}
		return rejectWith("unknown", "The Ollama key "+key.Fingerprint()+" is not registered; add it "+where+".")
	}
	if err != nil {
		return s.mapTokenErr(r, path, MethodOllamaKey, err)
	}
	return s.accept(r, ep, info, Credential{Method: MethodOllamaKey, ExpiresAt: info.ExpiresAt}, reject)
}

// signedOrigin is the configured origin the request was made to; ok is false without one. The request's own host never stands in for
// it: a signature is bound to a host its sender cannot choose (Q-AUTH-811).
func (s *Stage) signedOrigin(r *http.Request) (origin string, ok bool) {
	if s.o.SignedOrigin == nil {
		return "", false
	}
	return s.o.SignedOrigin(r)
}

// signedURL is the URL Ollama signs a token request with (R-AUTH-050 step 3): the origin of the realm Quader issues for the request,
// the token service's path and the raw query as received, byte for byte. Ollama builds the URL from the realm of the challenge, which
// names the request's response base URL (R-OCI-004); a Bastion's forward reaches this host with the Bastion's base URL as its response
// base URL (bastion.md R-BAS-017), so the request a client signed for the Bastion's host verifies here (Q-BAS-563).
func signedURL(origin string, r *http.Request) string {
	out := strings.TrimSuffix(origin, "/") + registrytoken.TokenPath
	if r.URL.RawQuery != "" {
		out += "?" + r.URL.RawQuery
	}
	return out
}

// ollamaRejection is the reason label of a signed request that failed before its key was looked up.
func ollamaRejection(err error) string {
	switch {
	case errors.Is(err, ollamakey.ErrTime):
		return "expired"
	case errors.Is(err, ollamakey.ErrSignature):
		return "signature"
	}
	return "malformed"
}

// anonymousRegistry accepts an anonymous registry token while the endpoint allows anonymous requests (R-AUTH-037,
// R-OCI-005); once it does not, the token is refused like a revoked one.
func (s *Stage) anonymousRegistry(r *http.Request, path string, ep EndpointRules, grant *registrytoken.Grant, expires *time.Time) (Result, error) {
	reject := func(reason string) (Result, error) {
		return s.fail(MethodBearer, reason, s.unauthenticated(r, path, errs.CodeInvalidToken, "The token is not valid.", true))
	}
	if !ep.Anonymous {
		ep.refused(r, Refusal{Reason: RefusedAnonymous})
		return reject("anonymous_off")
	}
	res := anonymousResult()
	res.Credential = Credential{Method: MethodBearer, ExpiresAt: expires, Registry: grant}
	return res, nil
}

// registryRejection is the reason label of a registry token that failed verification.
func registryRejection(err error) string {
	switch {
	case errors.Is(err, registrytoken.ErrExpired):
		return "expired"
	case errors.Is(err, registrytoken.ErrEndpoint):
		return "bound_elsewhere"
	case errors.Is(err, registrytoken.ErrSignature), errors.Is(err, registrytoken.ErrUnknownKey):
		return "signature"
	case errors.Is(err, registrytoken.ErrLifetime):
		return "lifetime"
	}
	return "malformed"
}

// Presented is the one credential of a token request of the registry's token service (R-OCI-004): the Authorization
// header of the request, or the user name and password of the OAuth 2.0 form, or none. The token service obtains it
// from [PresentedFrom] or [PresentedForm] and hands it to [Stage.AuthenticateTokenRequest]; it never reads the secret.
type Presented struct {
	method Method
	user   string
	// secret sits behind a pointer, so that even a reflective print of a struct that holds a Presented (fmt's %+v of the
	// token service's request) shows an address and never the token; Presented itself renders its kind only.
	secret *presentedSecret
}

// presentedSecret holds the presented token; it renders nothing of it.
type presentedSecret struct{ v string }

func (*presentedSecret) String() string   { return "[REDACTED]" }
func (*presentedSecret) GoString() string { return "[REDACTED]" }

// String, GoString and LogValue render the kind of the credential only, never the secret or the user name (R-AUTH-001).
func (c Presented) String() string { return "auth.Presented{" + c.Kind() + "}" }

// GoString implements fmt.GoStringer.
func (c Presented) GoString() string { return c.String() }

// LogValue implements slog.LogValuer.
func (c Presented) LogValue() slog.Value { return slog.StringValue(c.String()) }

// value is the presented secret, "" for none.
func (c Presented) value() string {
	if c.secret == nil {
		return ""
	}
	return c.secret.v
}

// methodUnreadable marks an Authorization header in a scheme the stage does not read: a credential that is rejected,
// never none.
const methodUnreadable Method = "unreadable"

// PresentedFrom is the credential of the request's Authorization header, read as the stage reads it (R-AUTH-001 item 2):
// Bearer or Basic with any user name; a header the stage cannot read is a credential that will be rejected. Without the
// header it is none.
func PresentedFrom(r *http.Request) Presented {
	raw, method, user, present := credentialHeader(r, &schemeAnswer{})
	if !present {
		return Presented{}
	}
	if method == MethodNone {
		if h := strings.TrimSpace(r.Header.Get("Authorization")); ollamakey.Looks(h) {
			// Ollama's signature has no scheme (R-AUTH-050); the token service alone reads it.
			return Presented{method: MethodOllamaKey, secret: &presentedSecret{v: h}}
		}
		method = methodUnreadable
	}
	return Presented{method: method, user: user, secret: &presentedSecret{v: raw}}
}

// PresentedForm is the credential of the OAuth 2.0 password grant (R-OCI-004 step 2): the password is the quader token and
// the user name is recorded and ignored, as for Basic (INV-8). An empty password is no credential.
func PresentedForm(user, password string) Presented {
	if password == "" {
		return Presented{}
	}
	return Presented{method: MethodBasic, user: user, secret: &presentedSecret{v: password}}
}

// PresentedToken is the credential of a client's own login whose body carries a Quader token as the password (npm's legacy login,
// R-AUTH-035): the token alone, decided as a Bearer one, so auth.clients.basic, which governs the Basic header, does not refuse it. An
// empty password is no credential.
func PresentedToken(password string) Presented {
	if password == "" {
		return Presented{}
	}
	return Presented{method: MethodBearer, secret: &presentedSecret{v: password}}
}

// None reports whether no credential was presented.
func (c Presented) None() bool { return c.method == MethodNone }

// Kind names how the credential was presented, for an audit event: basic, bearer, ollama_key, none or unreadable.
func (c Presented) Kind() string {
	if c.method == MethodNone {
		return "none"
	}
	return string(c.method)
}

// SecretSHA256 is the SHA-256 of the presented secret: the binding of the registry token issued for it to the token
// cache of R-AUTH-023 (R-OCI-005); for an Ollama key the SHA-256 of its public key, which its row holds in place of a
// secret's (R-AUTH-049). It is meaningful once [Stage.AuthenticateTokenRequest] accepted the credential.
func (c Presented) SecretSHA256() [32]byte {
	if c.method == MethodOllamaKey {
		sig, err := ollamakey.ParseAuthorization(c.value())
		if err != nil {
			return [32]byte{}
		}
		return sig.Key.Hash()
	}
	return token.Hash(c.value())
}

// PresentedTokenSHA256 is the SHA-256 of the Quader token that a request the stage accepted presented in its Authorization header, as
// Bearer or as a Basic password, in Quader's spelling or the Hugging Face Hub's (R-AUTH-022): the binding of a Xet token issued for the
// request to the token cache of R-AUTH-023 (formats/huggingface.md R-HF-029), as SecretSHA256 is a registry token's. false when the
// header carries no Quader token. It decides nothing: a Xet token whose binding disagrees with the token it names is refused at its use.
func PresentedTokenSHA256(r *http.Request) ([32]byte, bool) {
	raw, method, _, present := credentialHeader(r, &schemeAnswer{})
	if !present || (method != MethodBearer && method != MethodBasic) {
		return [32]byte{}, false
	}
	if q, ok := token.FromHubSpelling(raw); ok {
		raw = q
	}
	if _, err := token.Check(raw); err != nil {
		return [32]byte{}, false
	}
	return token.Hash(raw), true
}

// AuthenticateTokenRequest authenticates the credential of a token request of the registry's token service (R-OCI-004
// step 3) with every rule of this stage and of the endpoint: a quader token as Bearer or Basic (Basic only while
// auth.clients.basic is on), the failed-credential throttle, the endpoint's token types and bindings, and, without a
// credential, the anonymous principal where the endpoint and R-AUTH-037 allow it. A registry token is no credential here:
// it fails the syntax step of a quader token, so a registry token cannot renew itself. Ollama's signature is verified by
// [Stage.byOllamaKey] (R-AUTH-050). The 401 carries Basic realm="quader".
func (s *Stage) AuthenticateTokenRequest(r *http.Request, ep EndpointRules, c Presented) (Result, error) {
	if ep.ScanOnly {
		// The scan listener issues no token: its one credential is a scan token, which no token request yields (R-ARCH-037).
		return s.fail(c.method, "type_not_accepted", errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The token is not valid."))
	}
	p, raw := rulePaths(r, ep)
	switch c.method {
	case MethodNone:
		return s.noCredential(r, p, raw, ep)
	case MethodBasic, MethodBearer:
		return s.byToken(r, p, ep, c.value(), c.method, c.user)
	case MethodOllamaKey:
		return s.byOllamaKey(r, p, ep, c.value())
	}
	return s.byToken(r, p, ep, "", MethodNone, "")
}

func unsafeMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

func isManagementAPI(p string) bool { return p == "/api/v1" || strings.HasPrefix(p, "/api/v1/") }

// sessionAllowed is the path rule of R-AUTH-001 item 3: the session cookie is
// accepted on /api/v1 for every method, on /files for GET, HEAD, PUT and DELETE,
// on /api/<format> and on the documentation site /docs (R-API-054) for GET and
// HEAD, and ignored everywhere else. The login
// options ignore it too: an ended session's cookie would make the sign-in screen
// unreachable, and the browser cannot drop an HttpOnly cookie (Q-AUTH-177); the
// legal pages ignore it for the same reason, as the sign-in screen links to them
// (R-UI-225, Q-UI-1423). p is
// the unescaped path of [rulePaths], so a route of a family the process does not
// serve ignores the cookie as an unknown path does, an ended session's included
// (Q-ARCH-306), and an escape does not move a request out of its family's rule.
func sessionAllowed(method, p string) bool {
	switch {
	case p == "/api/v1/auth/login-options", p == "/api/v1/legal":
		return false
	case isRegistryPath(p):
		// Never below /v2/, whatever the method: registry clients hold no session, and a
		// browser's ambient cookie must not authorize a registry request (R-OCI-004).
		return false
	case isManagementAPI(p):
		return true
	case strings.HasPrefix(p, "/files/"):
		return slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete}, method)
	case strings.HasPrefix(p, "/api/"), p == "/docs" || strings.HasPrefix(p, "/docs/"):
		return method == http.MethodGet || method == http.MethodHead
	}
	return false
}

// alwaysOpen lists the routes reachable without a credential on every endpoint whose surface holds ui, whatever its auth.anonymous
// (R-AUTH-037 "Always unauthenticated"): reads of / (the redirect to the UI) and of the UI shell under /ui/, whose data comes from the
// management API (Q-AUTH-19); the login options, the legal pages (R-UI-225), the banner, the theme and the form of a time, which the
// sign-in screen shows or follows; the login tree, the CI exchange endpoint, revocation by value, and npm's legacy login and logout. None
// of them reads content: a route joins the list with the sign-in that needs it. A credential sent to one of them is still evaluated,
// but for the routes of [ownCredential]. p is the escaped path of [rulePaths]: a route reached only through an escape
// (/api/v1/tokens/revok%65) is not open.
func alwaysOpen(method, p string) bool {
	switch {
	case p == "/", p == "/ui", strings.HasPrefix(p, "/ui/"), p == "/api/v1/legal",
		p == "/api/v1/system/banner", p == "/api/v1/system/theme", p == "/api/v1/system/time-format":
		return method == http.MethodGet || method == http.MethodHead
	case p == "/api/v1/auth/login-options", p == "/api/v1/auth/oidc/token", strings.HasPrefix(p, "/auth/"):
		return true
	case npmLegacyLogin(p):
		return method == http.MethodPut
	case p == "/api/v1/tokens/revoke":
		return method == http.MethodPost
	}
	_, logout := npmLogout(method, p)
	return logout
}

// ownCredential reports whether a request is a step of npm's login that carries its credential itself (R-AUTH-034, R-AUTH-035): the web
// login's start, which has none yet, its poll, whose secret is in the path, the legacy login, whose password in the body is the token,
// and the logout, whose token is in the path. p is the escaped path of [rulePaths], as for [alwaysOpen].
func ownCredential(method, p string) bool {
	switch method {
	case http.MethodPost:
		return npmLoginStart(p)
	case http.MethodPut:
		return npmLegacyLogin(p)
	case http.MethodGet, http.MethodHead:
		return strings.HasPrefix(p, "/auth/cli/")
	}
	_, logout := npmLogout(method, p)
	return logout
}

// browserLogin is the kind of command-line login a route starts.
type browserLogin int

const (
	noLogin   browserLogin = iota
	pollLogin              // npm's web login and the device grant: the client polls for the token
	codeLogin              // Terraform's login: the browser carries a code to the client
)

// offers reports whether the endpoint offers the login l.
func (ep EndpointRules) offers(l browserLogin) bool {
	return l == pollLogin && ep.BrowserLogin || l == codeLogin && ep.CodeLogin
}

// loginStart is the login a client or its browser begins at a route without a credential (R-AUTH-034, R-AUTH-036, R-AUTH-037): npm's
// start, the device endpoints, and Terraform's discovery document at the host's root with the two endpoints it names. They are open
// where the endpoint offers the login, whatever its auth.anonymous. None of them reads content: the discovery document an anonymous
// caller gets on a closed endpoint holds the login alone. p is the escaped path of [rulePaths], as for [alwaysOpen].
func loginStart(method, p string) browserLogin {
	switch {
	case strings.HasPrefix(p, "/api/v1/auth/device/"), npmLoginStart(p):
		return pollLogin
	case replacingLogin(method, p) == codeLogin,
		p == "/api/v1/auth/code/authorize" && method == http.MethodGet,
		p == "/api/v1/auth/code/token" && method == http.MethodPost:
		return codeLogin
	}
	return noLogin
}

// replacingLogin is the login that begins at a route where a client still sends the token it holds for the host, which the login
// replaces: Terraform's, at the discovery document of the host's root. A valid token decides the document there, so the header is not
// ignored as on the routes of [ownCredential]; a refused one leaves the request without a credential (Q-AUTH-13850). p is the escaped
// path of [rulePaths], as for [alwaysOpen].
func replacingLogin(method, p string) browserLogin {
	if p == "/.well-known/terraform.json" && (method == http.MethodGet || method == http.MethodHead) {
		return codeLogin
	}
	return noLogin
}

// npmLoginStart reports whether p is the npm web login start (R-AUTH-034):
// /-/v1/login, or /api/npm/<projectKey>/<repoKey>/-/v1/login, read by
// qname.ParseAddress (one segment after the format is no address, and a "%" in the
// named segments is none either). Any other path that merely ends in /-/v1/login,
// under /files/ or /api/v1/ for example, is not open.
func npmLoginStart(p string) bool {
	if p == "/-/v1/login" {
		return true
	}
	a, ok := qname.ParseAddress(p)
	return ok && a.Family == qname.FamilyAPI && a.Format == "npm" && a.Rest == "-/v1/login"
}

// npmLegacyLogin reports whether p is npm's legacy login (R-AUTH-035), /api/npm/<projectKey>/<repoKey>/-/user/org.couchdb.user:<name>,
// read by qname.ParseAddress as npmLoginStart reads the start: pnpm and Yarn send it without a credential, the password in the body
// being the token, so a repository that admits no anonymous read must not refuse it before the login reads the body.
func npmLegacyLogin(p string) bool {
	a, ok := qname.ParseAddress(p)
	if !ok || a.Family != qname.FamilyAPI || a.Format != "npm" {
		return false
	}
	doc, found := strings.CutPrefix(a.Rest, "-/user/org.couchdb.user:")
	return found && doc != "" && !strings.Contains(doc, "/")
}

// npmLogout reports whether a request is npm's logout (R-AUTH-035), DELETE /api/npm/<projectKey>/<repoKey>/-/user/token/<token>, read by
// qname.ParseAddress as npmLoginStart reads the start, and returns the token it names.
func npmLogout(method, p string) (tok string, ok bool) {
	if method != http.MethodDelete {
		return "", false
	}
	a, ok := qname.ParseAddress(p)
	if !ok || a.Family != qname.FamilyAPI || a.Format != "npm" {
		return "", false
	}
	seg, found := strings.CutPrefix(a.Rest, "-/user/token/")
	if !found || seg == "" || strings.Contains(seg, "/") {
		return "", false
	}
	tok, err := url.PathUnescape(seg)
	return tok, err == nil
}

// isExchangeRoute reports whether a request is a POST to a route that takes a
// CI job's ID token as request input: the CI exchange, the npm trusted-publishing
// exchanges and ovsx's (R-AUTH-001). The stage does not evaluate the Authorization header
// of these; the handler validates the ID token. p is the escaped path of [rulePaths]:
// on a process that does not serve the exchange, the header is a credential as on
// any other path (Q-ARCH-302), and an escaped exchange path is no exchange.
func isExchangeRoute(method, p string) bool {
	if method != http.MethodPost {
		return false
	}
	if p == "/api/v1/auth/oidc/token" {
		return true
	}
	const marker = "/-/npm/v1/oidc/token/exchange/package/"
	if strings.HasPrefix(p, "/-/npm/v1/oidc/token/exchange/package/") {
		return true
	}
	a, ok := qname.ParseAddress(p)
	if !ok || a.Family != qname.FamilyAPI {
		return false
	}
	return a.Format == "npm" && strings.HasPrefix(a.Rest, marker[1:]) || a.Format == "vsx" && a.Rest == "api/-/trusted-publishing/token"
}
