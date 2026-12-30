package v1

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// GetNpmVersion implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/npm/packages/{packageName}/versions/{version}
// (formats/npm.md R-NPM-039, Q-NPM-104): the build tool's lookup of what one version is, for a local, a remote and a virtual npm
// repository. The declaration decided `read` on the package in the repository, before the repository was looked up, so a repository
// the caller may not see answers as an unknown one; the format decides which repository answers and what the caller may read there.
func (s *Server) GetNpmVersion(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, packageName, version string) {
	rq, err := s.npmRequest(r, qname.Repo{Project: projectKey, Key: repoKey})
	var got npm.Lookup
	if err == nil {
		defer rq.Host.Begin(rq)()
		got, err = npm.LookupVersion(rq.Context(), rq, packageName, version)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getNpmVersion"))
		return
	}
	out := gen.NpmVersion{
		Repository: rq.Subject.Shown(rq.Repo.Name, got.Repo).String(), Name: got.Name, Version: version,
		Integrity: got.Integrity, Shasum: got.Shasum, Sha256: got.SHA256, Size: got.Size, PublishedAt: got.PublishedAt,
	}
	if got.PublishedBy != "" {
		out.PublishedBy = &got.PublishedBy
	}
	writeJSON(w, r, http.StatusOK, out)
}

// npmRequest is the request of the format for an npm repository of any class and the caller, with the management host as its Host. A
// repository of another format answers 422 not_applicable.
func (s *Server) npmRequest(r *http.Request, key qname.Repo) (*formats.Request, error) {
	var host formats.Host
	if s.o.NPMHost != nil {
		host = s.o.NPMHost()
	}
	reader := s.o.Repositories.Reader
	if host == nil || reader == nil {
		return nil, unavailable("The npm repository operations")
	}
	ctx, acc, err := requestHolder(r.Context(), s.o.Repositories.Authz, key)
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, errNoDecisionPoint()
	}
	repo, err := reader.ByName(ctx, key)
	if err != nil {
		return nil, err
	}
	if repo.Lifecycle == repository.Deleting {
		return nil, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
	}
	if repo.Format != string(npm.ID) {
		return nil, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"The operation applies to an npm repository; "+key.String()+" is a "+string(repo.Class)+" "+repo.Format+" repository.")
	}
	return &formats.Request{
		Request: r.WithContext(ctx), Repo: &repo,
		Route:   &formats.Route{Name: "api.npm.version", Method: r.Method, Action: authz.Read, Kind: formats.Admin},
		Subject: acc.Subject, Uploaders: internalCaller(ctx), Index: acc.Index(), Endpoint: s.endpointFacts(ctx, acc, key),
		Host: host, Log: httpserver.Logger(ctx),
	}, nil
}
