package v1

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"path"
	"sort"
	"strconv"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// GetGenericLatestVersion implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/generic/latest-version (formats/generic.md
// R-GENERIC-012): the latest version of a module in a repository whose setting names a layout of modules (formats.ModuleLayouter). The
// declaration decided `read` on the repository; the folders and files are read through the files service as /files/ serves them, so a
// version counts only with a file the caller may read there.
func (s *Server) GetGenericLatestVersion(w http.ResponseWriter, r *http.Request, projectKey gen.ProjectKey, repoKey gen.RepoKey, params gen.GetGenericLatestVersionParams) {
	key := qname.Repo{Project: projectKey, Key: repoKey}
	out, err := s.genericLatest(r, key, params.Module)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getGenericLatestVersion"))
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) genericLatest(r *http.Request, key qname.Repo, module string) (gen.GenericLatestVersion, error) {
	svc, err := s.filesService()
	if err != nil || s.o.Repositories.Reader == nil {
		return gen.GenericLatestVersion{}, unavailable("The latest-version lookup")
	}
	repo, err := s.o.Repositories.Reader.ByName(r.Context(), key)
	if err != nil {
		return gen.GenericLatestVersion{}, err
	}
	if repo.Lifecycle == repository.Deleting {
		return gen.GenericLatestVersion{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
	}
	ml := moduleLayoutOf(repo)
	if ml == nil {
		return gen.GenericLatestVersion{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable, key.String()+" identifies no modules: the "+
			"lookup applies to a generic local repository whose module layout names a layout.")
	}
	folder, ok := ml.Folder(module)
	if !ok {
		return gen.GenericLatestVersion{}, refusedParam(errs.InvalidValue("module", errs.ReasonSyntax,
			"names no module of the repository's layout; for the Maven 2 layout it is <groupId>:<artifactId>"))
	}
	c, err := s.filesCaller(r, key)
	if err != nil {
		return gen.GenericLatestVersion{}, err
	}
	l := lister{svc: svc, c: c, repo: key}
	return l.latest(r.Context(), folder, module, ml)
}

func noVersion(module string, key qname.Repo) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "No version of "+module+" is stored in "+key.String()+".")
}

// moduleLayoutOf is the layout of modules a local repository's setting names, nil for none or another class.
func moduleLayoutOf(repo repository.Repository) formats.ModuleLayout {
	ml := formats.CapabilitiesFor(formats.ID(repo.Format)).ModuleLayout
	if ml == nil || repo.Class != repository.Local {
		return nil
	}
	return ml.ModuleLayout(repo.Config)
}

// latestCandidates orders a module folder's child folders as the lookup tries them: the versions of the layout, its releases from the
// highest down, then its pre-releases from the highest down (R-API-029's rule of the latest version). A name that is no version is left
// out.
func latestCandidates(names []string, ml formats.ModuleLayout) []string {
	type cand struct {
		v     string
		order []byte
		pre   bool
	}
	var cs []cand
	for _, n := range names {
		if k, pre, ok := ml.Version(n); ok {
			cs = append(cs, cand{n, k, pre})
		}
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].pre != cs[j].pre {
			return !cs[i].pre
		}
		return bytes.Compare(cs[i].order, cs[j].order) > 0
	})
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.v
	}
	return out
}

// childrenReader is the one read of the files service a lookup makes ([files.Service.Children]).
type childrenReader interface {
	Children(ctx context.Context, c files.Caller, repo qname.Repo, q files.ChildrenQuery) (items.ChildrenPage, error)
}

// lister reads a repository's folders through the files service, as /files/ lists them (the caller's reads, the repository's patterns).
// One lookup makes at most maxListings of them.
type lister struct {
	svc      childrenReader
	c        files.Caller
	repo     qname.Repo
	listings int // made so far
}

// listPage is the page size of the lookup's listings.
const listPage = 1000

// maxListings bounds the listings of one lookup, the pages of the module's version folders and of the folders it tries together, so that
// a module of many folders without a file of its own does not hold a request of any reader until the handler's bound (Q-GENERIC-52).
const maxListings = 100

// errListingsSpent ends a lookup that needs more than maxListings.
var errListingsSpent = errors.New("the lookup has made its listings")

// latest is the highest version of the module, in latestCandidates' order, whose folder below folder holds a file of it; a 404 without
// one, and when the lookup has made its listings before it found one.
func (l *lister) latest(ctx context.Context, folder, module string, ml formats.ModuleLayout) (gen.GenericLatestVersion, error) {
	names, err := l.names(ctx, folder, true)
	if errs.KindOf(err) == errs.NotFound {
		return gen.GenericLatestVersion{}, noVersion(module, l.repo)
	}
	if err != nil {
		return gen.GenericLatestVersion{}, l.ended(err, module)
	}
	for _, v := range latestCandidates(names, ml) {
		held, err := l.holds(ctx, path.Join(folder, v), ml, module, v)
		if err != nil {
			return gen.GenericLatestVersion{}, l.ended(err, module)
		}
		if held {
			return gen.GenericLatestVersion{Module: module, Version: v, Folder: path.Join(folder, v)}, nil
		}
	}
	return gen.GenericLatestVersion{}, noVersion(module, l.repo)
}

// ended is the answer to a listing that failed: the 404 of a lookup that has made its listings, else the failure.
func (l *lister) ended(err error, module string) error {
	if !errors.Is(err, errListingsSpent) {
		return err
	}
	return errs.E(errs.NotFound, errs.CodeNotFound, "No version of "+module+" was found in "+l.repo.String()+" within the "+
		strconv.Itoa(maxListings)+" listings a lookup reads: the module has more version folders than those cover, or its newest ones "+
		"hold no file of it that you may read.")
}

// names are the names of a folder's child folders (folders) or files.
func (l *lister) names(ctx context.Context, folder string, folders bool) ([]string, error) {
	var out []string
	err := l.each(ctx, folder, folders, func(name, _ string) bool {
		out = append(out, name)
		return true
	})
	return out, err
}

// holds reports whether a version's folder holds a file the layout reads as the module's at that version.
func (l *lister) holds(ctx context.Context, folder string, ml formats.ModuleLayout, module, version string) (bool, error) {
	found := false
	err := l.each(ctx, folder, false, func(_, abs string) bool {
		m, v, ok := ml.Module(abs)
		found = ok && m == module && v == version
		return !found
	})
	if errs.KindOf(err) == errs.NotFound {
		return false, nil
	}
	return found, err
}

// each walks a folder's child folders or files page by page until fn returns false.
func (l *lister) each(ctx context.Context, folder string, folders bool, fn func(name, abs string) bool) error {
	q := files.ChildrenQuery{Path: folder, Folders: folders, FoldersOnly: folders, Limit: listPage, Strict: true}
	for {
		if l.listings == maxListings {
			return errListingsSpent
		}
		l.listings++
		page, err := l.svc.Children(ctx, l.c, l.repo, q)
		if err != nil {
			return err
		}
		for _, it := range page.Items {
			if !fn(it.Path, it.Abs) {
				return nil
			}
		}
		if page.Next == "" {
			return nil
		}
		q.After = page.Next
	}
}
