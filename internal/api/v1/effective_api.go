package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
)

// The effective read of R-AUTHZ-024: who holds actions on a coordinate or on the names of a namespace, and who of them may publish
// there. The handler reads the parameters, completes a path to its package as the check of R-AUTHZ-023 does, and asks the ownership
// service on the request's index, which decides the gate (policies:read, or manage on the coordinate) and reads the rest.

// GetAuthzEffective implements GET /api/v1/authz/effective.
func (s *Server) GetAuthzEffective(w http.ResponseWriter, r *http.Request, params gen.GetAuthzEffectiveParams) {
	eq, err := s.effectiveQuery(r, params)
	var got authz.Effective
	if err == nil {
		ctx, svc, acc, err2 := s.ownership(r.Context(), eq.Repository)
		if err = err2; err == nil {
			got, err = svc.Effective(ctx, acc.Index(), acc.Subject, eq)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, effectiveRep(got))
}

// effectiveQuery reads the parameters: a repository, and at most one of package, path and namespace. A path that is not canonical
// is refused; a canonical one is decided on the package its format gives it (Server.checkedPath).
func (s *Server) effectiveQuery(r *http.Request, p gen.GetAuthzEffectiveParams) (authz.EffectiveQuery, error) {
	var eq authz.EffectiveQuery
	repo, err := qname.ParseRepo(p.Repository)
	if err != nil {
		return eq, refusedParam(errs.InvalidValue("repository", errs.ReasonPattern, "is not a repository name <projectKey>/<repoKey>"))
	}
	eq.Repository = repo
	given := 0
	for _, v := range []*string{p.Package, p.Path, p.Namespace} {
		if v != nil && *v != "" {
			given++
		}
	}
	if given > 1 {
		return eq, errs.E(errs.Invalid, errs.CodeValidation, "Give at most one of the query parameters \"package\", \"path\" and \"namespace\".",
			errs.WithFields(errs.InvalidValue("package", errs.ReasonExactlyOne, "excludes path and namespace")))
	}
	switch {
	case p.Namespace != nil && *p.Namespace != "":
		eq.Namespace = *p.Namespace
	case p.Package != nil && *p.Package != "":
		eq.Package = *p.Package
	case p.Path != nil && *p.Path != "":
		if _, err := CheckItemPath(*p.Path, PathOptions{}); err != nil {
			return eq, err
		}
		it, _ := s.checkedPath(r.Context(), authz.CheckItem{Repository: repo, Path: *p.Path})
		eq.Path, eq.Package = it.Path, it.Package
	}
	return eq, nil
}

// effectiveRep is the answer as the API shows it.
func effectiveRep(e authz.Effective) gen.EffectivePermissions {
	out := gen.EffectivePermissions{
		Repository: e.Repository.String(), Format: e.Format, Class: gen.EffectivePermissionsClass(e.Class),
		Package: optString(e.Package), Path: optString(e.Path), Namespace: optString(e.Namespace),
		Visibility: gen.VisibilityLevel(e.Visibility.String()), Epoch: e.Epoch,
		Ownership: effectiveOwnershipRep(e.Ownership), Principals: make([]gen.EffectivePrincipal, 0, len(e.Principals)),
	}
	for _, p := range e.Principals {
		out.Principals = append(out.Principals, effectivePrincipalRep(p))
	}
	return out
}

func effectiveOwnershipRep(o authz.EffectiveOwnership) gen.EffectiveOwnership {
	out := gen.EffectiveOwnership{Checked: o.Checked, Versions: o.Versions, Owners: ownersRep(o.Owners)}
	if o.State != "" {
		st := gen.EffectiveOwnershipState(o.State)
		out.State = &st
	}
	if o.Reservation != nil {
		out.Reservation = &gen.EffectiveReservation{Pattern: o.Reservation.Pattern, Owners: ownersRep(o.Reservation.Owners)}
	}
	return out
}

// ownersRep is the owners as the effective read and the permission explanation show them, whose callers hold policies:read or manage.
func ownersRep(owners []authz.Owner) []gen.PackageOwner {
	out := make([]gen.PackageOwner, 0, len(owners))
	for _, o := range owners {
		out = append(out, packageOwnerOf(o, true, true))
	}
	return out
}

func effectivePrincipalRep(p authz.EffectivePrincipal) gen.EffectivePrincipal {
	out := gen.EffectivePrincipal{
		Principal: p.Ref, Kind: gen.EffectivePrincipalKind(p.Kind), Name: p.Name, DisplayName: optString(p.DisplayName),
		Project: optString(p.Project), Conditional: p.Conditional, Actions: make([]gen.EffectivePrincipalActions, 0, 6),
		Sources: make([]gen.EffectiveSource, 0, len(p.Sources)), OwnerIdentities: append([]string{}, p.OwnerIdentities...),
	}
	if p.ID != "" {
		id := uuidOf(p.ID)
		out.Id = &id
		out.AvatarUrl = avatarURL(p.AvatarSHA256)
	}
	for _, a := range p.Actions.Strings() {
		out.Actions = append(out.Actions, gen.EffectivePrincipalActions(a))
	}
	for _, src := range p.Sources {
		out.Sources = append(out.Sources, effectiveSourceRep(src))
	}
	if p.Publish != "" {
		v := gen.EffectivePrincipalPublish(p.Publish)
		out.Publish = &v
	}
	if p.Covers != "" {
		v := gen.EffectivePrincipalCovers(p.Covers)
		out.Covers = &v
	}
	return out
}

func effectiveSourceRep(s authz.HolderSource) gen.EffectiveSource {
	out := gen.EffectiveSource{Kind: gen.EffectiveSourceKind(s.Kind)}
	switch s.Kind {
	case authz.HolderPolicy:
		out.Name, out.Project = optString(s.Policy), optString(s.Project)
	case authz.HolderRole:
		out.Project, out.Role = optString(s.Project), optString(s.Role)
	case authz.HolderAccount:
		out.Name = optString(s.Account)
	case authz.HolderSystemRole:
		out.Role = optString(string(s.SystemRole))
	case authz.HolderCIInline:
		n := s.Ordinal
		out.Ordinal = &n
		if len(s.Template) > 0 {
			t := s.Template
			out.Template = &t
		}
	}
	return out
}
