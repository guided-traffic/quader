package v1

import (
	"encoding/hex"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
)

// The trash can (storage.md R-STOR-023), R-API-027. The listing, the restore and the permanent removal declare `authenticated`: the files
// service decides each deletion and entry on its path (`deploy` or `manage` to see it, `deploy` and `delete` to restore it, `delete` or
// `manage` to remove it for good). Emptying the whole trash can is a system administrator's.

// ListTrashOperations implements GET /api/v1/trash-can/operations.
func (s *Server) ListTrashOperations(w http.ResponseWriter, r *http.Request, _ gen.ListTrashOperationsParams) {
	out, err := s.listTrashOperations(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, out)
}

func (s *Server) listTrashOperations(r *http.Request) (Page[gen.TrashOperation], error) {
	svc, err := s.filesService()
	if err != nil {
		return Page[gen.TrashOperation]{}, err
	}
	lq, err := ParseList(r, ListSpec{Filters: []string{"operationId", "repository", "path", "purgeFailed"}}, s.o.API.Paging)
	if err != nil {
		return Page[gen.TrashOperation]{}, err
	}
	failed, err := triBool(lq, "purgeFailed")
	if err != nil {
		return Page[gen.TrashOperation]{}, err
	}
	c, err := s.filesCallerFor(r)
	if err != nil {
		return Page[gen.TrashOperation]{}, err
	}
	// Why a purge failed is the administrator's, who acts on it (Q-STOR-859).
	admin, err := s.holds(r.Context(), authz.RolePermission(authz.RoleAdmin))
	if err != nil {
		return Page[gen.TrashOperation]{}, err
	}
	in := items.TrashOperationsQuery{Limit: lq.Limit, PurgeFailed: boolOr(failed, false)}
	// One deletion by its id: the page of its files names it (Q-UI-2091).
	if op := lq.First("operationId"); op != "" {
		if _, err := uuid.Parse(op); err != nil {
			return Page[gen.TrashOperation]{}, unreadParam("operationId", errs.ReasonUUID, "is not a deletion's id")
		}
		in.Operation = op
	}
	if in.RepoID, in.Path, err = s.trashScope(r, svc, lq.First("repository"), lq.First("path"), ""); err != nil {
		return Page[gen.TrashOperation]{}, err
	}
	if lq.After != nil {
		if in.AfterAt, in.AfterID, err = trashOperationCursor(lq.After); err != nil {
			return Page[gen.TrashOperation]{}, err
		}
	}
	page, err := svc.TrashOperations(r.Context(), c, in)
	if err != nil {
		return Page[gen.TrashOperation]{}, err
	}
	out := Page[gen.TrashOperation]{Items: make([]gen.TrashOperation, 0, len(page.Items))}
	for _, op := range page.Items {
		if !admin {
			op.Failure = nil
		}
		out.Items = append(out.Items, trashOperationRep(op))
	}
	labels := make([]labelledFile, len(page.Items))
	for i, op := range page.Items {
		labels[i] = labelledFile{repo: op.Repo.Name, path: op.Path, to: &out.Items[i].Label}
	}
	s.labelFiles(r.Context(), c, labels)
	if n := page.Next; n != nil { // the last deletion read, shown or not; the edge seals it (Q-API-2110)
		cur := lq.EncodeCursor([]string{strconv.FormatInt(n.TrashedAt.UnixMicro(), 10), n.ID})
		out.NextCursor = &cur
	}
	return out, nil
}

// trashOperationCursor is the time and the id a cursor's values name: the deletion's time in microseconds, which is PostgreSQL's
// resolution, and its uuid.
func trashOperationCursor(after []string) (time.Time, string, error) {
	if len(after) != 2 {
		return time.Time{}, "", invalidCursor()
	}
	us, err := strconv.ParseInt(after[0], 10, 64)
	if err != nil {
		return time.Time{}, "", invalidCursor()
	}
	if _, err := uuid.Parse(after[1]); err != nil {
		return time.Time{}, "", invalidCursor()
	}
	return time.UnixMicro(us).UTC(), after[1], nil
}

// trashScope reads the repository and the path a trash request narrows to: a path needs its repository, and a repository the caller
// cannot see is the 404 of a missing one. at is what a refusal's pointer puts before the name: "" for query parameters, "/source/" for
// the body's member source.
func (s *Server) trashScope(r *http.Request, svc *files.Service, repo, path, at string) (int64, string, error) {
	if repo == "" {
		if path != "" {
			return 0, "", errs.RefusedField(errs.InvalidValue(at+"path", errs.ReasonNeedsOther, "A path needs its repository."))
		}
		return 0, "", nil
	}
	name, err := copyRepoName(at+"repository", repo)
	if err != nil {
		return 0, "", err
	}
	if path != "" {
		if path, err = CheckItemPath(path, PathOptions{}); err != nil {
			return 0, "", err
		}
	}
	c, err := s.filesCallerFor(r, name)
	if err != nil {
		return 0, "", err
	}
	id, err := svc.TrashRepo(r.Context(), c, name)
	return id, path, err
}

