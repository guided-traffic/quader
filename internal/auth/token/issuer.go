package token

import (
	"context"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Issuer is the user a credential reads its status by besides its owner (authorization.md Q-AUTHZ-430): the user who issued a token's
// secret, or who last wrote a CI mapping. The authentication stage asks the principal cache for that user's status with every request,
// so a credential reads as external while its issuer is external now (R-AUTH-044), whichever path made the issuer so.
type Issuer struct {
	// ID is the user's principal ID; "" when the credential records none (a configuration, a command, a row of an earlier release, a
	// user deleted while internal), and the credential reads as its owner does.
	ID string
	// WasExternal is true when the issuer was deleted while external: the credential reads as external for good (migration 00224).
	WasExternal bool
}

// Recorded reports whether the credential records an issuer to ask, other than owner: a user's own personal access token reads as
// the user does already.
func (i Issuer) Recorded(owner string) bool { return i.ID != "" && i.ID != owner }

// IssuerOf is the issuer a credential that actor issues now records (authorization.md Q-AUTHZ-430): actor itself when it is a user; the
// issuer of the token it presents when it is any other principal (a service account's rotation or derivation, an account that
// administers another), so a chain of tokens never sheds the user at its root; none for a caller without either (a configuration, a
// command, the local administrator, who is never external).
func IssuerOf(ctx context.Context, qs *q.Queries, actor audit.Actor) (Issuer, error) {
	switch {
	case actor.Kind == string(principal.KindUser) && actor.ID != "":
		return Issuer{ID: actor.ID}, nil
	case actor.TokenID == "":
		return Issuer{}, nil
	}
	rows, err := qs.IdentityTokenIssuer(ctx, actor.TokenID)
	if err != nil || len(rows) == 0 {
		return Issuer{}, err
	}
	return Issuer{ID: rows[0].IssuerID, WasExternal: rows[0].IssuerWasExternal}, nil
}
