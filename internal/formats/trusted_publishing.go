package formats

import (
	"context"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// TrustedPublishing is a client's native trusted publishing (formats/npm.md R-NPM-022, formats/vsx.md R-VSX-027): a CI job's OIDC ID
// token, posted to a route of the format, becomes a short-lived CI token for one package. The composition root builds it over the CI
// exchange (ci-federation.md R-CI-007, INV-10): one entry into that code per format, never a second trust path. The format owns the
// protocol (the route, the request's and the answer's shapes); the core owns the validation, the mappings, the token and the audit
// (Q-ARCH-1502).
type TrustedPublishing interface {
	// Audience is the audience a client asks its CI system's ID token for when the format's protocol lets the registry name it (ovsx's
	// trustedPublishingAudience of api/version): server.base_url, the first default audience of a CI issuer (ci-federation.md R-CI-001).
	// "" where the exchange is switched off or the installation has no base URL.
	Audience() string
	// Admit is the CI exchange's limiter per client address (R-CI-021), which runs before anything of the request is read. Its refusal is
	// an *errs.Error of the kind RateLimited with a Retry-After.
	Admit(ctx context.Context, r *http.Request) error
	// Exchange validates the ID token and issues the token bound to the package (R-CI-007's order, the limiter per subject, the audit).
	// Every refusal is an *errs.Error: Invalid (400) for a request that cannot succeed by its parameters, Unauthenticated (401) for an
	// ID token the exchange does not accept, Forbidden (403) when no mapping grants deploy of the package where the exchange names,
	// RateLimited (429) and Unavailable (503) with their Retry-After, NotFound when the CI exchange is switched off. The error names no
	// token and no claim value, and it is the same whether or not the repository named exists.
	Exchange(ctx context.Context, r *http.Request, x TrustedExchange) (TrustedToken, error)
}

// TrustedExchange is one exchange of [TrustedPublishing].
type TrustedExchange struct {
	// Format is the format whose client exchanges.
	Format ID
	// Package is the package name as the format normalizes it, validated as a name to publish.
	Package string
	// Repository is the repository the client publishes to, as its path names it: the token publishes the package there alone, in a
	// local repository, or in a virtual one's deploy target through it (formats/vsx.md Q-VSX-105). The zero value binds no repository:
	// every local repository of the format where the mapping grants deploy of the package (npm's, Q-NPM-108).
	Repository qname.Repo
	// IDToken is the CI job's ID token, as the client sent it. It is a credential: never logged, never stored.
	IDToken string
	// TTL is the requested lifetime; the bounds of a CI token's lifetime still cut it (R-CI-016). 0 asks the exchange's default,
	// ci.token.default_ttl.
	TTL time.Duration
}

// TrustedToken is the token an exchange issued.
type TrustedToken struct {
	// Token is the qdr_cit_ value, the one place it appears.
	Token string
	// ExpiresIn is its lifetime from the exchange.
	ExpiresIn time.Duration
}

// NoTrustedPublishing returns the trusted publishing of a host that has not wired it: no audience, every address admitted and every
// exchange answered as with the CI exchange switched off. It is what Host.TrustedPublishing returns before the composition root wires it.
func NoTrustedPublishing() TrustedPublishing { return noTrustedPublishing{} }

type noTrustedPublishing struct{}

var _ TrustedPublishing = noTrustedPublishing{}

// Audience implements [TrustedPublishing]: none.
func (noTrustedPublishing) Audience() string { return "" }

// Admit implements [TrustedPublishing]: every address.
func (noTrustedPublishing) Admit(context.Context, *http.Request) error { return nil }

// Exchange implements [TrustedPublishing]: not found, as the CI exchange switched off.
func (noTrustedPublishing) Exchange(context.Context, *http.Request, TrustedExchange) (TrustedToken, error) {
	return TrustedToken{}, errs.E(errs.NotFound, errs.CodeNotFound, "The CI token exchange is not available on this replica.")
}
