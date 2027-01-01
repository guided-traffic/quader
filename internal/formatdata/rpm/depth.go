package rpm

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/workmem"
)

// rerootBatch is how many rows one transaction of a move takes to their new root, and how many frames it holds.
const rerootBatch = 500

// DepthChanged takes a change of a local repository's folder depth in the transaction of the repository's update (R-RPM-002, Q-RPM-45).
// It refuses with 409 rpm_depth_conflict when a stored package, live or in the trash, lies above the new depth, when two live packages of
// one <NEVRA> would share a new root (R-RPM-010), when the packages of a new root would list more than Quader's readers take of one
// (Q-RPM-4250), or when a root holds an attached document, which belongs to the root of the depth it was uploaded at. The update holds
// the lock of the repository's settings, so the writes that committed before it are among the rows checked here, and one that commits
// after it is held to the new depth (HoldDepth).
//
// It moves no row (Q-RPM-35380): it creates the new roots, marks every root changed and enqueues the build without delay, which moves the
// live rows a batch at a time (moveRows) before it builds the new roots and retires the old ones (Q-RPM-46). A row in the trash moves at
// its restore.
func (s *Store) DepthChanged(ctx context.Context, tx meta.Tx, repoID int64, depth int) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	docs, err := qs.RpmDocumentCount(ctx, repoID)
	if err != nil {
		return err
	}
	if docs > 0 {
		return errs.E(errs.Conflict, errs.CodeRPMDepthConflict, fmt.Sprintf(
			"The roots hold %d attached document%s (comps.xml, modules.yaml, updateinfo.xml); delete them, change the depth and upload them again at the new roots.",
			docs, plural(docs)))
	}
	rs, err := qs.RpmRerootRows(ctx, repoID)
	if err != nil {
		return err
	}
	roots, err := reroot(rs, depth)
	if err != nil {
		return err
	}
	if err := depthFits(roots, depth); err != nil {
		return err
	}
	if err := qs.RpmRaiseChangeSeq(ctx, repoID); err != nil {
		return err
	}
	if err := qs.RpmAddRoots(ctx, q.RpmAddRootsParams{RepoID: repoID, Roots: orEmpty(slices.Sorted(maps.Keys(roots)))}); err != nil {
		return err
	}
	return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, 0)
}

// heldDepths are the folder depths the write of a transaction attempt goes by, by repository.
type heldDepths map[int64]int32

type heldDepthsKey struct{}

// heldDepth is the folder depth the write of tx goes by: read once in a transaction, without a lock, and read again in the commit step
// under the shared lock of the repository's settings (settleDepth), so an open write keeps no save of the repository waiting.
func (s *Store) heldDepth(ctx context.Context, tx meta.Tx, qs *q.Queries, repoID int64) (int32, error) {
	held, _ := tx.Value(heldDepthsKey{}).(heldDepths)
	if held == nil {
		held = heldDepths{}
		tx.SetValue(heldDepthsKey{}, held)
	}
	depth, ok := held[repoID]
	if !ok {
		var err error
		if depth, err = qs.RpmDepth(ctx, repoID); err != nil {
			return 0, err
		}
		held[repoID] = depth
	}
	s.raiser().GoesBy(tx, repoID)
	return depth, nil
}

// settleDepth ends the attempt of a write that a change of the folder depth overtook: the runner runs it again, and its body is held to
// the new depth (meta.ErrConcurrentChange).
func settleDepth(ctx context.Context, tx meta.Tx, repoID int64) error {
	held, _ := tx.Value(heldDepthsKey{}).(heldDepths)
	depth, ok := held[repoID]
	if !ok {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	now, err := qs.RpmDepth(ctx, repoID)
	if err != nil {
		return err
	}
	return sameHeldDepth(depth, now)
}

func sameHeldDepth(held, now int32) error {
	if held == now {
		return nil
	}
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The folder depth of the repository changed while this write ran; retry.",
		errs.WithRetryAfter(time.Second), errs.WithCause(meta.ErrConcurrentChange))
}

// reroot computes the roots of the rows at depth with what their live rows will list there, or the conflict that refuses the change.
func reroot(rs []q.RpmRerootRowsRow, depth int) (map[string]repodata.RootSums, error) {
	roots := map[string]repodata.RootSums{}
	var above []string
	live := map[[2]string]string{}
	for _, r := range rs {
		root, _, ok := build.RootOf(r.Path, depth)
		if !ok {
			above = append(above, r.Path)
			continue
		}
		if r.State != rows.StateLive {
			continue
		}
		key := [2]string{root, r.Nevra}
		if other, dup := live[key]; dup {
			return nil, errs.E(errs.Conflict, errs.CodeRPMDepthConflict, fmt.Sprintf(
				"At the depth %d the packages %s and %s would share the root %q with one name, epoch, version, release and architecture; delete one of them first.",
				depth, other, r.Path, root))
		}
		live[key] = r.Path
		roots[root] = roots[root].Add(movedSums(repodata.RootSums{
			Packages: 1, Kept: r.KeptBytes,
			Entries: [3]int64{r.PrimaryBytes, r.FilelistsBytes, r.OtherBytes},
			Frames:  [3]int64{r.PrimaryFrame, r.FilelistsFrame, r.OtherFrame},
		}, r.Root, root))
	}
	if len(above) > 0 {
		return nil, errs.E(errs.Conflict, errs.CodeRPMDepthConflict, fmt.Sprintf(
			"%d %s above the depth %d, the first %s; delete them first, or choose a depth no deeper than their folders.",
			len(above), lie(len(above)), depth, strconv.Quote(above[0])))
	}
	return roots, nil
}

