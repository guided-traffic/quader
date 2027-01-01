package repository

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/journal/held"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The reservations' part of the replay of repository.claims_changed (R-REPO-061, R-AUTHZ-031, R-AUTHZ-018 rule 1). A
// reservation narrows who may start a name under its pattern, and so does an owner taken from one; both are brought back after a
// restore. Every part narrows: a reservation is re-applied only to a manual claim of the same pattern that is no reservation in
// the restored database, and only with the owners whose principal or CI issuer the restored database holds. One that is a reservation
// loses the owners the entry does not name (retain) and gets none, because adding the entry's would widen it. An owner removed is removed
// again wherever it is. A claim the restored database does not hold is left: the entry that created it was replayed before, or it was
// removed since.

// readReservationsEntry checks the reservations' part of an entry; why is not empty for a malformed one.
func readReservationsEntry(e claimsEntry) (why string) {
	if len(e.Reserved) > claimsEntryBound {
		return "more reservations than a repository holds"
	}
	if len(e.OwnersRemoved) > claimsEntryBound {
		return "owners removed from more reservations than a repository holds"
	}
	for _, r := range slices.Concat(e.Reserved, e.OwnersRemoved) {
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
	return ""
}

// valid reports whether the owner names exactly one identity: a principal, or a CI issuer with a repository.
func (o journalOwner) valid() bool {
	if o.PrincipalID != "" {
		_, err := uuid.Parse(o.PrincipalID)
		return err == nil && o.CIIssuerID == "" && o.CIRepositoryID == ""
	}
	_, err := uuid.Parse(o.CIIssuerID)
	return err == nil && o.CIRepositoryID != "" && len(o.CIRepositoryID) <= claims.MaxIDBytes
}

// reservations replays the reservations of the entry on the restored claims; it reports whether a row changed.
func (c *claimReplay) reservations(e claimsEntry) (bool, error) {
	r := c.r
	changed := false
	for _, res := range e.Reserved {
		claim, ok := c.named[res.Pattern]
		if !ok || claim.Source != SourceManual {
			continue
		}
		if claim.Reserved {
			n, err := c.retain(res)
			if err != nil {
				return false, err
			}
			changed = changed || n
			continue
		}
		if err := r.qs.SetClaimsReserved(r.ctx, q.SetClaimsReservedParams{RepoID: r.id, Patterns: []string{res.Pattern}, Reserved: []bool{true}}); err != nil {
			return false, err
		}
		claim.Reserved, changed = true, true
		c.named[res.Pattern] = claim
		for _, o := range res.Owners {
			if _, err := r.qs.ReplayInsertClaimOwner(r.ctx, q.ReplayInsertClaimOwnerParams{
				ID: uuid.Must(uuid.NewV7()).String(), RepoID: r.id, Pattern: res.Pattern, PrincipalID: o.PrincipalID,
				CiIssuerID: o.CIIssuerID, CiRepositoryID: o.CIRepositoryID, Display: o.Display,
				AddedAt: r.o.At.UTC().Format(time.RFC3339Nano),
			}); err != nil {
				return false, err
			}
		}
	}
	for _, res := range e.OwnersRemoved {
		for _, o := range res.Owners {
			n, err := r.qs.ReplayDeleteClaimOwner(r.ctx, q.ReplayDeleteClaimOwnerParams{
				RepoID: r.id, Pattern: res.Pattern, PrincipalID: o.PrincipalID, CiIssuerID: o.CIIssuerID, CiRepositoryID: o.CIRepositoryID,
			})
			if err != nil {
				return false, err
			}
			changed = changed || n > 0
		}
	}
	return changed, nil
}

// retain takes from a reservation the restored database holds the owners the entry does not name: the pattern became a reservation of the
// entry's owners after the backup, so it had been none in between and whoever owned it before had lost it. An entry whose act the
// database holds takes nobody: the owners are as the acts after it left them. An owner added after the act stays.
func (c *claimReplay) retain(res journalOwners) (bool, error) {
	r := c.r
	if in, err := held.Event(r.ctx, r.qs, r.o); err != nil || in {
		return false, err
	}
	owners := make([]string, len(res.Owners))
	for i, o := range res.Owners {
		owners[i] = strings.ToLower(o.PrincipalID)
		if o.PrincipalID == "" {
			owners[i] = strings.ToLower(o.CIIssuerID) + ":" + o.CIRepositoryID
		}
	}
	n, err := r.qs.ReplayRetainClaimOwners(r.ctx, q.ReplayRetainClaimOwnersParams{
		RepoID: r.id, Pattern: res.Pattern, At: r.o.At.UTC().Format(time.RFC3339Nano), Owners: owners,
	})
	return n > 0, err
}
