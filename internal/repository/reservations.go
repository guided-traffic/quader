package repository

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Name reservations (R-REPO-023, R-AUTHZ-018 rule 1; the owner's #32-D1 of 2026-12-06): a manual claim of a local repository may
// name owners. Then only they, or a holder of manage or content:bypass, publish a new name under its pattern, and the name is
// claimed for them. The claim keeps everything it does for resolution; the reservation adds who starts a name. This file holds the
// reservation's part of the claims resource: its owners as the API reads and writes them, the difference a write makes, and the
// warnings of a write. The rule itself is authz's (internal/authz/reservation.go), and the owner references are resolved by authz
// through the caller's [OwnerResolver], since this package cannot import it.

// MaxReservationOwners is the most owners one reservation holds: a reservation names teams, and a team is a group.
const MaxReservationOwners = 100

// The warnings of reservations (R-REPO-023).
const (
	// WarningReservationNamesOwned: a new reservation covers names that already have owners besides the reservation's; they
	// keep them.
	WarningReservationNamesOwned = "reservation_names_owned"
	// WarningReservationsInert: package ownership is switched off in a repository that holds reservations, so they decide
	// nothing until it is switched on again.
	WarningReservationsInert = "reservations_inert"
)

// ClaimOwner is one owner of a reservation.
type ClaimOwner struct {
	// Owner is the owner reference (R-AUTHZ-018): user:, group:, sa:, ci:<issuer>/<mapping> or ci:<issuer>:repo:<id>.
	Owner string
	// Display is the name when the owner was recorded.
	Display string
	AddedAt time.Time
	// AddedBy is the reference of who added the owner; empty for a principal deleted since.
	AddedBy string
	// PrincipalID is the owner's principal; CIIssuerID and CIRepositoryID the repository of a CI issuer instead (R-CI-015).
	PrincipalID, CIIssuerID, CIRepositoryID string
	// UserID, DisplayName and AvatarSHA256 are a user's ID, display name and avatar as the user is shown today; empty for every
	// other owner and for a user without them.
	UserID, DisplayName, AvatarSHA256 string

	id string
}

// identity is the owner as the store keys it (namespace_claim_owners_unique).
func (o ClaimOwner) identity() string {
	if o.PrincipalID != "" {
		return o.PrincipalID
	}
	return o.CIIssuerID + ":" + o.CIRepositoryID
}

// Reservation is the reservation of a claim: its owners, none when the last one was deleted or it was written with none.
type Reservation struct {
	Owners []ClaimOwner
}

// ReservationEntry is the reservation of a claim in a write: the owner references.
type ReservationEntry struct {
	Owners []string
}

// ReservationTarget is the repository whose claim an owner is resolved for.
type ReservationTarget struct {
	ID      int64
	Project string
	Format  string
}

// OwnerResolver resolves one owner reference of a reservation in the write's transaction. A reference that names no owner
// identity is an *errs.Error of status 422 whose field pointers are relative to the owner ("/owner"); the service places them at
// the owner's index. Any other error ends the write.
type OwnerResolver func(ctx context.Context, tx meta.Tx, target ReservationTarget, ref string) (ClaimOwner, error)

// ownerOfRow is an owner as ClaimReservationOwners reads it.
func ownerOfRow(r q.ClaimReservationOwnersRow) ClaimOwner {
	return ClaimOwner{
		Owner: r.OwnerRef, Display: r.Display, AddedAt: time.UnixMicro(r.AddedUs).UTC(), AddedBy: r.AddedByRef,
		PrincipalID: r.PrincipalID, CIIssuerID: r.CiIssuerID, CIRepositoryID: r.CiRepositoryID, id: r.ID,
		UserID: r.UserID, DisplayName: r.DisplayName, AvatarSHA256: r.AvatarSha256,
	}
}

// reservationOwners reads the owners of the reservations of the repositories, by repository and pattern.
func reservationOwners(ctx context.Context, qs *q.Queries, repoIDs []int64) (map[int64]map[string][]ClaimOwner, error) {
	out := map[int64]map[string][]ClaimOwner{}
	if len(repoIDs) == 0 {
		return out, nil
	}
	rows, err := qs.ClaimReservationOwners(ctx, q.ClaimReservationOwnersParams{RepoIds: repoIDs})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if out[r.RepoID] == nil {
			out[r.RepoID] = map[string][]ClaimOwner{}
		}
		out[r.RepoID][r.Pattern] = append(out[r.RepoID][r.Pattern], ownerOfRow(r))
	}
	return out, nil
}

// reservationOf is the reservation of a stored claim, nil for a claim without one.
func reservationOf(reserved bool, owners []ClaimOwner) *Reservation {
	if !reserved {
		return nil
	}
	if owners == nil {
		owners = []ClaimOwner{}
	}
	return &Reservation{Owners: owners}
}

// ownerChange is the owners a write adds to a reservation, or removes from it.
type ownerChange struct {
	pattern string
	owners  []ClaimOwner
}

