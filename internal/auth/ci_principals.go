package auth

import (
	"context"
	"errors"
	"slices"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// ciPrincipals reads the principals a CI token's bundle names besides its mappings (ci-federation.md R-CI-024, Q-AUTH-666): the
// triggering user of each bound contribution, each service account and the user who wrote each contribution's mapping
// (authorization.md Q-AUTHZ-430), by the ID the exchange froze, from the principal cache
// under its freshness gate, with the status, the external flag and the groups the cache holds now. The stage asks it for every
// request of such a token, and the job's standing and the commit-time re-check ask it again, so a user or an account disabled, made
// external or moved out of a group narrows a live token within auth.revocation_bound (R-AUTH-023), as it narrows the principal's
// own credentials. A principal the cache does not know is left out and gives nothing; an inactive one is read without its groups.
// A bundle without such a principal costs no lookup.
func ciPrincipals(ctx context.Context, store principal.Store, f *claims.Frozen) ([]authz.CIPrincipal, error) {
	if f == nil {
		return nil, nil
	}
	var out []authz.CIPrincipal
	var seen []string
	for _, m := range f.Contributions {
		ids := slices.Clone(m.ServiceAccounts)
		if m.TriggeringUser != nil {
			ids = append(ids, *m.TriggeringUser)
		}
		if m.Writer != "" {
			ids = append(ids, m.Writer) // whose status the contribution reads as internal by (Q-AUTHZ-430)
		}
		for _, id := range ids {
			if slices.Contains(seen, id) {
				continue
			}
			seen = append(seen, id)
			p, err := store.ByID(ctx, id)
			switch {
			case errors.Is(err, principal.ErrNotFound):
				continue
			case err != nil:
				return nil, unavailable(err)
			}
			cp := authz.CIPrincipal{ID: p.ID, Kind: p.Kind, Name: p.Name, Active: p.Status == principal.StatusActive, External: p.External}
			if cp.Active {
				groups, err := store.Groups(ctx, id)
				if err != nil && !errors.Is(err, principal.ErrNotFound) {
					return nil, unavailable(err)
				}
				cp.Groups = groups
			}
			out = append(out, cp)
		}
	}
	return out, nil
}
