package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/auth/downloadgrant"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/errs"
)

// GrantVerifier verifies a download grant without a lookup (endpoints.md R-EP-021): the form, the key, the MAC over the host, the
// escaped path, qdr_exp and qdr_tid, and the expiry; it returns the grant with the ID of the token it names, which binds only that
// token's hash. *downloadgrant.Signer implements it.
type GrantVerifier interface {
	Verify(host, escapedPath, rawQuery string) (downloadgrant.Grant, error)
}

// IDValidator is what the stage needs of the token package to load the token a grant names by its ID as a presented token is
// loaded (R-AUTH-023): the cache, the freshness gate, the throttle and the rejection events, once binds has confirmed the hash of the
// token's secret (token.ErrNotBound otherwise). *token.Service implements it. A validator without it refuses every grant's token as
// unknown.
type IDValidator interface {
	CheckID(ctx context.Context, id string, binds func(secretSHA256 [32]byte) bool, req token.Request) (token.Info, error)
}

// grantable reports whether a grant may name a token of the type: the tokens of R-AUTH-022 a client presents to a registry's API, and
// an Ollama key, which a registry token's request on a route that declares it names (R-EP-023). The MAC binds a grant to the path it
// was minted for, so an Ollama key's grant stands only where such a route minted it.
func grantable(t token.Type) bool {
	return t == token.TypePAT || t == token.TypeSAT || t == token.TypeCIT || t == token.TypeOLK
}

// byGrant authenticates a request whose query carries a download grant and no Authorization header (R-EP-021), or an upload grant on a
// route that declares it (ADR-486), each verified with its own keys. On a route that declares neither, the grant is refused. On one that
// does, the first MAC and the expiry are checked first, without a lookup, so a forged grant costs no query; then the token it names is
// read by its ID, the second MAC is checked against the hash of its secret, so a grant minted with the key ring and without the
// database is refused (Q-EP-11780), and the token is loaded as a presented token is, with the endpoint's token types and bindings. The
// request is decided as that token's own: its owner's groups and status now, its scope, a CI token's bundle.
// Every refusal is 401 invalid_grant, never a fall-through to the session cookie or to anonymous; a refusal of the form, the key, the
// MAC, the expiry or the route counts as a failed credential of the address, a token's refusal as the validator counts it (R-AUTH-038).
func (s *Stage) byGrant(r *http.Request, path string, ep EndpointRules) (Result, error) {
	ctx := r.Context()
	upload := ep.UploadGrantRoute != nil && ep.UploadGrantRoute(r)
	detail := "The download grant is not valid."
	if upload {
		detail = "The upload grant is not valid."
	}
	reject := func(reason string) (Result, error) {
		return s.fail(MethodGrant, reason, s.unauthenticated(r, path, errs.CodeInvalidGrant, detail, false))
	}
	counted := func(reason string) (Result, error) {
		s.countFailure(ctx, r)
		return reject(reason)
	}
	verifier := s.o.Grants
	switch {
	case upload:
		// an upload grant's own keys (ADR-486): a download grant does not verify here, nor an upload grant on a download route
		verifier = s.o.UploadGrants
	case ep.DownloadGrantRoute == nil || !ep.DownloadGrantRoute(r):
		return counted("not_declared")
	}
	if verifier == nil {
		return counted("malformed")
	}
	grant, err := verifier.Verify(s.grantHost(r), r.URL.EscapedPath(), r.URL.RawQuery)
	if errors.Is(err, downloadgrant.ErrExpired) && ep.XetTokenRoute != nil && ep.XetTokenRoute(r) {
		// A xorb link that has expired answers 403, on which hf_xet asks for the reconstruction again (formats/huggingface.md R-HF-034).
		// It is no failed credential of the address: a long download meets links that expired on its way, one per xorb.
		return s.fail(MethodGrant, "expired", errs.E(errs.Forbidden, errs.CodeInvalidGrant, "The download grant has expired; ask for the reconstruction again."))
	}
	if err != nil {
		return counted(grantRejection(err))
	}
	iv, ok := s.o.Tokens.(IDValidator)
	if !ok {
		return counted("unknown")
	}
	info, err := iv.CheckID(ctx, grant.TokenID, grant.Binds, s.tokenRequest(r))
	if err != nil {
		return s.mapGrantTokenErr(r, path, err, reject)
	}
	if !grantable(info.Type) {
		return counted("type_not_accepted")
	}
	if len(ep.TokenTypes) > 0 && !slices.Contains(ep.TokenTypes, info.Type) {
		ep.refused(r, Refusal{Reason: RefusedTokenType, TokenType: info.Type, TokenID: info.ID})
		return reject("type_not_accepted")
	}
	return s.accept(r, ep, info, Credential{Method: MethodGrant, ExpiresAt: info.ExpiresAt}, reject)
}

// mapGrantTokenErr answers the failure of the grant's token: a throttled address and a storage failure as for a presented token (429,
// 503), and every refusal of the token - unknown, revoked, expired, of a disabled owner - as invalid_grant, which says no more than
// invalid_token does.
func (s *Stage) mapGrantTokenErr(r *http.Request, path string, err error, reject func(string) (Result, error)) (Result, error) {
	switch {
	case errors.Is(err, token.ErrThrottled):
		return s.mapTokenErr(r, path, MethodGrant, err)
	case errors.Is(err, token.ErrOwnerDormant), errors.Is(err, token.ErrOwner):
		return reject("principal_disabled")
	case errors.Is(err, token.ErrNotBound):
		return reject("signature")
	case errors.Is(err, token.ErrMalformed), errors.Is(err, token.ErrUnknown), errors.Is(err, token.ErrRevoked), errors.Is(err, token.ErrExpired):
		return reject(rejectionReason(err))
	}
	return s.mapTokenErr(r, path, MethodGrant, err)
}

// grantHost is the host name the grant of a request is checked against ([Options.GrantHost]); without it, the Host header without
// its port.
func (s *Stage) grantHost(r *http.Request) string {
	if s.o.GrantHost != nil {
		return s.o.GrantHost(r)
	}
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		return h
	}
	return r.Host
}

// grantRejection is the reason label of a grant that failed verification.
func grantRejection(err error) string {
	switch {
	case errors.Is(err, downloadgrant.ErrExpired):
		return "expired"
	case errors.Is(err, downloadgrant.ErrSignature), errors.Is(err, downloadgrant.ErrUnknownKey):
		return "signature"
	}
	return "malformed"
}
