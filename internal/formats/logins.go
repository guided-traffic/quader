package formats

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
)

// CommandLineLogins is the login of a client's own login command (identity-and-authentication.md R-AUTH-034, R-AUTH-035, R-AUTH-036,
// ADR-334): npm login in its web and its legacy form, npm logout, and the authorization code login terraform login and tofu login find
// in a discovery document. The core owns the logins, the tokens and the approval; a format's identity routes ([Route.Identity]) read the
// protocol's request, call it and write the protocol's answer, and a discovery document names the code login's endpoints. Host.Logins
// returns it.
type CommandLineLogins interface {
	// StartWeb starts a web login at the address of rq and returns the page the user opens and the address the client polls, both
	// absolute https URLs. It does not say whether the address names a repository; the approval does (Q-AUTH-8180). A web login that is
	// switched off or that the endpoint does not offer answers errs.NotFound.
	StartWeb(ctx context.Context, rq *Request) (loginURL, doneURL string, err error)
	// Legacy returns the token a password is: a valid personal or service-account token the endpoint accepts comes back unchanged, so the
	// login creates no credential. Anything else answers errs.Unauthenticated, for every repository; a valid token at a repository it does
	// not see, or that rq's format does not serve, answers errs.NotFound.
	Legacy(ctx context.Context, rq *Request, password string) (string, error)
	// Logout revokes token by its value, whoever sends it. It never fails the request: the client keeps its credential on any error, and
	// the answer says nothing about the token.
	Logout(ctx context.Context, rq *Request, token string)
	// CodeLogin is the authorization code login the endpoint of rq offers (R-AUTH-036, Q-ARCH-1276); ok is false where it offers none:
	// an endpoint that does not serve the management API, whose token endpoint the client calls, that names no page of the web
	// interface, or that refuses the unbound personal access token the login mints.
	CodeLogin(ctx context.Context, rq *Request) (login CodeLogin, ok bool)
}

// CodeLogin is what a client needs to run an authorization code login with PKCE and a loopback redirect (RFC 6749 §4.1, RFC 7636):
// terraform's login.v1 service (formats/terraform.md R-TF-002).
type CodeLogin struct {
	// Client is the client ID the client sends.
	Client string
	// AuthorizationPath and TokenPath are the paths of the two endpoints on the host of the request: a client resolves them against
	// the address it asked, so the login stays on that host.
	AuthorizationPath, TokenPath string
	// PortMin and PortMax are the loopback ports the redirect may name.
	PortMin, PortMax int
}

// NoCommandLineLogins returns the logins of a host that has not wired them: a start is not found, a legacy login is refused, a
// logout does nothing and no code login is offered. It is what Host.Logins returns before the composition root wires the command-line login.
func NoCommandLineLogins() CommandLineLogins { return noLogins{} }

type noLogins struct{}

var _ CommandLineLogins = noLogins{}

// StartWeb implements [CommandLineLogins]: not found.
func (noLogins) StartWeb(context.Context, *Request) (string, string, error) {
	return "", "", errs.E(errs.NotFound, errs.CodeNotFound, "The web login is not available on this replica.")
}

// Legacy implements [CommandLineLogins]: refused.
func (noLogins) Legacy(context.Context, *Request, string) (string, error) {
	return "", errs.E(errs.Unauthenticated, errs.CodeInvalidCredentials, "The login is not available on this replica.")
}

// Logout implements [CommandLineLogins]: nothing.
func (noLogins) Logout(context.Context, *Request, string) {}

// CodeLogin implements [CommandLineLogins]: none.
func (noLogins) CodeLogin(context.Context, *Request) (CodeLogin, bool) { return CodeLogin{}, false }
