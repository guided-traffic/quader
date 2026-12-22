package ci

import (
	"context"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The provisioning choices (R-CI-040, Q-CI-120): the pipelines an administrator chooses to provision the installation. A
// choice is an ordinary mapping of its own tier, provisioning, so the exchange, the pins, freezing, the revocation journal,
// the issuance record and the audit events treat it as they treat any mapping; what is its own is the address (an issuer and
// a name under GET|PUT|DELETE /api/v1/ci/issuers/{issuer}/provisioning/{name}), the principal "<issuer>/provisioning:<name>",
// what it administers (Options.Provisioning), the save rules of claims.Check with IssuerFacts.Provisioning (pinned as a write
// whatever its grants), and that it contributes to a token only when the exchange asks for admin (Q-CI-121).

func provisioningTier() tierRef { return tierRef{tier: TierProvisioning} }

// ProvisioningChoice is a provisioning choice with the instant of its newest exchange, nil for one that never exchanged.
type ProvisioningChoice struct {
	Mapping      Mapping
	LastExchange *time.Time
}

// ListProvisioning returns every provisioning choice of every issuer, by issuer name and priority, each with its newest
// exchange.
func (s *MappingService) ListProvisioning(ctx context.Context) ([]ProvisioningChoice, error) {
	var out []ProvisioningChoice
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		rows, err := qs.CiProvisioningList(ctx)
		if err != nil {
			return err
		}
		ms, err := readMappings(ctx, qs, listRows(rows))
		if err != nil {
			return err
		}
		if err := fillUnconfirmed(ctx, qs, ms); err != nil {
			return err
		}
		ids := make([]string, 0, len(ms))
		for _, m := range ms {
			ids = append(ids, m.ID)
		}
		last := map[string]time.Time{}
		if len(ids) > 0 {
			ls, err := qs.CiProvisioningLastExchanges(ctx, ids)
			if err != nil {
				return err
			}
			for _, l := range ls {
				last[l.MappingID] = time.UnixMicro(l.IssuedUs).UTC()
			}
		}
		out = make([]ProvisioningChoice, 0, len(ms))
		for _, m := range ms {
			c := ProvisioningChoice{Mapping: m}
			if at, ok := last[m.ID]; ok {
				c.LastExchange = &at
			}
			out = append(out, c)
		}
		return nil
	})
	return out, err
}

// GetProvisioning returns one provisioning choice of the issuer; 404 when it has none of the name.
func (s *MappingService) GetProvisioning(ctx context.Context, issuer, name string) (Mapping, error) {
	return s.get(ctx, issuer, TierProvisioning, name)
}

// PutProvisioning creates the choice where the issuer has none of the name and replaces it where it has one, as the
// every-job mapping's PUT does (Q-CI-89): a replace needs If-Match (ifMatch with the version the client loaded in expected,
// errs.AnyRevision for *; 428 without), and an If-Match sent where there is none answers 412. The name is the path's. created
// reports a create. in.Options.Provisioning names what the choice administers.
func (s *MappingService) PutProvisioning(ctx context.Context, caller Actor, issuer, name string, ifMatch bool, expected int64, in MappingInput) (res MappingResult, created bool, err error) {
	if in.Name == "" {
		in.Name = name
	}
	fields := s.shapeFields(in)
	if in.Name != name {
		fields = append(fields, field("/name", errs.ReasonFixedValue, "A provisioning choice is named by its path."))
	}
	if in.Issuer != "" && in.Issuer != issuer {
		fields = append(fields, field("/issuer", errs.ReasonFixedValue, "A provisioning choice belongs to the issuer of the path."))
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
		before, exists, err := mappingByName(ctx, qs, is.Name, TierProvisioning, name)
		switch {
		case err != nil:
			return err
		case !exists && ifMatch:
			return errs.E(errs.PreconditionFailed, errs.CodePreconditionFailed,
				fmt.Sprintf("The CI issuer %q has no provisioning choice %q that If-Match could name: send none to create it.", is.Name, name))
		case !exists:
			created = true
			res, err = s.createTx(ctx, tx, qs, caller, is, provisioningTier(), "", in)
			return err
		case !ifMatch:
			return errs.E(errs.PreconditionRequired, errs.CodePreconditionRequired,
				"The provisioning choice exists: replacing it requires the If-Match header with the ETag you loaded, or * to overwrite deliberately.")
		case expected != errs.AnyRevision && expected != before.Version:
			return errs.Stale("The provisioning choice", before.Version)
		}
		res, err = s.replaceTx(ctx, tx, qs, caller, is, before, nil, in)
		return err
	})
	if err != nil {
		return MappingResult{}, false, err
	}
	return res, created, nil
}

// DeleteProvisioning deletes the choice, ends what its tokens hold of it within the revocation bound (R-CI-017) and deletes its
// principal, in one transaction; expected is optional (errs.AnyRevision). Whatever else names the choice's principal goes in
// that transaction too (deleteOf).
func (s *MappingService) DeleteProvisioning(ctx context.Context, caller Actor, issuer, name string, expected int64) error {
	return s.deleteOf(ctx, caller, issuer, TierProvisioning, name, nil, false, expected)
}
