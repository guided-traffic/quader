package v1

import (
	"context"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// The items operations of R-API-025 (R-STOR-016 to R-STOR-018, R-STOR-015): the
// description of a file or folder, the listing of a folder, the download
// statistics and the deletion. The operations declare the repository action on the
// path (read, delete), which the shared step decides before the handler runs; the
// service decides again for the entries of a listing and the items of a subtree.
// The raw transfer under /files/ is internal/api/rawfiles.

// filesCaller builds the caller of a request for the files service: the holder of
// the index the request decides on, which the shared step of the operation began
// (edge.AccessFrom; R-AUTHZ-015) or, for a request that reaches the handler
// without it, a holder begun here with the repository key made known; the subject
// behind it, whose endpoint is the ceiling of every decision (R-EP-013); and the
// actor and source of the audit events.
func (s *Server) filesCaller(r *http.Request, repoKey qname.Repo) (files.Caller, error) {
	c, _, err := s.filesAccess(r, repoKey)
	return c, err
}

// filesAccess is filesCaller with the holder of the request, for an operation
// that asks it more than the files service does.
func (s *Server) filesAccess(r *http.Request, repoKey qname.Repo) (files.Caller, *edge.Access, error) {
	ctx := r.Context()
	if _, ok := edge.AccessFrom(ctx); !ok && s.o.FilesDecider == nil {
		return files.Caller{}, nil, unavailable("The files service")
	}
	acc, err := edge.Resolve(ctx, s.o.FilesDecider, edge.SubjectFrom(r), repoKey)
	if err != nil {
		return files.Caller{}, nil, err
	}
	return files.Caller{
		Access: acc, Subject: acc.Subject,
		Actor: edge.ActorFrom(httpcaller.PrincipalFrom(ctx)), Source: auditSource(r),
	}, acc, nil
}

// WriteDeleteResult answers a delete of the files service: 204, or 202 with the
// job to poll and its location.
func WriteDeleteResult(w http.ResponseWriter, r *http.Request, res items.DeleteResult) {
	if res.Done {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	edge.WriteJob(w, r, res.JobID, items.DeleteJobKind, res.JobState)
}

func (s *Server) filesService() (*files.Service, error) {
	if s.o.Files == nil {
		return nil, unavailable("The files service")
	}
	return s.o.Files, nil
}

// links builds the addresses of an answer: the API's own on the request's endpoint, a file's on the one that serves files. The context
// holds the caller's decisions (requestHolder), so an endpoint with exposure rules is named where it shows the repository.
func (s *Server) links(ctx context.Context) edge.Links {
	return edge.Links{Base: httpserver.InfoFrom(ctx).BaseURL, Files: s.addressBases(ctx).files}
}

// itemPath validates the path parameter of an items operation: an item path
// without a trailing slash, empty for the root (R-API-004).
func itemPath(p *string) (string, error) {
	if p == nil {
		return "", nil
	}
	return CheckItemPath(*p, PathOptions{AllowRoot: true})
}

// GetItem implements GET /api/v1/repositories/{repoKey}/items (R-STOR-016).
func (s *Server) GetItem(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.GetItemParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.filesService()
	var path string
	if err == nil {
		path, err = itemPath(params.Path)
	}
	var it items.Item
	var c files.Caller
	var acc *edge.Access
	if err == nil {
		if c, acc, err = s.filesAccess(r, repoKey); err == nil {
			it, err = svc.ItemInfo(r.Context(), c, repoKey, path)
		}
	}
	// The item as the answer names it (R-EP-018); what the answer reads of it asks for the repository that holds it.
	shown := it
	if err == nil {
		shown.Repository = c.Subject.Shown(repoKey, it.Repository)
	}
	view := s.describeItem(r.Context(), shown, s.links(edge.WithAccess(r.Context(), acc)))
	if err == nil && shown.Repository != repoKey {
		// The item of the member a read through the virtual repository is served from (R-STOR-016), named as the member list names it.
		from := repository.MemberRef(repoKey.Project, it.Repository)
		view.ResolvedFrom = &from
	}
	if err == nil && it.Kind == items.KindFile {
		view.Malware, err = s.malwareMember(r.Context(), it)
	}
	if err == nil {
		// The package and version of the file, as the file search names them (Q-API-573).
		var v items.HitVersion
		var found bool
		if v, found, err = svc.ItemVersion(r.Context(), it); found {
			p := filePackage(v)
			view.Package = &p
		}
	}
	if err == nil {
		// The badge of the file's signatures (R-SIG-034): absent for a folder and while signatures are off.
		view.Signatures, err = s.signatureMember(r.Context(), it.Repository, it)
	}
	out := itemRep{ItemView: view}
	if err == nil && it.Kind == items.KindFile {
		err = s.labelFiles(r.Context(), c, []labelledFile{itemLabel(repoKey, it, it.Path, &out.Label)})
	}
	if err == nil {
		out.PathNames, err = s.pathNames(r.Context(), c, repoKey, it)
	}
	if err == nil {
		// A cleanup rule's mark of the file or of its version (storage.md Q-STOR-798, Q-STOR-803).
		out.Cleanup, err = itemCleanup(r.Context(), s.itemMarksOf(), it)
		markShown(out.Cleanup, c.Subject, repoKey)
	}
	if err == nil && it.Kind == items.KindFile {
		out.NotServed, err = notServed(r.Context(), svc, c, repoKey, path)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// itemRep is a file's or a folder's description with the members only the management API answers: cleanup of a file a cleanup rule
// scheduled for deletion (storage.md Q-STOR-798), label of a file its upstream names by a content address, pathNames of the folders on
// its path whose names are hashes (file_labels.go), and notServed of a file that no client gets.
type itemRep struct {
	edge.ItemView
	Label     *string                `json:"label,omitempty"`
	PathNames []pathNameRep          `json:"pathNames,omitempty"`
	Cleanup   *gen.ScheduledDeletion `json:"cleanup,omitempty"`
	NotServed *gen.ItemNotServed     `json:"notServed,omitempty"`
}

// notServed is why the addressed repository serves the stored file to no client, told to who manages it (Q-REPO-739); nil for a file that
// is served and for every other caller. A listing does not carry it: it would ask for each name of a page.
func notServed(ctx context.Context, svc *files.Service, c files.Caller, repo qname.Repo, path string) (*gen.ItemNotServed, error) {
	claimed, err := svc.KeptByClaim(ctx, c, repo, path)
	if err != nil || !claimed {
		return nil, err
	}
	why := gen.ItemNotServedClaimed
	return &why, nil
}

// DeleteItem implements DELETE /api/v1/repositories/{repoKey}/items (R-STOR-018).
// It deletes as DELETE /files/ does, the repository's patterns and its disabled
// flag included, for every caller but a holder of content:bypass, whose cleanup
// removes items stored before a pattern change and items of a disabled
// repository (R-REPO-005, Q-AUTHZ-162). Package ownership applies to every caller
// alike; content:bypass passes it as it passes every ownership check.
func (s *Server) DeleteItem(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.DeleteItemParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.filesService()
	var path string
	if err == nil {
		path, err = itemPath(params.Path)
	}
	var res items.DeleteResult
	if err == nil {
		var c files.Caller
		var acc *edge.Access
		if c, acc, err = s.filesAccess(r, repoKey); err == nil {
			cleanup := acc.Holds(string(authz.ContentBypass))
			res, err = svc.Delete(r.Context(), c, files.DeleteRequest{Repo: repoKey, Path: path, Strict: !cleanup})
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	WriteDeleteResult(w, r, res)
}

// childrenListSpec declares the parameters of the listing; its page sizes are
// those of R-STOR-017, not the general ones.
func childrenListSpec() ListSpec {
	return ListSpec{Filters: []string{"path", "recursive", "maxDepth", "folders", "files"}}
}

// childrenQuery is the listing a children request asks for. maxDepth runs from 0 (no bound) to items.MaxListDepth, the depth no
// stored path exceeds; a larger value is refused with 400 rather than taken as another depth (R-STOR-017).
func childrenQuery(lq ListQuery) (files.ChildrenQuery, error) {
	cq := files.ChildrenQuery{Limit: lq.Limit}
	var err error
	if cq.Path, err = itemPath(optional(lq.Filter["path"])); err != nil {
		return cq, err
	}
	if cq.Recursive, err = boolParam(lq, "recursive", false); err != nil {
		return cq, err
	}
	if cq.Folders, err = boolParam(lq, "folders", true); err != nil {
		return cq, err
	}
	withFiles, err := boolParam(lq, "files", true)
	if err != nil {
		return cq, err
	}
	if !withFiles && !cq.Folders {
		return cq, refusedParam(errs.InvalidValue("files", errs.ReasonOneOfTwo, "must be true when folders is false: the listing would hold nothing"))
	}
	cq.FoldersOnly = !withFiles
	if v := lq.First("maxDepth"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil {
			return cq, unreadParam("maxDepth", errs.ReasonNumber, "must be an integer from 0 to "+strconv.Itoa(items.MaxListDepth))
		}
		if n < 0 || n > items.MaxListDepth {
			return cq, refusedParam(errs.Between("maxDepth", 0, items.MaxListDepth, errs.UnitNumber))
		}
		cq.MaxDepth = n
	}
	switch len(lq.After) {
	case 0:
	case 1:
		cq.After = lq.After[0]
	default:
		return cq, invalidCursor()
	}
	return cq, nil
}

func boolParam(lq ListQuery, name string, def bool) (bool, error) {
	switch lq.First(name) {
	case "":
		return def, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, unreadParam(name, errs.ReasonType, "must be true or false")
}

// ListChildren implements GET /api/v1/repositories/{repoKey}/children (R-STOR-017).
func (s *Server) ListChildren(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, _ gen.ListChildrenParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.filesService()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	lq, err := ParseList(r, childrenListSpec(), s.o.API.Paging.WithSizes(1000, 10_000))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	cq, err := childrenQuery(lq)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	caller, err := s.filesCaller(r, repoKey)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	page, err := svc.Children(r.Context(), caller, repoKey, cq)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	reps, err := s.childrenMalware(r.Context(), repoKey, page.Items)
	if err == nil {
		err = childrenCleanup(r.Context(), s.itemMarksOf(), reps)
		for _, c := range reps {
			markShown(c.Cleanup, caller.Subject, repoKey)
		}
	}
	if err == nil {
		err = s.childrenLabels(r.Context(), caller, repoKey, cq.Path, reps)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := Page[childRep]{Items: reps}
	if page.Next != "" {
		c := lq.EncodeCursor([]string{page.Next})
		out.NextCursor = &c
	}
	WritePage(w, r, out)
}

func optional(v []string) *string {
	if len(v) == 0 {
		return nil
	}
	return &v[0]
}

// GetItemStats implements GET /api/v1/repositories/{repoKey}/stats (R-STOR-015).
func (s *Server) GetItemStats(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.GetItemStatsParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.filesService()
	var path string
	if err == nil {
		path, err = CheckItemPath(params.Path, PathOptions{})
	}
	var (
		acc *edge.Access
		it  items.Item
		st  items.DownloadStats
	)
	if err == nil {
		var c files.Caller
		if c, acc, err = s.filesAccess(r, repoKey); err == nil {
			it, st, err = svc.Stats(r.Context(), c, repoKey, path)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := struct {
		Downloads      int64   `json:"downloads"`
		LastDownloadAt *string `json:"lastDownloadAt"`
		LastDownloader *string `json:"lastDownloader"`
	}{Downloads: st.Downloads}
	if st.LastDownloadAt != nil {
		t := st.LastDownloadAt.UTC().Format("2006-01-02T15:04:05Z")
		out.LastDownloadAt = &t
	}
	if st.LastDownloader != "" && s.tellsDownloader(r.Context(), acc, it) {
		out.LastDownloader = &st.LastDownloader
	}
	writeJSON(w, r, http.StatusOK, out)
}

// tellsDownloader reports whether the caller is told who downloaded the file last (Q-STOR-874): a holder of identities:read, or of
// manage on the file, asked on the repository the file lies in, the member behind a virtual one. Both are questions: a plain reader's
// read of the statistics leaves no refusal in the audit log. False wherever the question fails, as for a caller without a credential.
func (s *Server) tellsDownloader(ctx context.Context, acc *edge.Access, it items.Item) bool {
	if acc.Holds(string(authz.IdentitiesRead)) {
		return true
	}
	check, refused := s.checkedPath(ctx, authz.CheckItem{Repository: it.Repository, Path: it.Path, Action: authz.Manage})
	return !refused && acc.Manages(ctx, check)
}
