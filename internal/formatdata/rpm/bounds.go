package rpm

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// A root lists only what every reader of Quader takes of one root (R-RPM-009, Q-RPM-4250). The triggers of migration 00412 keep what its
// live packages count with its row, so a check reads one row and no list; repodata.RootLimits.Excess alone compares.

// RootTakes implements the port.
func (s *Store) RootTakes(ctx context.Context, repoID int64, root string, added repodata.RootSums) error {
	return s.run(ctx, nil, func(qs *q.Queries) error { return rootTakes(ctx, qs, repoID, root, added, ownChange{}) })
}

// rootKey is a root of a repository.
type rootKey struct {
	repoID int64
	root   string
}

// ownChanges are what a transaction attempt changed of what roots list, which their rows count from the commit step on, and the roots it
// holds to their bounds there. They rewind with a savepoint (meta.Rewindable), so a refused unit of a restore counts nowhere.
type ownChanges struct {
	sums map[rootKey]repodata.RootSums
	// dropped are the repositories a live package may have left for good: its row went with its item, so what it counted is not known.
	dropped map[int64]bool
	held    map[rootKey]bool
}

type ownSlot struct{}

// Checkpoint implements meta.Rewindable.
func (o *ownChanges) Checkpoint() func() {
	saved := ownChanges{sums: maps.Clone(o.sums), dropped: maps.Clone(o.dropped), held: maps.Clone(o.held)}
	return func() { *o = saved }
}

func ownOf(tx meta.Tx) *ownChanges {
	o, _ := tx.Value(ownSlot{}).(*ownChanges)
	if o == nil {
		o = &ownChanges{sums: map[rootKey]repodata.RootSums{}, dropped: map[int64]bool{}, held: map[rootKey]bool{}}
		tx.SetValue(ownSlot{}, o)
	}
	return o
}

// ownChange is what the transaction changed of one root, unsure when it may have taken more from it.
type ownChange struct {
	sums   repodata.RootSums
	unsure bool
}

func (o *ownChanges) add(repoID int64, root string, s repodata.RootSums) ownChange {
	k := rootKey{repoID, root}
	o.sums[k] = o.sums[k].Add(s)
	return ownChange{sums: o.sums[k], unsure: o.dropped[repoID]}
}

// holdRoot holds the write of tx to the bounds of a root in the commit step: the triggers have counted the write by then and the root's row
// is the transaction's, so the sums are exact whatever runs beside it. again lets the runner run a refused transaction once more, whose
// body then sees what the other writer committed and refuses the one file (Restore). A restore's replay repeats writes the source took, in an
// order that may pass a bound on the way, and refuses none.
func (s *Store) holdRoot(tx meta.Tx, repoID int64, root string, again bool) {
	o, k := ownOf(tx), rootKey{repoID, root}
	if s.o.Replay || o.held[k] {
		return
	}
	o.held[k] = true
	s.raiser().Add(tx, repoID, nil, false, func(ctx context.Context, tx meta.Tx, _ map[string]rootSeq) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		err = rootTakes(ctx, qs, repoID, root, repodata.RootSums{}, ownChange{})
		if e, ok := errs.As(err); ok && e.Code == errs.CodeRPMRootFull && again {
			e.Err = meta.ErrConcurrentChange
		}
		return err
	})
}

// rootTakes refuses added, which no row holds yet, in a root that would then list more than its bounds with own, what the transaction
// changed and the root's row does not count yet. While a change of the folder depth moves the repository's rows, the root counts what will
// still move into it (Q-RPM-35380): the roots below it whole, as their rows' sums. Of a root above it only a part moves there, which is
// counted row by row where the whole would refuse; so is a root of which own is not sure.
func rootTakes(ctx context.Context, qs *q.Queries, repoID int64, root string, added repodata.RootSums, own ownChange) error {
	rs, err := qs.RpmRootSums(ctx, q.RpmRootSumsParams{RepoID: repoID, Root: root})
	if err != nil {
		return err
	}
	has, count := added.Add(own.sums), own.unsure
	for _, r := range rs {
		has = has.Add(movedSums(sumsOf(r), r.Root, root))
		count = count || len(r.Root) < len(root)
	}
	if err := full(root, has); err == nil || !count {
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

// countOf is what a package's row counts in its root.
func countOf(r q.RpmSetStateRow) repodata.RootSums {
	return repodata.RootSums{
		Packages: 1, Kept: r.KeptBytes,
		Entries: [3]int64{r.PrimaryBytes, r.FilelistsBytes, r.OtherBytes},
		Frames:  [3]int64{r.PrimaryFrame, r.FilelistsFrame, r.OtherFrame},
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
