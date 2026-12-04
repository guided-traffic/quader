package ci

import (
	"context"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The availability of an issuer to projects (R-CI-035, Q-CI-74, Q-CI-79). An administrator's switch, written with the
// rest of the issuer under its lock (writeUpdate). Withdrawn, the project-tier mappings of the issuer stay stored and are
// suspended: the evaluation skips them (Mapping.Suspended, Select), the grant index leaves them out (CiMappingsActive),
// and the tokens they gave lose their contribution in the same transaction, revoked when no other contribution of the
// token is live (RevokeMappingTx with the cause availability). Switched on again, the same mappings evaluate as before;
// the tokens that ended stay ended. The issuer's ci.issuer.updated carries both states in its journal entry, and its
// replay after a restore withdraws again through this path (issuerNarrower: available to not available narrows).

// CauseAvailability names the tokens a withdrawal of an issuer's availability to projects revoked (R-CI-035).
const CauseAvailability RevokeCause = "availability"

// availabilityChanged applies a change of AvailableToProjects in the issuer's write, after the row was updated, so the
// liveness the revoker reads (CiMappingsLive) already sees the issuer as it now is. Either direction notifies the area
// authz, so every replica's grant index takes the project-tier mappings out or back in.
func (s *Service) availabilityChanged(ctx context.Context, tx meta.Tx, qs *q.Queries, caller Actor, before, next Issuer) error {
	if before.AvailableToProjects == next.AvailableToProjects {
		return nil
	}
	if before.AvailableToProjects {
		if err := s.suspendProjects(ctx, tx, qs, caller, before); err != nil {
			return err
		}
	}
	return s.o.Changes.Notify(tx, cluster.AreaAuthz, changePayloadVersion, map[string]string{"type": "ci_issuer", "id": before.ID})
}

// suspendProjects ends the contributions of the issuer's project-tier mappings in the tokens that carry them. A mapping
// through which no token was ever issued has nothing to end, so the revoker is asked only for the others.
func (s *Service) suspendProjects(ctx context.Context, tx meta.Tx, qs *q.Queries, caller Actor, is Issuer) error {
	rows, err := qs.CiMappingsOfIssuerID(ctx, is.ID)
	if err != nil {
		return err
	}
	ms, err := readMappings(ctx, qs, listRows(rows))
	if err != nil {
		return err
	}
	for _, m := range ms {
		if m.Project == "" {
			continue
		}
		used, err := qs.CiMappingHasIssuances(ctx, q.CiMappingHasIssuancesParams{IssuerID: m.IssuerID, ID: m.ID})
		if err != nil {
			return err
		}
		if len(used) == 0 {
			continue
		}
		if s.o.Revoker == nil {
			return NotImplemented("W5")
		}
		if _, err := s.o.Revoker.RevokeMappingTx(ctx, tx, caller, m, CauseAvailability); err != nil {
			return err
		}
	}
	return nil
}
