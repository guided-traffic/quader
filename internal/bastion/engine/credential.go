package engine

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// anonymousKey is the credential key of every anonymous caller (R-BAS-019): the main installation's decision
// does not depend on the client address, so what they may read is shared. A refusal is kept per address (anonymousAt).
const anonymousKey = "anonymous"

// anonymousAt is the key of the anonymous callers of one client address, under which the shape none and the mark of a
// refused path are kept (R-BAS-019, Q-BAS-560). addr is the key the limits count the address by. No other credential key holds an "@", so the key of an address
// meets none of them.
func anonymousAt(addr string) string { return anonymousKey + "@" + addr }

// credential is what a request presents (R-BAS-019). The token string is held for the duration of the request
// only; every answer is keyed by [credential.key], the SHA-256 of the token string, for every presentation but Bearer with the
// presentation in front of it.
type credential struct {
	anonymous bool
	token     string
	key       string
	// hint is the public prefix of the token (prefix and four characters), for logs.
	hint string
	// method is "bearer", "basic", "form", "token" or "bare_token", for the request log.
	method string
	// registry is a registry token below the registry root (R-BAS-052): checked by its form only, checked by the main
	// installation on every use, its read shape at most partial. An anonymous registry token is no credential: it is
	// the anonymous caller (Q-BAS-168), and dropped is true.
	registry bool
	dropped  bool
	// link is the link in the path of /files/-/ (R-BAS-139): the request's one credential there, whatever else it sends.
	link bool
	// signed is a signed token request on the token service (identity-and-authentication.md R-AUTH-050, Q-BAS-563): checked by
	// its form only and verified by the main installation; each one is new, so no answer is kept for it.
	signed bool
	// grant is the download grant in the query of a request without Authorization (endpoints.md R-EP-021, Q-BAS-563): checked by
	// its form and its expiry only, verified by the main installation, and the token's own request there; its answers are kept
	// for no one, because a grant ends at its expiry and names one reader, so every read of one costs the main installation a request,
	// the conditional request of a kept entry at least. expires is the expiry it names.
	grant   bool
	expires time.Time
	// xet is the Xet token of a reconstruction of a Hugging Face repository (formats/huggingface.md R-HF-029, Q-BAS-570), a registry
	// token checked by its form and its expiry only (xetToken).
	xet bool
}

// keeps reports whether the answers the main installation gives for the credential are kept (R-BAS-020): never for a signed token
// request, a download grant or a Xet token, each of which stands for one request or one reader for minutes (Q-BAS-563, Q-BAS-570).
func (c credential) keeps() bool { return !c.signed && !c.grant && !c.xet }

// names reports whether the subject of a marking can be the caller of a request with this credential (R-BAS-020, Q-BAS-15530): the
// anonymous caller for a request the Bastion sends without a credential, a token for every other. Any other kind names no caller an
// answer is kept for, or (a link, an invalid credential) is read by its own rule.
func (c credential) names(sub iface.Subject) bool {
	switch sub.Kind {
	case iface.SubjectAnonymous:
		return c.anonymous
	case iface.SubjectToken:
		return !c.anonymous
	}
	return true
}

// hubSpellingFormat is the format whose routes read a token in the Hub's spelling (formats.Route.HubTokenSpelling, ADR-368); the Bastion
// links no format's code (R-BAS-001), so it is named here and held equal to the routes' declarations by
// TestR_BAS_019_ATokenInTheHubsSpellingIsReadOnTheRoutesThatDeclareIt.
const hubSpellingFormat = "huggingface"

// bareTokenFormats names the formats whose routes read a token without a scheme, as Cargo, RubyGems and Hex send it
// (formats.Route.AuthScheme, ADR-693, ADR-740); the Bastion links no format's code (R-BAS-001), so they are named here, in a function
// because R-ARCH-032 keeps package-level slices out of the Bastion, and held to the routes' declarations by
// TestR_BAS_019_ABareTokenIsReadOnThePathsOfTheFormatsThatDeclareIt.
func bareTokenFormats() []string { return []string{"cargo", "rubygems", "hex"} }

// hintLength is the length of the public prefix of a token in logs: the prefix and four characters.
const hintLength = 12

