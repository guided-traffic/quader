package conan

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/recipe"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/textfold"
)

// What the Conan format reads of a version beyond its JSON answers (formats/conan.md R-CONAN-026, R-CONAN-027): the facts of its newest
// recipe revision the repository holds, which the revision's row keeps as its reader took them from conanfile.py (Q-CONAN-63), with the
// binaries of that revision; the search over the facts; and the packages the recipe requires, written wherever the newest recipe revision
// of a version may change (a completion, a fill, a removal, a restore, a copy) and by the task describe. The format declares no runtime
// and no ecosystem of advisories (Q-CONAN-32, Q-CONAN-33).

// Dependencies reads the requirements of a recipe's facts (R-API-086, R-CONAN-027): one row per requirement the reader took, the package
// by its name, the kind the attribute or method that declares it (requires, build_requires, test_requires, tool_requires) and the range
// the version or range in brackets with the user and the channel, without a revision. A requirement whose name is no Conan name is no row.
func Dependencies(facts []byte) []dependents.Dependency {
	var f recipe.Facts
	if len(facts) == 0 || json.Unmarshal(facts, &f) != nil {
		return nil
	}
	out := make([]dependents.Dependency, 0, len(f.Requirements))
	for _, r := range f.Requirements {
		if name, rng, ok := refs.SplitRequirement(r.Ref); ok {
			out = append(out, dependents.Dependency{Name: name, Kind: string(r.Kind), Range: rng})
		}
	}
	return out
}

// DependencySource reads the dependencies of Conan versions from the facts of their newest held recipe revisions, for the task describe and
// for PutDependencies (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	rs, err := qs.ConanVersionRecipes(ctx, q.ConanVersionRecipesParams{Manifest: manifest.FileName, Ids: versionIDs})
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(rs))
	for _, r := range rs {
		out[r.ID] = Dependencies([]byte(r.Recipe))
	}
	return out, nil
}

// PutDependencies implements the port: the rows read after the version's mark, so that a recipe revision another transaction completes is
// read once it is committed.
func (s *Store) PutDependencies(ctx context.Context, tx meta.Tx, versionID int64) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return dependents.PutFrom(ctx, qs, versionID, DependencySource)
}

// ViewVersions implements the port.
func (s *Store) ViewVersions(ctx context.Context, keys []rows.ViewKey) ([]rows.ViewVersion, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	p := q.ConanViewVersionsParams{
		Manifest: manifest.FileName, Unchecked: rows.PropUnchecked,
		RepoIds: make([]int64, len(keys)), Names: make([]string, len(keys)), Versions: make([]string, len(keys)),
	}
	for i, k := range keys {
		p.RepoIds[i], p.Names[i], p.Versions[i] = k.RepoID, k.Name, k.Version
	}
	var out []rows.ViewVersion
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ConanViewVersions(ctx, p)
		out = make([]rows.ViewVersion, 0, len(rs))
		for _, r := range rs {
			v := rows.ViewVersion{
				At: int(r.Ord) - 1, RRev: r.Rrev, RevisedAt: r.RevisedAt.Time.UTC(), Revisions: int(r.Revisions), Unchecked: r.Unchecked,
			}
			if r.Recipe != "" {
				v.Recipe = []byte(r.Recipe)
			}
			out = append(out, v)
		}
		return err
	})
	return out, err
}

// ViewBinaries implements the port.
func (s *Store) ViewBinaries(ctx context.Context, k rows.Key, limit int, maxBytes int64) ([]rows.ViewBinary, int, error) {
	var out []rows.ViewBinary
	total := 0
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ConanViewBinaries(ctx, q.ConanViewBinariesParams{
			Unchecked: rows.PropUnchecked, RepoID: k.RepoID, Name: k.Name, Version: k.Version, Rrev: k.RRev, Manifest: manifest.FileName,
			MaxBytes: maxBytes, MaxRows: int64(max(limit, 0)),
		})
		out = make([]rows.ViewBinary, 0, len(rs))
		for _, r := range rs {
			total = int(r.Total)
			out = append(out, rows.ViewBinary{
				PackageID: r.PackageID, PRev: r.Prev, RevisedAt: r.RevisedAt.Time.UTC(), Conaninfo: r.Conaninfo, Revisions: int(r.Revisions),
				Size: r.Size, Unchecked: r.Unchecked, GoneAt: goneAt(r.UpstreamGoneAt.Valid, r.UpstreamGoneAt.Time),
			})
		}
		return err
	})
	return out, total, err
}

// FolderBinaries implements the port.
func (s *Store) FolderBinaries(ctx context.Context, recipes []rows.RecipeRef, limit int, maxBytes int64) ([]rows.FolderBinary, error) {
	if len(recipes) == 0 {
		return nil, nil
	}
	p := q.ConanFolderBinariesParams{MaxBytes: maxBytes, MaxRows: int64(max(limit, 0))}
	for _, r := range recipes {
		p.Repos, p.Names = append(p.Repos, r.Repo), append(p.Names, r.Name)
		p.Versions, p.Rrevs = append(p.Versions, r.Version), append(p.Rrevs, r.RRev)
	}
	var out []rows.FolderBinary
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ConanFolderBinaries(ctx, p)
		out = make([]rows.FolderBinary, 0, len(rs))
		for i, r := range rs {
			b := rows.FolderBinary{
				RecipeRef: rows.RecipeRef{Repo: r.Repo, Name: r.Name, Version: r.Version, RRev: r.Rrev}, PackageID: r.PackageID,
				Conaninfo: r.Conaninfo, Recipe: r.Recipe,
			}
			// The first row of a recipe revision carries the facts of its recipe.
			if i > 0 && out[i-1].RecipeRef == b.RecipeRef {
				b.Recipe = out[i-1].Recipe
			}
			out = append(out, b)
		}
		return err
	})
	return out, err
}

// ViewPending implements the port.
func (s *Store) ViewPending(ctx context.Context, k rows.ViewKey, limit int) ([]rows.Pending, error) {
	var out []rows.Pending
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.ConanViewPending(ctx, q.ConanViewPendingParams{RepoID: k.RepoID, Name: k.Name, Version: k.Version, MaxRows: atMost(limit)})
		out = make([]rows.Pending, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.Pending{RRev: r.Rrev, PackageID: r.PackageID, LastFileAt: r.LastFileAt.Time.UTC(), Files: int(r.Files)})
		}
		return err
	})
	return out, err
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text, topic string, limit int) ([]int64, error) {
	if text != "" {
		text = textfold.Pattern(text)
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ConanViewFind(ctx, q.ConanViewFindParams{
			Manifest: manifest.FileName, Repos: repos, Text: text, Keyword: topic, MaxRows: atMost(limit),
		})
		return err
	})
	return out, err
}

// ViewDeprecated implements the port.
func (s *Store) ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error) {
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.ConanViewDeprecated(ctx, q.ConanViewDeprecatedParams{Manifest: manifest.FileName, Repos: repos, MaxRows: atMost(limit)})
		return err
	})
	return out, err
}
