package ci

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The issuer changes that move trust (Q-CI-50), checked and applied in the transaction of an issuer write that holds
// the issuer row FOR UPDATE: a new key location, and a pin setting that the mappings were saved against.

// keyLocationChanged reports whether a write moves the location the key set comes from: jwks_uri, or discovery_url
// while no jwks_uri overrides it (R-CI-001).
func keyLocationChanged(before, next Issuer) bool {
	return derefStr(before.JWKSURI) != derefStr(next.JWKSURI) || derefStr(before.DiscoveryURL) != derefStr(next.DiscoveryURL)
}

// keyLocation is the URL a key row of the issuer names before its first fetch from it.
func keyLocation(is Issuer) string {
	for _, u := range []string{derefStr(is.JWKSURI), derefStr(is.DiscoveryURL)} {
		if u != "" {
			return u
		}
	}
	return is.Issuer
}

// resetKeysTx replaces the stored set of an issuer whose key location changed with the fail-closed placeholder (an
// empty set, fetched_at at the epoch, the next refresh due at once) and drops the key copies of every replica: the set
// came from the old location, and no key of it may validate a token once the write committed (R-CI-003, Q-CI-50). An
// issuer without a row has nothing to reset; its first fetch reads the new location.
func (s *Service) resetKeysTx(ctx context.Context, tx meta.Tx, qs *q.Queries, next Issuer) error {
	n, err := qs.CiKeysReset(ctx, q.CiKeysResetParams{IssuerID: next.ID, JwksUri: keyLocation(next)})
	if err != nil || n == 0 {
		return err
	}
	return s.o.Changes.Notify(tx, cluster.AreaCIIssuerKeys, changePayloadVersion, issuerChange{Issuer: next.ID})
}

// pinsNarrowed reports whether a write could unpin a saved mapping: public_issuer switched on (pin_required starts to
// apply) or a claim removed from pin_claims (a pin on it no longer counts).
func pinsNarrowed(before, next Issuer) bool {
	if next.PublicIssuer && !before.PublicIssuer {
		return true
	}
	for _, c := range before.PinClaims {
		if !slices.Contains(next.PinClaims, c) {
			return true
		}
	}
	return false
}

// checkPinsTx refuses an issuer write that would leave a mapping the pin rules of a save refuse under the new settings
// (R-CI-005, R-CI-010, Q-CI-50): pin_required on a public issuer, unpinned_write on a private one, judged with the
// actions the mapping's policies and groups give it now. The answer is 409 mappings_unpinned with the names, so the
// administrator pins or deletes them first; quader migrate stops with the same error for a declared issuer.
func (s *Service) checkPinsTx(ctx context.Context, qs *q.Queries, before, next Issuer) error {
	if !pinsNarrowed(before, next) {
		return nil
	}
	if err := checkClaimGroupsTx(ctx, qs, before, next); err != nil {
		return err
	}
	names, everyJob, err := unpinnedMappings(ctx, qs, next)
	if err != nil || len(names) == 0 {
		return err
	}
	detail := fmt.Sprintf("The change would leave %d mappings of the issuer %q unpinned (%s): pin them on one of %s, or delete them, first.",
		len(names), next.Name, strings.Join(names, ", "), strings.Join(next.PinClaims, ", "))
	if everyJob {
		// R-CI-039: "every job" of a public issuer would be every job of every account at the CI service; that mapping cannot be pinned.
		detail += " The issuer's every-job mapping lets every job of the issuer read and exists only on an issuer that is not public: delete it first."
	}
	return errs.E(errs.Conflict, errs.CodeMappingsUnpinned, detail, errs.WithExtension("mappings", names))
}