func trashOperationRep(op items.TrashOperation) gen.TrashOperation {
	id, _ := uuid.Parse(op.ID)
	var failure *gen.TrashPurgeFailure
	if f := op.Failure; f != nil {
		failure = &gen.TrashPurgeFailure{Failures: f.Failures, FailedAt: f.FailedAt.UTC(), RetryAt: f.RetryAt.UTC(), Code: f.Code, Reason: f.Reason}
	}
	return gen.TrashOperation{
		Id: id, Repository: op.Repo.Name.String(), Format: op.Repo.Format, Path: op.Path, Cause: gen.TrashOperationCause(op.Cause), Package: optString(op.Package),
		Version: optString(op.Version), Items: op.Items, Bytes: op.Bytes, TrashedAt: op.TrashedAt.UTC(), TrashedBy: optString(op.TrashedBy),
		ExpiresAt: op.ExpiresAt.UTC(), RevisedAt: optTime(op.RevisedAt), CommittedAt: optTime(op.CommittedAt), PurgeFailure: failure,
	}
}

// ListTrashItems implements GET /api/v1/trash-can/items.
func (s *Server) ListTrashItems(w http.ResponseWriter, r *http.Request, _ gen.ListTrashItemsParams) {
	out, err := s.listTrashItems(r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WritePage(w, r, out)
}

func (s *Server) listTrashItems(r *http.Request) (Page[gen.TrashEntry], error) {
	svc, err := s.filesService()
	if err != nil {
		return Page[gen.TrashEntry]{}, err
	}
	lq, err := ParseList(r, ListSpec{Filters: []string{"operationId", "repository", "path"}}, s.o.API.Paging)
	if err != nil {
		return Page[gen.TrashEntry]{}, err
	}
	c, err := s.filesCallerFor(r)
	if err != nil {
		return Page[gen.TrashEntry]{}, err
	}
	in := items.TrashEntriesQuery{Limit: lq.Limit}
	if op := lq.First("operationId"); op != "" {
		if _, err := uuid.Parse(op); err != nil {
			return Page[gen.TrashEntry]{}, unreadParam("operationId", errs.ReasonUUID, "is not a deletion's id")
		}
		in.Operation = op
	}
	if in.RepoID, in.Path, err = s.trashScope(r, svc, lq.First("repository"), lq.First("path"), ""); err != nil {
		return Page[gen.TrashEntry]{}, err
	}
	if lq.After != nil {
		id, err := strconv.ParseInt(firstOf(lq.After), 10, 64)
		if err != nil || id <= 0 || len(lq.After) != 1 {
			return Page[gen.TrashEntry]{}, invalidCursor()
		}
		in.AfterID = id
	}
	page, err := svc.TrashEntries(r.Context(), c, in)
	if err != nil {
		return Page[gen.TrashEntry]{}, err
	}
	out := Page[gen.TrashEntry]{Items: make([]gen.TrashEntry, 0, len(page.Items))}
	for _, e := range page.Items {
		op, _ := uuid.Parse(e.Operation)
		out.Items = append(out.Items, gen.TrashEntry{
			Id: e.ID, Repository: e.Repo.String(), Path: e.Path, Kind: gen.TrashEntryKind(e.Kind), Size: e.Size, Sha256: hex.EncodeToString(e.SHA256),
			TrashedAt: e.TrashedAt.UTC(), TrashedBy: optString(e.TrashedBy), OperationId: op, ExpiresAt: e.ExpiresAt.UTC(),
			RevisedAt: optTime(e.RevisedAt), CommittedAt: optTime(e.CommittedAt),
		})
	}
	labels := make([]labelledFile, len(page.Items))
	for i, e := range page.Items {
		labels[i] = labelledFile{repo: e.Repo, path: e.Path, to: &out.Items[i].Label}
	}
	s.labelFiles(r.Context(), c, labels)
	if page.Next != 0 { // the last entry read, shown or not; the edge seals it (Q-API-2110)
		cur := lq.EncodeCursor([]string{strconv.FormatInt(page.Next, 10)})
		out.NextCursor = &cur
	}
	return out, nil
}

// RestoreTrash implements POST /api/v1/trash-can/restorations.
func (s *Server) RestoreTrash(w http.ResponseWriter, r *http.Request) {
	var in gen.TrashRestoreInput
	if err := DecodeJSON(w, r, &in, s.bodyLimit()); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out, err := s.restoreTrash(r, in)
	switch {
	case err != nil:
		httpserver.Problem(w, r, err)
	case out.Job.JobID != "":
		edge.WriteJob(w, r, out.Job.JobID, items.TrashJobKind, out.Job.JobState)
	default:
		res := gen.TrashRestoreResult{Restored: out.Result.Restored, Skipped: out.Result.Skipped, Messages: []gen.RestoreMessage{}}
		for _, m := range out.Result.Messages {
			res.Messages = append(res.Messages, gen.RestoreMessage{Level: gen.RestoreMessageLevel(m.Level), Path: m.Path, Code: m.Code, Text: m.Text})
		}
		res.InFront = inFrontReps(out.Result.InFront)
		writeJSON(w, r, http.StatusOK, res)
	}
}

func (s *Server) restoreTrash(r *http.Request, in gen.TrashRestoreInput) (files.TrashOutcome, error) {
	svc, err := s.filesService()
	if err != nil {
		return files.TrashOutcome{}, err
	}
	c, err := s.filesCallerFor(r)
	if err != nil {
		return files.TrashOutcome{}, err
	}
	var op string
	if in.OperationId != nil {
		op = in.OperationId.String()
	}
	var ids []int64
	if in.Ids != nil {
		ids = *in.Ids
	}
	var repo, path string
	if in.Source != nil {
		repo, path = in.Source.Repository, in.Source.Path
	}
	sel, err := s.trashSelection(r, svc, op, ids, repo, path, "/", "/source/")
	if err != nil {
		return files.TrashOutcome{}, err
	}
	return svc.RestoreTrash(r.Context(), c, files.TrashRestoreRequest{Selection: sel, Overwrite: boolOr(in.Overwrite, false)})
}

// trashSelection reads what a restore or a permanent removal names: exactly one of a deletion, entry ids, or a repository with a path.
// at and source are what a refusal's pointer puts before the names of the selection and of the repository and the path.
func (s *Server) trashSelection(r *http.Request, svc *files.Service, op string, ids []int64, repo, path, at, source string) (items.TrashSelection, error) {
	n := 0
	for _, set := range []bool{op != "", ids != nil, repo != "" || path != ""} {
		if set {
			n++
		}
	}
	if n != 1 {
		return items.TrashSelection{}, errs.RefusedField(errs.InvalidValue(at+"operationId", errs.ReasonExactlyOne, "Name exactly one of operationId, ids, or a repository and a path."))
	}
	switch {
	case op != "":
		return items.TrashSelection{Operation: op}, nil
	case ids != nil:
		if len(ids) == 0 || len(ids) > maxTrashIDs {
			return items.TrashSelection{}, errs.RefusedField(errs.Between(at+"ids", 1, maxTrashIDs, errs.UnitEntries).Saying("Name between 1 and 10000 entry ids."))
		}
		return items.TrashSelection{IDs: ids}, nil
	}
	if path == "" {
		return items.TrashSelection{}, errs.RefusedField(errs.Required(source+"path", "A repository and a path are named together."))
	}
	id, path, err := s.trashScope(r, svc, repo, path, source)
	if err != nil {
		return items.TrashSelection{}, err
	}
	return items.TrashSelection{RepoID: id, Path: path}, nil
}

// maxTrashIDs bounds the entry ids of one request.
const maxTrashIDs = 10000

// DeleteTrashItems implements DELETE /api/v1/trash-can/items.
func (s *Server) DeleteTrashItems(w http.ResponseWriter, r *http.Request, p gen.DeleteTrashItemsParams) {
	if err := s.deleteTrashItems(r, p); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteTrashItems(r *http.Request, p gen.DeleteTrashItemsParams) error {
	svc, err := s.filesService()
	if err != nil {
		return err
	}
	c, err := s.filesCallerFor(r)
	if err != nil {
		return err
	}
	var op string
	if p.OperationId != nil {
		op = p.OperationId.String()
	}
	var ids []int64
	if p.Ids != nil {
		ids = *p.Ids
	}
	sel, err := s.trashSelection(r, svc, op, ids, derefString(p.Repository), derefString(p.Path), "", "")
	if err != nil {
		return err
	}
	_, err = svc.PurgeTrash(r.Context(), c, sel)
	return err
}

// PurgeTrash implements POST /api/v1/trash-can/purge: the route admits a system administrator only.
func (s *Server) PurgeTrash(w http.ResponseWriter, r *http.Request) {
	svc, err := s.filesService()
	var job items.DeleteResult
	if err == nil {
		var c files.Caller
		if c, err = s.filesCallerFor(r); err == nil {
			job, err = svc.EmptyTrash(r.Context(), c)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	edge.WriteJob(w, r, job.JobID, items.TrashPurgeJobKind, job.JobState)
}

// GetTrashSettings implements GET /api/v1/trash-can/settings (Q-API-539): the trash member of the storage settings for every signed-in
// caller, so that a delete dialog says whether its deletion goes to the trash can and for how long. It answers no ETag: it is no
// document a caller writes back.
func (s *Server) GetTrashSettings(w http.ResponseWriter, r *http.Request) {
	store, err := s.storageSettingsStore()
	var st items.StorageSettings
	if err == nil {
		st, err = store.StorageSettings(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getTrashSettings"))
		return
	}
	writeJSON(w, r, http.StatusOK, gen.StorageTrashSettings{Enabled: st.Trash.Enabled, RetentionDays: st.Trash.RetentionDays})
}
