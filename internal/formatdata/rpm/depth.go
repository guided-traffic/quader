package rpm

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// rerootBatch is how many rows one statement of a change of the folder depth moves, and how many frames the change holds.
const rerootBatch = 500

// DepthChanged takes a change of a local repository's folder depth in the transaction of the repository's update (R-RPM-002, Q-RPM-45).
// It refuses with 409 rpm_depth_conflict when a stored package, live or in the trash, lies above the new depth, when two live packages of
// one <NEVRA> would share a new root (R-RPM-010), when the packages of a new root would list more than Quader's readers take of one
// (Q-RPM-4250), or when a root holds an attached document, which belongs to the root of the depth it was uploaded at. It takes the repository's row FOR UPDATE first, so it waits for the uploads that read the old depth and the next
// ones wait for it (LockDepth). Otherwise every row moves to its root at the new depth with its primary entry's location relocated, a batch
// of them at a time, every existing root is marked changed, and the build is enqueued without delay: it builds the new roots and retires
// the old ones (Q-RPM-46).
func (s *Store) DepthChanged(ctx context.Context, tx meta.Tx, repoID int64, depth int) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	if err := qs.RpmLockForDepth(ctx, repoID); err != nil {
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
	moves, err := reroot(rs, depth)
	if err != nil {
		return err
	}
	if err := relocateRows(ctx, qs, repoID, moves); err != nil {
		return err
	}
	if err := depthFits(ctx, qs, repoID, depth); err != nil {
		return err
	}
	if err := qs.RpmRaiseChangeSeq(ctx, repoID); err != nil {
		return err
	}
	return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, 0)
}

// move is a row's place at the new depth: its root, its location below it and what a reader keeps of it there.
type move struct {
	item             int64
	path, root, href string
	kept             int64
}

// reroot computes where the rows lie at depth, or the conflict that refuses the change.
func reroot(rs []q.RpmRerootRowsRow, depth int) ([]move, error) {
	out := make([]move, 0, len(rs))
	var above []string
	live := map[[2]string]string{}
	for _, r := range rs {
		root, href, ok := build.RootOf(r.Path, depth)
		if !ok {
			above = append(above, r.Path)
			continue
		}
		if r.State == rows.StateLive {
			key := [2]string{root, r.Nevra}
			if other, dup := live[key]; dup {
				return nil, errs.E(errs.Conflict, errs.CodeRPMDepthConflict, fmt.Sprintf(
					"At the depth %d the packages %s and %s would share the root %q with one name, epoch, version, release and architecture; delete one of them first.",
					depth, other, r.Path, root))
			}
			live[key] = r.Path
		}
		out = append(out, move{item: r.ItemID, path: r.Path, root: root, href: href, kept: movedKept(r, href)})
	}
	if len(above) > 0 {
		return nil, errs.E(errs.Conflict, errs.CodeRPMDepthConflict, fmt.Sprintf(
			"%d %s above the depth %d, the first %s; delete them first, or choose a depth no deeper than their folders.",
			len(above), lie(len(above)), depth, strconv.Quote(above[0])))
	}
	return out, nil
}

// frames is what relocateRows needs of the queries.
type frames interface {
	RpmPrimaryFrames(ctx context.Context, arg q.RpmPrimaryFramesParams) ([]q.RpmPrimaryFramesRow, error)
	RpmReroot(ctx context.Context, arg q.RpmRerootParams) error
}

// relocateRows moves the rows with their relocated primary entries, rerootBatch of them at a time: it reads a batch's frames, writes the
// batch and holds none of them afterwards. A row removed for good since reroot saw it has no frame and is left out.
func relocateRows(ctx context.Context, qs frames, repoID int64, moves []move) error {
	for batch := range slices.Chunk(moves, rerootBatch) {
		at := make(map[int64]move, len(batch))
		ids := make([]int64, 0, len(batch))
		for _, m := range batch {
			at[m.item] = m
			ids = append(ids, m.item)
		}
		fs, err := qs.RpmPrimaryFrames(ctx, q.RpmPrimaryFramesParams{RepoID: repoID, ItemIds: ids})
		if err != nil {
			return err
		}
		arg := q.RpmRerootParams{RepoID: repoID}
		for _, f := range fs {
			m := at[f.ItemID]
			frame, size, err := repodata.RelocatePrimary(f.PrimaryXml, m.href)
			if err != nil {
				return fmt.Errorf("rpm: the entry of %s cannot move to the root %q: %w", m.path, m.root, err)
			}
			arg.ItemIds = append(arg.ItemIds, m.item)
			arg.Roots = append(arg.Roots, m.root)
			arg.Frames = append(arg.Frames, frame)
			arg.PrimaryBytes = append(arg.PrimaryBytes, size)
			arg.KeptBytes = append(arg.KeptBytes, m.kept)
		}
		if err := qs.RpmReroot(ctx, arg); err != nil {
			return err
		}
	}
	return nil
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
