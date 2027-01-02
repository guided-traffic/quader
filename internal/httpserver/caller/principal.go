package caller

import (
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/qname"
)

// This file holds the seam between the authentication stage (R-ARCH-005 step 6)
// and everything behind it: the value the chain stores in the request context.
// It is a plain value type of the edge layer. The domain packages (internal/auth,
// internal/authz) are below this layer and cannot import it; they define their
// own richer types, and the composition root and internal/api/v1 convert at the
// seam (docs/developer/architecture.md). The one type they share is the token
// scope, a leaf of its own (internal/auth/scope).

// PrincipalKind is what kind of identity a request was authenticated as
// (R-AUTHZ-002). The values are stable: they appear in audit events.
type PrincipalKind string

// The principal kinds.
const (
	// KindAnonymous is the caller without a credential (R-AUTH-037).
	KindAnonymous PrincipalKind = "anonymous"
	// KindUser is a user of the local table, signed in through OIDC or a token of
	// a user (R-AUTH-016).
	KindUser PrincipalKind = "user"
	// KindServiceAccount is a service account (R-AUTH-020).
	KindServiceAccount PrincipalKind = "service_account"
	// KindCI is a CI identity, the owner of a CI token (R-AUTH-022): an identity
	// mapping, issued by the CI exchange (R-CI-007).
	KindCI PrincipalKind = "ci"
	// KindBreakGlass is the break-glass administrator (R-AUTH-014). Authorization
	// grants it the administrator role without a role binding (R-AUTHZ-010).
	KindBreakGlass PrincipalKind = "break_glass"
	// KindBastion is the registration of a Bastion on its interface routes (R-BAS-008): the principal of a
	// request whose Bastion token the recognition stage checked. It holds no grant and is no subject of a
	// decision; the request log and the rate limits name it.
	KindBastion PrincipalKind = "bastion"
	// KindSystem is work of the product itself (R-AUTHZ-002): the subject vuln-scanner-trivy of a scan token on the scan
	// listener (R-OCI-037). It has no ID; the decision point decides it by a fixed rule.
	KindSystem PrincipalKind = "system"
	// KindCertificate is the certificate subject (R-AUTHZ-002, formats/clamav.md R-CLAMAV-010): a request without a token on an endpoint
	// with auth.client_certificates. It has no ID; its Name is the certificate's subject, Credential.ClientCert the leaf's names and
	// serial, and the decision point decides it by a fixed rule.
	KindCertificate PrincipalKind = "certificate"
	// KindLink is the link subject (storage.md R-STOR-113, authorization.md R-AUTHZ-044): a request on /files/-/<link>/<name>, whose
	// credential is the link in its path. It has no ID; its Name is the link's public hint, Credential.Link the one file it opens, and
	// the decision point decides it by a fixed rule.
	KindLink PrincipalKind = "link"
)

// AuthMethod is the credential source that proved the principal (R-AUTH-001).
type AuthMethod string

// The credential sources, in the order the stage tries them.
const (
	// MethodNone is the anonymous request.
	MethodNone AuthMethod = ""
	// MethodAPIKey is a quader token in the NuGet API-key header X-NuGet-ApiKey,
	// read only on a route that declares it (R-AUTH-033, Q-AUTH-186). The audit
	// records it as api_key; the request log and the metrics name it nuget_apikey.
	MethodAPIKey AuthMethod = "api_key"
	// MethodGalaxyToken is "Authorization: Token <token>", the scheme of the Ansible Galaxy clients, read only on a route that
	// declares it (R-ANS-006, Q-ANS-4). The request log, the metrics and the audit name it galaxy_token.
	MethodGalaxyToken AuthMethod = "galaxy_token"
	// MethodBareToken is "Authorization: <token>" without a scheme, the stored key Cargo and RubyGems send verbatim, read only on a
	// route that declares it (formats/cargo.md R-CARGO-009, formats/rubygems.md R-GEMS-008, ADR-740). The request log, the metrics and
	// the audit name it bare_token, whichever format's route read it.
	MethodBareToken AuthMethod = "bare_token"
	// MethodBearer is "Authorization: Bearer <token>".
	MethodBearer AuthMethod = "bearer"
	// MethodBasic is "Authorization: Basic base64(<any>:<token>)".
	MethodBasic AuthMethod = "basic"
	// MethodSession is the session cookie (R-AUTH-001 item 3).
	MethodSession AuthMethod = "session"
	// MethodClientCertificate is a client certificate: of a link between Quader's pods, the one credential of the scan listener's
	// database routes, which admit the malware scanner by its name (malware-scanning.md Q-MAL-27); and of the certificate subject on an
	// endpoint with auth.client_certificates (R-EP-010 item 5).
	MethodClientCertificate AuthMethod = "client_certificate"
	// MethodLink is the link in the path of /files/-/<link>/<name> (R-STOR-113): on that route the stage reads no other credential.
	MethodLink AuthMethod = "link"
	// MethodGrant is the download grant in a URL's query (endpoints.md R-EP-021): TokenID, TokenType, ExpiresAt and Scope are those
	// of the token it names. A request authenticated by a grant is handed no new grant.
	MethodGrant AuthMethod = "grant"
	// MethodOllamaKey is Ollama's signed token request of the registry's token service (R-AUTH-050): TokenID, TokenType (olk),
	// ExpiresAt and Scope are those of the Ollama key the signature verified with.
	MethodOllamaKey AuthMethod = "ollama_key"
)

