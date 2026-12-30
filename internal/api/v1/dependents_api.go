package v1

import (
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/view"
)

// ListPackageVersionDependents implements GET /api/v1/packages/{packageId}/versions/{version}/dependents (R-API-086, Q-API-490): the
// packages that depend on a package, in the repositories the caller may read, each by its newest visible version whose range holds the
// version, else by its newest that depends, every relation marked. The scope is the package list's (the endpoint's exposure included,
// packageScope): the repositories are decided before a row is read (view.Service.Dependents), so a dependent the caller may not read is
// neither listed nor counted. A version the caller may not read answers 404, as every read of a version; a format whose versions name
// no dependencies (formats.DependencyRanges) answers none.
func (s *Server) ListPackageVersionDependents(w http.ResponseWriter, r *http.Request, id gen.PackageId, version gen.PackageVersionPath,
	params gen.ListPackageVersionDependentsParams,
) {
	ps, err := s.packageServices()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	format, name, ok := view.ParseID(id)
	if !ok {
		httpserver.Problem(w, r, packageNotFound())
		return
	}
	project := ""
	if params.Project != nil {
		project = *params.Project
	}
	out := gen.PackageDependents{Items: []gen.PackageDependent{}}
	if formats.CapabilitiesFor(formats.ID(format)).DependencyRanges == nil {
		writeJSON(w, r, http.StatusOK, out)
		return
	}
	ctx, sc, err := s.packageScope(r, ps, view.ScopeRequest{Formats: []string{format}})
	var d view.Dependents
	found := false
	if err == nil {
		d, found, err = ps.View.Dependents(ctx, sc, format, name, version, project, view.MaxDependents)
	}
	if err == nil && !found {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "The version does not exist.")
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out.Total, out.Whole = d.Total, d.Whole
	for _, p := range d.Items {
		e := gen.PackageDependent{
			PackageId: p.ID, Format: p.Format, Name: p.Name, Key: p.Key, Version: p.Version,
			Relations: make([]gen.PackageDependentRelation, 0, len(p.Relations)),
		}
		for _, rel := range p.Relations {
			e.Relations = append(e.Relations, gen.PackageDependentRelation{
				Kind: rel.Kind, Range: rel.Range, Via: rel.Via, Holds: gen.PackageDependentRelationHolds(rel.Holds),
			})
		}
		out.Items = append(out.Items, e)
	}
	if err := s.addDependentMalware(ctx, d.Items, out.Items); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// dependsOnFilter reads the filter dependsOn of the package list (R-API-086): a package name of the one format asked, whose versions name
// dependencies, read by the format's name rule.
func dependsOnFilter(formatNames []string, raw string) (string, error) {
	if len(formatNames) != 1 || formats.CapabilitiesFor(formats.ID(formatNames[0])).DependencyRanges == nil {
		return "", refusedParam(errs.InvalidValue("dependsOn", errs.ReasonNeedsOther,
			"needs exactly one format whose versions name dependencies ("+strings.Join(dependencyFormats(), ", ")+")"))
	}
	if len(raw) > dependents.MaxName {
		return "", refusedParam(errs.AtMost("dependsOn", dependents.MaxName, errs.UnitBytes))
	}
	norm, ok := normalizeName(formatNames[0], raw)
	if !ok {
		return "", refusedParam(errs.InvalidValue("dependsOn", errs.ReasonPackageName, "is no package name of the format"))
	}
	return norm, nil
}

// dependencyFormats names the registered formats whose versions name dependencies (formats.DependencyRanges), sorted by
// ID.
func dependencyFormats() []string {
	var out []string
	for _, f := range formats.List() {
		if id := f.Descriptor().ID; formats.CapabilitiesFor(id).DependencyRanges != nil {
			out = append(out, string(id))
		}
	}
	return out
}