// reservationDiff is what a write changes of the reservations: the claims that become reservations (with their owners), the
// ones that stop being one, and the owners added to and removed from reservations that stay.
type reservationDiff struct {
	reserved      []string
	unreserved    []string
	ownersAdded   []ownerChange
	ownersRemoved []ownerChange
	// gone are the reservations of claims the write removes: their rows go with the claim.
	gone []string
}

func (d reservationDiff) changes() bool {
	return len(d.reserved)+len(d.unreserved)+len(d.ownersAdded)+len(d.ownersRemoved) > 0
}

// storedReservations are the reservations of a repository's claims before a write: pattern to owners, for the reserved claims.
func storedReservations(ctx context.Context, qs *q.Queries, repoID int64, existing []q.ListRepositoryClaimsRow) (map[string][]ClaimOwner, error) {
	out := map[string][]ClaimOwner{}
	hasAny := false
	for _, e := range existing {
		if e.Reserved {
			out[e.Pattern] = []ClaimOwner{}
			hasAny = true
		}
	}
	if !hasAny {
		return out, nil
	}
	owners, err := reservationOwners(ctx, qs, []int64{repoID})
	if err != nil {
		return nil, err
	}
	for p, list := range owners[repoID] {
		if _, ok := out[p]; ok {
			out[p] = list
		}
	}
	return out, nil
}

// resolveReservations resolves the owners of the reservations of a write: each reference through resolve, at the pointer of its
// owner, and the rules that need the stored state (a new reservation names an owner and needs a repository that checks
// ownership; one stored before ownership was switched off may be kept and edited, so that the other claims stay writable). It
// returns the wanted reservations by pattern.
func resolveReservations(ctx context.Context, tx meta.Tx, v *validation, want wantClaims, stored map[string][]ClaimOwner,
	target ReservationTarget, enforced bool, resolve OwnerResolver,
) (map[string][]ClaimOwner, error) {
	out := map[string][]ClaimOwner{}
	for _, p := range want.order {
		refs, ok := want.reserve[p]
		if !ok {
			continue
		}
		ptr := "/claims/" + strconv.Itoa(want.index[p]) + "/reservation"
		_, had := stored[p]
		if !enforced && !had {
			v.add(ptr, errs.ReasonNotForKind, "package ownership is off in this repository, so a reservation would not be enforced")
			continue
		}
		if !had && len(refs) == 0 {
			v.put(errs.Required(ptr+"/owners", "a new reservation names at least one owner"))
			continue
		}
		if resolve == nil && len(refs) > 0 {
			return nil, errors.New("repository: a reservation's owners need a resolver")
		}
		owners := make([]ClaimOwner, 0, len(refs))
		seen := map[string]bool{}
		for j, ref := range refs {
			optr := ptr + "/owners/" + strconv.Itoa(j)
			ow, err := resolve(ctx, tx, target, ref)
			if err != nil {
				if !placeOwnerProblem(v, optr, err) {
					return nil, err
				}
				continue
			}
			if seen[ow.identity()] {
				v.put(errs.Duplicate(optr, "the owner is listed twice"))
				continue
			}
			seen[ow.identity()] = true
			owners = append(owners, ow)
		}
		out[p] = owners
	}
	return out, nil
}

// placeOwnerProblem adds the 422 of an owner reference to the validation at the owner's pointer; false for an error that is no
// such problem. The one refusal of the resolution that names no member is principal_not_allowed (anonymous, authenticated, a
// Bastion): it refuses the owner as a whole. Another 422 without a member is no refusal of the owner and ends the write as it is.
func placeOwnerProblem(v *validation, ptr string, err error) bool {
	e, ok := errs.As(err)
	if !ok || e.Status() != 422 {
		return false
	}
	if len(e.Fields) == 0 {
		if e.Code != errs.CodePrincipalNotAllowed {
			return false
		}
		v.put(errs.Refused(ptr, errs.CodePrincipalNotAllowed, e.Detail))
		return true
	}
	for _, f := range e.Fields {
		v.put(f.WithPointer(ptr))
	}
	return true
}

// diffReservations computes what a replace changes of the reservations. removed are the patterns of the claims the write
// removes.
func diffReservations(want wantClaims, wanted, stored map[string][]ClaimOwner, removed []string) reservationDiff {
	var d reservationDiff
	for _, p := range want.order {
		next, reserve := wanted[p]
		cur, had := stored[p]
		switch {
		case reserve && !had:
			d.reserved = append(d.reserved, p)
			d.ownersAdded = appendOwners(d.ownersAdded, p, next)
		case !reserve && had:
			d.unreserved = append(d.unreserved, p)
		case reserve:
			d.ownersAdded = appendOwners(d.ownersAdded, p, ownersWithout(next, cur))
			d.ownersRemoved = appendOwners(d.ownersRemoved, p, ownersWithout(cur, next))
		}
	}
	for _, p := range removed {
		if _, had := stored[p]; had {
			d.gone = append(d.gone, p)
		}
	}
	return d
}

