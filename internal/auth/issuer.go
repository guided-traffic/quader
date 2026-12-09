package auth

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/token"
)

// issuerExternal is authorization.md Q-AUTHZ-430: a credential reads as external while the user who issued it is external now (its own
// flag or a group that marks its members external, R-AUTH-044, as the principal cache derives it with the user's groups), or was when
// that user was deleted, as the issuer's own credentials read. The status is asked with every request, like the owner's, so a flag, a
// group's mark, a membership change and a group synchronization reach the credential within auth.revocation_bound, whichever path
// made them. An issuer the cache no longer knows reads as external: it was deleted, and the change that deleted it also reloads the
// token's row, whose WasExternal says what the issuer was. A credential without a recorded issuer, and a user's own token, read as their
// owner. The administrator's own credentials, the system subjects and every credential of an internal issuer read as before.
func issuerExternal(ctx context.Context, store principal.Store, owner string, i token.Issuer) (bool, error) {
	if i.WasExternal {
		return true, nil
	}
	if !i.Recorded(owner) {
		return false, nil
	}
	p, err := store.ByID(ctx, i.ID)
	switch {
	case errors.Is(err, principal.ErrNotFound):
		return true, nil
	case err != nil:
		return false, unavailable(err)
	}
	return p.External, nil
}

// tokenExternal is the status of a token's subject: its owner's (Stage.external) or its issuer's (issuerExternal).
func tokenExternal(ctx context.Context, store principal.Store, ownerExternal bool, info token.Info) (bool, error) {
	if ownerExternal {
		return true, nil
	}
	return issuerExternal(ctx, store, info.Owner.ID, info.Issuer)
}
