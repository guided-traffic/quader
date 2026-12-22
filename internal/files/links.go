package files

import (
	"context"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The decisions of the links to one stored file (storage.md R-STOR-112, Q-STOR-534): whoever may deploy to a file's path may create,
// list, show and revoke its links, each decided on the coordinate the format gives the path, as an upload to the path would be.

// LinkTarget decides whether the caller may create a link to the stored file at the path, and returns the repository and the file. A
// link opens a file of a local repository (Q-STOR-538): a remote repository's cache and a virtual repository's view change without
// their publisher, and an OCI image is a unit of many blobs, not a file. The checks run in the order of every write: the decision first,
// so a caller who may not deploy there learns nothing of the repository, then the repository, then the file.
func (s *Service) LinkTarget(ctx context.Context, c Caller, repoKey qname.Repo, path string) (repository.Repository, items.Item, error) {
	t := s.locate(ctx, repoKey, path, false)
	if _, err := c.decide(ctx, repoKey, path, t.class, authz.KindWrite, authz.Deploy); err != nil {
		return repository.Repository{}, items.Item{}, err
	}
	repo, err := t.resolved(true)
	if err != nil {
		return repository.Repository{}, items.Item{}, err
	}
	switch {
	case repo.Format == "oci":
		return repository.Repository{}, items.Item{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"An image is a unit of a manifest and its layers, not a file: a link opens one file, so an OCI repository has none. Pull the image with its tag or digest.")
	case repo.Class != repository.Local:
		return repository.Repository{}, items.Item{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"A link opens a file stored in a local repository; a "+string(repo.Class)+" repository's content changes without its publisher. Create the link in the local repository that holds the file.")
	case path == "" || !admits(repo, path, false, t.class):
		return repository.Repository{}, items.Item{}, notFound()
	}
	it, found, err := s.items.Live(ctx, items.RepoOf(repo), path)
	if err != nil {
		return repository.Repository{}, items.Item{}, err
	}
	if !found || it.Kind != items.KindFile {
		return repository.Repository{}, items.Item{}, notFound()
	}
	return repo, it, nil
}

// MayLink decides for each path whether the caller may manage the links of the file there (deploy on the path's coordinate), on the
// request's index and without an audit event per path: a repository's list of links shows the links of the paths it may.
func (s *Service) MayLink(ctx context.Context, c Caller, repoKey qname.Repo, paths []string) ([]bool, error) {
	t := s.locate(ctx, repoKey, "", false)
	repo, err := t.resolved(false)
	if err != nil {
		return nil, err
	}
	classes := make(map[string]PathClass, len(paths))
	for _, p := range paths {
		classes[p] = s.classify(repo, p, false)
	}
	return c.allowedPaths(ctx, repoKey, authz.Deploy, paths, func(p string) (string, string) {
		pc := classes[p]
		return pc.Package, pc.Version
	})
}
