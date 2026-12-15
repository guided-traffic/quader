package files

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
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
	byID := make(map[int64]SearchRepo, len(repos))
	sq.Repos, sq.Whole = make([]int64, 0, len(repos)), make(map[int64]bool, len(repos))
	withheld := map[int64]rc.Withheld{}
	repos = slices.Clone(repos)
	for i, r := range repos {
		// A repository in which a request's examination withholds something from the caller is decided hit by hit (Q-CUR-283).
		w, err := s.withheldIn(ctx, c, r.Repo)
		if err != nil {
			return items.SearchPage{}, err
		}
		if !w.Empty() {
			withheld[r.Repo.NumericID()] = w
			repos[i].Whole = false
		}
	}
	for _, r := range repos {
		if _, seen := byID[r.Repo.NumericID()]; seen {
			if r.Whole {
				sq.Whole[r.Repo.NumericID()] = true
				byID[r.Repo.NumericID()] = r
			}
			continue
		}
		byID[r.Repo.NumericID()] = r
		sq.Repos = append(sq.Repos, r.Repo.NumericID())
		if r.Whole {
			sq.Whole[r.Repo.NumericID()] = true
		}
	}
	if len(sq.Repos) == 0 {
		return items.SearchPage{Hits: []items.Hit{}}, nil
	}
	return s.items.Search(ctx, sq, func(ctx context.Context, hits []items.Hit) ([]bool, error) {
		out, err := s.visibleHits(ctx, c, byID, hits)
		for i, h := range hits {
			w, ok := withheld[h.RepoID]
			if err != nil || !ok || !out[i] {
				continue
			}
			var hidden bool
			hidden, err = s.hides(ctx, byID[h.RepoID].Repo, w, h.Path, false)
			out[i] = !hidden
		}
		return out, err
	})
}

// visibleHits decides the hits of the repositories read in part, one decision of many paths per repository.
func (s *Service) visibleHits(ctx context.Context, c Caller, repos map[int64]SearchRepo, hits []items.Hit) ([]bool, error) {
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
		for j, i := range at {
			out[i] = j < len(allowed) && allowed[j]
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
