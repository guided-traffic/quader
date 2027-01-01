package authz

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// Name reservations (R-AUTHZ-018 rule 1, R-REPO-023; the owner's #32-D1 of 2026-12-06). A manual namespace claim of a local
// repository may name owners: then only they, or a holder of manage or content:bypass, publish a new name under its pattern, and
// the publish claims the name for the reservation's owners (reason reserved), not for the grants of rule 2. A reservation whose
// last owner was deleted stays closed: only manage or content:bypass start a name under it. The reservations are rows of the
// repository's claims, read in the writer's transaction like the ownership rows, so the rule needs nothing of a format: every
// format whose writer asks the ownership check (the formats contract C-14) gets it. A repository whose packageOwnership is off
// has no reservation in force (the claims API refuses one there and warns when ownership is switched off).

// OwnerReserved is the reason of an owner that a publish under a reservation recorded.
const OwnerReserved = "reserved"

// reservation is what holds a new name without owners for others: the most specific reserved claim of the name's repository that covers
// it, or the claimed name of another spelling (ownKey.fold), which comes first. An unreserved claim does not take part, however
// specific, so the auto claim of a released name cannot reopen a reserved prefix.
type reservation struct {
	// pattern is the reserved claim's; "" for another spelling.
	pattern string
	// spelling is the claimed name of another spelling; "" for a reserved claim.
	spelling string
	owners   []Owner
}

// ownedBy reports whether one of the subject's owner identities is an owner of the reservation (the test of rule 1 for owners).
func (r *reservation) ownedBy(f ownFacts) bool {
	for _, ow := range r.owners {
		if (ow.principalID != "" && f.identities[ow.principalID]) || f.ci.owns(ow) {
			return true
		}
	}
	return false
}

// reservedBy is what the refusal of a write under a reservation names: the name, the reservation's pattern and its repository,
// never an owner (Q-AUTHZ-157).
type reservedBy struct {
	name, pattern, repository string
}

// reservedText is the 403 name_reserved of R-AUTHZ-018 rule 1.
func (r *reservedBy) text() string {
	return fmt.Sprintf("%s lies under the reservation %s of %s; an owner of the reservation or a holder of manage can publish it or add you.",
		r.name, r.pattern, r.repository)
}

// readReservation reads the reservation that covers the name, nil for none; a repository whose packageOwnership is not enforce
// has none in force. It runs in the transaction of the check or of the read and takes no lock: a reservation committed before the
// statement counts, as a claim does (R-REPO-023).
func readReservation(ctx context.Context, qs *q.Queries, k ownKey) (*reservation, error) {
	if k.repo == nil || k.repo.ownership != OwnershipEnforce {
		return nil, nil
	}
	patterns, err := qs.ReservedClaimPatterns(ctx, k.repo.ID)
	if err != nil {
		return nil, err
	}
	pattern := coveringPattern(k.repo.ID, patterns, k.name, k.fold)
	if pattern == "" {
		return nil, nil
	}
	return readReservationOwners(ctx, qs, k.repo.ID, pattern)
}

// readReservationOwners reads the owners of one reserved pattern of a repository into its reservation.
func readReservationOwners(ctx context.Context, qs *q.Queries, repoID int64, pattern string) (*reservation, error) {
	rows, err := qs.ClaimReservationOwners(ctx, q.ClaimReservationOwnersParams{RepoIds: []int64{repoID}, Pattern: pattern})
	if err != nil {
		return nil, err
	}
	r := &reservation{pattern: pattern, owners: make([]Owner, 0, len(rows))}
	for _, row := range rows {
		r.owners = append(r.owners, Owner{
			Owner: row.OwnerRef, Display: row.Display, Reason: OwnerReserved, AddedAt: time.UnixMicro(row.AddedUs).UTC(),
			AddedBy: row.AddedByRef, id: row.ID, principalID: row.PrincipalID, ciIssuerID: row.CiIssuerID,
			ciRepositoryID: row.CiRepositoryID, UserID: row.UserID, DisplayName: row.DisplayName, AvatarSHA256: row.AvatarSha256,
		})
	}
	return r, nil
}

// coveringPattern is the most specific of the reserved patterns of a repository that covers the normalized name, by the claims'
// order (R-REPO-023 "most specific wins"); "" when none does. With a fold a pattern covers the name in every spelling, and of two
// patterns of one key the one that covers it as written decides. An exact fold compares only the patterns without "*" by their key, after
// an exact pattern that is the name and before a wildcard that covers it as written; of several the first in byte order decides.
func coveringPattern(repoID int64, patterns []string, name string, fold *catalog.NameFold) string {
	written := mostSpecific(repoID, patterns, name)
	if fold == nil || fold.Exact && written == name {
		return written
	}
	if fold.Exact {
		alike, key := "", fold.Key(name)
		for _, p := range patterns {
			if !strings.Contains(p, "*") && fold.Key(p) == key && (alike == "" || p < alike) {
				alike = p
			}
		}
		if alike != "" {
			return alike
		}
		return written
	}
	keys, of := make([]string, 0, len(patterns)), make(map[string]string, len(patterns))
	for _, p := range patterns {
		k := fold.Key(p)
		if _, held := of[k]; !held {
			keys, of[k] = append(keys, k), p
		} else if mostSpecific(repoID, []string{p}, name) != "" {
			of[k] = p
		}
	}
	return of[mostSpecific(repoID, keys, fold.Key(name))]
}

