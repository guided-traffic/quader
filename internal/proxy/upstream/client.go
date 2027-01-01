package upstream

import (
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// Client is the HTTP client of one remote repository in one version of its
// configuration. It is safe for concurrent use and keeps one connection pool.
//
// A request made with it carries no Authorization header of the caller's making:
// the hop policy removes any and adds the repository's credential for the hosts
// that may have it (R-REPO-033, R-REPO-039). Code that builds a request for an
// upstream therefore never sets that header.
type Client struct {
	key      string
	settings repository.RemoteSettings
	origin   *url.URL
	http     *http.Client
	// base is http without the guard, the outbound factory's own client: a connection test (probe.go) runs on a fresh pool of it and
	// checks the credential once before.
	base     *http.Client
	exchange *http.Client // the same policy, without the repository's read timeout (ExchangeHTTP)
	cred     *credential
	policy   *outbound.CredentialPolicy
	src      sources // remote.sources, resolved
}

// BearerSecret returns the repository's stored secret when its authMode is bearer, for a caller that must put it into a body (the
// refresh token of a single-sign-on exchange, R-ANS-019); false for any other mode and while the secret cannot be resolved.
func (c *Client) BearerSecret() (string, bool) {
	if c.cred == nil || c.cred.mode != repository.AuthBearer {
		return "", false
	}
	v, ok := strings.CutPrefix(c.cred.headers().Get("Authorization"), "Bearer ")
	return v, ok && v != ""
}

// CredentialHost reports whether the repository's credential may go to u: the hop policy's answer for the first hop.
func (c *Client) CredentialHost(u *url.URL) bool { return c.policy != nil && c.policy.Allows(u) }

// SendsCredential reports whether the client asks as the repository and not as anyone: with an account, a custom header, a client
// certificate or a key of remote.sources. What it fetches may be what only that account reads (remote-curation.md Q-CUR-93310). Every
// custom header counts: an upstream may grant access by any of them, and the hop policy treats them as the credential.
func (c *Client) SendsCredential() bool {
	s := c.settings
	return s.AuthMode == repository.AuthBasic || s.AuthMode == repository.AuthBearer || len(s.Headers) > 0 || s.ClientCertificate != nil ||
		c.src.sshSigner != nil || c.src.s3 != nil || c.src.gcs != nil
}

// ExchangeHeaderTimeout is the longest an exchange waits for response headers when its context does not end it first: the
// largest bound a format sets (npm.audit.timeout, 300 s).
const ExchangeHeaderTimeout = 5 * time.Minute

// Key is the key of the repository.
func (c *Client) Key() string { return c.key }

// Settings returns the settings the client was built from.
func (c *Client) Settings() repository.RemoteSettings { return c.settings }

// Origin is the parsed upstream URL.
func (c *Client) Origin() *url.URL {
	u := *c.origin
	return &u
}

// HTTP returns the client to send requests with. Its transport fails a request
// whose credential cannot be resolved with 502 upstream_secret_unavailable, and
// applies the egress rules, the TLS verification and the redirect rules.
func (c *Client) HTTP() *http.Client { return c.http }

// ExchangeHTTP returns the client for a request that a format makes outside the cache and bounds with its own context
// (the advisory request of an npm audit, R-NPM-038). It has the transport of [Client.HTTP] with the same credential,
// egress, TLS and redirect rules; its wait for response headers is [ExchangeHeaderTimeout] and not the repository's
// readTimeoutMs, which bounds the silence of a transfer. A client built without one (a test's) answers HTTP().
func (c *Client) ExchangeHTTP() *http.Client {
	if c.exchange != nil {
		return c.exchange
	}
	return c.http
}

// CredentialFingerprint is a digest of the credential the client sends now, the zero value for none. It changes with a rotation
// of a secret behind a reference, which moves no configuration version; the engine keys the tokens of an upstream's handshake
// with it.
func (c *Client) CredentialFingerprint() [32]byte { return c.cred.fingerprint() }

// Close drops the idle connections of the client's pools.
func (c *Client) Close() {
	c.http.CloseIdleConnections()
	if c.exchange != nil {
		c.exchange.CloseIdleConnections()
	}
}

// Allowed reports whether a request to u may be sent for this repository: its
// host is the upstream's, or matches an entry of extraHosts (R-REPO-043). The
// answer is 502 foreign_host_denied otherwise, and no request goes out. A URL
// that leaves an https upstream for http is refused as a redirect to http is,
// 502 insecure_redirect: upstream metadata cannot steer a fetch, or a credential
// of an extraHosts entry with sendCredentials, onto cleartext (R-REPO-039,
// Q-ARCH-224). It guards the URLs that come out of upstream metadata; redirects
// have their own rule (R-REPO-039) in the client. The refusal's cause is the
// [RefusedTarget], which a failure of the download queue names (R-CUR-011).
func (c *Client) Allowed(u *url.URL) error {
	if strings.EqualFold(c.origin.Scheme, "https") && !strings.EqualFold(u.Scheme, "https") {
		return errs.E(errs.UpstreamFailed, errs.CodeInsecureRedirect,
			"The upstream document of the repository "+c.key+" points to "+u.Scheme+"://"+u.Host+"; an https upstream is never left for cleartext.",
			refusedTarget(u))
	}
	return c.allowedHost(u)
}

// allowedHost is the host rule of [Client.Allowed]: the upstream's host or an extraHosts entry.
func (c *Client) allowedHost(u *url.URL) error {
	if Reachable(c.origin, c.settings.ExtraHosts, u) {
		return nil
	}
	return errs.E(errs.UpstreamFailed, errs.CodeForeignHostDenied,
		"The upstream document points to the host "+strings.ToLower(u.Hostname())+", which is neither the upstream of the repository "+c.key+" nor one of its extraHosts.", refusedTarget(u))
}

// Reachable is the host rule itself: u is on the origin's host, or on one an entry of extra matches.
func Reachable(origin *url.URL, extra []repository.ExtraHost, u *url.URL) bool {
	return sameHost(origin, u) || extraHostOf(extra, u) != nil
}

// extraHostOf names the extraHosts pattern that lets a request reach u, for the upstream test's answer (Q-REPO-489); nil for the
// upstream's own host and for a host that no entry matches.
func (c *Client) extraHostOf(u *url.URL) *string {
	if sameHost(c.origin, u) {
		return nil
	}
	return extraHostOf(c.settings.ExtraHosts, u)
}

// extraHostOf names the pattern of extra that matches u's host, nil for none.
func extraHostOf(extra []repository.ExtraHost, u *url.URL) *string {
	host := strings.ToLower(u.Hostname())
	for _, h := range extra {
		if ok, _ := path.Match(h.Pattern, host); ok {
			p := h.Pattern
			return &p
		}
	}
	return nil
}

func refusedTarget(u *url.URL) errs.Option {
	return errs.WithCause(&RefusedTarget{Address: observability.ScrubURLPath(u)})
}

// RefusedTarget is the cause of an [Client.Allowed] refusal, and of a refused redirect of a format that holds redirects to the
// repository's hosts (catalog.Facts.RedirectsHeldToHosts): the address the
// upstream named and Quader did not ask, scheme, host, port and path without the
// query, user information and fragment (a signed address of a CDN carries a
// credential in its query), rendered by observability.ScrubURLPath (R-OPS-013
// rule 7, Q-OPS-426). It stays in the process (R-ARCH-023); the download queue's
// failure names it as its target (R-CUR-011, Q-CUR-169).
type RefusedTarget struct {
	Address string
}

func (t *RefusedTarget) Error() string {
	return "upstream: the address " + t.Address + " was not asked"
}

// RefusedAddress is the address that was not asked: a format that read through a document, and does not know the address the
// engine derived, names its host from it (formats.UnreachedHost, remote-curation.md R-CUR-028).
func (t *RefusedTarget) RefusedAddress() string { return t.Address }

// Host is the host name of the address that was not asked.
func (t *RefusedTarget) Host() string {
	u, err := url.Parse(t.Address)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// sameHost compares the host names and the effective ports. A port that is the
// default of its scheme equals the other default, so that an upstream document of
// an http upstream may move to https on the same host; the way back is refused
// before (Allowed).
func sameHost(a, b *url.URL) bool {
	if !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	pa, pb := a.Port(), b.Port()
	return pa == pb || (isDefaultPort(a.Scheme, pa) && isDefaultPort(b.Scheme, pb))
}

func isDefaultPort(scheme, port string) bool {
	switch {
	case port == "":
		return true
	case strings.EqualFold(scheme, "https"):
		return port == "443"
	}
	return port == "80"
}

// guard fails a request before it is sent when the credential cannot be
// resolved, so a vanished secret file or a copied sealed value is 502
// upstream_secret_unavailable and never an anonymous request that the upstream
// would answer with 401.
type guard struct {
	next http.RoundTripper
	repo string
	cred *credential
}

func (g *guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := g.cred.check(g.repo); err != nil {
		return nil, err
	}
	return g.next.RoundTrip(r)
}

// CloseIdleConnections lets http.Client.CloseIdleConnections reach the pool.
func (g *guard) CloseIdleConnections() {
	if c, ok := g.next.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// AllowedMirror is [Client.Allowed] for a request of a mirror's discovery (Q-REPO-151): besides the upstream's host and the
// extraHosts entries, the host may be one of mirrorHosts, the hosts a format's lister names for this upstream (npm's replication
// host). viaMirrorHost is true for such a host; the request to it must carry no credential, no custom header and no client
// certificate (outbound.WithoutCredentials), also when an extraHosts entry with sendCredentials matches the host. The upstream's own
// host is never a mirror host. A host that is none of the three is 502 foreign_host_denied, and an https upstream is never left
// for cleartext, as for every other host.
func (c *Client) AllowedMirror(u *url.URL, mirrorHosts []string) (viaMirrorHost bool, err error) {
	if !sameHost(c.origin, u) {
		host := strings.ToLower(u.Hostname())
		for _, h := range mirrorHosts {
			if strings.EqualFold(h, host) {
				if strings.EqualFold(c.origin.Scheme, "https") && !strings.EqualFold(u.Scheme, "https") {
					return false, c.Allowed(u) // the insecure-redirect refusal
				}
				return true, nil
			}
		}
	}
	return false, c.Allowed(u)
}
