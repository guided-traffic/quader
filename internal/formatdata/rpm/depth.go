package rpm

import (
	"context"
	"fmt"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// rerootBatch is how many rows one statement of a change of the folder depth moves.
const rerootBatch = 500

// DepthChanged takes a change of a local repository's folder depth in the transaction of the repository's update (R-RPM-002, Q-RPM-45).
// It refuses with 409 rpm_depth_conflict when a stored package, live or in the trash, lies above the new depth, when two live packages of
// one <NEVRA> would share a new root (R-RPM-010), when the packages of a new root would list more than Quader's readers take of one
// (Q-RPM-4250), or when a root holds an attached document, which belongs to the root of the depth it was uploaded at. It takes the repository's row FOR UPDATE first, so it waits for the uploads that read the old depth and the next
// ones wait for it (LockDepth). Otherwise every row moves to its root at the new depth with its primary entry's location relocated, every existing
// root is marked changed, and the build is enqueued without delay: it builds the new roots and retires the old ones (Q-RPM-46).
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
	arg, err := reroot(rs, depth)
	if err != nil {
		return err
	}
	for i := 0; i < len(arg.ItemIds); i += rerootBatch {
		j := min(i+rerootBatch, len(arg.ItemIds))
		if err := qs.RpmReroot(ctx, q.RpmRerootParams{
			RepoID: repoID, ItemIds: arg.ItemIds[i:j], Roots: arg.Roots[i:j], Frames: arg.Frames[i:j],
			PrimaryBytes: arg.PrimaryBytes[i:j], KeptBytes: arg.KeptBytes[i:j],
		}); err != nil {
			return err
		}
	}
	if err := depthFits(ctx, qs, repoID, depth); err != nil {
		return err
	}
	if err := qs.RpmRaiseChangeSeq(ctx, repoID); err != nil {
		return err
	}
	return indexjob.Enqueue(ctx, tx, s.o.Jobs, IndexJobKind, repoID, 0)
}

// reroot computes the rows' roots at depth and their relocated primary entries, or the conflict that refuses the change.
func reroot(rs []q.RpmRerootRowsRow, depth int) (q.RpmRerootParams, error) {
	var out q.RpmRerootParams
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
				return out, errs.E(errs.Conflict, errs.CodeRPMDepthConflict, fmt.Sprintf(
					"At the depth %d the packages %s and %s would share the root %q with one name, epoch, version, release and architecture; delete one of them first.",
					depth, other, r.Path, root))
			}
			live[key] = r.Path
		}
		frame, size, err := repodata.RelocatePrimary(r.PrimaryXml, href)
		if err != nil {
			return out, fmt.Errorf("rpm: the entry of %s cannot move to the depth %d: %w", r.Path, depth, err)
		}
		out.ItemIds = append(out.ItemIds, r.ItemID)
		out.Roots = append(out.Roots, root)
		out.Frames = append(out.Frames, frame)
		out.PrimaryBytes = append(out.PrimaryBytes, size)
		out.KeptBytes = append(out.KeptBytes, movedKept(r, href))
	}
	if len(above) > 0 {
		return out, errs.E(errs.Conflict, errs.CodeRPMDepthConflict, fmt.Sprintf(
			"%d %s above the depth %d, the first %s; delete them first, or choose a depth no deeper than their folders.",
			len(above), lie(len(above)), depth, strconv.Quote(above[0])))
	}
	return out, nil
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