// TokenType is the type of a quader token, from its prefix (R-AUTH-022).
type TokenType string

// The token types.
const (
	TokenPAT TokenType = "pat" // qdr_pat_, personal access token
	TokenSAT TokenType = "sat" // qdr_sat_, service-account token
	TokenCIT TokenType = "cit" // qdr_cit_, CI token
	TokenLNK TokenType = "lnk" // qdr_lnk_, a link to one stored file (R-STOR-112)
	TokenOLK TokenType = "olk" // an Ollama key, a server's public key without a secret or a prefix (R-AUTH-049)
)

// TokenHash is the SHA-256 of a token's secret. It is no secret of a client, and with a key of the key ring it is what mints a
// credential for the token, so it sits behind a pointer and renders nothing: no print, log line or JSON document of a [Principal] shows
// it. The zero value holds none.
type TokenHash struct{ sum *[32]byte }

// HashOf is the token hash sum.
func HashOf(sum [32]byte) TokenHash { return TokenHash{sum: &sum} }

// Sum is the hash; ok is false for the zero value.
func (h TokenHash) Sum() (sum [32]byte, ok bool) {
	if h.sum == nil {
		return sum, false
	}
	return *h.sum, true
}

// String, GoString and LogValue render nothing of the hash.
func (TokenHash) String() string { return "[REDACTED]" }

// GoString implements fmt.GoStringer.
func (TokenHash) GoString() string { return "[REDACTED]" }

// LogValue implements slog.LogValuer.
func (TokenHash) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// GroupRef names a group the caller belongs to.
type GroupRef struct {
	// ID is the immutable ID in the principal table (R-AUTHZ-002).
	ID   string
	Name string
}

// Credential is what proved the principal. The zero value is the anonymous
// request. It holds IDs and states, never a token value or session secret; the one
// hash it carries renders nothing ([TokenHash], R-AUTH-041).
type Credential struct {
	Method AuthMethod
	// SessionID is the ID of the UI session (MethodSession).
	SessionID string
	// SecurityKey is the name of the declared security key a local administrator session was opened with (R-AUTH-048); "" for
	// every other credential and for a session opened with the password alone.
	SecurityKey string
	// TokenID and TokenType identify the token (MethodBearer, MethodBasic, MethodAPIKey).
	TokenID   string
	TokenType TokenType
	// TokenHash is what a download grant of the request is bound to beside TokenID (endpoints.md R-EP-021): set for a token presented
	// itself or through a registry token, for an Ollama key through its registry token.
	TokenHash TokenHash
	// TechnicalTokenID is the technical token a service-account token is a secret of (R-AUTH-045): the subject of the
	// request's budget, the same across rotations and new secrets (usage-and-limits.md R-LIM-001). Read from the token
	// cache entry, so it costs no query; empty for every credential that is no service-account token. For a registry
	// token it is the one of the quader token the registry token was issued for.
	TechnicalTokenID string
	// ExpiresAt is when the credential stops authenticating: a token's expiry, or a session's end without another request
	// (Q-AUTH-686); nil for a token that does not expire and for every other credential. whoami states it; the marking of a
	// Bastion request reports a token's (R-BAS-013).
	ExpiresAt *time.Time
	// Scope is the token's ceiling: the owner's grants at use time intersected
	// with it (R-AUTH-024, R-AUTHZ-013); it never grants anything. Nil means there
	// is none: sessions and the break-glass session are bounded by the
	// principal's own rights only. Its Endpoints bind the token to endpoint names
	// (R-EP-011); the stage has already refused a token on another endpoint.
	Scope *scope.Scope
	// BasicUsername is the username of a Basic credential, recorded for
	// diagnostics and otherwise ignored (R-AUTH-001).
	BasicUsername string
	// Registry is the grant of a registry token (R-OCI-005), nil for every other
	// credential: a further ceiling below /v2/ that the registry root checks before
	// the decision point. With it, TokenID, TokenType and Scope are those of the
	// quader token the registry token was issued for (none for an anonymous one).
	Registry *RegistryGrant
	// ScanID is the scan's ID of a scan token (R-OCI-037): what joins the request log of
	// the scan listener with the worker's and the scanner's log lines. It is no secret.
	ScanID string
	// ScanBlob is what a blob token reaches (malware-scanning.md R-MAL-006): the one repository
	// and the one blob of the malware scanner's read. Nil for every other credential.
	ScanBlob *ScanBlob
	// ClientCert is the leaf of the certificate subject's client certificate (formats/clamav.md R-CLAMAV-010, Q-CLAMAV-12): what the
	// request log, the usage store and an audit event name. Nil for every other credential.
	ClientCert *ClientCert
	// Link is the one file a link opens (MethodLink, R-STOR-113): nil for every other credential. A link the stage could not
	// accept carries a Link with Refusal set and no file.
	Link *LinkReach
}

