package app

import (
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// xetTokens issues the Xet access tokens behind formats.Host.XetTokens (formats/huggingface.md R-HF-029, Q-HF-69, ADR-486): registry
// tokens of the kind Xet, signed with keys derived from the replica's key ring and incarnation as every registry token, so that the
// authentication stage, which builds its signer from the same ring, verifies them. nil for an area built without a ring (a test).
func (a *App) xetTokens() (formats.XetTokens, error) {
	ring := part[keysArea](a.parts).ring
	if ring == nil {
		return nil, nil
	}
	signer, err := registrytoken.NewSigner(ring, part[postgresArea](a.parts).facts.Incarnation, a.cfg.OCI.TokenLifetime)
	if err != nil {
		return nil, err
	}
	return xetIssuer{signer: signer, now: time.Now}, nil
}

// xetIssuer implements formats.XetTokens over a registry token signer.
type xetIssuer struct {
	signer *registrytoken.Signer
	now    func() time.Time
}

// Issue implements formats.XetTokens: an anonymous token of pull for an anonymous caller, who gets no token of push (401: an upload has
// a writer, R-HF-030); for a caller a PAT, a SAT or a CI token authenticated
// through Authorization a token bound to it (the SHA-256 of the presented secret, its ID, type and owner), ending no later than it; 403
// for every other credential, whose request no registry token can stand for.
func (x xetIssuer) Issue(rq *formats.Request, pkg string, write bool) (string, time.Time, error) {
	p := caller.PrincipalFrom(rq.Context())
	req := registrytoken.XetRequest{Endpoint: endpointName(rq.Request), Repo: rq.Addressed(), Model: pkg, Access: registrytoken.XetRead}
	if write {
		req.Access = registrytoken.XetWrite
	}
	if p.Anonymous {
		if write {
			return "", time.Time{}, errs.E(errs.Unauthenticated, errs.CodeCredentialsRequired, "A Xet upload needs a token.")
		}
		req.Anonymous = true
		return x.signer.IssueXet(req, x.now())
	}
	c := p.Credential
	sum, ok := auth.PresentedTokenSHA256(rq.Request)
	switch {
	case !ok, c.Registry != nil, c.TokenID == "",
		c.Method != caller.MethodBearer && c.Method != caller.MethodBasic,
		c.TokenType != caller.TokenPAT && c.TokenType != caller.TokenSAT && c.TokenType != caller.TokenCIT:
		return "", time.Time{}, errs.E(errs.Forbidden, errs.CodeForbidden, "A Xet token is issued for a Quader token in HF_TOKEN.")
	}
	req.PrincipalKind, req.PrincipalID = string(p.Kind), p.ID
	req.Binding = registrytoken.Binding{TokenID: c.TokenID, TokenType: string(c.TokenType), SecretSHA256: sum}
	req.NarrowedExpiresAt = c.ExpiresAt
	tok, exp, err := x.signer.IssueXet(req, x.now())
	if err != nil {
		return "", time.Time{}, errs.Wrap(err, "huggingface.xet.token")
	}
	return tok, exp, nil
}

// endpointName is the name of the endpoint a request arrived on: the one a registry token is bound to and verified against (R-OCI-005).
func endpointName(r *http.Request) string {
	if ep := httpserver.EndpointFrom(r.Context()); ep != nil {
		return ep.Name()
	}
	return "default"
}

// xetTokenRoute tells the stage which requests reach a format route that declares the Xet token (R-HF-029, ADR-486): the dispatcher's
// own match, as for the API-key header.
func (a *App) xetTokenRoute() func(*http.Request) bool {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	return disp.XetTokenRoute
}
