package ci

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/profile"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The pick of the mapping editor's picker turned into a condition (R-CI-038, Q-CI-81): what a user picked at the provider
// (a tenant, or a repository with a branch and an environment) becomes top-level equals leaves on the claims the issuer's
// profile names for those roles, so nobody types an ID. The condition names the provider's claims (Q-CI-77); the labels
// keep what the IDs stand for, for display only (Q-CI-84).

// PickedTenant is a group, an organization, a user or a workspace as the provider names it: its immutable ID, as the job's
// token carries it, and its name.
type PickedTenant struct{ ID, Name string }

// PickedRepository is a repository: its immutable ID, as the token carries it, and its path.
type PickedRepository struct{ ID, Path string }

// Pick is what the user picked. Without a repository the tenant alone is pinned; a branch and an environment need a repository.
// Write asks for the leaves a writing mapping needs: the protection claim where the issuer's CI system has one (R-CI-011).
type Pick struct {
	Tenant      *PickedTenant
	Repository  *PickedRepository
	Branch      string
	Environment string
	Write       bool
}

// PickCondition is the condition of a pick and its labels.
type PickCondition struct {
	Match  claims.Node
	Labels map[string]string
}

// FromPick turns a pick into the condition of a system-tier mapping of the issuer.
func (s *MappingService) FromPick(ctx context.Context, issuer string, p Pick) (PickCondition, error) {
	return s.fromPick(ctx, issuer, "", p)
}

// FromPickIn turns a pick into the condition of a mapping of the project's tier: the issuer must be available to projects
// (R-CI-035).
func (s *MappingService) FromPickIn(ctx context.Context, project, issuer string, p Pick) (PickCondition, error) {
	return s.fromPick(ctx, issuer, project, p)
}

func (s *MappingService) fromPick(ctx context.Context, issuerName, project string, p Pick) (PickCondition, error) {
	var is Issuer
	err := s.o.DB.Read(ctx, func(db q.DBTX) error {
		rows, err := q.New(db).CiIssuerByName(ctx, issuerName)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return notFound(issuerName)
		}
		is = toIssuer(q.CiIssuerByIDRow(rows[0]))
		return nil
	})
	if err != nil {
		return PickCondition{}, err
	}
	if project != "" {
		if err := availableTo(is, projectTier(project)); err != nil {
			return PickCondition{}, err
		}
	}
	return ConditionOfPick(is.Profile(), p)
}

// ConditionOfPick is the rule of R-CI-038 over a profile: the repository's ID, or without one the tenant's; the branch in the
// profile's ref form, with ref_type branch where the profile has a ref type; the protection claim equals true for a write where
// the profile names one; the environment. A role the profile does not name cannot be picked (422 pick_not_supported).
func ConditionOfPick(p profile.Profile, pick Pick) (PickCondition, error) {
	if err := mappingViolation(pickFields(pick)); err != nil {
		return PickCondition{}, err
	}
	r := p.Roles
	var leaves []claims.Node
	labels := map[string]string{}
	missing := func(role string) error {
		return errs.E(errs.Unprocessable, errs.CodePickNotSupported,
			"The tokens of "+p.Title+" carry no "+role+" claim, so a pick cannot pin it.")
	}
	switch {
	case pick.Repository != nil:
		if r.RepositoryID.IsZero() {
			return PickCondition{}, missing("repository")
		}
		leaves = append(leaves, equalsLeaf(r.RepositoryID, pick.Repository.ID))
		labels[pick.Repository.ID] = pick.Repository.Path
	default:
		if r.TenantID.IsZero() {
			return PickCondition{}, missing("tenant")
		}
		leaves = append(leaves, equalsLeaf(r.TenantID, pick.Tenant.ID))
		labels[pick.Tenant.ID] = pick.Tenant.Name
	}
	if pick.Branch != "" {
		if r.Ref.IsZero() {
			return PickCondition{}, missing("branch")
		}
		ref := pick.Branch
		if p.RefFormat == profile.RefFull {
			ref = "refs/heads/" + strings.TrimPrefix(ref, "refs/heads/")
		}
		leaves = append(leaves, equalsLeaf(r.Ref, ref))
		if !r.RefType.IsZero() {
			leaves = append(leaves, equalsLeaf(r.RefType, "branch"))
		}
	}
	if pick.Write && !r.Protection.IsZero() {
		leaves = append(leaves, leafOf(r.Protection, json.RawMessage("true")))
	}
	if pick.Environment != "" {
		if r.Environment.IsZero() {
			return PickCondition{}, missing("environment")
		}
		leaves = append(leaves, equalsLeaf(r.Environment, pick.Environment))
	}
	return PickCondition{Match: claims.Node{All: leaves}, Labels: labels}, nil
}

// pickFields holds a pick to its shape: a tenant or a repository, IDs and names of 1 to 256 characters (the bounds of a label),
// a branch and an environment only with a repository.
func pickFields(p Pick) []errs.FieldError {
	var fe []errs.FieldError
	text := func(pointer, v string, need bool) {
		n := utf8.RuneCountInString(v)
		if (need && n == 0) || n > maxLabelLength || strings.ContainsAny(v, "\x00\r\n") {
			fe = append(fe, field(pointer, "invalid_request", "1 to 256 characters on one line."))
		}
	}
	switch {
	case p.Repository != nil:
		text("/repository/id", p.Repository.ID, true)
		text("/repository/path", p.Repository.Path, true)
	case p.Tenant != nil:
		text("/tenant/id", p.Tenant.ID, true)
		text("/tenant/name", p.Tenant.Name, true)
		if p.Branch != "" || p.Environment != "" {
			fe = append(fe, field("/repository", "required", "A branch or an environment is picked in a repository."))
		}
	default:
		fe = append(fe, field("/tenant", "required", "A pick names a tenant or a repository."))
	}
	text("/branch", p.Branch, false)
	text("/environment", p.Environment, false)
	return fe
}

// equalsLeaf is `{"claim": c, "equals": "v"}`, or the path form for a nested claim. IDs compare as strings (R-CI-010).
func equalsLeaf(ref claims.ClaimRef, v string) claims.Node {
	return leafOf(ref, json.RawMessage(strconv.Quote(v)))
}

// leafOf is an equals leaf on a claim reference: a top-level claim by its name, a nested one by its path.
func leafOf(ref claims.ClaimRef, literal json.RawMessage) claims.Node {
	if len(ref) == 1 {
		return claims.Node{Claim: ref[0], Equals: literal}
	}
	return claims.Node{Path: append([]string(nil), ref...), Equals: literal}
}
