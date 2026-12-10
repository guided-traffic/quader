package formathost

import (
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// GrantMinter mints the query of a download grant for a token on a host name and an escaped path (endpoints.md R-EP-021); qdr_exp is
// never later than tokenExpires. *downloadgrant.Signer implements it.
type GrantMinter interface {
	Mint(host, escapedPath, tokenID string, tokenExpires *time.Time) string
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

// URL implements [formats.DownloadGrants]: the grant of the token that authenticated rq, read from the caller the authentication stage
// stored, on the URL's host name and escaped path.
func (g hostGrants) URL(rq *formats.Request, rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || !u.IsAbs() || u.Hostname() == "" {
		return "", errs.E(errs.Internal, errs.CodeInternal, "A download grant needs an absolute URL.")
	}
	p := caller.PrincipalFrom(rq.Context())
	if !grantsFor(p) {
		return rawURL, nil
	}
	q := g.m.Mint(u.Hostname(), u.EscapedPath(), p.Credential.TokenID, p.Credential.ExpiresAt)
	if u.RawQuery != "" {
		q = u.RawQuery + "&" + q
	}
	u.RawQuery = q
	return u.String(), nil
}

// grantsFor reports whether the caller of a request gets a grant (R-EP-021): a PAT, a SAT or a CI token presented through
// Authorization or the API-key header. A registry token is excluded, because its own grant is a further ceiling a download grant
// would not carry; a request a grant authenticated is excluded, so a grant cannot renew itself beyond its qdr_exp.
func grantsFor(p caller.Principal) bool {
	c := p.Credential
	if p.Anonymous || c.TokenID == "" || c.Registry != nil {
		return false
	}
	switch c.Method {
	case caller.MethodBearer, caller.MethodBasic, caller.MethodAPIKey, caller.MethodGalaxyToken:
	default:
		return false
	}
	switch c.TokenType {
	case caller.TokenPAT, caller.TokenSAT, caller.TokenCIT:
		return true
	}
	return false
}
