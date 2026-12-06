package formats

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
)

// CommandLineLogins is the login of a client's own login command (identity-and-authentication.md R-AUTH-034, R-AUTH-035, ADR-334):
// npm login in its web and its legacy form, and npm logout. The core owns the logins, the tokens and the approval; a format's identity
// routes ([Route.Identity]) read the protocol's request, call it and write the protocol's answer. Host.Logins returns it.
type CommandLineLogins interface {
	// StartWeb starts a web login at the repository of rq and returns the page the user opens and the address the client polls, both
	// absolute https URLs. A switched-off web login answers errs.NotFound.
	StartWeb(ctx context.Context, rq *Request) (loginURL, doneURL string, err error)
	// Legacy returns the token a password is: a valid personal or service-account token comes back unchanged, so the login creates no
	// credential. Anything else answers errs.Unauthenticated.
	Legacy(ctx context.Context, rq *Request, password string) (string, error)
	// Logout revokes the token that authenticates rq when it is token. It never fails the request: the client keeps its credential on
	// any error, and the answer says nothing about another token.
	Logout(ctx context.Context, rq *Request, token string)
}

// NoCommandLineLogins returns the logins of a host that has not wired them: a start is not found, a legacy login is refused and a
// logout does nothing. It is what Host.Logins returns before the composition root wires the command-line login.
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
