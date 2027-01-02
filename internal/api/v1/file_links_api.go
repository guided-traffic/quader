package v1

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"path"
	"slices"
	"strconv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/filelinks"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The operations of the links to one stored file (R-API-088, storage.md R-STOR-112): create, list, read, show again and revoke. Each
// declares deploy on the repository, or on the path where it names one, which the shared step decides first; the handler decides again
// on the coordinate the format gives the file's path (files.Service.LinkTarget, MayLink), so whoever may deploy to a file lists and
// revokes its links (Q-STOR-534). A link the caller may not manage is the 404 of a missing one. Only a person in a signed-in session
// makes a link (Q-STOR-644), and only its creator is shown it again (Q-STOR-646), each with read of the file beside deploy
// (Q-STOR-70150); a link opens its file while its creator may read and deploy there (Q-STOR-645, files.Service.CreatorMayOpen), which
// the list shows as the state of each link (Q-STOR-647).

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

// linkSession is the caller of a creation and of a reveal: a person in a signed-in session (Q-STOR-644, Q-STOR-646), or 403
// session_required for every token, decided before anything is read. A token, a CI job or a narrow credential mints no permanent public
// link and collects none of the links its owner made.
func linkSession(r *http.Request) (httpcaller.Principal, error) {
	p := httpcaller.PrincipalFrom(r.Context())
	if p.Credential.Method != httpcaller.MethodSession || p.Credential.SessionID == "" || p.ID == "" {
		return httpcaller.Principal{}, errs.E(errs.Forbidden, errs.CodeSessionRequired,
			"A link is made and shown again by a person signed in in the browser: a token makes no link and is shown none.")
	}
	return p, nil
}

// CreateFileLink implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/links (R-API-088).
func (s *Server) CreateFileLink(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.CreateFileLinkParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	p, err := linkSession(r)
	var svc *files.Service
	var links *filelinks.Service
	if err == nil {
		svc, links, _, err = s.linkServices(r, repoKey)
	}
	var itemPath string
	if err == nil {
		itemPath, err = CheckItemPath(params.Path, PathOptions{})
	}
	var c files.Caller
	if err == nil {
		c, err = s.filesCaller(r, repoKey)
	}
	var created filelinks.Created
	if err == nil {
		repo, it, lerr := svc.LinkTarget(ctx, c, repoKey, itemPath)
		var admin bool
		if err = lerr; err == nil {
			admin, err = s.holds(ctx, string(authz.SecuritySettingsWrite))
		}
		if err == nil {
			created, err = links.Create(ctx, filelinks.Caller{Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint, Admin: admin},
				filelinks.Target{RepoID: repo.NumericID(), Repo: repo.Name, ItemID: it.ID, Path: it.Path})
			err = lacks(err, string(authz.SecuritySettingsWrite), audit.OfFile(repoKey, it.Path))
		}
	}
	if err != nil {
		s.recordRefused(ctx, err)
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, s.revealedFileLinkView(ctx, repoKey, created.Link, p.ID, created.Secret))
}

