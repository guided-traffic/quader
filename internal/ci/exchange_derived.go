package ci

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The grants derived from the job's subject at the exchange (R-CI-024, Q-CI-105 to Q-CI-108). The selection rendered each
// contributing mapping's groups_from_claim already (Select, no partial outcome); in the transaction, after the jti and before
// the bundle, resolveDerived reads what only the database knows and freezes the principal IDs per contribution:
//
//   - triggering_user: the login provider's issuer is read again from the configuration (a provider gone, or one whose
//     issuer is no longer the CI issuer's, fails the tier whatever if_unknown says), then the user of the login identity
//     (that issuer, the profile's actor-ID claim). No user under deny, a user who is not active, or the local
//     administrator fails the tier: the system tier fails the exchange with no_matching_mapping, any other tier is dropped
//     like a render failure, with no fall-through (Q-CI-47). No user under mapping_only leaves the contribution unbound;
//   - service_accounts: the mapping's account IDs, frozen as stored; what they give is decided at use time;
//   - groups_from_claim: each rendered name that an allowed glob matches literally, that is a group name of R-AUTH-018 and
//     that names an existing group counts, at most claims.MaxFrozenClaimGroups per contribution; every other name is
//     listed in the issuance record with its reason (claim_groups_ignored);
//   - the grants of the accounts and the claim groups are capped to read when the mapping fails the write rules as if it
//     wrote (claims.DerivedWriteRule, Q-CI-100), computed from the mapping and the issuer row the transaction holds.
//
// Everything here is a statement on the exchange's transaction or a computation in memory (R-ARCH-019). A judgement of the
// issuer's public_issuer flag or of a fork on this path is marked "public issuer" or "fork" in its comment.

// The details of a tier that the triggering user fails (Q-CI-105): ci.exchange.denied records the one that failed the exchange.
const (
	// DetailLoginProviderGone: the mapping's login provider is no longer configured, or its issuer is no longer the CI issuer's.
	DetailLoginProviderGone = "login_provider_gone"
	// DetailTriggeringUserUnknown: no actor-ID claim, or no user with that login identity, and if_unknown is deny.
	DetailTriggeringUserUnknown = "triggering_user_unknown"
	// DetailTriggeringUserInactive: the user exists and is not active; refused whatever if_unknown says.
	DetailTriggeringUserInactive = "triggering_user_inactive"
	// DetailTriggeringUserLocalAdministrator: the login identity is the local administrator's, which holds none and whose rights bound
	// no job; refused whatever if_unknown says (Q-AUTH-698).
	DetailTriggeringUserLocalAdministrator = "triggering_user_local_administrator"
)

// IgnoredClaimGroup is a name groups_from_claim rendered that gave the token no group (R-CI-024, Q-CI-107).
type IgnoredClaimGroup struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// The reasons of an ignored claim group (Q-CI-107).
const (
	// IgnoredNotAllowed: no allowed glob matches the name.
	IgnoredNotAllowed = "not_allowed"
	// IgnoredInvalidName: the name is no group name of R-AUTH-018, so no group can have it.
	IgnoredInvalidName = "invalid_name"
	// IgnoredNoSuchGroup: no group has the name.
	IgnoredNoSuchGroup = "no_such_group"
	// IgnoredOverLimit: the contribution holds claims.MaxFrozenClaimGroups groups already.
	IgnoredOverLimit = "over_limit"
	// IgnoredPublicIssuer: the issuer is public, where a claim proves no membership: the save refuses groups_from_claim there
	// and the issuer write refuses to become public under such a mapping, so this is the exchange's own check of the same rule.
	IgnoredPublicIssuer = "public_issuer"
)

// ClaimGroupsIgnored is the issuance record's claim_groups_ignored (Q-CI-107): the first MaxIgnoredClaimGroups names in the
// order of the claim, and the count of all.
type ClaimGroupsIgnored struct {
	Names []IgnoredClaimGroup `json:"names"`
	Count int                 `json:"count"`
}

// MaxIgnoredClaimGroups is the most ignored names an issuance record lists; maxIgnoredName the most bytes of each.
const (
	MaxIgnoredClaimGroups = 100
	maxIgnoredName        = 256
)

