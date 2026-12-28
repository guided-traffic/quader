package rpm

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A root lists only what every reader of Quader takes of one root (R-RPM-009, Q-RPM-4250). The triggers of migration 00361 keep what its
// live packages count with its row, so a check reads one row and no list; repodata.RootLimits.Excess alone compares.

// RootTakes implements the port.
func (s *Store) RootTakes(ctx context.Context, repoID int64, root string, added repodata.RootSums) error {
	return s.run(ctx, nil, func(qs *q.Queries) error { return rootTakes(ctx, qs, repoID, root, added) })
}

// rootHolds refuses the write of the caller's transaction that took a root past its bounds. The trigger has counted the write and holds
// the root's row, so the sums are exact whatever runs beside it. A restore's replay repeats writes the source took, in an order that may
// pass a bound on the way, and refuses none.
func (s *Store) rootHolds(ctx context.Context, qs *q.Queries, repoID int64, root string) error {
	if s.o.Replay {
		return nil
	}
	return rootTakes(ctx, qs, repoID, root, repodata.RootSums{})
}

// rootTakes refuses added in a root that would then list more than its bounds. While a change of the folder depth moves the repository's
// rows, the root counts what will still move into it (Q-RPM-35380): the roots below it whole, as their rows' sums. Of a root above it only
// a part moves there, which is counted row by row where the whole would refuse.
func rootTakes(ctx context.Context, qs *q.Queries, repoID int64, root string, added repodata.RootSums) error {
	rs, err := qs.RpmRootSums(ctx, q.RpmRootSumsParams{RepoID: repoID, Root: root})
	if err != nil {
		return err
	}
	has, above := added, false
	for _, r := range rs {
		has = has.Add(movedSums(sumsOf(r), r.Root, root))
		above = above || len(r.Root) < len(root)
	}
	if err := full(root, has); err == nil || !above {
		return err
	}
	m, err := qs.RpmRootSumsMoving(ctx, q.RpmRootSumsMovingParams{RepoID: repoID, Root: root})
	if err != nil {
		return err
	}
	return full(root, added.Add(repodata.RootSums{
		Packages: m.Packages, Kept: m.KeptBytes,
		Entries: [3]int64{m.PrimaryBytes, m.FilelistsBytes, m.OtherBytes},
		Frames:  [3]int64{m.PrimaryFrameBytes, m.FilelistsFrameBytes, m.OtherFrameBytes},
	}))
}

func sumsOf(r q.RpmRootSumsRow) repodata.RootSums {
	return repodata.RootSums{
		Packages: r.Packages, Kept: r.KeptBytes,
		Entries: [3]int64{r.PrimaryBytes, r.FilelistsBytes, r.OtherBytes},
		Frames:  [3]int64{r.PrimaryFrameBytes, r.FilelistsFrameBytes, r.OtherFrameBytes},
	}
}

// full is the 409 of an upload or a restore that would take root to has, nil when Quader's readers take it.
func full(root string, has repodata.RootSums) error {
	e, past := repodata.DefaultLimits().Root().Excess(has)
	if !past {
		return nil
	}
	folder, other := folderName(root), "folder"
	if root == "" {
		other = "repository"
	}
	return errs.E(errs.Conflict, errs.CodeRPMRootFull, fmt.Sprintf(
		"%s is full: with this package %s, more than the %d Quader's metadata take of one folder. The limit is Quader's own; no setting raises it. "+
			"Delete packages the folder no longer needs, or publish into another %s.", folder, wouldHold(e), e.Limit, other),
		errs.WithExtension("root", root), errs.WithExtension("list", e.List), errs.WithExtension("limit", e.Limit))
}

// depthFits refuses a change of the folder depth that would join folders to a root past its bounds: roots are what each root of the new
// depth will list.
func depthFits(roots map[string]repodata.RootSums, depth int) error {
	for _, root := range slices.Sorted(maps.Keys(roots)) {
		if err := joins(root, depth, roots[root]); err != nil {
			return err
		}
	}
	return nil
}

func joins(root string, depth int, has repodata.RootSums) error {
	e, past := repodata.DefaultLimits().Root().Excess(has)
	if !past {
		return nil
	}
	folder := "the repository"
	if root != "" {
		folder = fmt.Sprintf("the folder %q", root)
	}
	return errs.E(errs.Conflict, errs.CodeRPMDepthConflict, fmt.Sprintf(
		"At the depth %d %s would list more than Quader's metadata take of one folder (%s); delete packages first, or choose a depth that keeps these folders apart.",
		depth, folder, listName(e)))
}

func folderName(root string) string {
	if root == "" {
		return "The repository"
	}
	return fmt.Sprintf("The folder %q", root)
}

// listName names what of a root passed its bound, for a person.
func listName(e repodata.Excess) string {
	switch e.List {
	case repodata.Primary.Type():
		return "its list of packages"
	case repodata.Filelists.Type():
		return "its list of files"
	case repodata.Other.Type():
		return "its list of changelogs"
	case repodata.ExcessRows:
		return "the names, versions and paths of its packages together"
	}
	return "the number of its packages"
}

func wouldHold(e repodata.Excess) string {
	switch {
	case e.List == repodata.ExcessPackages:
		return fmt.Sprintf("it would hold %d packages", e.Has)
	case e.Stored:
		return fmt.Sprintf("%s would take %d bytes as stored", listName(e), e.Has)
	}
	return fmt.Sprintf("%s would hold %d bytes", listName(e), e.Has)
}
