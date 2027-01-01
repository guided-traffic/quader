package repository

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// What decides a publish into a namespace besides the grants (api-and-ui.md R-UI-220, Q-UI-1292): the claims of a local repository
// that cover names of the namespace (R-REPO-023), its package ownership (R-AUTHZ-018) and whether its first publish of a name claims
// it. The page of a name reads them for the repositories whose configuration its reader may read.

// How a claim covers the names of a namespace.
const (
	// CoversAll: every name of the namespace (acme.* of acme, @acme/* of @acme, team/** of team).
	CoversAll = "all"
	// CoversSome: some names of it (an exact name inside it, a narrower prefix, team/* of team, whose names below team/x/ it misses).
	CoversSome = "some"
)

// Within says how the claim pattern covers the names that start with prefix, the namespace's prefix with its separator
// (catalog.NamespaceRule.Prefix): [CoversAll], [CoversSome], or "" when it covers none of them. deep says that a name of the
// namespace may hold a "/" after the prefix (a nested namespace, an image path), which a trailing "*" does not cross (R-AUTHZ-005).
func (p ClaimPattern) Within(prefix string, deep bool) string {
	switch {
	case strings.HasPrefix(prefix, p.literal) && p.kind != claimExact:
		rest := prefix[len(p.literal):]
		switch {
		case p.kind == claimGlobstar:
			return CoversAll
		case strings.Contains(rest, "/"):
			return "" // a "*" before the prefix's slash stops there
		case deep:
			return CoversSome
		}
		return CoversAll
	case strings.HasPrefix(p.literal, prefix) && p.literal != prefix:
		return CoversSome
	}
	return ""
}

// Within says how a name pattern of a grant (R-AUTHZ-005) covers the names that start with prefix, as [ClaimPattern.Within] says it
// of a claim: [CoversAll] only where it is proven (a literal followed by one trailing "*" or "**" that the prefix starts with),
// [CoversSome] where some name of the namespace may match it, "" where none can (the pattern's literal lead and the prefix part
// ways). A path pattern answers "": it says nothing about names. The effective read of a namespace asks it (authz, R-AUTHZ-024).
func (p *Pattern) Within(prefix string, deep bool) string {
	if p == nil || p.subject != SubjectName {
		return ""
	}
	if lit, ok := p.Literal(); ok {
		return ClaimPattern{literal: lit, kind: claimExact}.Within(prefix, deep)
	}
	if lit, ok := p.prefixLiteral(); ok {
		kind := claimStar
		if toks := p.segs[0].toks; toks[len(toks)-1].kind == tokAny {
			kind = claimGlobstar
		}
		return ClaimPattern{literal: lit, kind: kind}.Within(prefix, deep)
	}
	if strings.HasPrefix(prefix, p.lead) || strings.HasPrefix(p.lead, prefix) {
		return CoversSome
	}
	return ""
}

// CoveringAll is the most specific of the claim patterns that covers every name of the namespace with the prefix ([ClaimPattern.Within]
// answers [CoversAll]), by the claims' order (R-REPO-023 "most specific wins"); "" when none does. A pattern that does not parse covers
// nothing. The effective read of a namespace takes the reservation that decides a new name of it with it (authz, R-AUTHZ-024).
func CoveringAll(patterns []string, prefix string, deep bool) string {
	var best *ClaimPattern
	out := ""
	for _, raw := range patterns {
		p, err := ParseClaimPattern(raw)
		if err != nil || p.Within(prefix, deep) != CoversAll {
			continue
		}
		if best == nil || p.moreSpecific(*best) {
			best, out = &p, p.String()
		}
	}
	return out
}

// NamespaceClaims is what the claims of a repository say about a namespace.
type NamespaceClaims struct {
	// Manual are the claims made by hand that cover names of it, in pattern order.
	Manual []NamespaceClaim
	// Auto is how many names of it a first publish claimed.
	Auto int64
}

// NamespaceClaim is a claim made by hand that covers names of a namespace.
type NamespaceClaim struct {
	Pattern string
	Scope   string
	// Covers is [CoversAll] or [CoversSome].
	Covers string
	// Reservation is the claim's reservation with its owners (R-AUTHZ-018 rule 1), nil for a claim without one.
	Reservation *Reservation
}

// ClaimsWithin reads what the claims of the repositories (by numeric id) say about the names starting with prefix, by repository
// (R-UI-220): the manual claims that cover some, and the number of the automatic ones, which the database counts. One statement whatever
// the number of repositories.
func (s *Service) ClaimsWithin(ctx context.Context, repoIDs []int64, prefix string, deep bool) (map[int64]NamespaceClaims, error) {
	out := map[int64]NamespaceClaims{}
	if len(repoIDs) == 0 {
		return out, nil
	}
	err := s.run.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rows, err := qs.ListClaimsWithin(ctx, q.ListClaimsWithinParams{RepoIds: repoIDs, Prefix: prefix})
		if err != nil {
			return err
		}
		var reserving []int64
		for _, r := range rows {
			if r.Reserved && !slices.Contains(reserving, r.RepoID) {
				reserving = append(reserving, r.RepoID)
			}
		}
		owners, err := reservationOwners(ctx, qs, reserving)
		if err != nil {
			return err
		}
		for _, r := range rows {
			of := out[r.RepoID]
			if r.AutoClaims > 0 {
				of.Auto = r.AutoClaims
			} else {
				of.Manual = appendWithin(of.Manual, r, prefix, deep, owners[r.RepoID][r.Pattern])
			}
			out[r.RepoID] = of
		}
		return nil
	})
	return out, err
}

func appendWithin(list []NamespaceClaim, r q.ListClaimsWithinRow, prefix string, deep bool, owners []ClaimOwner) []NamespaceClaim {
	pat, err := ParseClaimPattern(r.Pattern)
	if err != nil {
		return list // a stored claim that does not parse protects nothing (buildClaimIndex)
	}
	if c := pat.Within(prefix, deep); c != "" {
		list = append(list, NamespaceClaim{
			Pattern: r.Pattern, Scope: r.Scope, Covers: c, Reservation: reservationOf(r.Reserved, owners),
		})
	}
	return list
}

// AutoClaim reports whether a first publish of a name no claim of the repository covers claims it (local.autoClaim with the format's
// default, R-REPO-023).
func (r Repository) AutoClaim() bool { return r.autoClaim }

// PackageOwnership is local.packageOwnership as the stored document holds it, "enforce" or "off" (R-AUTHZ-018: the document of a local
// repository of a format with package names always holds it); "" for another repository.
func (r Repository) PackageOwnership() string {
	var d struct {
		Local *struct {
			PackageOwnership string `json:"packageOwnership"`
		} `json:"local"`
	}
	if r.Class != Local || json.Unmarshal(r.Config, &d) != nil || d.Local == nil {
		return ""
	}
	return d.Local.PackageOwnership
}
