package auth

import (
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// Method is the credential source that proved the principal (R-AUTH-001). The
// values match caller.AuthMethod. The stage evaluates only the first source
// present, in this order: [MethodAPIKey] (on the routes of
// [EndpointRules.APIKeyRoute] only), then the Authorization header
// ([MethodBearer], [MethodBasic], or [MethodGalaxyToken] and [MethodBareToken] on the routes
// [EndpointRules.SchemeRoute] names only), then a download grant in the query
// ([MethodGrant]), then [MethodSession], then none.
type Method string

// The credential sources.
const (
	MethodNone Method = ""
	// MethodAPIKey is a quader token in [HeaderAPIKey] (R-AUTH-033).
	MethodAPIKey Method = "api_key"
	// MethodGalaxyToken is a quader token in "Authorization: Token <token>", the scheme the Ansible Galaxy clients send a configured
	// token with, read only on a route that declares it (R-ANS-006, Q-ANS-4). It is the label of the request log and of
	// quader_auth_attempts_total as well as the audit method.
	MethodGalaxyToken Method = "galaxy_token"
	// MethodBareToken is a quader token in "Authorization: <token>" without a scheme, the stored key Cargo and RubyGems send
	// verbatim, read only on a route that declares it (formats/cargo.md R-CARGO-009, formats/rubygems.md R-GEMS-008, ADR-740). It is
	// the label of the request log and of quader_auth_attempts_total as well as the audit method, whichever format's route read it.
	MethodBareToken Method = "bare_token"
	MethodBearer    Method = "bearer"
	MethodBasic     Method = "basic"
	MethodSession   Method = "session"
	// MethodClientCertificate is a client certificate: of a link between Quader's pods, the one credential of the scan listener's
	// database routes, which admit the malware scanner by its name (malware-scanning.md R-MAL-006, Q-MAL-27); and of a request on an
	// endpoint with auth.client_certificates, the certificate subject (R-EP-010 item 5, formats/clamav.md R-CLAMAV-010).
	MethodClientCertificate Method = "client_certificate"
	// MethodLink is the link in the path of /files/-/<link>/<name> (storage.md R-STOR-113): on that route the stage reads it and no
	// other credential (R-AUTH-001).
	MethodLink Method = "link"
	// MethodGrant is the download grant in the query of a request without Authorization on a route that declares it (endpoints.md
	// R-EP-021): the token it names is the principal's credential, and the request log, the metrics and the audit name the method
	// grant beside the token's ID.
	MethodGrant Method = "grant"
	// MethodOllamaKey is Ollama's signature, "Authorization: <base64 key blob>:<base64 signature>" without a scheme (R-AUTH-050): the
	// registry's token service presents it ([PresentedFrom]) and nothing else reads it, so on every other route a value of its form has
	// no scheme the stage reads and is rejected (R-AUTH-049).
	MethodOllamaKey Method = "ollama_key"
)

// Scheme is a form of the Authorization header besides Bearer and Basic that a route reads as a Quader token
// ([EndpointRules.SchemeRoute]): the composition root maps formats.AuthScheme to it, since the stage links no format code.
type Scheme uint8

// The schemes a route declares.
const (
	// SchemeNone is a route that reads Bearer and Basic only, and every request outside the package protocols.
	SchemeNone Scheme = iota
	// SchemeToken is "Authorization: Token <token>" of the Galaxy clients (R-ANS-006).
	SchemeToken
	// SchemeBare is "Authorization: <token>" without a scheme, as Cargo sends it (R-CARGO-009).
	SchemeBare
)

// HeaderAPIKey is the NuGet API-key header (R-AUTH-001 item 1, R-AUTH-033). The
// stage examines it on the routes that declare it while
// auth.clients.nuget_api_key_header is on ([Options.APIKeyHeader]).
const HeaderAPIKey = "X-NuGet-ApiKey" //nolint:gosec // G101: a header name, not a credential

// Credential is what proved the principal: IDs and states, and the hash of a token's secret, never the secret.
type Credential struct {
	Method    Method
	SessionID string
	// SecurityKey is the name of the declared security key a local administrator session was opened with (R-AUTH-048); "" for
	// every other credential and for a session opened with the password alone.
	SecurityKey string
	TokenID     string
	TokenType   token.Type
	// SecretSHA256 is the SHA-256 of the secret of the token TokenID names, or of an Ollama key's public key, when the token itself or a
	// registry token issued for it was presented: what a download grant of the request is bound to (endpoints.md R-EP-021). Zero for
	// every other credential, a grant included, whose request is handed no new grant.
	SecretSHA256 [32]byte
	// TechnicalTokenID is the technical token of a service-account token (R-AUTH-045), from the token cache entry; empty for
	// every other credential.
	TechnicalTokenID string
	// ExpiresAt is when the credential stops authenticating: a token's expiry, or a session's end without another request (the
	// earlier of its two deadlines, Q-AUTH-686); nil for a token that does not expire and for every other credential.
	ExpiresAt     *time.Time
	Scope         *scope.Scope // nil: no ceiling (sessions)
	BasicUsername string
	// Registry is the grant of a registry token (R-OCI-005): the further ceiling the route's action must be within on the
	// routes below /v2/. Nil for every other credential. With a registry token, Method is MethodBearer, TokenID, TokenType
	// and Scope are those of the quader token it was issued for (nothing for an anonymous one), and ExpiresAt is the registry
	// token's expiry.
	Registry *registrytoken.Grant
	// NarrowedExpiresAt is, with a registry token, the expiry of the quader token it was issued for: the bound of a download grant
	// its request gets (endpoints.md R-EP-023). Nil when that token does not expire, and for every other credential.
	NarrowedExpiresAt *time.Time
	// ScanID is the scan's ID of a scan token (R-OCI-037), for the request log; empty for every other credential.
	ScanID string
	// Blob is what a blob token reaches (malware-scanning.md R-MAL-006): one repository and one blob. Nil for every other credential.
	Blob *registrytoken.BlobRef
	// Certificate is the leaf of the client certificate of the certificate subject (R-EP-010 item 5, formats/clamav.md R-CLAMAV-010);
	// nil for every other credential.
	Certificate *ClientCertificate
	// Link is the link of a request on the link route (MethodLink, storage.md R-STOR-113): the file it opens, or the reason it opens
	// none. Nil for every other credential.
	Link *LinkCredential
}

// ClientCertificate is what the record of a certificate subject names of the leaf its listener verified (Q-CLAMAV-12): the subject and
// the issuer as RFC 4514 strings, each cut at MaxCertificateName bytes, and the serial in lower-case hexadecimal.
type ClientCertificate struct {
	Subject string
	Issuer  string
	Serial  string
}

// Result is what the stage yields for an authenticated or anonymous request. A
// rejection is the error return of [Authenticator.Authenticate].
type Result struct {
	// Anonymous is true when the request carries no credential and the endpoint
	// and R-AUTH-037 allow anonymous access.
	Anonymous  bool
	Principal  principal.Principal
	Groups     []principal.GroupRef
	Credential Credential
	// CI is the frozen bundle of a CI token (token.Info.CI); nil for every other credential
	// (R-AUTHZ-014, Q-CI-17).
	CI *claims.Frozen
	// CIPrincipals are the triggering users and service accounts the bundle names (R-CI-024), read at this request
	// (ciPrincipals, Q-AUTH-666); nil for every other credential.
	CIPrincipals []authz.CIPrincipal
}

// EndpointRules is what the stage needs to know about the endpoint of the
// request (R-EP-010). The composition root builds it from the endpoint of the
// request context; the defaults are those of the default endpoint.
type EndpointRules struct {
	// Name is the endpoint name; "default" for the default endpoint.
	Name string
	// AcceptsSession is true when the endpoint's surface holds ui.
	AcceptsSession bool
	// TokenTypes are the accepted token types (auth.token_types).
	TokenTypes []token.Type
	// BoundTokensOnly refuses unbound tokens (auth.bound_tokens_only).
	BoundTokensOnly bool
	// Anonymous is true when the endpoint admits requests without a credential (auth.anonymous): the visibility levels decide
	// what they read (R-AUTH-037). False closes content, not the sign-in: see SignIn.
	Anonymous bool
	// SignIn is true when the endpoint's configured surface holds ui: while Anonymous is false, the routes of the sign-in
	// (R-AUTH-037 "Always unauthenticated") stay open there and no public operation does (R-EP-010 item 4). It is the
	// configured surface, not the one the process's role leaves of it, which AcceptsSession is: npm's legacy login is a route
	// of the family packages. A route the process does not serve stays an unknown path (Served).
	SignIn bool
	// BrowserLogin is true when the endpoint offers the command-line logins that end in the browser
	// (httpserver.Endpoint.OffersBrowserLogin): while Anonymous is false, the starts of npm's web login and of the device grant
	// stay open there (R-AUTH-037, Q-AUTH-3980).
	BrowserLogin bool
	// CodeLogin is true when the endpoint offers Terraform's login too (httpserver.Endpoint.OffersCodeLogin): while Anonymous is
	// false, its discovery document and its two endpoints stay open there, and whatever Anonymous is, a refused token does not stop
	// the login at the document (Q-AUTH-13850). False for a request a Bastion forwards, which is offered no login.
	CodeLogin bool
	// ClientCertificates is auth.client_certificates (R-EP-010 item 5): a request without a token whose connection carries a chain
	// the listener verified is the certificate subject. Configuration allows it on a further endpoint with tls.client_ca_file only.
	ClientCertificates bool
	// Served reports whether the process serves the route family of the request on this
	// endpoint (R-EP-005, Q-ARCH-298, Q-ARCH-302). A request of a family it does not serve
	// is never "always open" and never public: without a credential it is decided like an
	// unknown path, so that the 401 or the anonymous pass that the chain gives does not tell
	// an outside audience which routes the process serves. Nil: every family is served.
	Served func(*http.Request) bool
	// PublicRoute reports whether the request matches a management API operation
	// that is declared public (or public by a switch): on an endpoint that admits
	// requests without a credential, such a request reaches its handler as the
	// anonymous principal whatever its method, because the operation's own declaration
	// decides (R-AUTH-037, R-API-008). A closed endpoint does not ask it: among these
	// operations are the reads of projects, packages and search. Nil: none is.
	PublicRoute func(*http.Request) bool
	// CredentialsIgnored reports whether the request matches a management API operation that declares x-quader-credentials: ignored
	// (a status badge, R-API-087, or the browser's start of terraform login, R-AUTH-036) or a format route that declares a constant answer (formats.Route.Constant, Q-ARCH-1500, Q-REPO-723):
	// the stage reads none of its credentials and decides it as a request without one, so a presented token, cookie or certificate
	// changes neither its answer nor its rate-limit class, and an invalid one is no 401. Nil: none is.
	CredentialsIgnored func(*http.Request) bool
	// QueryCredentialRefused reports whether the request names, in its query below the prefix of a format, the parameter in which that
	// format's clients have carried a credential (formats.Descriptor.QueryCredential: ovsx's token, formats/vsx.md Q-VSX-112). The stage
	// refuses such a request with the 401 of a missing credential before it reads any credential, a presented header included, so the
	// value in the URL never authenticates and no token is looked up; only on an endpoint that admits anonymous requests, since on any
	// other the client cannot learn that the header suffices (H-4685). The composition root hands the dispatcher's own reading of the
	// request line and leaves out a request a Bastion forwards (H-4685). Nil: none is.
	QueryCredentialRefused func(*http.Request) bool
	// APIKeyRoute reports whether the request matches a package-protocol route that
	// declares the API-key header (formats.Route.APIKey: NuGet's push, delete, relist
	// and symbol push, R-NUGET-012). Only there is [HeaderAPIKey] examined, before
	// Authorization (R-AUTH-001 item 1, R-AUTH-033), and there the session cookie is
	// never accepted, whatever the method (Q-AUTH-187). The composition root hands
	// the dispatcher's own match of the route, so the stage and the dispatcher agree
	// on it (Q-AUTH-186). The stage asks it only when a credential depends on the
	// answer. Nil: no route is.
	APIKeyRoute func(*http.Request) bool
	// SchemeRoute is the authorization scheme the package-protocol route the request matches declares (formats.Route.AuthScheme,
	// ADR-693): [SchemeToken] on every route of the Ansible Galaxy format (R-ANS-006), [SchemeBare] on every route of the Cargo
	// format (R-CARGO-009) and on RubyGems' push, yank, signin and owners (R-GEMS-008), [SchemeNone] elsewhere. Only on such a route is "Authorization: Token <quader token>", or the token
	// without a scheme, a credential, with the checks of a Bearer token and the method [MethodGalaxyToken] or [MethodBareToken];
	// on every other route that header is not a quader token and is rejected without a lookup. The composition root hands the
	// dispatcher's own match, as for APIKeyRoute, and the stage asks it only for a request whose header has the scheme Token or
	// none. Nil: no route is.
	SchemeRoute func(*http.Request) Scheme
	// HubTokenSpellingRoute reports whether the request matches a package-protocol route that declares the Hub spelling of a token
	// (formats.Route.HubTokenSpelling: every route of the Hugging Face format, R-HF-009, ADR-368). Only there is a Bearer token or a
	// Basic password hf_qdr<type><rest> the Quader token qdr_<type>_<rest> (R-AUTH-022); on every other route it is no Quader token
	// and is rejected without a lookup. The composition root hands the dispatcher's own match, as for APIKeyRoute, and the stage asks
	// it only for a secret in that form. Nil: no route is.
	HubTokenSpellingRoute func(*http.Request) bool
	// DownloadGrantRoute reports whether the request matches a package-protocol route that declares the download grant
	// (formats.Route.DownloadGrant, endpoints.md R-EP-021). Only there is a grant in the query of a request without Authorization a
	// credential; anywhere else a grant is refused with 401 invalid_grant. The composition root hands the dispatcher's own match, as for
	// APIKeyRoute, and the stage asks it only for a request whose query carries a grant. Nil: no route is.
	DownloadGrantRoute func(*http.Request) bool
	// XetTokenRoute reports whether the request matches a package-protocol route that declares the Xet token (formats.Route.XetToken:
	// the Xet read routes of the Hugging Face format, formats/huggingface.md R-HF-029, R-HF-034, ADR-486). Only there is a registry token
	// outside /v2/ a credential, and only one of the kind Xet; on every other route outside /v2/ a registry token is no Quader token and is
	// rejected without a lookup. There a download grant that has expired answers 403, on which hf_xet asks for its links again. The
	// composition root hands the dispatcher's own match, as for APIKeyRoute, and the stage asks it only for a registry token outside /v2/
	// or a grant that has expired. Nil: no route is.
	XetTokenRoute func(*http.Request) bool
	// UploadGrantRoute reports whether the request matches a package-protocol route that declares the upload grant
	// (formats.Route.UploadGrant, ADR-486: a Hugging Face LFS object). Only there is a grant in the query a credential, and only an upload
	// grant: it is verified with the upload grant's keys, never a download grant's. Nil: no route is.
	UploadGrantRoute func(*http.Request) bool
	// Refused, when set, is told of every request the endpoint's rules refused
	// (R-EP-010): a token type the endpoint does not accept, a token bound
	// elsewhere or an unbound token where only bound ones are accepted, and a
	// request without a credential on an endpoint without anonymous access. The
	// composition root counts it in quader_endpoint_credentials_refused_total and
	// records token.rejected with reason endpoint_not_accepted (R-EP-009). The
	// answer is the 401 of an unknown token or of a missing credential either way.
	Refused func(r *http.Request, f Refusal)
	// Unknown, when set, is told of a request that presents a token in quader's form of which this installation holds nothing: it never
	// issued it, or the token's row is gone. A token that was revoked or has expired, one whose owner is disabled, the token behind a
	// registry token, which this installation signed, and a Bastion's token or a link's secret are none of these. The answer is the same
	// 401 either way and names no reason (R-AUTH-002); only the check of the Bastion interface asks (R-BAS-9350).
	Unknown func(*http.Request)
	// ScanOnly marks the endpoint of the scan listener (R-ARCH-037, R-EP-010): it accepts a scan token of an image below /v2/, a
	// blob token on the blob route and the malware scanner's certificate on the database routes, and nothing else, the anonymous
	// request included, with 401 and no challenge, and counts nothing towards the failed-credential throttle (R-AUTH-038). scan.go.
	ScanOnly bool
	// MalwareScanner reports whether the client certificate of a request on the scan listener is the malware scanner's
	// (malware.scan_listener.client_name): the malware scanning's routes admit no other kind of pod (Q-MAL-27, Q-MAL-61). A request
	// without TLS has no certificate to ask and passes (H-1108). Nil admits every client the listener's handshake admitted.
	MalwareScanner func(*http.Request) bool
	// MalwareDatabase is the system subject of the client certificate of a request on the scan listener's database routes: the malware
	// scanner's (registrytoken.BlobSubject) for malware.scan_listener.client_name, the updater's (registrytoken.UpdaterSubject) for
	// updater_client_name, "" for any other certificate, which the routes refuse (Q-MAL-27, R-MAL-032). A request without TLS has no
	// certificate to ask and passes as the malware scanner (H-1108). Nil admits every client the listener's handshake admitted, as the
	// malware scanner.
	MalwareDatabase func(*http.Request) string
	// TrivyDatabase reports whether the client certificate of a request on the scan listener's image-scanning database routes is the
	// image scanner's (vulnerabilities.images.registry.client_name, R-VULN-049, Q-VULN-206): the loader of a scanner pod presents the
	// pod's pair. A request without TLS has no certificate to ask and passes (a listener without TLS, Q-VULN-210). Nil admits every client
	// the listener's handshake admitted.
	TrivyDatabase func(*http.Request) bool
	// ScannerKind is the kind of scanner the client certificate of a request on the scan listener names (trivy, clamav), "" for none:
	// the route of the scanner replicas admits a request of a kind and nothing else (R-OPS-048, Q-OPS-223). Without TLS there is no
	// certificate and no kind. Nil admits nothing there.
	ScannerKind func(*http.Request) string
}

// The reasons of an endpoint's refusal, the values of the reason label of
// quader_endpoint_credentials_refused_total (R-EP-009).
const (
	RefusedTokenType    = "token_type"
	RefusedTokenBinding = "token_binding"
	RefusedAnonymous    = "anonymous"
)

// Refusal is a request the endpoint's credential rules refused (R-EP-010).
type Refusal struct {
	// Reason is one of the Refused* values.
	Reason string
	// TokenType is the type of a refused token; TokenID its ID when the refusal
	// came after the lookup (a binding refusal). A type refusal makes no lookup,
	// so it has no ID.
	TokenType token.Type
	TokenID   string
}

func (ep EndpointRules) refused(r *http.Request, f Refusal) {
	if ep.Refused != nil {
		ep.Refused(r, f)
	}
}

func (ep EndpointRules) unknown(r *http.Request) {
	if ep.Unknown != nil {
		ep.Unknown(r)
	}
}

// Authenticator is the authentication stage. An error it returns is an
// *errs.Error of kind Unauthenticated (401 with the challenge of R-AUTH-002,
// code unauthenticated or invalid_token); a credential that is present but
// invalid never falls through to a lower-ranked source or to anonymous.
type Authenticator interface {
	Authenticate(r *http.Request, ep EndpointRules) (Result, error)
}