// resolveDerived resolves the grant kinds of R-CI-024 of the selection's contributions on the exchange's transaction and
// returns the selection with each contribution's Derived set and the tiers the triggering user fails dropped. A failure of the
// system tier, or of every tier, is an *ExchangeError with the reason no_matching_mapping and the tier's detail.
func (s *ExchangeService) resolveDerived(ctx context.Context, qs exchangeQueries, row Issuer, c claims.Claims, sel Selection) (Selection, error) {
	var kept []Contribution
	var failed *ExchangeError
	for _, ct := range sel.Contributions {
		m := ct.Mapping
		if tu := m.Grants.TriggeringUser; tu != nil {
			user, fail, err := s.triggeringUser(ctx, qs, row, c, m, *tu)
			if err != nil {
				return Selection{}, err
			}
			if fail != nil {
				if m.Tier == TierSystem {
					return Selection{}, fail
				}
				sel.Dropped = append(sel.Dropped, Dropped{Mapping: m, Reason: fail.Reason, Detail: fail.Description})
				if failed == nil {
					failed = fail
				}
				continue
			}
			ct.Derived.TriggeringUser = user
		}
		if m.Grants.Derived() {
			ct.Derived.ServiceAccounts = slices.Clone(m.ServiceAccountIDs)
			ct.Derived.ReadOnly = claims.DerivedWriteRule(row.FactsOf(m), claims.SaveInput{Match: m.Match, Grants: m.Grants, Options: m.Options}) != nil
		}
		kept = append(kept, ct)
	}
	if len(kept) == 0 {
		return Selection{}, failed
	}
	if _, err := resolveClaimGroups(ctx, qs, row, kept); err != nil {
		return Selection{}, err
	}
	sel.Contributions = kept
	return sel, nil
}

// triggeringUser resolves the bound of one contribution (Q-CI-105): the user's ID, nil for a contribution left unbound under
// mapping_only, or the refusal of the tier with its detail.
func (s *ExchangeService) triggeringUser(ctx context.Context, qs exchangeQueries, row Issuer, c claims.Claims, m Mapping, tu claims.TriggeringUser) (*string, *ExchangeError, error) {
	issuer, known := "", false
	if s.o.LoginIssuer != nil {
		issuer, known = s.o.LoginIssuer(tu.LoginProvider)
	}
	if !known || issuer != row.Issuer {
		return nil, tierRefused(DetailLoginProviderGone, "the login provider "+strconv.Quote(tu.LoginProvider)+" of the mapping "+m.Name+
			" is no longer configured with the CI issuer's issuer, so no job of it is bound to its user"), nil
	}
	actor := row.Profile().Roles.Of(c).ActorID
	var found []q.CiExchangeTriggeringUserRow
	if actor != "" {
		var err error
		if found, err = qs.CiExchangeTriggeringUser(ctx, q.CiExchangeTriggeringUserParams{Issuer: issuer, Subject: actor}); err != nil {
			return nil, nil, err
		}
	}
	switch {
	case len(found) > 0 && found[0].IsBreakGlass:
		return nil, tierRefused(DetailTriggeringUserLocalAdministrator, "the login identity of the user who triggered the job is linked to the local administrator, and the mapping "+
			m.Name+" is bound to an ordinary user's rights"), nil
	case len(found) > 0 && found[0].Status != string(principal.StatusActive):
		return nil, tierRefused(DetailTriggeringUserInactive, "the user who triggered the job is not active, and the mapping "+m.Name+" is bound to that user's rights"), nil
	case len(found) > 0:
		id := found[0].UserID
		return &id, nil, nil
	case tu.ResolvedIfUnknown() == claims.IfUnknownMappingOnly:
		return nil, nil, nil
	}
	return nil, tierRefused(DetailTriggeringUserUnknown, "no user of the login provider "+strconv.Quote(tu.LoginProvider)+
		" triggered the job, and the mapping "+m.Name+" refuses a job without one"), nil
}

// tierRefused is the refusal of a tier by its triggering user: no_matching_mapping, as R-CI-024 says, with the detail that
// ci.exchange.denied records.
func tierRefused(detail, description string) *ExchangeError {
	return &ExchangeError{Reason: reason.NoMatchingMapping, Detail: detail, Description: description}
}

// groupLookup is the statement resolveClaimGroups runs: the exchange's transaction, or the dry run's read.
type groupLookup interface {
	CiGroupsByName(ctx context.Context, names []string) ([]q.CiGroupsByNameRow, error)
}

