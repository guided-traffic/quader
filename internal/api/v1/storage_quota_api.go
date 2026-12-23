package v1

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/quota"
	"github.com/guided-traffic/quader/internal/repository"
)

// The storage quota of a project (storage.md R-STOR-029, api/openapi.yaml getProjectStorageQuota): the read is the project's
// members' and the holders of projects:read (the figure counts every repository of the project, also one a member may not read,
// because it is the number an upload is refused on, Q-STOR-577); the writes are limits:write's, declared in the document.

// quotaService returns the quota service, or the 503 of a replica without it.
func (s *Server) quotaService() (*quota.Service, error) {
	if s.o.Quota == nil {
		return nil, unavailable("The storage quotas")
	}
	return s.o.Quota, nil
}

// quotaServices are the two services of a quota operation, or the 503 of a replica without one.
func (s *Server) quotaServices() (project.Service, *quota.Service, error) {
	svc, err := s.projects()
	if err != nil {
		return nil, nil, err
	}
	qs, err := s.quotaService()
	return svc, qs, err
}

// quotaProject is the project of a write of a quota, whose caller holds limits:write.
func (s *Server) quotaProject(r *http.Request, key string) (project.Project, *quota.Service, error) {
	svc, qs, err := s.quotaServices()
	if err != nil {
		return project.Project{}, nil, err
	}
	p, err := svc.Get(r.Context(), key)
	return p, qs, err
}

// quotaRep is a project's quota as the API shows it (ProjectStorageQuota).
func quotaRep(key string, pq quota.ProjectQuota) gen.ProjectStorageQuota {
	out := gen.ProjectStorageQuota{Project: key, UsedBytes: pq.Used, CachedBytes: pq.Cached, Reached: pq.Reached()}
	if pq.Bytes > 0 {
		b, v, at := pq.Bytes, pq.Version, pq.UpdatedAt
		out.QuotaBytes, out.Version, out.UpdatedAt = &b, &v, &at
	}
	return out
}