// unmoved is the first root that holds live packages and is none of the folder depth: the move of a change of the depth has not ended.
func unmoved(ctx context.Context, qs *q.Queries, repoID int64, depth int) (root string, found bool, err error) {
	roots, err := qs.RpmHoldingRoots(ctx, repoID)
	if err != nil {
		return "", false, err
	}
	i := slices.IndexFunc(roots, func(r string) bool { return !atDepth(r, depth) })
	if i < 0 {
		return "", false, nil
	}
	return roots[i], true, nil
}

// moveRows moves every live row that lies in no root of the repository's folder depth to its root (Q-RPM-35380): rerootBatch rows in
// each transaction, which shares the lock of the repository's settings before it reads the depth, so that a second change of the depth
// waits for one batch and the next batch follows it. An upload into a root waits for at most the batch that writes it. A run that stops leaves what it moved, and the next
// one goes on from there.
func (s *Store) moveRows(ctx context.Context, repoID int64) error {
	for {
		var left bool
		err := s.runTx(ctx, nil, func(tx meta.Tx, qs *q.Queries) error {
			if err := cluster.LockSettings(ctx, tx, []int64{repoID}, false, settingsChanging); err != nil {
				return err
			}
			depth, err := qs.RpmDepth(ctx, repoID)
			if err != nil {
				return err
			}
			var root string
			if root, left, err = unmoved(ctx, qs, repoID, int(depth)); err != nil || !left {
				return err
			}
			rs, err := qs.RpmRowsToMove(ctx, q.RpmRowsToMoveParams{RepoID: repoID, Root: root, MaxRows: rerootBatch})
			if err != nil {
				return err
			}
			arg, err := relocated(ctx, repoID, int(depth), rs)
			if err != nil {
				return err
			}
			return qs.RpmReroot(ctx, arg)
		})
		if err != nil || !left {
			return err
		}
	}
}

// relocated is the write that moves rows to their roots at depth, with their primary entries relocated. It runs in the
// transaction of the move, which does not wait for memory while it holds locks: a replica without room now refuses it with 503
// server_busy, and nothing is changed.
func relocated(ctx context.Context, repoID int64, depth int, rs []q.RpmRowsToMoveRow) (q.RpmRerootParams, error) {
	ctx = workmem.AtOnce(ctx, errs.E(errs.Unavailable, errs.CodeServerBusy,
		"The replica's memory has no room to move the packages to their folder now; nothing was changed. Try again.", errs.WithRetryAfter(time.Second)))
	arg := q.RpmRerootParams{RepoID: repoID}
	for _, r := range rs {
		root, href, ok := build.RootOf(r.Path, depth)
		if !ok {
			return arg, fmt.Errorf("rpm: %s lies above the folder depth %d", r.Path, depth)
		}
		frame, size, err := repodata.RelocatePrimary(ctx, r.PrimaryXml, href)
		if err != nil {
			return arg, fmt.Errorf("rpm: the entry of %s cannot move to the root %q: %w", r.Path, root, err)
		}
		arg.ItemIds = append(arg.ItemIds, r.ItemID)
		arg.Roots = append(arg.Roots, root)
		arg.Frames = append(arg.Frames, frame)
		arg.PrimaryBytes = append(arg.PrimaryBytes, size)
		arg.KeptBytes = append(arg.KeptBytes, r.KeptBytes+longer(r.Root, root))
	}
	return arg, nil
}

// moveTrashed moves the row of an item in the trash to its root at the folder depth, in the transaction that restores it: a change of the
// depth leaves the trash where it is.
func (s *Store) moveTrashed(ctx context.Context, tx meta.Tx, qs *q.Queries, repoID, itemID int64) error {
	depth, err := s.heldDepth(ctx, tx, qs, repoID)
	if err != nil {
		return err
	}
	rs, err := qs.RpmTrashedPackage(ctx, q.RpmTrashedPackageParams{RepoID: repoID, ItemID: itemID})
	if err != nil || len(rs) == 0 || atDepth(rs[0].Root, int(depth)) {
		return err
	}
	ms, err := qs.RpmTrashedToMove(ctx, q.RpmTrashedToMoveParams{RepoID: repoID, ItemID: itemID})
	if err != nil || len(ms) == 0 {
		return err
	}
	arg, err := relocated(ctx, repoID, int(depth), []q.RpmRowsToMoveRow{q.RpmRowsToMoveRow(ms[0])})
	if err != nil {
		return err
	}
	return qs.RpmReroot(ctx, arg)
}

// longer is how many bytes the location of a package grows by when its row moves from one root above it to another: what the one names of
// its path more than the other. It is negative for a root deeper than the one before.
func longer(from, to string) int64 {
	return int64(len(build.Under(from, "")) - len(build.Under(to, "")))
}

// movedSums is what packages of the root from count in the root to: the location is all of an entry a move changes, and it holds no byte
// XML escapes. What a frame of another length compresses to is known only once it is written, so a longer location counts in full and a
// shorter one not at all.
func movedSums(s repodata.RootSums, from, to string) repodata.RootSums {
	d := s.Packages * longer(from, to)
	s.Entries[repodata.Primary] += d
	s.Kept += d
	s.Frames[repodata.Primary] += max(d, 0)
	return s
}

func lie(n int) string {
	if n == 1 {
		return "package lies"
	}
	return "packages lie"
}

func plural(n int64) string {
	if n == 1 {
		return ""
	}
	return "s"
}
