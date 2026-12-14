package v1

import (
	"context"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Reindexer is what a format with a job-built index offers the reindex endpoint (R-REPO-016, R-ARCH-012 item 2, Q-ARCH-384). The
// composition root offers every data port that implements it, by format ID (Options.Reindexers); a format that does not has no
// reindex and answers 405 not_applicable. The Debian data port implements it (formatdata/deb/enqueue.go) and the index builder's job
// does the work; the Ansible Galaxy, npm, NuGet and Terraform data ports implement it with a reindex job of their own
// (formatdata/ansible/reindex.go, formatdata/npm/reindex.go, formatdata/nuget/symbols_reindex.go, formatdata/terraform/reindex.go).
type Reindexer interface {
	// Reindex enqueues, in tx, the full rebuild of the repository's index and returns its job. A build that waits automatically is
	// upgraded to the full one and moved to now (the job it returns is that one); a reindex that meets a waiting or running reindex
	// enqueues nothing and returns that job with conflict true. by is the principal's id or "".
	Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error)
	// ReindexKind is the kind of the job Reindex enqueues, whose newest job of the repository GET .../reindex answers.
	ReindexKind() string
}

// GetRepositoryReindex implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/reindex (R-REPO-016, Q-NUGET-183): the
// newest job of the format's reindex kind for the repository, whatever its state, or null. The screen that offers the reindex reads it
// while it is seen, so a reindex started elsewhere shows in place (R-UI-213). The caller holds `manage` (api/openapi.yaml), which is
// not the right to read every job: who started it and the replica that runs it are given only to a caller who holds settings:read or
// started it, the readers of GET /api/v1/system/jobs/{id} (R-API-015).
func (s *Server) GetRepositoryReindex(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey) {
	if s.o.API.Store == nil || s.o.Repositories.Reader == nil {
		httpserver.Problem(w, r, unavailable("The reindex"))
		return
	}
	repo, rx, err := s.reindexerOf(r.Context(), qname.Repo{Project: projectKey, Key: repoKey})
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	var out gen.RepositoryReindex
	var createdBy string
	err = s.o.API.Store.Read(r.Context(), func(db q.DBTX) error {
		rows, err := q.New(db).NewestJobViewOfTarget(r.Context(), q.NewestJobViewOfTargetParams{
			Kind: rx.ReindexKind(), TargetKind: "repository", TargetKey: strconv.FormatInt(repo.NumericID(), 10),
		})
		if err != nil || len(rows) == 0 {
			return err
		}
		j := toJob(jobFields(rows[0]))
		out.Job = &j
		if rows[0].CreatedBy.Valid {
			createdBy = rows[0].CreatedBy.String()
		}
		return nil
	})
	if err == nil && out.Job != nil && (createdBy == "" || createdBy != callerID(r.Context())) {
		var all bool
		if all, err = s.holds(r.Context(), string(authz.SettingsRead)); err == nil && !all {
			out.Job.TriggeredBy, out.Job.Replica = nil, nil
		}
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getRepositoryReindex"))
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// reindexerOf resolves the repository and the reindexer of its format: 405 not_applicable for a repository without a job-built index
// (another format, or a remote repository, whose index is the upstream's).
func (s *Server) reindexerOf(ctx context.Context, name qname.Repo) (repository.Repository, Reindexer, error) {
	repo, err := s.o.Repositories.Reader.ByName(ctx, name)
	if err != nil {
		return repository.Repository{}, nil, errs.Wrap(err, "api.reindex")
	}
	rx := s.o.Reindexers[repo.Format]
	if rx == nil || string(repo.Class) == "remote" {
		return repository.Repository{}, nil, errs.E(errs.MethodNotAllowed, errs.CodeNotApplicable,
			"The "+string(repo.Class)+" repository "+name.String()+" has no job-built index to rebuild (R-REPO-016).")
	}
	return repo, rx, nil
}

// ReindexRepository implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/reindex (R-REPO-016) for the formats that have
// a job-built index: 202 with the job, 409 reindex_running naming the job of a reindex that waits or runs, and 405 not_applicable for
// a repository without one (another format, or a remote repository, whose index is the upstream's). The permission, `manage`, is
// declared in api/openapi.yaml and enforced before the handler runs.
//
// npm's job reads the stored tarballs of a local repository again and rewrites what differs; a virtual repository's reindex drops its
// merged documents in the request's transaction (R-NPM-035). NuGet's job reads the stored packages of a local repository again and
// rewrites their rows, then brings its symbol packages to their indexing (R-NUGET-025, Q-NUGET-181, Q-NUGET-182).
func (s *Server) ReindexRepository(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, _ gen.ReindexRepositoryParams) {
	if s.idem == nil || s.o.Repositories.Reader == nil {
		httpserver.Problem(w, r, unavailable("The reindex"))
		return
	}
	name := qname.Repo{Project: projectKey, Key: repoKey}
	repo, rx, err := s.reindexerOf(r.Context(), name)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	body, err := readOptionalBody(w, r, int64(s.o.API.Config.MaxRequestBodyBytes))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		job, conflict, err := rx.Reindex(ctx, tx, repo.NumericID(), callerID(ctx))
		if err != nil {
			return Outcome{}, err
		}
		ref := jobReference(job.ID, job.Kind, job.State)
		if conflict {
			return Outcome{}, errs.E(errs.Conflict, errs.CodeReindexRunning,
				"A reindex of "+name.String()+" is queued or running; the job is "+job.ID+".", errs.WithExtension("job", ref))
		}
		return Outcome{
			Status: http.StatusAccepted,
			Header: map[string]string{"Location": jobLocation(r, job.ID)},
			Body:   gen.JobReferenceEnvelope{Job: ref},
		}, nil
	}})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}
