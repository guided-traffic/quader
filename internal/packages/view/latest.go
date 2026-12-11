package view

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The latest version a format names itself (R-API-029, formats/huggingface.md R-HF-014, ADR-370): the order of the versions chooses a
// package row's latest (latestOf), and a format whose order says nothing of which version is current (a model's commits) names the
// versions it holds the latest instead. The list, the search and the package's page show the first of them the caller may read.

// latestPick is the latest version of a package row and the id of that row.
type latestPick struct {
	pkgID int64
	row   q.PackageViewVersionsRow
}

// rowsReader reads the rows the caller may read of the given versions of the given package rows (versionRows without the size).
type rowsReader func(ctx context.Context, pkgIDs []int64, versions []string) ([]q.PackageViewVersionsRow, error)

// namedLatest replaces the order's choice of each pick by the first version its format names the latest ([LatestNamer]) that the caller
// may read in the same package row. A format without the hook, a pick it names nothing for, a version named before the order's own choice
// that the row does not hold or the caller may not read, and a pick whose named versions are all such keep the order's choice. It asks
// each format of the picks once and reads the rows of every named version in one statement, none when no format named another version.
func namedLatest(ctx context.Context, adapters Adapters, topo Topology, picks []latestPick, read rowsReader) error {
	byFormat := map[string][]int{}
	for i, p := range picks {
		byFormat[p.row.Format] = append(byFormat[p.row.Format], i)
	}
	named := map[int][]string{}
	var pkgIDs []int64
	var versions []string
	for _, f := range slices.Sorted(maps.Keys(byFormat)) {
		a, ok := adapters.For(f)
		if !ok {
			continue
		}
		ln, ok := a.(LatestNamer)
		if !ok {
			continue
		}
		idx := byFormat[f]
		vs := make([]Version, len(idx))
		for j, i := range idx {
			r := picks[i].row
			vs[j] = Version{ID: r.VersionID, Format: r.Format, Repo: topo.Name(r.RepoID).String(), Package: r.Name, Version: r.Version}
		}
		got, err := ln.LatestOf(ctx, vs)
		if err != nil {
			return err
		}
		for _, i := range idx {
			want := got[picks[i].row.VersionID]
			// The order's own choice ends the list: what the format prefers less is never shown in its place.
			if k := slices.Index(want, picks[i].row.Version); k >= 0 {
				want = want[:k]
			}
			if len(want) == 0 {
				continue
			}
			named[i] = want
			pkgIDs = append(pkgIDs, picks[i].pkgID)
			versions = append(versions, want...)
		}
	}
	if len(named) == 0 {
		return nil
	}
	slices.Sort(pkgIDs)
	slices.Sort(versions)
	rows, err := read(ctx, slices.Compact(pkgIDs), slices.Compact(versions))
	if err != nil {
		return err
	}
	type key struct {
		repo          int64
		name, version string
	}
	held := make(map[key]q.PackageViewVersionsRow, len(rows))
	for _, r := range rows {
		held[key{r.RepoID, r.Name, r.Version}] = r
	}
	for i, want := range named {
		for _, v := range want {
			if r, ok := held[key{picks[i].row.RepoID, picks[i].row.Name, v}]; ok {
				picks[i].row = r
				break
			}
		}
	}
	return nil
}
