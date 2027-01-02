package v1

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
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
// reindex and answers 422 not_applicable; which classes it reindexes is OwnIndexer's. The Debian, Conda, RubyGems, RPM and apk data ports
// implement it (formatdata/deb/enqueue.go, formatdata/conda/build.go, formatdata/rubygems/build.go, formatdata/rpm/index.go,
// formatdata/apk/index.go) and the index builder's job does the work; the Ansible Galaxy, npm, NuGet and Terraform data ports implement it with a reindex job of their own
// (formatdata/ansible/reindex.go, formatdata/npm/reindex.go, formatdata/nuget/symbols_reindex.go, formatdata/terraform/reindex.go).
type Reindexer interface {
	// Reindex enqueues, in tx, the full rebuild of the repository's index and returns its job. A build that waits automatically is
	// upgraded to the full one and moved to now (the job it returns is that one); a reindex that meets a waiting or running reindex
	// enqueues nothing and returns that job with conflict true. by is the principal's id or "".
	Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error)
	// ReindexKind is the kind of the job Reindex enqueues, whose newest job of the repository GET .../reindex answers.
	ReindexKind() string
}

// OwnIndexer is a Reindexer whose format decides which of its repositories keep a job-built index of their own, by class and the
// repository's state (Q-REPO-681): Debian's, Conda's and RPM's local and virtual ones (R-DEB-026, R-CONDA-018, R-RPM-021), RubyGems'
// virtual ones and remotes with delivery rules (R-GEMS-020). A Reindexer that does not implement it, apk's among them, keeps one for a
// local repository alone: a virtual repository of its format merges its members per request (R-APK-018) and a remote serves the
// upstream's index, so a cache invalidation is what either needs (R-REPO-045).
type OwnIndexer interface {
	KeepsIndex(r *repository.Repository) bool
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
		j := toJob(r.Context(), jobFields(rows[0]))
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

// reindexerOf resolves the repository and the reindexer of its format (R-REPO-016, Q-REPO-603, Q-REPO-681, Q-API-575): a repository
// whose format keeps it an index of its own (keepsIndex) is reindexed; any other answers 422 not_applicable: a remote repository serves
// the upstream's index, a virtual one merges its members at each request, and the format of a local one has no reindex.
func (s *Server) reindexerOf(ctx context.Context, name qname.Repo) (repository.Repository, Reindexer, error) {
	repo, err := s.o.Repositories.Reader.ByName(ctx, name)
	if err != nil {
		return repository.Repository{}, nil, errs.Wrap(err, "api.reindex")
	}
	rx := s.o.Reindexers[repo.Format]
	if keepsIndex(rx, &repo) {
		return repo, rx, nil
	}
	switch repo.Class {
	case repository.Remote:
		return repository.Repository{}, nil, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"The remote repository "+name.String()+" has no index of its own to rebuild: it serves the upstream's. "+
				"To read the upstream again, invalidate its cache.")
	case repository.Virtual:
		return repository.Repository{}, nil, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"The virtual repository "+name.String()+" has no index of its own to rebuild: it merges its members at each request. "+
				"Reindex a local member, or invalidate its cache.")
	}
	return repository.Repository{}, nil, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
		"The format of "+name.String()+" has no reindex: its metadata is read from the rows at each request.")
}

// keepsIndex reports whether rx rebuilds the repository's index: the format's own answer (OwnIndexer), or a local repository's alone.
func keepsIndex(rx Reindexer, r *repository.Repository) bool {
	if rx == nil {
		return false
	}
	if oi, ok := rx.(OwnIndexer); ok {
		return oi.KeepsIndex(r)
	}
	return r.Class == repository.Local
}

// ReindexRepository implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/reindex (R-REPO-016) for the formats that have
// a reindex: 202 with the job, 409 reindex_running naming the job of a reindex that runs, or of one that waits, which it moves to now, 422
// not_applicable for a repository without an index of its own to rebuild (reindexerOf), and
// 400 malformed_request for a body that asks for anything (asksNothing). The permission, `manage`, is declared in api/openapi.yaml and
// enforced before the handler runs.
//
// npm's job reads the stored tarballs of a local repository again and rewrites what differs (R-NPM-035). NuGet's job reads the stored
// packages of a local repository again and rewrites their rows, then brings its symbol packages to their indexing (R-NUGET-025,
// Q-NUGET-181, Q-NUGET-182).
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
	if err == nil {
		err = asksNothing(body)
	}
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
			// The reindex that waits for its next try was moved to now, which the refusal keeps.
			return Outcome{Refusal: errs.E(errs.Conflict, errs.CodeReindexRunning,
				"A reindex of "+name.String()+" is queued or running; the job is "+job.ID+".", errs.WithExtension("job", ref))}, nil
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

// asksNothing refuses a request body that asks for something (Q-API-580): a reindex runs over the whole repository and takes no
// parameters, so a member such as {"dryRun": true} answers 400 malformed_request at its pointer, as a parameter of a task that takes
// none does (decodeTaskParams), instead of being ignored by a reindex that then runs in full. No body, a body of white space and {}
// ask for nothing and pass, whatever their media type; a body that is no JSON object is malformed. The media type is not checked: the
// operation declares no body, and anything but those three is refused already.
func asksNothing(body []byte) error {
	if body == nil {
		return nil
	}
	var members map[string]json.RawMessage
	if err := StrictUnmarshal(body, &members); err != nil {
		return err
	}
	if members == nil {
		return malformed("", errs.ReasonType, "the value must be an object", nil)
	}
	if len(members) > 0 {
		first := slices.Min(slices.Collect(maps.Keys(members)))
		return malformed("/"+pointerEscape(first), errs.ReasonUnknownMember, "a reindex runs over the whole repository and takes no parameters", nil)
	}
	return nil
}
