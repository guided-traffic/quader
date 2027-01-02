package evaluate

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// A job evaluates the versions it read, and one of them can leave while it writes. A finding it inserts or opens again for such a version
// belongs to nothing that is stored, so the job looks at those findings once more after its commit, under the packages' rows, which every
// removal, restore and publish of the version holds (R-VULN-011, Q-VULN-15380).

// openedFinding is a finding that a job inserted or opened again, with the package whose row orders it with a removal.
type openedFinding struct {
	repoID   int64
	name, id string
}

// open notes a finding that the run inserted or opened again, where the run collects them (run.opened).
func (r *run) open(repoID int64, name, id string) {
	if r.opened != nil {
		*r.opened = append(*r.opened, openedFinding{repoID: repoID, name: name, id: id})
	}
}

// lookAgain resolves, of the findings a committed batch inserted or opened again, those whose version is not stored any more, with
// version_removed: one short transaction per repository. It takes the packages' rows, by name as every writer of several does, while it
// holds nothing else, so it waits for a removal, a restore or a publish in flight and is in no cycle with one; the resolve is a statement of
// its own after the lock, which sees what the wait was for. Without such a finding it asks nothing.
func (s *Service) lookAgain(ctx context.Context, opened []openedFinding) error {
	byRepo := map[int64][]openedFinding{}
	for _, o := range opened {
		byRepo[o.repoID] = append(byRepo[o.repoID], o)
	}
	for _, repoID := range slices.Sorted(maps.Keys(byRepo)) {
		var names, ids []string
		for _, o := range byRepo[repoID] {
			names, ids = append(names, o.name), append(ids, o.id)
		}
		slices.Sort(names)
		names = slices.Compact(names)
		if err := s.o.Runner.InTx(ctx, func(tx meta.Tx) error {
			ev, err := store.EvalOf(tx)
			if err != nil {
				return err
			}
			if err := ev.LockPackages(ctx, repoID, names); err != nil {
				return err
			}
			done, err := ev.ResolveRemovedVersions(ctx, ids, nil)
			if err != nil {
				return err
			}
			if len(done) > 0 {
				s.changed(tx, repoID)
			}
			return s.resolvedEvents(ctx, ev, done, vuln.ResolvedVersionRemoved)
		}); err != nil {
			return err
		}
	}
	return nil
}
