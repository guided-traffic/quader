package files

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// Listed says of each path, a file's of the repository holder, whether the caller is listed it on the road addressed names: the zero name or
// holder for the repository itself, else the virtual repository the holder's files were read through. It is the decision the listings and
// the search make their rows with (visibleRows, mergedRows, visibleHits): the grant on the coordinate the format gives the path, the
// endpoint's exposure, and what an examination or a claim keeps. What names a row by another file (a manifest by its tags, api-and-ui.md
// R-UI-283) asks it before it says that file's name. A repository that is gone lists nothing. Whether a file lies at a path is not asked.
func (s *Service) Listed(ctx context.Context, c Caller, addressed, holder qname.Repo, paths []string) ([]bool, error) {
	none := make([]bool, len(paths))
	if c.Access == nil || len(paths) == 0 {
		return none, nil
	}
	repo, ok, err := s.heldRepo(ctx, holder)
	if err != nil || !ok {
		return none, err
	}
	rows := make([]items.Child, len(paths))
	for i, p := range paths {
		rows[i] = items.Child{Abs: p, Kind: items.KindFile}
	}
	if addressed.IsZero() || addressed == holder {
		return s.visibleRows(ctx, s.keptFrom(c, repo, nil, shows), false, rows)
	}
	via, ok, err := s.heldRepo(ctx, addressed)
	if err != nil || !ok {
		return none, err
	}
	member := s.keptFrom(c, repo, &via, serves)
	if s.mergesMembers(via) {
		return s.mergedRows(ctx, s.keptFrom(c, via, nil, serves), member, rows)
	}
	id := repo.NumericID()
	hits := make([]items.Hit, len(paths))
	for i, p := range paths {
		hits[i] = items.Hit{RepoID: id, Path: p}
	}
	out, err := s.visibleHits(ctx, c, map[int64]searched{id: {SearchRepo: SearchRepo{Repo: repo, Addressed: addressed}, kept: member}}, hits)
	if err != nil {
		return nil, err
	}
	for i, p := range paths {
		out[i] = out[i] && admits(repo, p, false, s.classify(repo, p, false)) && admits(via, p, false, s.classify(via, p, false))
	}
	return out, nil
}

// heldRepo is the repository of the name as the management API reads its files; ok is false for one that is gone.
func (s *Service) heldRepo(ctx context.Context, name qname.Repo) (repository.Repository, bool, error) {
	repo, err := s.locate(ctx, name, "", true).resolved(false)
	if errs.KindOf(err) == errs.NotFound {
		return repository.Repository{}, false, nil
	}
	return repo, err == nil, err
}
