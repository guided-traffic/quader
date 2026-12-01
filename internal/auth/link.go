package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// LinkPrefix starts every path of the link route (storage.md R-STOR-113): /files/-/<link>/<name>. "-" is no project key
// (qname), so no repository address has it.
const LinkPrefix = "/files/-/"

// LinkResolver resolves the secret of a link by its SHA-256 (R-STOR-112): the one file it opens, from PostgreSQL. It refuses an
// unknown, a revoked link and one whose file is gone with token.ErrUnknown or token.ErrRevoked, after it counted the failure on the
// request's throttle, and a throttled address before any lookup with a *token.ThrottledError (R-AUTH-038).
type LinkResolver interface {
	ResolveLink(ctx context.Context, hash [32]byte, req token.Request) (Link, error)
}

// Link is the file a link opens.
type Link struct {
	ID     string
	Hint   string
	Repo   qname.Repo
	ItemID int64
	Path   string
}

// LinkCredential is the credential of a request on the link route: the link's ID and the file it opens, or the reason the stage
// opened nothing. It holds no secret and no hash.
type LinkCredential struct {
	Link
	// Refusal is "" for a link that opens its file; otherwise one of the Link* reasons.
	Refusal string
}

// The reasons of a link that opens nothing. Every one but LinkThrottled and LinkUnavailable is answered with the route's one
// refusal (R-STOR-113), so the reason reaches the metrics only.
const (
	LinkMalformed   = "malformed"
	LinkNotAccepted = "type_not_accepted"
	LinkUnknown     = "unknown"
	LinkThrottled   = "throttled"
	LinkUnavailable = "unavailable"
)

// isLinkRoute reports whether the escaped path is the link route. p is the escaped path of [rulePaths], so an escape never makes
// another path one.
func isLinkRoute(p string) bool { return strings.HasPrefix(p, LinkPrefix) }

// linkSecret is the first segment after [LinkPrefix] of the escaped path: the link as the client sent it.
func linkSecret(raw string) string {
	secret, _, _ := strings.Cut(strings.TrimPrefix(raw, LinkPrefix), "/")
	return secret
}

// byLink is the authentication of the link route (R-AUTH-001, R-STOR-113): the link in the path is the request's one credential.
// Authorization, the session cookie, the API-key header and a client certificate are not read, so a link answers every holder alike
// whatever else the client sends, and an invalid credential beside it is no 401. A GET or HEAD reads the link; any other method reads
// nothing and is the anonymous caller, whom the route answers 405.
//
// The stage refuses nothing here: a link that opens nothing is the link subject without a file, which the route answers with its one
// refusal, so that an unknown, a revoked, a malformed link and one the endpoint does not accept look alike, and no answer of the chain
// echoes the path. A link that fails the syntax or the checksum, and a link the lookup does not know, count as a failed credential of
// the client address (R-AUTH-038); a throttled address is not looked up.
func (s *Stage) byLink(r *http.Request, ep EndpointRules, raw string) (Result, error) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return anonymousResult(), nil
	}
	ctx := r.Context()
	secret := linkSecret(raw)
	refused := func(reason string) (Result, error) {
		s.o.Metrics.Attempt(metricMethod(MethodLink), "failure", reason)
		return linkResult(LinkCredential{Refusal: reason}), nil
	}
	typ, err := token.Check(secret)
	if err != nil || typ != token.TypeLNK {
		s.countFailure(ctx, r)
		return refused(LinkMalformed)
	}
	if len(ep.TokenTypes) > 0 && !slices.Contains(ep.TokenTypes, token.TypeLNK) {
		ep.refused(r, Refusal{Reason: RefusedTokenType, TokenType: token.TypeLNK})
		return refused(LinkNotAccepted) // refused without a database lookup (R-EP-010)
	}
	if s.o.Links == nil {
		return refused(LinkUnavailable)
	}
	req := token.Request{Source: sourceOf(r, s.clientAddr(r)), RetryAfter: failureWindow}
	if addr := s.clientAddr(r); s.o.Limiter != nil && addr.IsValid() && !exempt(addr, s.o.ExemptCIDRs) {
		req.Throttle = addrThrottle{l: s.o.Limiter, bucket: addr.String()}
	}
	l, err := s.o.Links.ResolveLink(ctx, token.Hash(secret), req)
	var throttled *token.ThrottledError
	switch {
	case err == nil:
		s.o.Metrics.Attempt(metricMethod(MethodLink), "success", "")
		return linkResult(LinkCredential{Link: l}), nil
	case errors.As(err, &throttled):
		s.o.Metrics.RateLimited("credential_failures")
		return refused(LinkThrottled)
	case errors.Is(err, token.ErrUnknown), errors.Is(err, token.ErrRevoked):
		return refused(LinkUnknown)
	}
	if _, ok := errs.As(err); !ok {
		s.log.Warn("link resolution failed", "err", err)
	}
	return refused(LinkUnavailable)
}

// linkResult is the result of the link route: the link subject, named by the link's public hint, with the file it opens or none.
func linkResult(c LinkCredential) Result {
	return Result{
		Principal:  principal.Principal{Kind: principal.KindLink, Name: c.Hint, Status: principal.StatusActive},
		Credential: Credential{Method: MethodLink, TokenID: c.ID, TokenType: token.TypeLNK, Link: &c},
	}
}