// resolveClaimGroups sets the claim groups and the ignored names of every contribution with groups_from_claim: the rendered
// names in the order of the claim, each once, the candidates looked up in one statement for all contributions. It returns
// the IDs of the groups the candidates name.
func resolveClaimGroups(ctx context.Context, qs groupLookup, row Issuer, cs []Contribution) (map[string]string, error) {
	var candidates []string
	for i := range cs {
		cg := cs[i].Mapping.Grants.GroupsFromClaim
		if cg == nil {
			continue
		}
		for _, name := range uniqueNames(cs[i].ClaimGroupNames) {
			if unchecked(row, *cg, name) == "" && !slices.Contains(candidates, name) {
				candidates = append(candidates, name)
			}
		}
	}
	ids := map[string]string{}
	if len(candidates) > 0 {
		rows, err := qs.CiGroupsByName(ctx, candidates)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			ids[r.Name] = r.ID
		}
	}
	for i := range cs {
		cg := cs[i].Mapping.Grants.GroupsFromClaim
		if cg == nil {
			continue
		}
		d := &cs[i].Derived
		for _, name := range uniqueNames(cs[i].ClaimGroupNames) {
			why := unchecked(row, *cg, name)
			id, ok := ids[name]
			switch {
			case why != "":
			case !ok:
				why = IgnoredNoSuchGroup
			case len(d.ClaimGroups) >= claims.MaxFrozenClaimGroups:
				why = IgnoredOverLimit
			default:
				d.ClaimGroups = append(d.ClaimGroups, id)
				continue
			}
			d.Ignored = append(d.Ignored, IgnoredClaimGroup{Name: name, Reason: why})
		}
	}
	return ids, nil
}

// unchecked is the reason a rendered name gives no group before any lookup, "" for a name to look up: the issuer is public, no
// allowed glob matches it (compared literally), or it is no group name.
func unchecked(row Issuer, cg claims.ClaimGroups, name string) string {
	switch {
	case row.PublicIssuer: // public issuer: a claim proves no membership (claim_groups_on_public_issuer)
		return IgnoredPublicIssuer
	case !cg.Allows(name):
		return IgnoredNotAllowed
	case !principal.ValidGroupName(name):
		return IgnoredInvalidName
	}
	return ""
}

// uniqueNames are the names in their order, each once: a claim that names a group twice names it once.
func uniqueNames(names []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// ignoredRecord is the column claim_groups_ignored of the contributions' ignored names, "" (NULL) when there are none.
func ignoredRecord(cs []Contribution) (string, int, error) {
	var rec ClaimGroupsIgnored
	for _, c := range cs {
		for _, g := range c.Derived.Ignored {
			rec.Count++
			if len(rec.Names) < MaxIgnoredClaimGroups {
				rec.Names = append(rec.Names, IgnoredClaimGroup{Name: boundedName(g.Name), Reason: g.Reason})
			}
		}
	}
	if rec.Count == 0 {
		return "", 0, nil
	}
	b, err := json.Marshal(rec)
	return string(b), rec.Count, err
}

// boundedName cuts a name to maxIgnoredName bytes on a rune boundary: a rendered name that is no group name may be long.
func boundedName(s string) string {
	if len(s) <= maxIgnoredName {
		return s
	}
	return bounded(s)
}

// liveAccounts reads the active service accounts of the contributions and their groups, for the scope (Q-CI-108): an account
// that is disabled or deleted is not in the map and gives nothing. Nil when no contribution names an account.
func liveAccounts(ctx context.Context, qs exchangeQueries, cs []Contribution) (map[string][]string, error) {
	var ids []string
	for _, c := range cs {
		for _, id := range c.Derived.ServiceAccounts {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := qs.CiExchangeServiceAccounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Groups
	}
	return out, nil
}

// maxEventAccounts is the most service-account IDs ci.exchange.succeeded lists, the bound of an event's arrays (R-OPS-014): a
// mapping's list has no bound of its own, and the issuance record's bundle holds them all.
const maxEventAccounts = 1000

// derivedDetails are the members of ci.exchange.succeeded for the kinds of R-CI-024: whether a contribution is bound to the
// triggering user, the account IDs (at most maxEventAccounts) and claim-group IDs of the bundle, and the count of the ignored
// names. Nil members are left out.
func derivedDetails(f claims.Frozen, ignored int, d map[string]any) {
	var bound bool
	var accounts, groups []string
	for _, m := range f.Contributions {
		bound = bound || m.TriggeringUser != nil
		accounts = append(accounts, m.ServiceAccounts...)
		groups = append(groups, m.ClaimGroups...)
	}
	if bound {
		d["triggeringUserBound"] = true
	}
	if len(accounts) > 0 {
		d["serviceAccounts"] = accounts[:min(len(accounts), maxEventAccounts)]
	}
	if len(groups) > 0 {
		d["claimGroups"] = groups
	}
	if ignored > 0 {
		d["claimGroupsIgnored"] = ignored
	}
}
