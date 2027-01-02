package v1

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The batch operations on the repositories of a project (R-REPO-014, R-API-023). Each entry is the single call's write in the
// domain service (internal/repository/batch.go); this file reads the bodies, the per-entry ifMatch and the confirmations, and
// renders the answers. The operations declare the single calls' permissions on the path's project, so every entry passes the
// authorization of its single call, and the writes run in the transaction of an Idempotency-Key as the single create does.

// batchCreateBody is the body of batch-create, read strictly; the documents are read one by one like the body of a create.
type batchCreateBody struct {
	Repositories     []json.RawMessage `json:"repositories"`
	ConfirmShadowing map[string]string `json:"confirmShadowing"`
	TermsAccepted    map[string]string `json:"termsAccepted"`
}

// batchUpdateBody is the body of batch-update.
type batchUpdateBody struct {
	Updates []struct {
		Key     string          `json:"key"`
		IfMatch *string         `json:"ifMatch"`
		Patch   json.RawMessage `json:"patch"`
	} `json:"updates"`
	ConfirmShadowing map[string]string `json:"confirmShadowing"`
	TermsAccepted    map[string]string `json:"termsAccepted"`
}

// batchDeleteBody is the body of batch-delete.
type batchDeleteBody struct {
	Keys             []string          `json:"keys"`
	Detach           bool              `json:"detach"`
	ConfirmShadowing map[string]string `json:"confirmShadowing"`
}

// batchStored is the answer of batch-create and batch-update.
type batchStored struct {
	Repositories []repositoryRep `json:"repositories"`
}

// batchRead is the answer of batch-get: each read is the full document or the consumer view, as GetRepository answers it.
type batchRead struct {
	Repositories   map[string]any   `json:"repositories"`
	ConfigVersions map[string]int64 `json:"configVersions"`
	Missing        []string         `json:"missing"`
}

// batchDeleted is the answer of batch-delete.
type batchDeleted struct {
	Results []batchDeleteResult `json:"results"`
}

type batchDeleteResult struct {
	Key     string            `json:"key"`
	Status  int               `json:"status"`
	Job     *gen.JobReference `json:"job,omitempty"`
	Problem *errs.Problem     `json:"problem,omitempty"`
}

// readBatch reads the body of a batch operation strictly into dst, bounded by api.max_configuration_body_bytes as a whole.
func (s *Server) readBatch(w http.ResponseWriter, r *http.Request, dst any) ([]byte, error) {
	raw, err := readBatchBody(w, r, int64(s.o.API.Config.MaxConfigurationBodyBytes))
	if err != nil {
		return nil, err
	}
	return raw, StrictUnmarshal(raw, dst)
}

// readBatchBody is [ReadBody] for a batch. Neither bound of the body, its bytes or its values, follows repositories.batch_limit, so the 413
// of either names the bound and says that fewer entries help.
func readBatchBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	raw, err := ReadBody(w, r, MediaJSON, limit)
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeTooLarge {
		return raw, err
	}
	bound := strings.TrimSuffix(e.Detail, ".")
	if errors.As(err, new(*http.MaxBytesError)) {
		bound = "The request body is larger than " + errs.SizeText(limit) + " (api.max_configuration_body_bytes)"
	}
	return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, bound+", the most of one batch, whatever number of entries repositories.batch_limit allows. "+
		"Nothing was done; send fewer entries in one request.")
}