// credentialKey is the SHA-256 of the token string in hex.
func credentialKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// authorization reads the Authorization header the way the main installation does (internal/auth stage.go):
// Bearer, Basic with the token as the password, the scheme Token of the Galaxy clients (method "token", which
// parseCredential admits on the protocol family only), or a value without a scheme (method "bare", which
// parseCredential admits on the paths of bareTokenFormats only). present is true when the header carries any value, so a
// header that cannot be read is a refused credential and never a fall-through to anonymous. Cookies and
// X-NuGet-ApiKey are never read (R-BAS-019).
func authorization(h http.Header) (token, method string, present bool) {
	v := strings.TrimSpace(h.Get("Authorization"))
	if v == "" {
		return "", "", false
	}
	scheme, rest, spaced := strings.Cut(v, " ")
	rest = strings.TrimSpace(rest)
	switch {
	case strings.EqualFold(scheme, "Bearer"):
		return rest, "bearer", true
	case strings.EqualFold(scheme, "Token"):
		return rest, "token", true
	case !spaced && !strings.EqualFold(scheme, "Basic"):
		return v, "bare", true
	case strings.EqualFold(scheme, "Basic"):
		dec, err := base64.StdEncoding.DecodeString(rest)
		if err != nil {
			return "", "basic", true
		}
		_, pw, ok := strings.Cut(string(dec), ":")
		if !ok {
			return "", "basic", true
		}
		return pw, "basic", true
	}
	return "", "", true
}

// parseCredential classifies the credential of a request. ok is false for a credential the Bastion refuses
// itself: an unreadable header, a token that fails the syntax or the checksum, a token of the type bst or of an
// unknown prefix (R-BAS-019). Such a request is never sent to the main installation. Below the registry root a
// registry token as Bearer is a credential of its own (R-BAS-052): it has no checksum, so its form is checked
// (iface.RegistryTokenWellFormed), and one whose unverified claims name the anonymous principal is the anonymous
// caller (iface.RegistryTokenAnonymous, Q-BAS-168). On every other family its prefix is unknown. The scheme Token,
// which the main installation reads as a Quader token on the routes that declare it (every route of Ansible Galaxy,
// R-ANS-006), is read on /api/<format>/… only, checked like any token and forwarded unchanged; the main installation
// decides whether the scheme is a credential on the route. Its answers are keyed apart from the same token's under
// another scheme, so a refusal of the scheme on one route is never the token's answer on another (Q-BAS-203). On
// /api/huggingface/… a Bearer token or Basic password in the Hub's spelling, hf_qdr<type><rest>, is the token it spells
// (R-AUTH-022, ADR-368), as every route of that format reads it at the main installation; its answers are those of that token in the
// same header, and the header is forwarded unchanged. On every other path that spelling fails the syntax step. A Basic password is
// keyed apart from the token as Bearer (parsePassword). A value without a scheme, which Cargo and RubyGems send, is read on
// /api/cargo/… and /api/rubygems/… only, the formats whose routes read it at the main installation (R-CARGO-009, R-GEMS-008,
// ADR-740): checked like any token, keyed apart from the same token under another scheme and forwarded unchanged; on every other path
// it is refused without a request, as the main installation refuses it without a lookup.
func parseCredential(h http.Header, fam forwardable.Family, format string) (c credential, ok bool) {
	token, method, present := authorization(h)
	if !present {
		return credential{anonymous: true, key: anonymousKey}, true
	}
	if method == "bare" {
		if fam != forwardable.FamilyAPI || !slices.Contains(bareTokenFormats(), format) {
			return credential{method: method}, false
		}
		c, ok := parseToken(token, "bare_token")
		if ok {
			c.key = credentialKey("Bare " + token)
		}
		return c, ok
	}
	if fam == forwardable.FamilyAPI && format == hubSpellingFormat && method != "token" && strings.HasPrefix(token, mainclient.HubSpellingPrefix) {
		if raw, ok := mainclient.FromHubSpelling(token); ok {
			token = raw
		}
	}
	if method == "token" {
		if fam != forwardable.FamilyAPI {
			return credential{method: method}, false
		}
		c, ok := parseToken(token, method)
		if ok {
			c.key = credentialKey("Token " + token)
		}
		return c, ok
	}
	if fam == forwardable.FamilyRegistry && method == "bearer" && strings.HasPrefix(token, iface.RegistryTokenPrefix) {
		switch {
		case !iface.RegistryTokenWellFormed(token):
			return credential{method: method, registry: true}, false
		case iface.RegistryTokenAnonymous(token):
			return credential{anonymous: true, key: anonymousKey, registry: true, dropped: true}, true
		}
		return credential{token: token, key: credentialKey(token), hint: token[:hintLength], method: method, registry: true}, true
	}
	if method == "basic" {
		return parsePassword(token, method)
	}
	return parseToken(token, method)
}

// parsePassword is parseToken for a token presented as a password, in a Basic header or in the token form. Its answers are keyed apart
// from the token's as Bearer (Q-BAS-601): the main installation may refuse the presentation alone (auth.clients.basic.enabled) with the
// answer an unknown token gets, which it does until the next handshake says so (refusePassword), so what it says of a password is never
// the token's answer as Bearer, nor the other way round. Both forms of a password share the key, because the token service decides them
// alike (Q-OCI-57).
func parsePassword(token, method string) (credential, bool) {
	c, ok := parseToken(token, method)
	if ok {
		c.key = credentialKey("Basic " + token)
	}
	return c, ok
}