// mostSpecific is the most specific of the patterns that covers the name as it stands, "" for none.
func mostSpecific(repoID int64, patterns []string, name string) string {
	stored := make([]repository.StoredClaim, len(patterns))
	for i, p := range patterns {
		stored[i] = repository.StoredClaim{RepoID: repoID, Pattern: p}
	}
	if hits := repository.MatchClaims(stored, name); len(hits) > 0 {
		return hits[0].Pattern
	}
	return ""
}

// readCheckState reads what the check of a write decides on: the state and the owners of the name and, for a name without
// owners, what holds it: the claimed name of another spelling, which only a name without a claim and without a live version (first)
// has, else the reservation that covers it. lock takes the claim row FOR UPDATE first.
func readCheckState(ctx context.Context, qs *q.Queries, k ownKey, first, lock bool) (string, []Owner, *reservation, error) {
	state, owners, err := readOwnership(ctx, qs, k, lock)
	if err != nil || len(owners) > 0 {
		return state, owners, nil, err
	}
	if first && state != StateClaimed {
		if res, err := readOtherSpelling(ctx, qs, k); err != nil || res != nil {
			return state, owners, res, err
		}
	}
	res, err := readReservation(ctx, qs, k)
	return state, owners, res, err
}

// readOtherSpelling reads the claimed name that differs from this one in its spelling only, nil for none: the format holds the two as one
// name, so the owners of the one decide the other (R-AUTHZ-018 rule 1). Of several the first in byte order decides. It takes no lock: a
// claim committed before the statement counts, as a reservation does.
func readOtherSpelling(ctx context.Context, qs *q.Queries, k ownKey) (*reservation, error) {
	key := k.folded()
	if key == "" {
		return nil, nil
	}
	names, err := qs.OwnershipOtherSpelling(ctx, q.OwnershipOtherSpellingParams{Domain: k.domain, Format: k.format, NameFold: key, PackageName: k.name})
	if err != nil || len(names) == 0 {
		return nil, err
	}
	other := k
	other.name = names[0]
	_, owners, err := readOwnership(ctx, qs, other, false)
	return &reservation{spelling: names[0], owners: owners}, err
}

// claimsForReservation reports whether a claim of the check records the owners of the reservation that covers the name or of its other
// spelling: one with owners. A reservation whose owners are all gone leaves the claim to rule 2, as a name without a reservation.
func claimsForReservation(chk OwnershipCheck) bool {
	return chk.reservation != nil && len(chk.reservation.owners) > 0
}

// recordReservedOwner writes one owner of a claim under a reservation or of a further spelling, with the owner's reason: a principal, or
// the repository of a CI issuer (R-CI-015).
func recordReservedOwner(ctx context.Context, qs *q.Queries, k ownKey, ow Owner) error {
	if ow.ciIssuerID != "" {
		_, err := qs.CiOwnershipInsertRepositoryOwner(ctx, q.CiOwnershipInsertRepositoryOwnerParams{
			ID: newID(), Domain: k.domain, Format: k.format, PackageName: k.name, CiIssuerID: ow.ciIssuerID,
			CiRepositoryID: ow.ciRepositoryID, Display: ow.Display, Reason: ow.Reason,
		})
		return err
	}
	_, err := qs.OwnershipInsertOwner(ctx, q.OwnershipInsertOwnerParams{
		ID: newID(), Domain: k.domain, Format: k.format, PackageName: k.name, PrincipalID: ow.principalID,
		Display: ow.Display, Reason: ow.Reason,
	})
	return err
}

// ReservationOwners resolves an owner reference of a reservation in the transaction of the claims write (R-REPO-023,
// R-AUTHZ-019's rules for an owner): a principal of R-AUTHZ-018's table, or the repository of a CI issuer. An unknown
// reference is 422 with the reason unknown, anonymous and authenticated 422 principal_not_allowed, a service account of another
// project 422 principal_outside_project and one of another repository 422 principal_outside_repository; each problem names
// the pointer /owner, which the claims service places at the owner's index. told says whether the caller holds identities:read:
// without it an account of another project or repository answers as one that does not exist (Q-AUTHZ-197).
func ReservationOwners(told bool) repository.OwnerResolver {
	return func(ctx context.Context, tx meta.Tx, target repository.ReservationTarget, ref string) (repository.ClaimOwner, error) {
		return resolveReservationOwner(ctx, tx, target, ref, told)
	}
}

// resolveReservationOwner is [ReservationOwners] for one reference; target is the repository the claim belongs to.
func resolveReservationOwner(ctx context.Context, tx meta.Tx, target repository.ReservationTarget, ref string, told bool) (repository.ClaimOwner, error) {
	qs, err := queriesOf(tx)
	if err != nil {
		return repository.ClaimOwner{}, err
	}
	if p, ok := parseCIRepositoryRef(ref); ok {
		issuerID, err := ciIssuerID(ctx, qs, p)
		if err != nil {
			return repository.ClaimOwner{}, err
		}
		return repository.ClaimOwner{Owner: p.Ref(), Display: p.RepositoryID, CIIssuerID: issuerID, CIRepositoryID: p.RepositoryID}, nil
	}
	r, pid, err := ownerRef(ctx, qs, ref)
	if err != nil {
		return repository.ClaimOwner{}, err
	}
	if err := refuseAccountElsewhere(ctx, qs, r, pid, target.ID, target.Project, told); err != nil {
		return repository.ClaimOwner{}, err
	}
	return repository.ClaimOwner{Owner: r.String(), Display: r.Name, PrincipalID: pid}, nil
}
