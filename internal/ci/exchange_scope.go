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
	// DeploysPackage reports whether the bundle's grants allow deploy of the package in at least one local repository of the
	// format, with their package and path patterns: the check of a package-bound exchange (formats/npm.md R-NPM-022).
	DeploysPackage(format, name string) bool
	// PublishesPackageIn reports whether the bundle's grants allow a publish of the package to the repository named
	// ("<project>/<key>"), decided as a publish of the token would be: in a local repository of the format, deploy there; in a virtual
	// one of the format, the gate's read on it and deploy in its deploy target, a local repository of the format (formats/vsx.md
	// R-VSX-027, Q-CI-149). target is the repository the publish lands in; false for a name that names no such repository.
	PublishesPackageIn(repository, format, name string) (target string, ok bool)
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

// bindPackage turns the scope of a package-bound exchange into the token's one grant (formats/npm.md R-NPM-022): read and deploy
// on every repository of the format, for the package alone, its name a literal pattern (R-CI-014's escaping), so neither a glob in
// the name nor a scope selector can widen the token. A bundle whose grants allow deploy of the package in no local repository of the
// format is scope_not_granted, and no token is issued. The answer's scope names the two items without the package, as the request
// grammar shows no package pattern (R-CI-007); the issuance record and the event name the package.
func bindPackage(sc *scoped, b PackageBinding, idx GrantIndex) *ExchangeError {
	if b.Repository != "" {
		return bindPackageIn(sc, b, idx)
	}
	if !idx.DeploysPackage(b.Format, b.Name) {
		return refuse(reason.ScopeNotGranted, "the matched grants do not allow deploy of the package in any local repository of its format")
	}
	sel := "@any:" + b.Format
	sc.stored = scope.Scope{Repositories: []scope.Grant{{
		Repositories: []string{sel}, Packages: scope.Patterns{Include: []string{claims.EscapeGlob(b.Name)}},
		Actions: []string{string(claims.Read), string(claims.Deploy)},
	}}}
	sc.granted = string(claims.Read) + ":" + sel + " " + string(claims.Deploy) + ":" + sel
	return nil
}

// bindPackageIn is bindPackage for a binding that names the repository of the client's path (formats/vsx.md R-VSX-027, Q-CI-149): read
// and deploy of the package on the repository the publish lands in, and read of it on the virtual repository named when that is where
// the client publishes through, its gate (authorization.md R-AUTHZ-009 rule 5). A bundle that may not publish the package there, and a
// name that names no local repository of the format and no virtual one with such a deploy target, are scope_not_granted alike, so a job
// learns nothing of which repositories exist (Q-CI-51). The answer's scope names the items without the package.
func bindPackageIn(sc *scoped, b PackageBinding, idx GrantIndex) *ExchangeError {
	target, ok := idx.PublishesPackageIn(b.Repository, b.Format, b.Name)
	if !ok {
		return refuse(reason.ScopeNotGranted, "the matched grants do not allow a publish of the package to the repository")
	}
	pkg := scope.Patterns{Include: []string{claims.EscapeGlob(b.Name)}}
	grants := []scope.Grant{{Repositories: []string{target}, Packages: pkg, Actions: []string{string(claims.Read), string(claims.Deploy)}}}
	granted := string(claims.Read) + ":" + target + " " + string(claims.Deploy) + ":" + target
	if target != b.Repository {
		grants = append(grants, scope.Grant{Repositories: []string{b.Repository}, Packages: pkg, Actions: []string{string(claims.Read)}})
		granted += " " + string(claims.Read) + ":" + b.Repository
	}
	sc.stored = scope.Scope{Repositories: grants}
	sc.granted = granted
	return nil
}