// BatchCreateRepositories implements POST /api/v1/projects/{projectKey}/repositories/batch-create (R-REPO-014).
func (s *Server) BatchCreateRepositories(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.BatchCreateRepositoriesParams) {
	svc, err := s.repositoryService()
	if err == nil && s.idem == nil {
		err = unavailable("The repository service")
	}
	var in batchCreateBody
	var raw []byte
	if err == nil {
		raw, err = s.readBatch(w, r, &in)
	}
	if err == nil {
		err = svc.CheckBatchSize("repositories", len(in.Repositories))
	}
	var cfg bool
	if err == nil {
		cfg, err = s.readsConfig(r.Context(), projectKey)
	}
	var caller repository.Caller
	if err == nil {
		caller, err = s.writeCaller(r)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	entries := make([]repository.BatchCreate, len(in.Repositories))
	for i, doc := range in.Repositories {
		entries[i].Body, entries[i].Err = batchDocument(doc, projectKey)
	}
	s.batchWrite(w, r, svc, caller, raw, http.StatusCreated, repository.HoldBatchCreate(entries), func(ctx context.Context, tx meta.Tx, c repository.Caller) ([]repository.Stored, error) {
		return svc.BatchCreateTx(ctx, tx, c, projectKey, entries, repository.BatchConfirm{Shadowing: in.ConfirmShadowing, Terms: in.TermsAccepted})
	}, cfg)
}

// batchDocument reads one document of batch-create as documentBody reads the body of a create: the read-only members dropped,
// project compared with the path, no unknown member.
func batchDocument(raw json.RawMessage, project string) ([]byte, error) {
	doc, err := stripReadOnly(raw)
	var named *string
	if err == nil {
		doc, named, err = takeProject(doc)
	}
	if err == nil {
		err = sameProject(named, project)
	}
	if err == nil {
		err = StrictUnmarshal(doc, &repository.Document{})
	}
	return doc, err
}

// BatchUpdateRepositories implements POST /api/v1/projects/{projectKey}/repositories/batch-update (R-REPO-014).
func (s *Server) BatchUpdateRepositories(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.BatchUpdateRepositoriesParams) {
	svc, err := s.repositoryService()
	if err == nil && s.idem == nil {
		err = unavailable("The repository service")
	}
	var in batchUpdateBody
	var raw []byte
	if err == nil {
		raw, err = s.readBatch(w, r, &in)
	}
	if err == nil {
		err = svc.CheckBatchSize("updates", len(in.Updates))
	}
	var cfg bool
	if err == nil {
		cfg, err = s.readsConfig(r.Context(), projectKey)
	}
	var caller repository.Caller
	if err == nil {
		caller, err = s.writeCaller(r)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	updates := make([]repository.BatchUpdate, len(in.Updates))
	for i, u := range in.Updates {
		updates[i].Key = u.Key
		var patch []byte
		if updates[i].Pre, updates[i].Err = batchIfMatch(u.IfMatch); updates[i].Err == nil {
			patch, updates[i].Err = batchPatch(u.Patch, projectKey)
		}
		updates[i].Apply = MergePatcher(patch)
	}
	s.batchWrite(w, r, svc, caller, raw, http.StatusOK, nil, func(ctx context.Context, tx meta.Tx, c repository.Caller) ([]repository.Stored, error) {
		return svc.BatchUpdateTx(ctx, tx, c, projectKey, updates, repository.BatchConfirm{Shadowing: in.ConfirmShadowing, Terms: in.TermsAccepted})
	}, cfg)
}

// batchIfMatch reads the ifMatch of an entry of batch-update (Q-API-543): absent is the zero precondition, which the service
// answers 428; * overwrites; digits are the config_version; a quoted entity tag is read as the If-Match header of PATCH reads it,
// the suffix of a read's tag included. Anything else is 422 at /ifMatch.
func batchIfMatch(v *string) (repository.Precondition, error) {
	if v == nil {
		return repository.Precondition{}, nil
	}
	tag := strings.TrimSpace(*v)
	if tag == "*" {
		return repository.MatchAny(), nil
	}
	if n, err := strconv.ParseInt(tag, 10, 64); err == nil && n >= 1 {
		return repository.MatchVersion(n), nil
	}
	if len(tag) >= 2 && tag[0] == '"' && tag[len(tag)-1] == '"' && !strings.ContainsAny(tag[1:len(tag)-1], `",`) {
		return repositoryPrecondition(Precondition{Present: true, Tag: tag}), nil
	}
	return repository.Precondition{}, errs.E(errs.Invalid, errs.CodeValidation, "ifMatch is a config_version, an entity tag or *.",
		errs.WithFields(errs.InvalidValue("/ifMatch", errs.ReasonSyntax, "a config_version, an entity tag or *")))
}

// batchPatch reads the merge patch of an entry of batch-update as patchBody reads the body of PATCH: an object whose members the
// document knows, the read-only ones ignored, project compared with the path. Its pointers are the entry's (/patch/...).
func batchPatch(raw json.RawMessage, project string) ([]byte, error) {
	doc, err := stripReadOnly(raw)
	var named *string
	if err == nil {
		doc, named, err = takeProject(doc)
	}
	if err == nil {
		var probe any
		if json.Unmarshal(doc, &probe) == nil {
			if p, ok := unknownMember(probe, reflect.TypeFor[repository.Document](), ""); ok {
				err = malformed(p, errs.ReasonUnknownMember, "the member is not part of the resource", nil)
			}
		}
	}
	if err == nil {
		err = sameProject(named, project)
	}
	if err != nil {
		return nil, underPatch(err)
	}
	return doc, nil
}

// underPatch moves the pointers of a refusal of an entry's patch below /patch.
func underPatch(err error) error {
	e, ok := errs.As(err)
	if !ok {
		return err
	}
	cp := *e
	cp.Fields = make([]errs.FieldError, len(e.Fields))
	for i, f := range e.Fields {
		f.Pointer = "/patch" + f.Pointer
		cp.Fields[i] = f
	}
	return &cp
}

// batchWrite runs an all-or-nothing batch write in the transaction of the request's Idempotency-Key, again while the shadowing
// check asks the remote members first (R-REPO-048), and answers status with the stored documents in request order. hold is the
// wait for what the write creates, nil for one that creates nothing.
func (s *Server) batchWrite(w http.ResponseWriter, r *http.Request, svc *repository.Service, caller repository.Caller, raw []byte, status int,
	hold repository.Hold, write func(context.Context, meta.Tx, repository.Caller) ([]repository.Stored, error), cfg bool,
) {
	err := svc.WithShadowing(r.Context(), caller, func(caller repository.Caller) error {
		return s.idem.Do(w, r, raw, IdempotentOp{Hold: hold, Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			stored, err := write(ctx, tx, caller)
			if err != nil {
				return Outcome{}, err
			}
			// Pictures are written by requests of their own, so what stands outside this transaction is the present one.
			icons := s.iconsAfterWrite(ctx, stored...)
			out := batchStored{Repositories: make([]repositoryRep, len(stored))}
			bases := s.uncommittedBases(ctx)
			for i, st := range stored {
				rep := toRep(bases, s.listedBastions(st), icons[st.Repository.ID], cfg, true)
				rep.TermsConfirmation = termsConfirmation(st, cfg, internalCaller(ctx))
				// The writes have not committed: the markers are read in their transaction (R-TFP-013).
				if rep.ManagedBy, err = markerInTx(ctx, tx, managed.Repository(st.Repository.ID)); err != nil {
					return Outcome{}, err
				}
				out.Repositories[i] = rep
			}
			return Outcome{Status: status, Body: out}, nil
		}})
	})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// BatchGetRepositories implements POST /api/v1/projects/{projectKey}/repositories/batch-get (R-REPO-014): each key as
// GetRepository answers it, a key the caller may not see under missing like one without a repository (R-AUTHZ-016).
func (s *Server) BatchGetRepositories(w http.ResponseWriter, r *http.Request, projectKey string) {
	ctx := r.Context()
	svc, err := s.repositoryService()
	if err == nil {
		err = s.anonymousGate(ctx)
	}
	var in struct {
		Keys []string `json:"keys"`
	}
	if err == nil {
		_, err = s.readBatch(w, r, &in)
	}
	if err == nil {
		err = svc.CheckBatchSize("keys", len(in.Keys))
	}
	names := make([]qname.Repo, len(in.Keys))
	for i, k := range in.Keys {
		names[i] = qname.Repo{Project: projectKey, Key: k}
	}
	var visible []qname.Repo
	var cfg bool
	if err == nil {
		var acc *edge.Access
		ctx, acc, err = requestHolder(ctx, s.o.Repositories.Authz, names...)
		if err == nil {
			cfg, err = s.readsConfig(ctx, projectKey)
		}
		if err == nil {
			// Authorization first, then the lookup, as GetRepository decides (R-AUTHZ-016); the ceiling binds a configuration
			// reader too (R-EP-013).
			visible, err = s.visibleKeys(ctx, acc, names, cfg)
		}
	}
	var found map[string]repository.Stored
	if err == nil {
		found, err = svc.BatchGet(ctx, projectKey, bareKeys(visible))
	}
	var icons map[string]string
	if err == nil {
		icons, err = s.repositoryIcons(ctx, slices.Collect(maps.Values(found))...)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := batchRead{Repositories: map[string]any{}, ConfigVersions: map[string]int64{}, Missing: []string{}}
	bases := s.addressBases(ctx)
	for _, k := range in.Keys {
		st, ok := found[k]
		if _, done := out.Repositories[k]; done {
			continue
		}
		switch {
		case !ok, !cfg && st.Repository.Lifecycle != repository.Active:
			if !contains(out.Missing, k) {
				out.Missing = append(out.Missing, k)
			}
			continue
		case cfg:
			rep := toRep(bases, s.listedBastions(st), icons[st.Repository.ID], true, false)
			rep.TermsConfirmation = termsConfirmation(st, true, internalCaller(ctx))
			out.Repositories[k] = rep
		default:
			out.Repositories[k] = consumerViewRep{
				ConsumerView: consumerRep(bases, s.listedBastions(st)), AvatarURL: repositoryAvatarURL(st.Repository.Name, icons[st.Repository.ID]),
			}
		}
		out.ConfigVersions[k] = st.Repository.Version
	}
	writeJSON(w, r, http.StatusOK, out)
}

func bareKeys(names []qname.Repo) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = n.Key
	}
	return out
}

// BatchDeleteRepositories implements POST /api/v1/projects/{projectKey}/repositories/batch-delete (R-REPO-014): best effort per
// key in request order, 202 with one result per key (Q-REPO-576).
func (s *Server) BatchDeleteRepositories(w http.ResponseWriter, r *http.Request, projectKey string, _ gen.BatchDeleteRepositoriesParams) {
	svc, err := s.repositoryService()
	if err == nil && s.idem == nil {
		err = unavailable("The repository service")
	}
	var in batchDeleteBody
	var raw []byte
	if err == nil {
		raw, err = s.readBatch(w, r, &in)
	}
	if err == nil {
		err = svc.CheckBatchSize("keys", len(in.Keys))
	}
	var caller repository.Caller
	if err == nil {
		caller, err = s.deleteCaller(r)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	var deleted []repository.BatchDeleted // of the run that answers; none where a stored answer does
	err = svc.WithShadowing(r.Context(), caller, func(caller repository.Caller) error {
		return s.idem.Do(w, r, raw, IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			res, err := svc.BatchDeleteTx(ctx, tx, caller, projectKey, in.Keys, in.Detach, in.ConfirmShadowing)
			if err != nil {
				return Outcome{}, err
			}
			deleted = res
			out := batchDeleted{Results: make([]batchDeleteResult, len(res))}
			for i, d := range res {
				out.Results[i] = batchDeleteOutcome(r, d)
			}
			return Outcome{Status: http.StatusAccepted, Body: out}, nil
		}})
	})
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	for _, d := range deleted {
		if d.Err != nil {
			caller.RecordRefused(r.Context(), d.Err)
		}
	}
}

// batchDeleteOutcome is the result of one key: the job of a deletion that runs (202), a virtual repository gone at once (204), or
// the refusal as the single delete would answer it, with the forward texts of the request (R-BAS-114).
func batchDeleteOutcome(r *http.Request, d repository.BatchDeleted) batchDeleteResult {
	switch {
	case d.Err != nil:
		p, _ := errs.ProblemFor(r, d.Err, "")
		return batchDeleteResult{Key: d.Key, Status: p.Status, Problem: &p}
	case d.Result.Done:
		return batchDeleteResult{Key: d.Key, Status: http.StatusNoContent}
	}
	job := jobReference(d.Result.JobID, repository.DeleteJobKind, d.Result.JobState)
	return batchDeleteResult{Key: d.Key, Status: http.StatusAccepted, Job: &job}
}
