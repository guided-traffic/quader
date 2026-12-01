package v1

import (
	"net/http"
	"path"
	"slices"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The operations of the links to one stored file (R-API-088, storage.md R-STOR-112): create, list, show again and revoke. Each declares
// deploy on the repository, or on the path where it names one, which the shared step decides first; the handler decides again on the
// coordinate the format gives the file's path (files.Service.LinkTarget, MayLink), so whoever may deploy to a file manages its links
// (Q-STOR-534). A link the caller may not manage is the 404 of a missing one.

// linkServices returns the files service, the links' service and the repository, or the error to answer.
func (s *Server) linkServices(r *http.Request, repoKey qname.Repo) (*files.Service, *filelinks.Service, repository.Repository, error) {
	svc, err := s.filesService()
	if err != nil {
		return nil, nil, repository.Repository{}, err
	}
	if s.o.FileLinks == nil || s.o.Repositories.Reader == nil {
		return nil, nil, repository.Repository{}, unavailable("The links of files")
	}
	repo, err := s.o.Repositories.Reader.ByName(r.Context(), repoKey)
	if err != nil {
		return nil, nil, repository.Repository{}, err
	}
	return svc, s.o.FileLinks, repo, nil
}

// CreateFileLink implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/links (R-API-088).
func (s *Server) CreateFileLink(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.CreateFileLinkParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	svc, links, _, err := s.linkServices(r, repoKey)
	var p string
	if err == nil {
		p, err = CheckItemPath(params.Path, PathOptions{})
	}
	var c files.Caller
	if err == nil {
		c, err = s.filesCaller(r, repoKey)
	}
	var created filelinks.Created
	if err == nil {
		repo, it, lerr := svc.LinkTarget(ctx, c, repoKey, p)
		var admin bool
		if err = lerr; err == nil {
			admin, err = s.holds(ctx, string(authz.SecuritySettingsWrite))
		}
		if err == nil {
			created, err = links.Create(ctx, filelinks.Caller{Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint, Admin: admin},
				filelinks.Target{RepoID: repo.NumericID(), Repo: repo.Name, ItemID: it.ID, Path: it.Path})
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, fileLinkView(r, created.Link, created.Secret))
}

// ListFileLinks implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/links (R-API-088): the links of a file, or of the
// repository, each of a path the caller may deploy to.
func (s *Server) ListFileLinks(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.ListFileLinksParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	svc, links, repo, err := s.linkServices(r, repoKey)
	p := ""
	if err == nil && params.Path != nil {
		p, err = CheckItemPath(*params.Path, PathOptions{})
	}
	var list []filelinks.Link
	if err == nil {
		list, err = links.List(ctx, repo.NumericID(), p)
	}
	var may map[string]bool
	if err == nil {
		may, err = s.mayLink(r, svc, repoKey, list)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.FileLinkList{Items: []gen.FileLink{}}
	for _, l := range list {
		if may[l.Path] {
			out.Items = append(out.Items, fileLinkView(r, l, ""))
		}
	}
	writeJSON(w, r, http.StatusOK, out)
}

// mayLink decides once per path of the links whether the caller may manage the links of the file there.
func (s *Server) mayLink(r *http.Request, svc *files.Service, repoKey qname.Repo, list []filelinks.Link) (map[string]bool, error) {
	paths := make([]string, 0, len(list))
	for _, l := range list {
		if !slices.Contains(paths, l.Path) {
			paths = append(paths, l.Path)
		}
	}
	out := make(map[string]bool, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	c, err := s.filesCaller(r, repoKey)
	if err != nil {
		return nil, err
	}
	ok, err := svc.MayLink(r.Context(), c, repoKey, paths)
	if err != nil {
		return nil, err
	}
	for i, p := range paths {
		out[p] = ok[i]
	}
	return out, nil
}

// fileLink reads one link of the repository that the caller may manage; a link it may not manage is the 404 of a missing one.
func (s *Server) fileLink(r *http.Request, repoKey qname.Repo, id string) (*filelinks.Service, repository.Repository, filelinks.Link, error) {
	svc, links, repo, err := s.linkServices(r, repoKey)
	if err != nil {
		return nil, repository.Repository{}, filelinks.Link{}, err
	}
	l, found, err := links.Get(r.Context(), repo.NumericID(), id)
	if err != nil {
		return nil, repository.Repository{}, filelinks.Link{}, err
	}
	if !found {
		return nil, repository.Repository{}, filelinks.Link{}, authz.NotFound()
	}
	may, err := s.mayLink(r, svc, repoKey, []filelinks.Link{l})
	if err != nil {
		return nil, repository.Repository{}, filelinks.Link{}, err
	}
	if !may[l.Path] {
		return nil, repository.Repository{}, filelinks.Link{}, authz.NotFound()
	}
	return links, repo, l, nil
}

// GetFileLink implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/links/{linkId} (R-API-088): a live link with the
// link itself again (Q-STOR-535).
func (s *Server) GetFileLink(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, linkID openapi_types.UUID) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	links, repo, l, err := s.fileLink(r, repoKey, linkID.String())
	secret := ""
	if err == nil && l.Active() {
		var found bool
		if secret, found, err = links.Secret(r.Context(), repo.NumericID(), l.ID); err == nil && !found {
			secret = "" // revoked since it was read: shown without the link
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, fileLinkView(r, l, secret))
}

// RevokeFileLink implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/links/{linkId} (R-API-088).
func (s *Server) RevokeFileLink(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, linkID openapi_types.UUID) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	links, repo, l, err := s.fileLink(r, repoKey, linkID.String())
	revoked := false
	if err == nil {
		c := filelinks.Caller{Actor: edge.ActorFrom(httpserver.PrincipalFrom(r.Context())), Source: auditSource(r), Endpoint: edge.SubjectFrom(r).Endpoint}
		revoked, err = links.Revoke(r.Context(), c, repo.NumericID(), repo.Name, l.ID)
	}
	if err == nil && !revoked {
		err = authz.NotFound() // revoked already, or ended with its file
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fileLinkView is the API's form of a link; secret is the link's own secret where the answer shows it, "" elsewhere.
func fileLinkView(r *http.Request, l filelinks.Link, secret string) gen.FileLink {
	v := gen.FileLink{
		Path: l.Path, Name: path.Base(l.Path), Hint: l.Hint, State: gen.FileLinkStateActive, CreatedAt: l.CreatedAt, CreatedBy: l.CreatedBy,
		RevokedAt: l.RevokedAt, Downloads: l.Downloads, LastUsedAt: l.LastUsedAt,
	}
	_ = v.Id.UnmarshalText([]byte(l.ID))
	switch {
	case l.RevokedAt != nil && l.RevokedReason == filelinks.ReasonRevoked:
		v.State = gen.FileLinkStateRevoked
	case l.RevokedAt != nil, !l.FilePresent:
		v.State = gen.FileLinkStateFileDeleted
	}
	if l.RevokedAt != nil {
		by := l.RevokedBy
		v.RevokedBy = &by
	}
	if secret != "" && v.State == gen.FileLinkStateActive {
		address := filelinks.Address(secret, l.Path)
		url := strings.TrimSuffix(httpserver.InfoFrom(r.Context()).BaseURL, "/") + address
		v.Address, v.Url = &address, &url
	}
	return v
}
