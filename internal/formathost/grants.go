package formathost

import (
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// GrantMinter mints the query of a download grant for a token on a host name and an escaped path (endpoints.md R-EP-021): qdr_exp is
// now plus life (zero: the configured lifetime, R-EP-023) and never later than tokenExpires. *downloadgrant.Signer implements it.
type GrantMinter interface {
	Mint(host, escapedPath, tokenID string, life time.Duration, tokenExpires *time.Time) string
}

// DownloadGrants implements [formats.Host]: the grants of the minter the composition root wired (Options.Grants), or
// [formats.NoDownloadGrants] for a replica that has not wired it (ADR-340).
func (h *Host) DownloadGrants() formats.DownloadGrants {
	if h.o.Grants == nil {
		return formats.NoDownloadGrants()
	}
	return hostGrants{m: h.o.Grants}
}

type hostGrants struct{ m GrantMinter }

// URL implements [formats.DownloadGrants]: the grant of the credential that authenticated rq, read from the caller the authentication
// stage stored, on the URL's host name and escaped path, with the life of the request's route.
func (g hostGrants) URL(rq *formats.Request, rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || !u.IsAbs() || u.Hostname() == "" {
		return "", errs.E(errs.Internal, errs.CodeInternal, "A download grant needs an absolute URL.")
	}
	p := caller.PrincipalFrom(rq.Context())
	var route formats.Route
	if rq.Route != nil {
		route = *rq.Route
	}
	tokenID, expires, ok := grantFor(p, route)
	if !ok {
		return rawURL, nil
	}
	if p.Credential.Registry != nil && u.EscapedPath() != rq.URL.EscapedPath() {
		// The registry token's grant admitted the request's own path; a grant for another would reach past it (R-EP-023).
		return "", errs.E(errs.Internal, errs.CodeInternal, "A registry token's request gets a download grant for its own path only.")
	}
	q := g.m.Mint(u.Hostname(), u.EscapedPath(), tokenID, route.DownloadGrantTTL, expires)
	if u.RawQuery != "" {
		q = u.RawQuery + "&" + q
	}
	u.RawQuery = q
	return u.String(), nil
}

// grantFor names the credential a request's grant is minted for and its expiry, false when the request gets none. A PAT, a SAT or a CI
// token presented through Authorization or the API-key header gets a grant of its own (R-EP-021). A registry token gets one only on a
// route that declares [formats.Route.RegistryTokenGrant], for the Quader credential it narrows, a token or an Ollama key, bounded by
// that credential's expiry (R-EP-023); everywhere else its grant is a further ceiling a download grant would not carry. A request a
// grant authenticated is excluded, so a grant cannot renew itself beyond its qdr_exp.
func grantFor(p caller.Principal, route formats.Route) (string, *time.Time, bool) {
	c := p.Credential
	if p.Anonymous || c.TokenID == "" {
		return "", nil, false
	}
	if c.Registry != nil {
		ok := route.RegistryTokenGrant && c.Method == caller.MethodBearer && c.Registry.Digest == "" &&
			(directToken(c.TokenType) || c.TokenType == caller.TokenOLK)
		return c.TokenID, c.Registry.NarrowedExpiresAt, ok
	}
	switch c.Method {
	case caller.MethodBearer, caller.MethodBasic, caller.MethodAPIKey, caller.MethodGalaxyToken:
		return c.TokenID, c.ExpiresAt, directToken(c.TokenType)
	}
	return "", nil, false
}

// directToken reports whether a client presents a token of the type to a registry's API itself (R-AUTH-022).
func directToken(t caller.TokenType) bool {
	return t == caller.TokenPAT || t == caller.TokenSAT || t == caller.TokenCIT
}