// LinkReach is what the link of a request on /files/-/<link>/<name> opens, as the stage resolved it (R-STOR-113): the repository and
// the stored file, by the item's row and its path, and the link's creator. Refusal is why the stage accepted no file ("" when it did):
// every refusal is answered alike by the route, so the reason only reaches the request's metrics. Throttled and Unavailable are the two
// that are answered as what they are, as for every credential (R-AUTH-038).
type LinkReach struct {
	Repo   qname.Repo
	ItemID int64
	Path   string
	// Creator is who created the link, as the stage read it at this request; the decision point opens the file only while its access
	// allows deploy on the path (storage.md Q-STOR-645). Nil for a link that opens nothing.
	Creator *LinkCreator
	// Refusal is "" for a link that opens its file, otherwise the reason of the stage.
	Refusal string
}

// CIPrincipal is a triggering user or a service account a CI token's bundle names (R-CI-024), as the edge carries it: the principal
// with its status, its external flag and its groups.
type CIPrincipal struct {
	ID       string
	Kind     PrincipalKind
	Name     string
	Active   bool
	External bool
	Groups   []GroupRef
}

// LinkCreator is the creator of a link as the edge carries it: the principal with its status, its external flag and its groups.
type LinkCreator struct {
	ID       string
	Kind     PrincipalKind
	Name     string
	Active   bool
	External bool
	Groups   []GroupRef
}

// The refusals of a link the route answers as what they are (the values of auth.LinkThrottled and auth.LinkUnavailable); every
// other refusal is the route's one answer of a link that opens nothing.
const (
	LinkThrottled   = "throttled"
	LinkUnavailable = "unavailable"
)

// Opens reports whether the reach names a file.
func (l *LinkReach) Opens() bool { return l != nil && l.Refusal == "" && l.ItemID != 0 }

// ClientCert is the leaf of a certificate subject's client certificate as the edge carries it: the subject and the issuer as RFC 4514
// strings of at most 255 bytes (a longer one cut, with its marker), and the serial in lower-case hexadecimal.
type ClientCert struct {
	Subject string
	Issuer  string
	Serial  string
}

// ScanBlob is the reach of a blob token as the edge carries it: the repository that holds the
// blob, which the decision point's rule of system:malware-scanner-clamav reads and the usage store
// records the read under (Q-LIM-80), and the blob's digest, sha256:<64 hex>.
type ScanBlob struct {
	Repo   qname.Repo
	Digest string
}