// checkClaimGroupsTx refuses public_issuer switched on while a mapping of the issuer takes groups from a claim (R-CI-024,
// Q-CI-102): on a public issuer anyone can create a group at the CI service and join it, so the save rule that keeps
// groups_from_claim off a public issuer holds for the mappings already saved too. The answer is 422
// claim_groups_on_public_issuer at /publicIssuer with the names in mappings; a mapping save holds the issuer row as this
// write does, so none slips in between.
func checkClaimGroupsTx(ctx context.Context, qs *q.Queries, before, next Issuer) error {
	if !next.PublicIssuer || before.PublicIssuer {
		return nil
	}
	rows, err := qs.CiMappingsOfIssuerID(ctx, next.ID)
	if err != nil {
		return err
	}
	ms, err := readMappings(ctx, qs, listRows(rows))
	if err != nil {
		return err
	}
	var names []string
	for _, m := range ms {
		if m.Grants.GroupsFromClaim != nil {
			names = append(names, m.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	detail := fmt.Sprintf("The mappings %s of the issuer %q take groups from a claim, which a public issuer cannot prove: remove groupsFromClaim from them, or delete them, first.",
		strings.Join(names, ", "), next.Name)
	return errs.E(errs.Invalid, errs.CodeClaimGroupsOnPublicIssuer, detail,
		errs.WithFields(errs.Refused("/publicIssuer", errs.CodeClaimGroupsOnPublicIssuer, detail)),
		errs.WithExtension("mappings", names))
}

// unpinnedMappings lists the mappings of the issuer that fail claims.PinViolation under its settings next, in
// evaluation order, and whether the issuer's every-job mapping is among them (R-CI-039). The principal rows of the mappings and their groups are locked first (CiPrincipalsLock), so a
// policy write that widens one of them in the meantime is counted here or meets the issuer's new settings in its own
// check (PolicyGuard).
func unpinnedMappings(ctx context.Context, qs *q.Queries, next Issuer) (names []string, everyJob bool, err error) {
	rows, err := qs.CiMappingsOfIssuerID(ctx, next.ID)
	if err != nil {
		return nil, false, err
	}
	ms, err := readMappings(ctx, qs, listRows(rows))
	if err != nil || len(ms) == 0 {
		return nil, false, err
	}
	acts, err := mappingActions(ctx, qs, ms, true)
	if err != nil {
		return nil, false, err
	}
	for i, m := range ms {
		if claims.PinViolation(next.FactsOf(m), claims.SaveInput{Name: m.Name, Match: m.Match, Grants: m.Grants, PolicyActions: acts[i]}) != nil {
			names = append(names, m.Name)
			everyJob = everyJob || m.Tier == TierEveryJob
		}
	}
	return names, everyJob, nil
}

// mappingActions returns, per mapping of ms, the actions its policies and groups give it now, as the evaluator counts
// them: a project tier's own project's policies only (Q-CI-26), a system tier's groups by ID. With lock, the principal
// rows of the mappings and of their groups are locked first (CiPrincipalsLock), in one statement and in ID order.
func mappingActions(ctx context.Context, qs *q.Queries, ms []Mapping, lock bool) ([][]claims.Action, error) {
	pids := make([]string, 0, len(ms))
	locked := make([]string, 0, len(ms))
	for _, m := range ms {
		pids = append(pids, m.PrincipalID)
		locked = append(locked, m.PrincipalID)
		locked = append(locked, m.GroupIDs...)
	}
	if lock {
		if _, err := postgres.TakeRows(ctx, waitMappingPrincipals, func() ([]string, error) { return qs.CiPrincipalsLock(ctx, locked) }); err != nil {
			return nil, err
		}
	}
	binds, err := qs.CiMappingPolicyBindings(ctx, pids)
	if err != nil {
		return nil, err
	}
	out := make([][]claims.Action, len(ms))
	for i, m := range ms {
		for _, b := range binds {
			if b.PrincipalID == m.PrincipalID && (m.Project == "" || b.Project == m.Project) {
				for _, a := range b.Actions {
					out[i] = append(out[i], claims.Action(a))
				}
			}
		}
		if len(m.GroupIDs) > 0 && m.Project == "" {
			groupActs, err := qs.CiGroupActions(ctx, m.GroupIDs)
			if err != nil {
				return nil, err
			}
			for _, a := range groupActs {
				out[i] = append(out[i], claims.Action(a))
			}
		}
	}
	return out, nil
}
