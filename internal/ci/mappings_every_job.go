package ci

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

// The every-job mapping of an issuer (R-CI-039, Q-CI-87): the owner's "weiter gefasste Freigaben", every valid job of a
// private issuer reads what is named once. It is an ordinary mapping of its own tier, every-job, so the evaluation, the
// revocation journal, the token's bundle and the audit events treat it as they treat any mapping; what is its own is the
// address (one per issuer, named every-job, no list), the condition {"everyJob": true} and the save rules of claims.Check
// with IssuerFacts.EveryJob (read only, never on a public issuer).

func everyJobTier() tierRef { return tierRef{tier: TierEveryJob} }

// mappingOfTierNotFound is the 404 of a mapping the tier does not hold: the every-job tier's says that the issuer has
// no every-job mapping.
func mappingOfTierNotFound(issuer, tier, name string) error {
	switch tier {
	case TierEveryJob:
		return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The CI issuer %q has no every-job mapping: only jobs that a mapping matches receive a token.", issuer))
	case TierProvisioning:
		return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The CI issuer %q has no provisioning choice %q.", issuer, name))
	}
	return mappingNotFound(issuer, name)
}

// mappingOfAddressNotFound is mappingOfTierNotFound for a project's provisioning choice too (R-CI-041): its 404 names the
// project's choice, and a choice addressed as a mapping answers as a mapping that does not exist.
func mappingOfAddressNotFound(issuer, tier, name string, choice bool) error {
	if choice {
		return errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("The project has no provisioning choice %q of the CI issuer %q.", name, issuer))
	}
	return mappingOfTierNotFound(issuer, tier, name)
}

// GetEveryJob returns the issuer's every-job mapping; 404 when the issuer has none (or does not exist).
func (s *MappingService) GetEveryJob(ctx context.Context, issuer string) (Mapping, error) {
	return s.get(ctx, issuer, TierEveryJob, EveryJobName)
}

// PutEveryJob creates the issuer's every-job mapping where it has none and replaces it where it has one (Q-API-354):
// a replace needs If-Match (ifMatch with the version the client loaded in expected, errs.AnyRevision for *; 428
// without), and an If-Match sent where there is none answers 412. The name is every-job and stays so; the condition is
// {"everyJob": true}; the save rules are claims.Check's with IssuerFacts.EveryJob. created reports a create.
func (s *MappingService) PutEveryJob(ctx context.Context, caller Actor, issuer string, ifMatch bool, expected int64, in MappingInput) (res MappingResult, created bool, err error) {
	if in.Name == "" {
		in.Name = EveryJobName
	}
	fields := s.shapeFields(in)
	if in.Name != EveryJobName {
		fields = append(fields, field("/name", errs.ReasonFixedValue, "The every-job mapping is named every-job."))
	}
	if in.Issuer != "" && in.Issuer != issuer {
		fields = append(fields, field("/issuer", errs.ReasonFixedValue, "The every-job mapping belongs to the issuer of the path."))
	}
	if err := mappingViolation(uniqueFields(fields)); err != nil {
		return MappingResult{}, false, err
	}
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queriesOf(tx)
		if err != nil {
			return err
		}
		lock, err := lockIssuer(ctx, qs, issuer, errs.AnyRevision)
		if err != nil {
			return err
		}
		is, _, err := loadByID(ctx, qs, lock.ID)
		if err != nil {
			return err
		}
		before, exists, err := mappingByName(ctx, qs, is.Name, TierEveryJob, EveryJobName)
		switch {
		case err != nil:
			return err
		case !exists && ifMatch:
			return errs.E(errs.PreconditionFailed, errs.CodePreconditionFailed,
				fmt.Sprintf("The CI issuer %q has no every-job mapping that If-Match could name: send none to create it.", is.Name))
		case !exists:
			created = true
			res, err = s.createTx(ctx, tx, qs, caller, is, everyJobTier(), "", in)
			return err
		case !ifMatch:
			return errs.E(errs.PreconditionRequired, errs.CodePreconditionRequired,
				"The CI issuer's every-job mapping exists: replacing it requires the If-Match header with the ETag you loaded, or * to overwrite deliberately.")
		case expected != errs.AnyRevision && expected != before.Version:
			return errs.Stale("The CI mapping", before.Version)
		}
		res, err = s.replaceTx(ctx, tx, qs, caller, is, before, nil, in)
		return err
	})
	if err != nil {
		return MappingResult{}, false, err
	}
	return res, created, nil
}

// DeleteEveryJob deletes the issuer's every-job mapping, revokes what its tokens hold of it and deletes its principal;
// expected is optional (errs.AnyRevision).
func (s *MappingService) DeleteEveryJob(ctx context.Context, caller Actor, issuer string, expected int64) error {
	return s.deleteOf(ctx, caller, issuer, TierEveryJob, EveryJobName, nil, false, expected)
}