// ListFileLinks implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/links (R-API-088): a page of the links of a file,
// with their number, or of the repository's of the paths the caller may deploy to, each with its state.
func (s *Server) ListFileLinks(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.ListFileLinksParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, links, repo, err := s.linkServices(r, repoKey)
	var lq ListQuery
	if err == nil {
		lq, err = ParseList(r, ListSpec{Filters: []string{"path"}}, s.o.API.Paging)
	}
	var after *filelinks.Position
	if err == nil && len(lq.After) > 0 {
		after, err = linkPosition(lq.After)
	}
	var page Page[filelinks.Link]
	if err == nil && params.Path != nil {
		page, err = s.linksOfFile(r, svc, links, repo, *params.Path, lq, after)
	} else if err == nil {
		page, err = s.linksOfRepository(r, svc, links, repo, lq, after)
	}
	var opens map[creatorPath]bool
	if err == nil {
		opens, err = s.creatorsMayLink(r, svc, repoKey, page.Items)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	caller := httpcaller.PrincipalFrom(r.Context()).ID
	WritePage(w, r, MapPage(page, func(l filelinks.Link) gen.FileLink {
		state := linkState(l)
		if state == gen.FileLinkStateActive && !opens[creatorPath{l.CreatorID, l.Path}] {
			state = gen.FileLinkStateCreatorWithoutAccess
		}
		return fileLinkView(l, caller, state)
	}))
}

// linksOfFile reads a page of one file's links with their number, for a caller who may manage them; any other sees none and is told of
// none. The path is decided once, so the number is the whole list's (R-API-010).
func (s *Server) linksOfFile(r *http.Request, svc *files.Service, links *filelinks.Service, repo repository.Repository, text string, lq ListQuery, after *filelinks.Position) (Page[filelinks.Link], error) {
	none := Page[filelinks.Link]{Items: []filelinks.Link{}}
	p, err := CheckItemPath(text, PathOptions{})
	if err != nil {
		return none, err
	}
	may, err := s.mayLink(r, svc, repo.Name, []string{p})
	if err != nil || !may[p] {
		return none.WithTotal(0), err
	}
	rows, err := links.List(r.Context(), repo.NumericID(), p, after, lq.FetchLimit())
	if err != nil {
		return none, err
	}
	total, err := links.Count(r.Context(), repo.NumericID(), p)
	return NewPage(lq, rows, linkKey).WithTotal(total), err
}

// The reads behind one page of a repository's links: at most linkReadBudget rows, linkReadBatch or a page at a time.
const (
	linkReadBudget = 1000
	linkReadBatch  = 250
)

// linksOfRepository reads the repository's links on until the page holds its links of paths the caller may deploy to, or the budget of
// one request is spent: the page is then short, or empty, and its cursor is the last row read (R-API-010). It carries no number, which
// would count links the caller is not shown.
func (s *Server) linksOfRepository(r *http.Request, svc *files.Service, links *filelinks.Service, repo repository.Repository, lq ListQuery, after *filelinks.Position) (Page[filelinks.Link], error) {
	may := map[string]bool{}
	var shown []filelinks.Link
	for budget := linkReadBudget; budget > 0; {
		n := min(max(lq.FetchLimit(), linkReadBatch), budget)
		rows, err := links.List(r.Context(), repo.NumericID(), "", after, n)
		if err != nil {
			return Page[filelinks.Link]{}, err
		}
		if err := s.mayLinkAlso(r, svc, repo.Name, rows, may); err != nil {
			return Page[filelinks.Link]{}, err
		}
		for _, l := range rows {
			if may[l.Path] {
				shown = append(shown, l)
			}
		}
		if len(rows) < n || len(shown) > lq.Limit {
			return NewPage(lq, shown, linkKey), nil
		}
		last := rows[n-1].Position()
		after, budget = &last, budget-n
	}
	page := NewPage(lq, shown, linkKey)
	next := lq.EncodeCursor(positionKey(*after))
	page.NextCursor = &next
	return page, nil
}

// linkKey is a link's place in the list as the cursor carries it, which linkPosition reads.
func linkKey(l filelinks.Link) []string { return positionKey(l.Position()) }

func positionKey(p filelinks.Position) []string {
	return []string{strconv.FormatBool(p.Revoked), p.CreatedAt.UTC().Format(time.RFC3339Nano), p.ID}
}

func linkPosition(key []string) (*filelinks.Position, error) {
	if len(key) != 3 {
		return nil, invalidCursor()
	}
	revoked, err := strconv.ParseBool(key[0])
	at, terr := time.Parse(time.RFC3339Nano, key[1])
	var id openapi_types.UUID
	if err != nil || terr != nil || id.UnmarshalText([]byte(key[2])) != nil {
		return nil, invalidCursor()
	}
	return &filelinks.Position{Revoked: revoked, CreatedAt: at, ID: id.String()}, nil
}

// mayLinkAlso adds to may the decision of each path of the links it does not hold yet.
func (s *Server) mayLinkAlso(r *http.Request, svc *files.Service, repoKey qname.Repo, list []filelinks.Link, may map[string]bool) error {
	var paths []string
	for _, l := range list {
		if _, decided := may[l.Path]; !decided {
			may[l.Path] = false
			paths = append(paths, l.Path)
		}
	}
	more, err := s.mayLink(r, svc, repoKey, paths)
	maps.Copy(may, more)
	return err
}

// mayLink decides for each path whether the caller may manage the links of the file there.
func (s *Server) mayLink(r *http.Request, svc *files.Service, repoKey qname.Repo, paths []string) (map[string]bool, error) {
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

// creatorPath is one creator's question of the list: may it read and deploy to the path.
type creatorPath struct{ creator, path string }

// creatorsMayLink decides for the live links of the list whether each opens its file: its creator, read once from the principal cache,
// an active user whose own decision allows read of the artifact and deploy on the path (Q-STOR-645, Q-STOR-70150), each creator's paths
// in one question on the request's index.
// A link whose creator is unknown, is not a user or is not active opens nothing.
func (s *Server) creatorsMayLink(r *http.Request, svc *files.Service, repoKey qname.Repo, list []filelinks.Link) (map[creatorPath]bool, error) {
	byCreator := map[string][]string{}
	for _, l := range list {
		if l.Active() && l.CreatorID != "" && !slices.Contains(byCreator[l.CreatorID], l.Path) {
			byCreator[l.CreatorID] = append(byCreator[l.CreatorID], l.Path)
		}
	}
	out := map[creatorPath]bool{}
	if len(byCreator) == 0 {
		return out, nil
	}
	if s.o.FileLinkCreators == nil {
		return nil, unavailable("The links of files")
	}
	c, acc, err := s.filesAccess(r, repoKey)
	if err != nil {
		return nil, err
	}
	for id, paths := range byCreator {
		creator, err := s.linkCreator(r, id)
		if err != nil {
			return nil, err
		}
		as, ok := acc.AsLinkCreator(creator)
		if !ok {
			continue
		}
		c.Access, c.Subject = as, as.Subject
		allowed, err := svc.CreatorMayOpen(r.Context(), c, repoKey, paths)
		if err != nil {
			return nil, err
		}
		for i, p := range paths {
			out[creatorPath{id, p}] = allowed[i]
		}
	}
	return out, nil
}

// linkCreator reads a link's creator from the principal cache with its groups, as the authentication stage reads it for a request on
// the link route; nil for a creator the cache does not know.
func (s *Server) linkCreator(r *http.Request, id string) (*authz.LinkCreator, error) {
	ctx := r.Context()
	p, err := s.o.FileLinkCreators.ByID(ctx, id)
	if errors.Is(err, principal.ErrNotFound) {
		return nil, nil
	}
	var groups []principal.GroupRef
	if err == nil {
		groups, err = s.o.FileLinkCreators.Groups(ctx, id)
	}
	if err != nil && !errors.Is(err, principal.ErrNotFound) {
		return nil, errs.Wrap(err, "api.fileLinks")
	}
	return &authz.LinkCreator{ID: p.ID, Kind: p.Kind, Name: p.Name, Active: p.Status == principal.StatusActive, External: p.External, Groups: groups}, nil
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
	may, err := s.mayLink(r, svc, repoKey, []string{l.Path})
	if err != nil {
		return nil, repository.Repository{}, filelinks.Link{}, err
	}
	if !may[l.Path] {
		return nil, repository.Repository{}, filelinks.Link{}, authz.NotFound()
	}
	return links, repo, l, nil
}

// GetFileLink implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/links/{linkId} (R-API-088): one link as the list
// shows it, never with the link itself.
func (s *Server) GetFileLink(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, linkID openapi_types.UUID) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	_, _, l, err := s.fileLink(r, repoKey, linkID.String())
	var opens map[creatorPath]bool
	if err == nil {
		var svc *files.Service
		if svc, err = s.filesService(); err == nil {
			opens, err = s.creatorsMayLink(r, svc, repoKey, []filelinks.Link{l})
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	state := linkState(l)
	if state == gen.FileLinkStateActive && !opens[creatorPath{l.CreatorID, l.Path}] {
		state = gen.FileLinkStateCreatorWithoutAccess
	}
	writeJSON(w, r, http.StatusOK, fileLinkView(l, httpcaller.PrincipalFrom(r.Context()).ID, state))
}

// errNotTheCreator is the refusal of a reveal by anyone but the link's creator who may manage the link (Q-STOR-646).
func errNotTheCreator() error {
	return errs.E(errs.Forbidden, errs.CodeForbidden, "Only the person who created a link is shown it again.")
}

// RevealFileLink implements POST /api/v1/projects/{projectKey}/repositories/{repoKey}/links/{linkId}/reveal (R-API-088, Q-STOR-646):
// a live link with the link itself, to its creator in a signed-in session who holds the creation's rights now: deploy on the file
// (fileLink), read of it and, while public is restricted, security-settings:write (filelinks.Service.Reveal). Its creator holds deploy and
// read there, so a link shown again is active; one that opens nothing, because it is no longer live (Q-API-577) or because its creator
// may not read its file, answers the 404 of a missing one.
func (s *Server) RevealFileLink(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, linkID openapi_types.UUID) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ctx := r.Context()
	p, err := linkSession(r)
	var links *filelinks.Service
	var repo repository.Repository
	var l filelinks.Link
	if err == nil {
		links, repo, l, err = s.fileLink(r, repoKey, linkID.String())
	}
	if err == nil && (l.CreatorID == "" || l.CreatorID != p.ID) {
		err = errNotTheCreator()
	}
	if err == nil && linkState(l) != gen.FileLinkStateActive {
		err = authz.NotFound()
	}
	if err == nil {
		err = s.mayOpenLink(r, repoKey, l.Path)
	}
	secret := ""
	if err == nil {
		var admin, found bool
		if admin, err = s.holds(ctx, string(authz.SecuritySettingsWrite)); err == nil {
			secret, found, err = links.Reveal(ctx, filelinks.Caller{Admin: admin}, repo.NumericID(), l.ID)
			err = lacks(err, string(authz.SecuritySettingsWrite), audit.OfFile(repoKey, l.Path))
		}
		if err == nil && !found {
			err = authz.NotFound() // revoked since it was read
		}
	}
	if err != nil {
		s.recordRefused(ctx, err)
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, s.revealedFileLinkView(ctx, repoKey, l, p.ID, secret))
}

// mayOpenLink refuses the caller a link of its own that would open nothing: it may not read the file any more (Q-STOR-70150).
func (s *Server) mayOpenLink(r *http.Request, repoKey qname.Repo, path string) error {
	svc, err := s.filesService()
	if err != nil {
		return err
	}
	c, err := s.filesCaller(r, repoKey)
	if err != nil {
		return err
	}
	opens, err := svc.CreatorMayOpen(r.Context(), c, repoKey, []string{path})
	if err != nil {
		return err
	}
	if !opens[0] {
		return authz.NotFound()
	}
	return nil
}

// RevokeFileLink implements DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/links/{linkId} (R-API-088): whoever may manage
// the link revokes it, its creator or not.
func (s *Server) RevokeFileLink(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, linkID openapi_types.UUID) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	links, repo, l, err := s.fileLink(r, repoKey, linkID.String())
	revoked := false
	if err == nil {
		c := filelinks.Caller{Actor: edge.ActorFrom(httpcaller.PrincipalFrom(r.Context())), Source: auditSource(r), Endpoint: edge.SubjectFrom(r).Endpoint}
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

// linkState is the state of a link by its row: active, revoked, or ended with its file. Whether an active one's creator may still read and
// deploy there is the list's question (creatorsMayLink).
func linkState(l filelinks.Link) gen.FileLinkState {
	switch {
	case l.RevokedAt != nil && l.RevokedReason == filelinks.ReasonRevoked:
		return gen.FileLinkStateRevoked
	case l.RevokedAt != nil, !l.FilePresent:
		return gen.FileLinkStateFileDeleted
	}
	return gen.FileLinkStateActive
}

// fileLinkView is the API's form of a link in its state, without the link itself (Q-API-576); caller is the principal ID of the request.
func fileLinkView(l filelinks.Link, caller string, state gen.FileLinkState) gen.FileLink {
	v := gen.FileLink{
		Path: l.Path, Name: path.Base(l.Path), Hint: l.Hint, State: state, CreatedAt: l.CreatedAt, CreatedBy: l.CreatedBy,
		CreatedByCaller: caller != "" && l.CreatorID == caller, RevokedAt: l.RevokedAt, Downloads: l.Downloads, LastUsedAt: l.LastUsedAt,
	}
	_ = v.Id.UnmarshalText([]byte(l.ID))
	if l.RevokedAt != nil {
		by := l.RevokedBy
		v.RevokedBy = &by
	}
	return v
}

// revealedFileLinkView is the form of a live link with the link itself, secret, on the host that opens links and as a path for any base URL:
// the answer of a creation and of a reveal (Q-API-576). Without a host to name the path stands alone (endpoints.md Q-EP-65420).
func (s *Server) revealedFileLinkView(ctx context.Context, repo qname.Repo, l filelinks.Link, caller, secret string) gen.RevealedFileLink {
	v := fileLinkView(l, caller, gen.FileLinkStateActive)
	address := filelinks.Address(secret, l.Path)
	var url *string
	if base := s.basesTaking(ctx, takesLink).files(repo); base != "" {
		url = optString(base + address)
	}
	return gen.RevealedFileLink{
		Id: v.Id, Path: v.Path, Name: v.Name, Hint: v.Hint, State: gen.RevealedFileLinkState(v.State), CreatedAt: v.CreatedAt,
		CreatedBy: v.CreatedBy, CreatedByCaller: v.CreatedByCaller, RevokedAt: v.RevokedAt, RevokedBy: v.RevokedBy, Downloads: v.Downloads,
		LastUsedAt: v.LastUsedAt, Address: address, Url: url,
	}
}
