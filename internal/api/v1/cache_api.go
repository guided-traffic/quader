package v1

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/proxy/invalidation"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/internal/repository"
)

// The cache operations of remote and virtual repositories: the invalidation of
// cached metadata and misses (R-OPS-021, R-REPO-045, R-API-024), the list of the
// stored entries for diagnosis (R-REPO-032) and the deletion of a disabled remote's
// cache (Q-REPO-505), which declares manage as the invalidation does. The invalidate operation declares the
// repository action manage, which the shared step decides before the handler runs.
// The list is open to a holder of repositories:read-config or of manage, a
// disjunction the declaration forms cannot express, so it declares only that the
// caller is authenticated and decides in the handler (Q-OPS-155).

// CacheInvalidations is what the cache operations need of the invalidation package;
// *invalidation.Service implements it.
type CacheInvalidations interface {
	Invalidate(ctx context.Context, c repository.Caller, repo repository.Repository, prefix, scope string) (int64, error)
	Entries(ctx context.Context, repoID int64, f invalidation.EntryFilter) ([]invalidation.Entry, error)
}

// CacheRepositories looks a repository up by name; *repository.Service implements
// it.
type CacheRepositories interface {
	Get(ctx context.Context, name qname.Repo) (repository.Stored, error)
}

// CacheServices are the services of the cache operations. A nil member disables
// the operations with 503.
type CacheServices struct {
	Invalidations CacheInvalidations
	Repositories  CacheRepositories
	// Authz is the decision point of the entry list; it decides per request.
	Authz authz.Decider
}

func (s *Server) cacheServices() (CacheServices, error) {
	c := s.o.Cache
	if c.Invalidations == nil || c.Repositories == nil {
		return c, unavailable("The cache service")
	}
	return c, nil
}

// cacheInvalidateRequest is the body of the invalidate operation. The members are
// pointers so that an absent one takes its default and a null is told from it.
type cacheInvalidateRequest struct {
	Path  *string `json:"path"`
	Scope *string `json:"scope"`
}

// InvalidateRepositoryCache implements POST /api/v1/repositories/{repoKey}/cache/invalidate
// (R-OPS-021). manage on the repository, or the administrator role, was decided by
// the shared step.
func (s *Server) InvalidateRepositoryCache(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	svc, err := s.cacheServices()
	var in cacheInvalidateRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	var st repository.Stored
	if err == nil {
		st, err = svc.Repositories.Get(ctx, repoKey)
	}
	var n int64
	if err == nil {
		var path, scope string
		if in.Path != nil {
			path = *in.Path
		}
		if in.Scope != nil {
			scope = *in.Scope
		}
		n, err = svc.Invalidations.Invalidate(ctx, s.repositoryCaller(r), st.Repository, path, scope)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]int64{"invalidated": n})
}

// cacheEntryRep is the representation of a cache entry.
type cacheEntryRep struct {
	Path           string     `json:"path"`
	Variant        string     `json:"variant"`
	Kind           string     `json:"kind"`
	UpstreamURL    string     `json:"upstreamUrl"`
	FetchedAt      time.Time  `json:"fetchedAt"`
	ValidatedAt    time.Time  `json:"validatedAt"`
	ExpiresAt      *time.Time `json:"expiresAt"`
	UpstreamGoneAt *time.Time `json:"upstreamGoneAt"`
	LastUsedAt     time.Time  `json:"lastUsedAt"`
	// Malware is the member of an artifact's verdict (R-MAL-022); absent for a metadata entry and while the scanning is off.
	Malware *edge.MalwareView `json:"malware,omitempty"`
}

func toCacheEntryRep(e invalidation.Entry) cacheEntryRep {
	return cacheEntryRep{
		Path: e.Path, Variant: e.Variant, Kind: e.Kind, UpstreamURL: e.UpstreamURL,
		FetchedAt: e.FetchedAt, ValidatedAt: e.ValidatedAt, ExpiresAt: e.ExpiresAt,
		UpstreamGoneAt: e.UpstreamGoneAt, LastUsedAt: e.LastUsedAt,
	}
}

func cacheEntriesSpec() ListSpec { return ListSpec{Filters: []string{"pathPrefix", "kind"}} }