// appendOwners adds the change of a pattern's owners, when there is one.
func appendOwners(to []ownerChange, pattern string, owners []ClaimOwner) []ownerChange {
	if len(owners) == 0 {
		return to
	}
	return append(to, ownerChange{pattern, owners})
}

// ownersWithout are the owners that are not among others.
func ownersWithout(owners, others []ClaimOwner) []ClaimOwner {
	var out []ClaimOwner
	for _, o := range owners {
		if !slices.ContainsFunc(others, func(c ClaimOwner) bool { return c.identity() == o.identity() }) {
			out = append(out, o)
		}
	}
	return out
}

// applyReservations writes the difference, after the claims themselves were written (a new claim's row exists).
func applyReservations(ctx context.Context, qs *q.Queries, repoID int64, actor string, d reservationDiff) error {
	for _, p := range d.unreserved {
		if err := qs.DeleteClaimOwners(ctx, q.DeleteClaimOwnersParams{RepoID: repoID, Pattern: p}); err != nil {
			return err
		}
		if err := qs.SetClaimReserved(ctx, q.SetClaimReservedParams{RepoID: repoID, Pattern: p, Reserved: false}); err != nil {
			return err
		}
	}
	for _, p := range d.reserved {
		if err := qs.SetClaimReserved(ctx, q.SetClaimReservedParams{RepoID: repoID, Pattern: p, Reserved: true}); err != nil {
			return err
		}
	}
	for _, c := range d.ownersRemoved {
		for _, o := range c.owners {
			if err := qs.DeleteClaimOwner(ctx, o.id); err != nil {
				return err
			}
		}
	}
	for _, c := range d.ownersAdded {
		for _, o := range c.owners {
			if _, err := qs.InsertClaimOwner(ctx, q.InsertClaimOwnerParams{
				ID: uuid.Must(uuid.NewV7()).String(), RepoID: repoID, Pattern: c.pattern, PrincipalID: o.PrincipalID, CiIssuerID: o.CIIssuerID,
				CiRepositoryID: o.CIRepositoryID, Display: o.Display, AddedBy: actor,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownershipDomain is the ownership domain of a repository as package_ownership keys it: the repository itself until shared
// domains exist (R-AUTHZ-018, R-AUTHZ-020; authz's domainOf).
func ownershipDomain(repoID int64) string { return "repo:" + strconv.FormatInt(repoID, 10) }

// namesOwnedWarnings returns the warning reservation_names_owned for each new reservation that covers names whose owners are not
// all among the reservation's: those names keep their owners (R-AUTHZ-018 rule 1 decides an owned name), and the count says how
// many. The names are not listed: the caller need not be able to read their owners.
func namesOwnedWarnings(ctx context.Context, qs *q.Queries, row q.Repository, want wantClaims, wanted map[string][]ClaimOwner, d reservationDiff) ([]Warning, error) {
	var out []Warning
	for _, p := range d.reserved {
		pat, err := ParseClaimPattern(p)
		if err != nil {
			continue
		}
		rows, err := qs.OwnershipOwnersUnder(ctx, q.OwnershipOwnersUnderParams{Domain: ownershipDomain(row.ID), Format: row.Format, Prefix: pat.literal})
		if err != nil {
			return nil, err
		}
		mine := map[string]bool{}
		for _, ow := range wanted[p] {
			mine[ow.identity()] = true
		}
		other := map[string]bool{}
		for _, r := range rows {
			id := r.PrincipalID
			if id == "" {
				id = r.CiIssuerID + ":" + r.CiRepositoryID
			}
			if !mine[id] && pat.Match(r.PackageName) {
				other[r.PackageName] = true
			}
		}
		if n := len(other); n > 0 {
			out = append(out, Warning{
				Code: WarningReservationNamesOwned, Pointer: "/claims/" + strconv.Itoa(want.index[p]) + "/reservation",
				Detail: strconv.Itoa(n) + " names under the pattern already have other owners and keep them; the reservation decides new names only",
			})
		}
	}
	return out, nil
}

// warnReservationsInert adds the warning reservations_inert to an update that switches package ownership off in a repository
// that holds reservations: they stay, and decide nothing until it is switched on again (R-REPO-023).
func warnReservationsInert(ctx context.Context, qs *q.Queries, v *validation, id int64, cur, nd *Document) error {
	if nd.Class != Local || documentOwnership(nd) != "off" || documentOwnership(cur) == "off" {
		return nil
	}
	n, err := qs.CountReservedClaims(ctx, id)
	if err != nil || n == 0 {
		return err
	}
	v.warnings = append(v.warnings, Warning{
		Code: WarningReservationsInert, Pointer: "/local/packageOwnership",
		Detail: strconv.FormatInt(n, 10) + " reservations of the repository decide nothing while package ownership is off",
	})
	return nil
}

// documentOwnership is local.packageOwnership of a document, "" when it sets none.
func documentOwnership(d *Document) string {
	if d.Local == nil || d.Local.PackageOwnership == nil {
		return ""
	}
	return *d.Local.PackageOwnership
}
