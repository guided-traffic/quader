package npm

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
)

// Trusted publishing (R-NPM-022). npm, pnpm and Yarn 4, run in a CI job with an ID token in NPM_ID_TOKEN, post that token to an
// exchange and publish with the token it answers. Two routes run one handler:
//
//	POST /-/npm/v1/oidc/token/exchange/package/{name}                the host root: npm, and pnpm before 11.28.7 and 12.15.0
//	POST <registry URL>/-/npm/v1/oidc/token/exchange/package/{name}  below every registry URL: Yarn 4 and current pnpm
//
// Both belong to the route family ci_exchange: the role api answers the host root, the role packages the route below a registry
// URL, whose /api prefix the edge sends it to (ha-and-helm.md R-HA-037, Q-HA-72 (b)). api has no format dispatcher, so the
// composition root registers both patterns itself with [Format.ExchangeHandler], and the router keeps each where its role serves it.
// The registry-relative route looks up no repository (Q-NPM-108): the token is bound to the package, not to the repository in the
// path, and an answer that is the same below any two keys tells an anonymous caller nothing about which repositories exist.

// TrustedPublishing is the exchange behind the routes: the composition root builds it over the CI exchange (ci-federation.md
// R-CI-007, INV-10), a second entry into that code, not a second trust path. npm owns the protocol (the paths, the name, the
// answer's shape); the core owns the token.
type TrustedPublishing interface {
	// Admit is the CI exchange's limiter per client address (R-CI-021), which runs before anything of the request is read. Its
	// refusal is an *errs.Error of the kind RateLimited with a Retry-After.
	Admit(ctx context.Context, r *http.Request) error
	// Exchange validates the ID token and issues the token bound to the package (R-CI-007's order, the limiter per subject, the
	// audit). Every refusal is an *errs.Error: Invalid (400) for a request that cannot succeed by its parameters, Unauthenticated
	// (401) for an ID token the exchange does not accept, Forbidden (403) when no mapping grants deploy of the package,
	// RateLimited (429) and Unavailable (503) with their Retry-After, NotFound when the CI exchange is switched off. The error
	// names no token and no claim value.
	Exchange(ctx context.Context, r *http.Request, x Exchange) (token string, err error)
}

// Exchange is one exchange of [TrustedPublishing].
type Exchange struct {
	// Package is the package name, normalized and validated as a name to publish (R-NPM-002).
	Package string
	// IDToken is the CI job's ID token, as the client sent it. It is a credential: never logged, never stored.
	IDToken string
	// TTL is npm.trusted_publishing.token_ttl; the bounds of a CI token's lifetime still cut it (R-CI-016).
	TTL time.Duration
}

// The patterns of the two routes (INV-6, Q-NPM-1 for the host root).
const (
	HostRootExchangePattern = "POST /-/npm/v1/oidc/token/exchange/package/{name...}"
	RegistryExchangePattern = "POST /api/npm/{projectKey}/{repoKey}/-/npm/v1/oidc/token/exchange/package/{name...}"
)

// exchangeSegments are the segments of the exchange path after "-".
func exchangeSegments() []string {
	return []string{"npm", "v1", "oidc", "token", "exchange", "package"}
}

// matchExchange matches "-/npm/v1/oidc/token/exchange/package/{name}", the name with its scope separator as "/" or "%2f".
func matchExchange(escaped string) (string, bool) {
	segs := segments(escaped)
	op := exchangeSegments()
	if len(segs) < len(op)+2 || !isLiteral(segs[0], "-") {
		return "", false
	}
	for i, o := range op {
		if !isLiteral(segs[i+1], o) {
			return "", false
		}
	}
	n, rest, ok := splitName(segs[len(op)+1:])
	if !ok || len(rest) != 0 {
		return "", false
	}
	return n, true
}

// ExchangeHandler is the one handler of [HostRootExchangePattern] and [RegistryExchangePattern]: 201 {"token": "qdr_cit_…"}; 400
// for a name that breaks the rules of a new name (R-NPM-002, so "@acme%2F*" can never name a whole scope), 401 without an ID token
// or for one the exchange refuses, 403 when no mapping grants deploy of the package, and the exchange's 429 and 503. Every answer
// is Cache-Control no-store: the 201 holds a credential. With npm.trusted_publishing.enabled false the host root answers the 404 of
// every host-root path without a route (R-ARCH-005) and the registry URL the 501 of an npm endpoint Quader does not implement
// (R-NPM-043). The body is not read: npm and Yarn send none, pnpm an empty one.
func (f *Format) ExchangeHandler(tp TrustedPublishing, cfg config.NPMTrustedPublishing) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if err := f.exchange(w, r, tp, cfg); err != nil {
			f.WriteError(w, r, err)
		}
	})
}

// exchange runs the steps of [Format.ExchangeHandler]: the switch, the address limiter, the name, the ID token, the exchange.
func (f *Format) exchange(w http.ResponseWriter, r *http.Request, tp TrustedPublishing, cfg config.NPMTrustedPublishing) error {
	rest, registry := exchangeRest(r.URL.EscapedPath())
	if !cfg.Enabled {
		if registry {
			return notImplemented(http.MethodPost)
		}
		return errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path.")
	}
	if err := tp.Admit(r.Context(), r); err != nil {
		return err
	}
	escaped, ok := matchExchange(rest)
	if !ok {
		return errs.E(errs.Invalid, errs.CodeNPMInvalidName, "The exchange path ends in one package name.")
	}
	n, err := name.ParseEscaped(escaped)
	if err == nil {
		err = name.ValidateNew(n)
	}
	if err != nil {
		return err
	}
	idToken, ok := bearerOf(r)
	if !ok {
		return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "The exchange takes the CI job's ID token as Authorization: Bearer.")
	}
	tok, err := tp.Exchange(r.Context(), r, Exchange{Package: n.String(), IDToken: idToken, TTL: cfg.TokenTTL})
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, map[string]string{"token": tok})
}

// exchangeRest is the escaped path from "-/npm/v1/…" on, and whether it lies below a registry URL (/api/npm/<project>/<repo>/).
func exchangeRest(escapedPath string) (rest string, registry bool) {
	if after, ok := strings.CutPrefix(escapedPath, "/api/"+string(ID)+"/"); ok {
		parts := strings.SplitN(after, "/", 3)
		if len(parts) < 3 {
			return "", true
		}
		return parts[2], true
	}
	return strings.TrimPrefix(escapedPath, "/"), false
}

// bearerOf reads the credential of "Authorization: Bearer <token>", the scheme case-insensitive (RFC 9110 section 11.1).
func bearerOf(r *http.Request) (string, bool) {
	scheme, tok, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	tok = strings.TrimSpace(tok)
	return tok, ok && strings.EqualFold(scheme, "Bearer") && tok != ""
}