// refusePassword refuses the request's password by its form while the configuration says that the main installation accepts no token as
// one (R-BAS-019, Q-BAS-115890): nothing is sent, no kept answer is read, none is kept or checked, and it is no failed authentication.
func (e *engine) refusePassword(q *rq) {
	if (q.cred.method == "basic" || q.cred.method == "form") && !e.d.Link.Configuration().For(q.ctx()).Configuration.TokenAsPassword {
		q.cred, q.credOK = credential{method: q.cred.method}, false
	}
}

// signedRequest reads the signed token request of R-AUTH-050 on a GET of the token service (Q-BAS-563): an Authorization value
// without a scheme of the form iface.SignedTokenRequestWellFormed checks. It is a credential there and nowhere else, as at the
// main installation, which verifies its time, its signature over the URL the client built on the Bastion's host and its key; the
// value is forwarded unchanged. ok is false for every other request, whose credential parseCredential has read.
func signedRequest(h http.Header, core, method string) (credential, bool) {
	v := strings.TrimSpace(h.Get("Authorization"))
	if core != forwardable.CoreToken || method != http.MethodGet || !iface.SignedTokenRequestWellFormed(v) {
		return credential{}, false
	}
	return credential{token: v, key: credentialKey("Signed " + v), method: "signed", signed: true}, true
}

// grantCredential reads the download grant of R-EP-021 in the query of a request without Authorization (Q-BAS-563), as the main
// installation's authentication stage does: there such a query is the request's credential on a route that declares it and a 401
// everywhere else, never the anonymous caller, so the Bastion never answers it from or for the anonymous caller's answers. present
// is false for a request with Authorization or without a grant's parameter; ok is false for a grant that is not of the minted form.
func grantCredential(r *http.Request, hasAuth bool) (c credential, present, ok bool) {
	raw := r.URL.RawQuery
	if hasAuth || !iface.DownloadGrantPresent(raw) {
		return credential{}, false, false
	}
	exp, ok := iface.DownloadGrantExpiry(raw)
	return credential{key: credentialKey("Grant " + r.URL.EscapedPath() + "?" + raw), method: "grant", grant: true, expires: exp}, true, ok
}

// grantMark ends the cache target of a read that carries a download grant (grantTarget): no path or query holds a NUL byte.
const grantMark = "\x00grant"

// grantTarget is the target a read that carries a download grant is kept under (R-BAS-018, Q-BAS-563): the path and the query
// without the grant's parameters, marked as a grant's. The bytes one grant's read fills serve the next grant's read of the same path,
// each after the conditional request in which the main installation verifies that grant, since no answer is kept for a grant; a read
// without a grant never reaches them, because the main installation answers it at the same path otherwise (an Ollama blob with the
// redirect that names a grant).
func grantTarget(r *http.Request) string {
	t := r.URL.EscapedPath()
	var rest []string
	for part := range strings.SplitSeq(r.URL.RawQuery, "&") {
		name, _, _ := strings.Cut(part, "=")
		if part != "" && !iface.DownloadGrantPresent(name+"=") {
			rest = append(rest, part)
		}
	}
	if len(rest) > 0 {
		t += "?" + strings.Join(rest, "&")
	}
	return t + grantMark
}

// parseToken classifies a Quader token: the syntax and the checksum, never a Bastion token (R-BAS-019) and never a link, which is a
// credential of its route's path only (R-BAS-139, storage.md R-STOR-112).
func parseToken(token, method string) (credential, bool) {
	typ, valid := mainclient.TokenType(token)
	if !valid || typ == "bst" || typ == "lnk" {
		return credential{method: method}, false
	}
	return credential{token: token, key: credentialKey(token), hint: token[:hintLength], method: method}, true
}

// challenge is the WWW-Authenticate value of a 401 for the path family (R-AUTH-002): below the registry root the
// registry's challenge with the token service's realm, error="invalid_token" for a credential the Bastion refused
// (R-OCI-004, R-BAS-051); on the token service and every other family Basic for the package clients, Bearer for a
// browser, which Fetch Metadata headers reveal (the choice of internal/auth, Q-AUTH-173).
func (e *engine) challenge(q *rq, rejected bool) string {
	if q.fam == forwardable.FamilyRegistry && q.core != forwardable.CoreToken {
		return e.registryChallenge(registryScope(q.r.URL.EscapedPath()), rejected)
	}
	if q.r.Header.Get("Sec-Fetch-Mode") != "" || q.r.Header.Get("Sec-Fetch-Dest") != "" {
		return `Bearer realm="quader"`
	}
	return `Basic realm="quader"`
}
