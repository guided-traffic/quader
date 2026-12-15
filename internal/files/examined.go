package files

import (
	"context"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/items"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/repository"
)

// What a request's examination stored in a remote repository is the deciders' until an allow (remote-curation.md R-CUR-015,
// Q-CUR-283): to a caller who may not decide the repository's requests, the files view lists none of it, its search finds none of it,
// and a read of such a path answers as for a path that holds nothing.

// folderProbe is the most files a folder above a withheld file is read for one that is shown; a folder that holds more is shown: an
// examination stores a version's files, not that many.
const folderProbe = 200

// withheldIn reads what the requests' examinations keep from the caller in a repository: nothing in a repository that is not remote or
// whose format has no package names (no request names anything there, Q-REPO-545), to a system subject (a scanner reads what it scans)
// and to who may decide the repository's requests (manage, R-CUR-005).
func (s *Service) withheldIn(ctx context.Context, c Caller, repo repository.Repository) (rc.Withheld, error) {
	if s.examined == nil || repo.Class != repository.Remote || c.Subject.Kind == principal.KindSystem {
		return rc.Withheld{}, nil
	}
	if e, ok := s.catalog.Lookup(repo.Format); ok && !e.PackageNames {
		return rc.Withheld{}, nil
	}
	if c.Access != nil {
		manage := authz.Coordinate{Repository: repo.Name, Kind: authz.KindWrite, Actions: []authz.Action{authz.Manage}}
		if c.Access.Decide(ctx, manage).Allowed() {
			return rc.Withheld{}, nil
		}
	}
	all, err := s.examined(ctx, []int64{repo.NumericID()})
	if err != nil {
		return rc.Withheld{}, err
	}
	return all[repo.NumericID()], nil
}

// hides reports whether the entry at a path is withheld: a file of a withheld version (a document of the package: of a package withheld
// whole), a folder its format places in a package withheld whole, and a folder above a withheld file that holds no file that is shown.
func (s *Service) hides(ctx context.Context, repo repository.Repository, w rc.Withheld, path string, folder bool) (bool, error) {
	if w.Empty() || path == "" {
		return false, nil
	}
	if pc := s.classify(repo, path, folder); pc.Package != "" {
		name, version := repo.Delivery().Fold(pc.Package, pc.Version)
		if folder {
			return w.Package(name), nil
		}
		return w.Version(name, version), nil
	}
	if !folder || !w.Above(path) {
		return false, nil
	}
	every := func(_ context.Context, rows []items.Child) ([]bool, error) {
		out := make([]bool, len(rows))
		for i := range out {
			out[i] = true
		}
		return out, nil
	}
	page, err := s.items.Children(ctx, items.RepoOf(repo), items.ChildrenQuery{Path: path, Recursive: true, Limit: folderProbe}, every)
	if err != nil || page.Next != "" {
		return false, err
	}
	for _, r := range page.Items {
		hidden, err := s.hides(ctx, repo, w, r.Abs, false)
		if err != nil || !hidden {
			return false, err
		}
	}
	return true, nil
}

// hidesFor is hides for the caller: what withheldIn reads, asked of one path.
func (s *Service) hidesFor(ctx context.Context, c Caller, repo repository.Repository, path string, folder bool) (bool, error) {
	w, err := s.withheldIn(ctx, c, repo)
	if err != nil {
		return false, err
	}
	return s.hides(ctx, repo, w, path, folder)
}