// requireCacheReader decides who may list the entries of a repository: a holder of
// repositories:read-config, whom the exposure ceiling of the request's endpoint
// binds like everyone, or a caller with manage on the repository. A caller with
// neither is answered by the decision on manage: 403, or 404 where the repository
// is hidden from them (R-AUTHZ-016).
func (s *Server) requireCacheReader(ctx context.Context, svc CacheServices, key qname.Repo) error {
	ctx, acc, err := requestHolder(ctx, svc.Authz, key)
	if err != nil {
		return err
	}
	if acc == nil {
		return errNoDecisionPoint()
	}
	cfg, err := s.holds(ctx, capabilityReadConfig)
	if err != nil {
		return err
	}
	if cfg {
		if len(acc.Exposed([]qname.Repo{key})) == 0 {
			return authz.NotFound()
		}
		return nil
	}
	return acc.Decide(ctx, authz.Coordinate{Repository: key, Kind: authz.KindWrite, Actions: []authz.Action{authz.Manage}}).Err()
}

// ListCacheEntries implements GET /api/v1/repositories/{repoKey}/cache/entries
// (R-REPO-032).
func (s *Server) ListCacheEntries(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, _ gen.ListCacheEntriesParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	svc, err := s.cacheServices()
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, cacheEntriesSpec(), s.o.API.Paging)
	}
	var f invalidation.EntryFilter
	if err == nil {
		f, err = cacheEntryFilter(lq)
	}
	if err == nil {
		err = s.requireCacheReader(ctx, svc, repoKey)
	}
	var st repository.Stored
	if err == nil {
		st, err = svc.Repositories.Get(ctx, repoKey)
	}
	if err == nil && st.Repository.Class != repository.Remote {
		err = errs.E(errs.Unprocessable, errs.CodeNotApplicable, "Only a remote repository has cache entries; "+strconv.Quote(repoKey.String())+" is a "+string(st.Repository.Class)+" repository.")
	}
	var id int64
	if err == nil {
		id, err = strconv.ParseInt(st.Repository.ID, 10, 64)
	}
	var rows []invalidation.Entry
	if err == nil {
		rows, err = svc.Invalidations.Entries(ctx, id, f)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listCacheEntries"))
		return
	}
	page := NewPage(lq, rows, func(e invalidation.Entry) []string { return []string{e.Path, e.Variant} })
	out := MapPage(page, toCacheEntryRep)
	if err := s.addCacheMalware(ctx, repoKey, page.Items, out.Items); err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listCacheEntries"))
		return
	}
	WritePage(w, r, out)
}

// addCacheMalware adds the member malware to the artifact entries of a page (R-MAL-022): the cache view is gated as the remote
// is (R-MAL-018), so an entry shows the verdict its download meets.
func (s *Server) addCacheMalware(ctx context.Context, key qname.Repo, rows []invalidation.Entry, out []cacheEntryRep) error {
	var hexes []string
	for _, e := range rows {
		if e.Kind == invalidation.EntryKindArtifact {
			hexes = append(hexes, hex.EncodeToString(e.SHA256[:]))
		}
	}
	verdicts, err := s.malwareVerdicts(ctx, hexes)
	if err != nil || verdicts == nil {
		return err
	}
	mc, err := s.malwareContexts(ctx)
	if err != nil {
		return err
	}
	for i, e := range rows {
		if e.Kind == invalidation.EntryKindArtifact {
			if out[i].Malware, err = mc.describe(key, e.Path, verdicts[blob.Digest(e.SHA256)], false); err != nil {
				return err
			}
		}
	}
	return nil
}

// cacheEntryFilter reads the filters and the cursor of the entry list.
func cacheEntryFilter(lq ListQuery) (invalidation.EntryFilter, error) {
	f := invalidation.EntryFilter{Prefix: lq.First("pathPrefix"), Limit: lq.FetchLimit()}
	if err := invalidation.CheckPrefix(f.Prefix); err != nil {
		return f, refusedParam(errs.InvalidValue("pathPrefix", errs.ReasonPath, "must be a path prefix of whole segments, without a leading or trailing slash"))
	}
	switch k := lq.First("kind"); k {
	case "", invalidation.EntryKindMetadata:
		f.Kinds = []string{invalidation.EntryKindMetadata}
	case invalidation.EntryKindArtifact:
		f.Kinds = []string{invalidation.EntryKindArtifact}
	default:
		return f, refusedParam(errs.NotOneOf("kind", invalidation.EntryKindMetadata, invalidation.EntryKindArtifact))
	}
	if lq.After != nil {
		if len(lq.After) != 2 {
			return f, invalidCursor()
		}
		f.After = &invalidation.EntryKey{Path: lq.After[0], Variant: lq.After[1]}
	}
	return f, nil
}