// GetProjectStorageQuota implements GET /api/v1/projects/{projectKey}/storage-quota. A caller who does not see the project is
// answered as for a project that does not exist; one who sees it without being a member or holding projects:read is refused.
func (s *Server) GetProjectStorageQuota(w http.ResponseWriter, r *http.Request, projectKey string) {
	ctx := r.Context()
	svc, qs, err := s.quotaServices()
	var p project.Project
	var sight projectSight
	if err == nil {
		p, sight, err = s.projectInSight(r, svc, projectKey)
	}
	if err == nil && !sight.all && !sight.roles[projectKey].Valid() {
		err = errs.E(errs.Forbidden, errs.CodeForbidden, "The storage quota of a project is read by its members and with projects:read.")
	}
	var pq quota.ProjectQuota
	if err == nil {
		pq, err = qs.Project(ctx, p.ID)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if pq.Bytes > 0 {
		SetETag(w, pq.Version, "")
	}
	writeJSON(w, r, http.StatusOK, quotaRep(projectKey, pq))
}

type quotaWrite struct {
	QuotaBytes *int64 `json:"quotaBytes"`
}

// SetProjectStorageQuota implements PUT /api/v1/projects/{projectKey}/storage-quota. The first quota is created without If-Match;
// a replace requires it, and an If-Match sent where the project has none fails (Q-API-354, as a project's maximum).
func (s *Server) SetProjectStorageQuota(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.SetProjectStorageQuotaParams) {
	ctx := r.Context()
	p, qs, err := s.quotaProject(r, projectKey)
	var cur quota.ProjectQuota
	if err == nil {
		cur, err = qs.Project(ctx, p.ID)
	}
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	exists := cur.Bytes > 0
	switch {
	case err != nil:
	case exists:
		if err = pre.Require(); err == nil && !pre.Matches(cur.Version, "") {
			err = Failed(cur.Version)
		}
	case pre.Present:
		err = errs.E(errs.PreconditionFailed, errs.CodePreconditionFailed,
			"The project has no storage quota that If-Match could name: send none to set a first one.")
	}
	var in quotaWrite
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.QuotaBytes == nil {
		err = errs.E(errs.Invalid, errs.CodeValidation, "The quota is missing.", errs.WithFields(errs.Required("/quotaBytes", "is required")))
	}
	if err == nil {
		err = qs.SetProject(ctx, limitsActor(r), p.ID, projectKey, cur.Bytes, *in.QuotaBytes, cur.Version)
	}
	if err == nil {
		cur, err = qs.Project(ctx, p.ID)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	status := http.StatusOK
	if !exists {
		status = http.StatusCreated
	}
	SetETag(w, cur.Version, "")
	writeJSON(w, r, status, quotaRep(projectKey, cur))
}

// DeleteProjectStorageQuota implements DELETE /api/v1/projects/{projectKey}/storage-quota.
func (s *Server) DeleteProjectStorageQuota(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.DeleteProjectStorageQuotaParams) {
	ctx := r.Context()
	p, qs, err := s.quotaProject(r, projectKey)
	var cur quota.ProjectQuota
	if err == nil {
		cur, err = qs.Project(ctx, p.ID)
	}
	if err == nil && cur.Bytes == 0 {
		err = errs.E(errs.NotFound, errs.CodeNotFound, "The project has no storage quota.")
	}
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil && !pre.Matches(cur.Version, "") {
		err = Failed(cur.Version)
	}
	if err == nil {
		err = qs.DeleteProject(ctx, limitsActor(r), p.ID, projectKey, cur.Bytes, cur.Version)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetRepositoryStorageQuota implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/storage-quota: the repository's
// figures for every caller who reads it, decided as the read of the repository is (GetRepository), and the project's for a member
// and a holder of projects:read.
func (s *Server) GetRepositoryStorageQuota(w http.ResponseWriter, r *http.Request, projectKey, repoKey string) {
	ctx := r.Context()
	st, err := s.readableRepository(ctx, qname.Repo{Project: projectKey, Key: repoKey})
	var qs *quota.Service
	if err == nil {
		qs, err = s.quotaService()
	}
	var sight projectSight
	if err == nil {
		sight, err = s.sight(ctx)
	}
	var rq quota.RepositoryQuota
	if err == nil {
		rq, err = qs.Repository(ctx, repository.QuotaTarget(st.Repository))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.RepositoryStorageQuota{
		Repository: st.Repository.Name.String(), UsedBytes: rq.Used, ScheduledBytes: rq.Scheduled,
		Reached: rq.Bytes > 0 && rq.Used >= rq.Bytes,
	}
	if rq.Bytes > 0 {
		b := rq.Bytes
		out.QuotaBytes = &b
	}
	if sight.all || sight.roles[projectKey].Valid() {
		p := quotaRep(projectKey, rq.Project)
		out.Project = &p
	}
	writeJSON(w, r, http.StatusOK, out)
}

// readableRepository is the repository of the request when the caller reads it, decided as GetRepository decides: a reader of the
// configuration through the endpoint's ceiling, any other caller by the read of the repository's metadata; a repository the caller
// may not read, and one being deleted for a caller who reads no configuration, is the 404 of one that does not exist.
func (s *Server) readableRepository(ctx context.Context, key qname.Repo) (repository.Stored, error) {
	svc, err := s.repositoryService()
	if err != nil {
		return repository.Stored{}, err
	}
	if err := s.anonymousGate(ctx); err != nil {
		return repository.Stored{}, err
	}
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, key)
	var cfg bool
	if err == nil {
		cfg, err = s.readsConfig(ctx, key.Project)
	}
	if err != nil {
		return repository.Stored{}, err
	}
	if !cfg {
		if acc == nil {
			return repository.Stored{}, errNoDecisionPoint()
		}
		c := authz.Coordinate{Repository: key, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}
		if d := acc.Decide(ctx, c); !d.Allowed() {
			return repository.Stored{}, d.Err()
		}
	} else {
		exposed, err := s.visibleKeys(ctx, acc, []qname.Repo{key}, true)
		if err != nil {
			return repository.Stored{}, err
		}
		if len(exposed) == 0 {
			return repository.Stored{}, authz.NotFound()
		}
	}
	st, err := svc.Get(ctx, key)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Code == errs.CodeRepositoryNotFound && !cfg {
			err = authz.NotFound()
		}
		return repository.Stored{}, err
	}
	if !cfg && st.Repository.Lifecycle != repository.Active {
		return repository.Stored{}, authz.NotFound()
	}
	return st, nil
}