// RegistryGrant is the grant of a registry token as the edge carries it: at most
// 16 entries of an image name of a repository with the actions of the distribution
// token protocol, and the catalog (R-OCI-005, R-OCI-006). It never grants anything:
// the decision point decides every request again.
type RegistryGrant struct {
	Entries []RegistryEntry
	// Catalog is the grant registry:catalog:* (R-OCI-017).
	Catalog bool
	// Digest pins the grant of a scan token to one manifest (R-OCI-037, Q-OCI-227):
	// the enforcement point admits that manifest by its digest and the blobs of the
	// entry's name, nothing else. Empty for a client's registry token.
	Digest string
	// NarrowedExpiresAt is the expiry of the Quader credential the token was issued for (Credential.TokenID): the bound of the
	// download grant a request of it gets on a route that declares one (endpoints.md R-EP-023). Nil when that credential does not
	// expire and for an anonymous token.
	NarrowedExpiresAt *time.Time
}

// RegistryEntry is one entry of a [RegistryGrant]: the repository and the image
// name as the client addressed them, and the actions.
type RegistryEntry struct {
	Repo               qname.Repo
	Name               string
	Pull, Push, Delete bool
}

// Allows reports whether the grant holds the token action ("pull", "push" or
// "delete") on the image name of the repository. A nil grant holds nothing.
func (g *RegistryGrant) Allows(repo qname.Repo, name, action string) bool {
	if g == nil {
		return false
	}
	for _, e := range g.Entries {
		if e.Repo == repo && e.Name == name &&
			(action == "pull" && e.Pull || action == "push" && e.Push || action == "delete" && e.Delete) {
			return true
		}
	}
	return false
}

// PullsImage reports whether the grant holds pull on the whole image name of the repository: an entry of the name with pull,
// and no pin to one manifest (a scan token's grant reaches one manifest and its blobs, never the tags of the image). A nil grant
// holds nothing. The marking and the check of a Bastion limit a caller's shape on a package with it (bastion.md R-BAS-082,
// R-BAS-083).
func (g *RegistryGrant) PullsImage(repo qname.Repo, name string) bool {
	return g != nil && g.Digest == "" && g.Allows(repo, name, "pull")
}

// Principal is the authenticated caller, or the anonymous one. It is the seam
// between the authentication stage and the handlers: handlers and the
// authorization step receive only this and never parse credentials themselves
// (R-AUTH-001).
//
// Whether the caller holds the system administrator capability is not a field.
// Authorization decides it from the principal's role bindings, the credential's
// scope and the principal kind (R-AUTHZ-010, R-AUTHZ-013).
type Principal struct {
	// Anonymous is true when the request carried no credentials. Existing code
	// tests this field; it equals Kind == KindAnonymous for principals the
	// authentication stage builds.
	Anonymous bool
	// Kind is the principal kind; empty for a Principal built by a test that only
	// sets Name.
	Kind PrincipalKind
	// ID is the immutable ID of the principal table row; empty when anonymous.
	ID string
	// Name is the username, service-account name or CI principal reference
	// (R-AUTHZ-002); empty when anonymous.
	Name string
	// Groups are the groups of the principal as the stage resolved them from the
	// principal cache at request time: local memberships plus the synchronized
	// ones (R-AUTHZ-002, R-AUTH-023). Tokens carry no group lists. Empty for
	// anonymous and CI principals, whose principal set is not group-derived by
	// membership of a user.
	Groups []GroupRef
	// Mappings are the CI identity mapping references ("ci:<issuer>/<mapping>")
	// recorded on a CI token at exchange (R-AUTHZ-002).
	Mappings []string
	// CI is the frozen use-time bundle of a CI token: inline grants, groups, the
	// grants derived from the job's subject and the project identity (R-AUTHZ-014,
	// Q-CI-17). Nil for every other principal; the stage fills it from the token
	// cache entry.
	CI *claims.Frozen
	// CIPrincipals are the triggering users and service accounts the bundle names
	// (R-CI-024), as the stage read them at this request (Q-AUTH-666).
	CIPrincipals []CIPrincipal
	// Credential is what proved the principal.
	Credential Credential
	// External is the user's status as the authentication stage resolved it with the status and the groups from the principal
	// cache: its own flag or a group that marks its members external (R-AUTH-044); false for every principal that is no user. It makes the caller, through its session and
	// each of its tokens, not internal (R-AUTHZ-030).
	External bool
	// MinEpoch is the value of the request header Quader-Authz-Min-Epoch of an
	// authenticated request, 0 when absent or anonymous (R-AUTHZ-032). The
	// composition root fills it after authentication succeeded.
	MinEpoch int64
}

// AnonymousPrincipal returns the caller without a credential.
func AnonymousPrincipal() Principal {
	return Principal{Anonymous: true, Kind: KindAnonymous}
}