// DeleteRepositoryCache implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/cache (R-REPO-045, Q-REPO-505): it
// queues the job remote-cache-delete, which removes every cached file of a disabled remote repository in batches, and answers 202
// with it. A repository that is not remote answers 422 not_applicable, one that serves 409 repository_enabled, and a deletion that
// waits or runs 409 cache_delete_running naming its job. delete on the repository, or the administrator role, was decided by the
// shared step. The request and what the cache held are recorded as repository.cache_deleted in the transaction of the job.
func (s *Server) DeleteRepositoryCache(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKeyText gen.RepoKey, _ gen.DeleteRepositoryCacheParams) {
	key := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	var repo repository.Repository
	var err error
	if s.idem == nil || s.o.Repositories.Reader == nil || s.o.API.Queue == nil {
		err = unavailable("The cache deletion")
	} else {
		repo, err = s.o.Repositories.Reader.ByName(ctx, key)
	}
	if err == nil {
		err = cacheDeleteRefusal(repo)
	}
	var body []byte
	if err == nil {
		body, err = readOptionalBody(w, r, s.bodyLimit())
	}
	if err == nil {
		err = s.idem.Do(w, r, body, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			return s.enqueueCacheDelete(ctx, r, tx, repo)
		}})
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.deleteRepositoryCache"))
	}
}

// cacheDeleteRefusal answers why the cache of repo is not deleted: only a remote repository has a cache, and only one that is disabled
// loses it, since a remote that serves would fetch the files again for the next client (Q-REPO-505).
func cacheDeleteRefusal(repo repository.Repository) error {
	switch {
	case repo.Class != repository.Remote:
		return errs.E(errs.Unprocessable, errs.CodeNotApplicable, "The "+string(repo.Class)+" repository "+repo.Name.String()+
			" has no cache; only a remote repository caches.")
	case !repo.Disabled:
		return errs.E(errs.Conflict, errs.CodeRepositoryEnabled, "The remote repository "+repo.Name.String()+
			" serves, so its cache is not deleted: a client would fetch the files again. Disable it, or switch the registry off, first.")
	}
	return nil
}

// enqueueCacheDelete enqueues the job first, so that a deletion that waits or runs answers 409 before anything is written, then
// records the request with what the cache holds.
func (s *Server) enqueueCacheDelete(ctx context.Context, r *http.Request, tx meta.Tx, repo repository.Repository) (Outcome, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return Outcome{}, errors.New("the cache deletion needs a transaction of internal/meta/postgres")
	}
	actor := ActorFrom(httpcaller.PrincipalFrom(ctx))
	res, err := s.o.API.Queue.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: remotecache.DeleteKind, DedupKey: remotecache.DeleteKey(repo.NumericID()),
		Args:       remotecache.DeleteArgs{RepoID: repo.NumericID(), Key: repo.Name.String(), Actor: actor},
		TargetKind: "repository", TargetKey: repo.Name.String(), CreatedBy: callerID(ctx),
	})
	if err != nil {
		return Outcome{}, err
	}
	ref := jobReference(res.Job.ID, res.Job.Kind, res.Job.State)
	if !res.Created {
		return Outcome{}, errs.E(errs.Conflict, errs.CodeCacheDeleteRunning,
			"A deletion of the cache of "+strconv.Quote(repo.Name.String())+" was queued or running when this one was asked for: job "+res.Job.ID+".", errs.WithExtension("job", ref))
	}
	held, err := q.New(ptx).RemoteCacheStored(ctx, repo.NumericID())
	if err != nil {
		return Outcome{}, err
	}
	details, err := json.Marshal(map[string]any{"files": held.Files, "bytes": held.LogicalBytes, "job": res.Job.ID})
	if err != nil {
		return Outcome{}, err
	}
	if err := s.recorder().RecordTx(ctx, tx, audit.Event{
		Type: audit.EventRepositoryCacheDeleted, Actor: actor, Outcome: audit.Success, Source: auditSource(r),
		Subject:    audit.Subject{Kind: "repository", ID: repo.ID, Name: repo.Name.String()},
		Repository: repo.Name.String(), Project: repo.Name.Project, Details: details,
	}); err != nil {
		return Outcome{}, err
	}
	return Outcome{
		Status: http.StatusAccepted,
		Header: map[string]string{"Location": jobLocation(r, res.Job.ID)},
		Body:   gen.JobReferenceEnvelope{Job: ref},
	}, nil
}
