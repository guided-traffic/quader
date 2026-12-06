package repository

import (
	"slices"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reservations' part of the replay of repository.claims_changed (R-REPO-061, R-AUTHZ-031, R-AUTHZ-018 rule 1). A
// reservation narrows who may start a name under its pattern, and so does an owner taken from one; both are brought back after a
// restore. Every part narrows: a reservation is re-applied only to a manual claim of the same pattern that is no reservation in
// the restored database (one that is keeps its owners: adding the entry's would widen it), and only with the owners whose
// principal or CI issuer the restored database holds; an owner removed is removed again wherever it is. A claim the restored
// database does not hold is left: the entry that created it was replayed before, or it was removed since.

// readReservationsEntry checks the reservations' part of an entry; why is not empty for a malformed one.
func readReservationsEntry(e claimsEntry) (why string) {
	if len(e.Reserved) > claimsEntryBound {
		return "more reservations than a repository holds"
	}
	for _, r := range e.Reserved {
		if _, err := ParseClaimPattern(r.Pattern); err != nil {
			return "a reservation pattern does not parse: " + err.Error()
		}
		if len(r.Owners) > MaxReservationOwners {
			return "a reservation with more owners than one holds"
		}
		for _, o := range r.Owners {
			if !o.valid() {
				return "an owner names neither a principal nor a CI repository"
			}
		}
	}
	if len(e.OwnersRemoved) > claimsEntryBound*MaxReservationOwners {
		return "more owners removed than the reservations of a repository hold"
	}
	for _, o := range e.OwnersRemoved {
		if _, err := ParseClaimPattern(o.Pattern); err != nil || !o.valid() {
			return "an owner removed names no pattern, or neither a principal nor a CI repository"
		}
	}
	return ""
}

// valid reports whether the owner names exactly one identity: a principal, or a CI issuer with a repository.
func (o journalOwner) valid() bool {
	if o.PrincipalID != "" {
		_, err := uuid.Parse(o.PrincipalID)
		return err == nil && o.CIIssuerID == "" && o.CIRepositoryID == ""
	}
	_, err := uuid.Parse(o.CIIssuerID)
	return err == nil && o.CIRepositoryID != "" && len(o.CIRepositoryID) <= 256
}

// reservations replays the reservations of the entry on the restored claims; it reports whether a row changed.
func (c *claimReplay) reservations(e claimsEntry) (bool, error) {
	r := c.r
	changed := false
	for _, res := range e.Reserved {
		i := slices.IndexFunc(c.existing, func(x q.ListRepositoryClaimsRow) bool { return x.Pattern == res.Pattern })
		if i < 0 || c.existing[i].Source != SourceManual || c.existing[i].Reserved {
			continue
		}
		if err := r.qs.SetClaimReserved(r.ctx, q.SetClaimReservedParams{RepoID: r.id, Pattern: res.Pattern, Reserved: true}); err != nil {
			return false, err
		}
		c.existing[i].Reserved, changed = true, true
		for _, o := range res.Owners {
			if _, err := r.qs.ReplayInsertClaimOwner(r.ctx, q.ReplayInsertClaimOwnerParams{
				ID: uuid.Must(uuid.NewV7()).String(), RepoID: r.id, Pattern: res.Pattern, PrincipalID: o.PrincipalID,
				CiIssuerID: o.CIIssuerID, CiRepositoryID: o.CIRepositoryID, Display: o.Display,
			}); err != nil {
				return false, err
			}
		}
	}
	for _, o := range e.OwnersRemoved {
		n, err := r.qs.ReplayDeleteClaimOwner(r.ctx, q.ReplayDeleteClaimOwnerParams{
			RepoID: r.id, Pattern: o.Pattern, PrincipalID: o.PrincipalID, CiIssuerID: o.CIIssuerID, CiRepositoryID: o.CIRepositoryID,
		})
		if err != nil {
			return false, err
		}
		changed = changed || n > 0
	}
	return changed, nil
}
