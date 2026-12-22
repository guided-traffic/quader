package v1

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/qname"
)

// The yank of a version (PEP 592; R-API-085, Q-UI-2016). As for the deprecation, the operation is the API's and the decision the
// format's: the handler checks the request's shape and bounds the reason, the repository's class and whether the format yanks, builds a
// request of the format for the repository and the caller (localPackageRequest), and hands it to the format's Yanker, which decides deploy
// on the package, writes its rows, raises the package's revision and records package.metadata_changed with the change yank or unyank in
// one transaction.

// SetPackageYank implements PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/yank.
func (s *Server) SetPackageYank(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText, packageName string) {
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	var in gen.PackageYankInput
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	y := &formats.Yank{}
	if in.Reason != nil {
		y.Reason = strings.TrimSpace(*in.Reason)
	}
	held, err := s.changeYank(r, qname.Repo{Project: projectKey, Key: repoKeyText}, packageName, in.Version, y)
	if err == nil && held == nil {
		err = errs.E(errs.Internal, errs.CodeInternal, "The format set no yank.")
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, yankRep(viewYank(held)))
}

// ClearPackageYank implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/yank.
func (s *Server) ClearPackageYank(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText, packageName string, params gen.ClearPackageYankParams) {
	if _, err := s.changeYank(r, qname.Repo{Project: projectKey, Key: repoKeyText}, packageName, params.Version, nil); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changeYank runs one change: the shape of the request, the request of a local repository's package, the format's capability, and the
// format's own decision and write.
func (s *Server) changeYank(r *http.Request, key qname.Repo, pkg, version string, y *formats.Yank) (*formats.Yank, error) {
	at := "/version"
	if y == nil {
		at = "version" // the clear names it in the query
	}
	if strings.TrimSpace(version) == "" {
		return nil, errs.RefusedField(errs.Required(at, "Name the version to yank or unyank."))
	}
	if y != nil && utf8.RuneCountInString(y.Reason) > formats.MaxYankReason {
		return nil, errs.RefusedField(errs.AtMost("/reason", formats.MaxYankReason, errs.UnitCharacters).Saying("The reason is longer than 512 characters."))
	}
	rq, repo, err := s.localPackageRequest(r, key, "api.package.yank",
		"A remote repository shows the yank its upstream records; it is set at the upstream.",
		"A virtual repository shows the yanks of its members; yank the version in the local repository that holds it.")
	if err != nil {
		return nil, err
	}
	yanker := s.o.PackageState.capabilities(repo.Format).Yanker
	if yanker == nil {
		return nil, errs.E(errs.Unprocessable, errs.CodeNotApplicable, noYank(repo.Format))
	}
	defer rq.Host.Begin(rq)()
	held, _, err := yanker.Yank(rq.Context(), rq, formats.YankChange{Package: pkg, Version: version, Yank: y})
	return held, err
}

// noYank says why a format's versions are never yanked (R-API-085).
func noYank(format string) string {
	name := format
	if f, ok := formats.Lookup(format); ok && f.Descriptor().DisplayName != "" {
		name = f.Descriptor().DisplayName
	}
	return "The format " + name + " has no yank its clients read."
}

// viewYank is a format's yank in the terms of the read model, which the representation is made from.
func viewYank(y *formats.Yank) *view.Yank {
	if y == nil {
		return nil
	}
	return &view.Yank{Reason: y.Reason}
}

// yankRep is the member yanked of an answer (R-API-085); nil for a version that is not yanked.
func yankRep(y *view.Yank) *gen.PackageYank {
	if y == nil {
		return nil
	}
	return &gen.PackageYank{Reason: y.Reason}
}
