package files

import (
	"context"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// SearchRepo is a repository a file search reads (api-and-ui.md R-API-028): Whole when the caller reads every file of it (read shape
// ReadAll), else each hit is decided as the Files listing decides an entry. Addressed is the virtual repository the search was asked
// through, the zero name when it was asked directly or across repositories.
type SearchRepo struct {
	Repo      repository.Repository
	Addressed qname.Repo
	Whole     bool
}

// Search reads a page of a file search over the repositories. A hit of a repository the caller reads in part is decided on the
// coordinate its format gives the path, as a listing (KindMetadata with Listing: true, the rule of visibleRows): never as a read of the
// artifact at the path, which a level admits on an unlisted repository (formats/generic.md R-GENERIC-018) and which would name the
// files of such a repository to a reader of its level. The repository's include and exclude patterns are not applied, as the Files
// pages of the management API do not apply them.
func (s *Service) Search(ctx context.Context, c Caller, repos []SearchRepo, sq items.SearchQuery) (items.SearchPage, error) {
	byID := make(map[int64]searched, len(repos))
	sq.Repos, sq.Whole = make([]int64, 0, len(repos)), make(map[int64]bool, len(repos))
	for _, r := range repos {
		e, ok, err := s.searchedRepo(ctx, c, r)
		if err != nil {
			return items.SearchPage{}, err
		}
		if !ok {
			continue
		}
		id := r.Repo.NumericID()
		if _, seen := byID[id]; !seen {
			sq.Repos = append(sq.Repos, id)
		} else if !e.Whole {
			continue
		}
		byID[id] = e
		if e.Whole {
			sq.Whole[id] = true
		}
	}
	if len(sq.Repos) == 0 {
		return items.SearchPage{Hits: []items.Hit{}}, nil
	}
	page, err := s.items.Search(ctx, sq, func(ctx context.Context, hits []items.Hit) ([]bool, error) {
		return s.visibleHits(ctx, c, byID, hits)
	})
	for i, h := range page.Hits {
		page.Hits[i].Addressed = byID[h.RepoID].Addressed
	}
	return page, err
}

// searched is a repository a search reads with what is kept from the caller in it.
type searched struct {
	SearchRepo
	kept *kept
}

// searchedRepo reads what is kept from the caller in a repository of a search: asked directly as the management API shows it, through a
// virtual repository as a read through that one is served. A repository something may be kept in is decided hit by hit. ok is false
// when the virtual repository is gone since the scope was read.
func (s *Service) searchedRepo(ctx context.Context, c Caller, r SearchRepo) (searched, bool, error) {
	k := s.keptFrom(c, r.Repo, nil, shows)
	if !r.Addressed.IsZero() {
		via, err := s.repos.ByName(ctx, r.Addressed)
		if err != nil {
			if errs.KindOf(err) == errs.NotFound {
				return searched{}, false, nil
			}
			return searched{}, false, err
		}
		k = s.keptFrom(c, r.Repo, &via, serves)
	}
	some, err := k.some(ctx)
	if some {
		r.Whole = false
	}
	return searched{SearchRepo: r, kept: k}, true, err
}

// visibleHits decides the hits of the repositories read in part, one decision of many paths per repository, and leaves out what is kept
// from the caller (kept).
func (s *Service) visibleHits(ctx context.Context, c Caller, repos map[int64]searched, hits []items.Hit) ([]bool, error) {
	out := make([]bool, len(hits))
	byRepo := map[int64][]int{}
	for i, h := range hits {
		byRepo[h.RepoID] = append(byRepo[h.RepoID], i)
	}
	for id, at := range byRepo {
		r, ok := repos[id]
		if !ok {
			continue
		}
		paths := make([]string, len(at))
		for j, i := range at {
			paths[j] = hits[i].Path
		}
		base := authz.Coordinate{Repository: r.Repo.Name, Kind: authz.KindMetadata, Listing: true, Addressed: r.Addressed}
		allowed, err := c.Access.PathsAllowed(ctx, base, authz.Read, paths, s.classifier(r.Repo))
		if err != nil {
			return nil, err
		}
		rows, shown := make([]items.Child, len(at)), make([]bool, len(at))
		for j, p := range paths {
			rows[j], shown[j] = items.Child{Abs: p, Kind: items.KindFile}, j < len(allowed) && allowed[j]
		}
		if err := r.kept.clear(ctx, rows, shown); err != nil {
			return nil, err
		}
		for j, i := range at {
			out[i] = shown[j]
		}
	}
	return out, nil
}

// HitVersions reads the package and version of the hits that belong to one.
func (s *Service) HitVersions(ctx context.Context, hits []items.Hit) (map[int64]items.HitVersion, error) {
	var ids []int64
	for _, h := range hits {
		if h.VersionID != 0 {
			ids = append(ids, h.VersionID)
		}
	}
	return s.items.HitVersions(ctx, ids)
}

// ItemVersion reads the package and version a described file belongs to, as the file search reads a hit's (R-STOR-016, Q-API-573);
// found false for an item of none. The caller read the item already, which decided its read.
func (s *Service) ItemVersion(ctx context.Context, it items.Item) (items.HitVersion, bool, error) {
	if it.Kind != items.KindFile || it.VersionID == 0 {
		return items.HitVersion{}, false, nil
	}
	got, err := s.items.HitVersions(ctx, []int64{it.VersionID})
	v, ok := got[it.VersionID]
	return v, ok, err
}
