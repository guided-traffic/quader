package ci

import (
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The scope of the exchange (R-CI-007 step 8, Q-CI-2): the request's items narrow the bundle, the token stores
// them as its scope, and the answer's `scope` lists the effective grants in the request grammar. What the text of
// the inline grants cannot tell (a policy or group grant, a class or a format filter against a key) the grant index
// of the replica answers ([GrantIndex]), in memory. Whether a key names a repository is asked of nobody: a key that
// names none is not held, and answers scope_not_granted like a repository that exists and is not granted
// (Q-CI-51), so a matched job learns nothing of which repositories exist.

// GrantIndex is the grant index of the replica seen from one bundle: internal/authz.CIScope.
type GrantIndex interface {
	// Held reports whether the bundle's grants (policies, groups, inline grants, and the grants of the service accounts and
	// claim groups of R-CI-024, each under its contribution's cap and project bound) hold the action on a repository the
	// selector covers.
	Held(a claims.Action, selector string) bool
	// PolicyItems lists the `<action>:<selector>` items of the bundle's policy and group grants, those of its service
	// accounts and claim groups among them.
	PolicyItems() []string
}

// GrantIndexes resolves a bundle against the index. accounts maps each active service account of the bundle to the principal
// IDs of its groups, which the index does not hold (liveAccounts, Q-CI-108); an account the map lacks gives nothing. The
// triggering user is no term of the scope: its bound applies at use time, so the scope stays a ceiling.
type GrantIndexes interface {
	CIScope(f *claims.Frozen, accounts map[string][]string) GrantIndex
}

// GrantIndexFunc adapts a function to [GrantIndexes].
type GrantIndexFunc func(f *claims.Frozen, accounts map[string][]string) GrantIndex

// CIScope implements GrantIndexes.
func (fn GrantIndexFunc) CIScope(f *claims.Frozen, accounts map[string][]string) GrantIndex {
	return fn(f, accounts)
}

// scoped is the outcome of step 8: the narrowed bundle, the token's stored scope and the answer's scope string.
type scoped struct {
	bundle  claims.Frozen
	stored  scope.Scope
	granted string
}

// narrow applies the request's items to the bundle. Without items the token inherits the bundle unnarrowed
// ({"inherit": true}) and the answer lists the policy and group items, then the inline items. With items, an item no
// grant holds is scope_not_granted (no partial token), whether or not its key names a repository (Q-CI-51), and the
// answer lists the items the index held, then the narrowed inline items.
func narrow(f claims.Frozen, items []claims.ScopeItem, idx GrantIndex) (scoped, *ExchangeError) {
	if len(items) == 0 {
		return scoped{bundle: f, stored: scope.Scope{Inherit: true}, granted: joinItems(idx.PolicyItems(), f.InlineScope())}, nil
	}
	var held []string
	narrowed, err := claims.NarrowFrozen(f, items, func(a claims.Action, selector string) bool {
		if !idx.Held(a, selector) {
			return false
		}
		item := claims.ScopeItem{Action: a, Selector: selector}
		if selector == "@any" {
			item.Selector = ""
		}
		held = append(held, item.String())
		return true
	})
	if err != nil {
		return scoped{}, fromClaims(err)
	}
	stored := scope.Scope{Repositories: make([]scope.Grant, 0, len(items))}
	for _, it := range items {
		sel := it.Selector
		if sel == "" {
			sel = "@any"
		}
		stored.Repositories = append(stored.Repositories, scope.Grant{Repositories: []string{sel}, Actions: []string{string(it.Action)}})
	}
	return scoped{bundle: narrowed, stored: stored, granted: joinItems(held, narrowed.InlineScope())}, nil
}

// joinItems is the answer's scope: the items in front, then the inline ones, each once.
func joinItems(front []string, inline string) string {
	out := slices.Clone(front)
	for _, it := range strings.Fields(inline) {
		if !slices.Contains(out, it) {
			out = append(out, it)
		}
	}
	return strings.Join(out, " ")
}

// admitAdmin applies the scope item admin (R-CI-040, Q-CI-121): with a provisioning contribution the token's scope holds
// admin: true and the answer lists admin first; without one, admin is scope_not_granted, as an item no grant holds. A bundle
// selected without admin holds no provisioning contribution (SelectFor), so the scope of every other token stays as it was.
func admitAdmin(sc *scoped, admin bool) *ExchangeError {
	if !admin {
		return nil
	}
	if _, ok := sc.bundle.Provisioned(); !ok {
		return refuse(reason.ScopeNotGranted, "the scope names admin and no provisioning choice of the issuer matches the job")
	}
	sc.stored.Admin = true
	sc.granted = strings.TrimSpace(claims.ScopeAdmin + " " + sc.granted)
	return nil
}
