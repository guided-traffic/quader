package formathost

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// GrantMinter mints the query of a download grant for a token, by its ID and the SHA-256 of its secret, on a host name and an escaped
// path (endpoints.md R-EP-021): qdr_exp is now plus life (zero: the configured lifetime, R-EP-023) and never later than tokenExpires.
// *downloadgrant.Signer implements it.
type GrantMinter interface {
	Mint(host, escapedPath, tokenID string, secretSHA256 [32]byte, life time.Duration, tokenExpires *time.Time) string
}

// errNoTokenHash is the error of a request whose caller names a token without its hash, which the authentication stage never builds: a
// grant without it would be refused at its use.
func errNoTokenHash() error {
	return errs.E(errs.Internal, errs.CodeInternal, "A grant needs the hash of the token that authenticated the request.")
}

// XetTokens implements [formats.Host]: the issuer the composition root wired (Options.XetTokens), or [formats.NoXetTokens] (ADR-486).
func (h *Host) XetTokens() formats.XetTokens {
	if h.o.XetTokens == nil {
		return formats.NoXetTokens()
	}
	return h.o.XetTokens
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
	if p.Credential.Registry != nil && u.EscapedPath() != rq.URL.EscapedPath() && !xetLink(rq, route, u) {
		// The registry token's grant admitted the request's own path; a grant for another would reach past it (R-EP-023). A Xet token's
		// request mints for the links of its answer below the same repository (ADR-486).
		return "", errs.E(errs.Internal, errs.CodeInternal, "A registry token's request gets a download grant for its own path only.")
	}
	sum, ok := p.Credential.TokenHash.Sum()
	if !ok {
		return "", errNoTokenHash()
	}
	q := g.m.Mint(u.Hostname(), u.EscapedPath(), tokenID, sum, route.DownloadGrantTTL, expires)
	if u.RawQuery != "" {
		q = u.RawQuery + "&" + q
	}
	u.RawQuery = q
	return u.String(), nil
}

// xetLink reports whether u may carry the grant of a Xet token's request on a route that declares formats.Route.XetToken (ADR-486): a
// link below the repository the request addressed on the request's host, a virtual repository's when a member serves the request
// (formats/huggingface.md R-HF-035). The format names the links; the grant names the Quader token the Xet token narrows, which the
// link's route decides as that token's own request.
func xetLink(rq *formats.Request, route formats.Route, u *url.URL) bool {
	if !route.XetToken || rq.Repo == nil || rq.Host == nil {
		return false
	}
	base, err := url.Parse(rq.Host.Links(rq).Registry(rq.Addressed()))
	return err == nil && base.Hostname() == u.Hostname() && strings.HasPrefix(u.EscapedPath(), base.EscapedPath())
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
	case caller.MethodBearer, caller.MethodBasic, caller.MethodAPIKey, caller.MethodGalaxyToken, caller.MethodBareToken:
		return c.TokenID, c.ExpiresAt, directToken(c.TokenType)
	}
	return "", nil, false
}

// directToken reports whether a client presents a token of the type to a registry's API itself (R-AUTH-022).
func directToken(t caller.TokenType) bool {
	return t == caller.TokenPAT || t == caller.TokenSAT || t == caller.TokenCIT
}

// UploadGrants implements [formats.Host]: the upload grants of the minter the composition root wired (Options.UploadGrants), or
// [formats.NoUploadGrants] for a replica that has not wired it (ADR-486).
func (h *Host) UploadGrants() formats.UploadGrants {
	if h.o.UploadGrants == nil {
		return formats.NoUploadGrants()
	}
	return hostUploadGrants{m: h.o.UploadGrants}
}

type hostUploadGrants struct{ m GrantMinter }

// URL implements [formats.UploadGrants]: the grant of the token presented through Authorization or the API-key header, with the
// minter's lifetime, and its expiry read back from the grant.
func (g hostUploadGrants) URL(rq *formats.Request, rawURL string) (string, time.Time, error) {
	u, err := url.Parse(rawURL)
	if err != nil || !u.IsAbs() || u.Hostname() == "" {
		return "", time.Time{}, errs.E(errs.Internal, errs.CodeInternal, "An upload grant needs an absolute URL.")
	}
	p := caller.PrincipalFrom(rq.Context())
	c := p.Credential
	if p.Anonymous || c.TokenID == "" || c.Registry != nil || !directToken(c.TokenType) {
		return rawURL, time.Time{}, nil
	}
	switch c.Method {
	case caller.MethodBearer, caller.MethodBasic, caller.MethodAPIKey:
	default:
		return rawURL, time.Time{}, nil
	}
	sum, ok := c.TokenHash.Sum()
	if !ok {
		return "", time.Time{}, errNoTokenHash()
	}
	q := g.m.Mint(u.Hostname(), u.EscapedPath(), c.TokenID, sum, 0, c.ExpiresAt)
	exp, _ := url.ParseQuery(q)
	secs, _ := strconv.ParseInt(exp.Get("qdr_exp"), 10, 64)
	if u.RawQuery != "" {
		q = u.RawQuery + "&" + q
	}
	u.RawQuery = q
	return u.String(), time.Unix(secs, 0), nil
}
