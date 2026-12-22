package indexjob

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/meta"
)

// Raiser raises the change sequences of a format's units in the pre-commit step of the transaction that changed them and enqueues the
// build that publishes the change (R-REPO-081, Q-DEB-157): a unit's row and the waiting build of the repository are what every change of
// the repository writes, so they are taken in the stage of the repository's rows, after the work of every other step, and held for the
// commit only (meta.StageRepositoryRows, Q-REPO-624). S is what the raise returns of each unit, the numbers a client waits on.
type Raiser[S any] struct {
	// Slot names the transaction's slot of the format's pending raises; one per format.
	Slot string
	// Raise raises change_seq of a repository's units in tx and returns their numbers after the raise; a unit that does not exist is
	// no change.
	Raise func(ctx context.Context, tx meta.Tx, repoID int64, units []string) (map[string]S, error)
	// Enqueue enqueues the build of a repository's change in tx, after the format's index delay.
	Enqueue func(ctx context.Context, tx meta.Tx, repoID int64) error
	// Replay is set in the data port of a restore's replay: a unit named to [Raiser.Left] is withheld until its next build.
	Replay bool
	// RaiseAbove raises, in tx, change_seq of the units the virtual repositories have, when the replay withholds them with a member's; nil
	// in a format whose virtual repositories store no index.
	RaiseAbove func(ctx context.Context, tx meta.Tx, virtuals []int64, units []string) error
}

// After runs in the pre-commit step after the raise of a repository's units, with the numbers of the units it raised: the reading of the
// numbers a client waits on, so that only the others are read while the rows are held.
type After[S any] func(ctx context.Context, tx meta.Tx, raised map[string]S) error

type slotKey struct{ name string }

// Left names the units a file left in tx, beside the [Raiser.Add] of the change. In a restore's replay their indexes are withheld from the
// commit until the next build published, because the published one is the backup's and names the file (Q-ARCH-1534). In the running system
// it does nothing: a deletion reaches the index with its build, after the format's index delay. A file that comes back withholds nothing.
func (r Raiser[S]) Left(tx meta.Tx, repoID int64, units []string) {
	if !r.Replay || len(units) == 0 {
		return
	}
	pr := r.pending(tx).of(repoID)
	for _, u := range units {
		pr.left[u] = true
	}
}

// Add registers the raise of a repository's units in tx. changed says that a change happened that a build must publish: a unit created
// by it starts with change_seq 1 and is not raised, but it needs its build as much as a raised one. after, when not nil, runs in the
// same step once the units are raised.
func (r Raiser[S]) Add(tx meta.Tx, repoID int64, units []string, changed bool, after After[S]) {
	pr := r.pending(tx).of(repoID)
	for _, u := range units {
		pr.units[u] = true
	}
	pr.changed = pr.changed || changed
	if after != nil {
		pr.after = append(pr.after, after)
	}
}

// pending is the transaction's pending raises of the format, registering the pre-commit step with the first.
func (r Raiser[S]) pending(tx meta.Tx) *pendingRaises[S] {
	key := slotKey{r.Slot}
	p, _ := tx.Value(key).(*pendingRaises[S])
	if p == nil {
		p = &pendingRaises[S]{repos: map[int64]*pendingRaise[S]{}}
		tx.SetValue(key, p)
		tx.BeforeAt(meta.StageRepositoryRows, func(ctx context.Context, tx meta.Tx) error { return r.atCommit(ctx, tx, p) })
	}
	return p
}

// pendingRaises are the raises of one transaction attempt, per repository. They live in the attempt's value slot and in the closure of
// its pre-commit step, so a retried attempt starts empty, and they rewind with a savepoint (meta.Rewindable): the raise of a copy's
// refused unit leaves no change_seq raise and no build in the target (storage.md Q-STOR-776).
type pendingRaises[S any] struct{ repos map[int64]*pendingRaise[S] }

// of is the pending raise of a repository.
func (p *pendingRaises[S]) of(repoID int64) *pendingRaise[S] {
	pr := p.repos[repoID]
	if pr == nil {
		pr = &pendingRaise[S]{units: map[string]bool{}, left: map[string]bool{}}
		p.repos[repoID] = pr
	}
	return pr
}

// Checkpoint implements meta.Rewindable: a copy of every repository's raise, put back by the function it returns.
func (p *pendingRaises[S]) Checkpoint() func() {
	saved := make(map[int64]*pendingRaise[S], len(p.repos))
	for id, r := range p.repos {
		saved[id] = &pendingRaise[S]{units: maps.Clone(r.units), left: maps.Clone(r.left), changed: r.changed, after: slices.Clone(r.after)}
	}
	return func() { p.repos = saved }
}

type pendingRaise[S any] struct {
	units   map[string]bool
	left    map[string]bool
	changed bool
	after   []After[S]
}

// atCommit is the pre-commit step: per repository in the order of its id, one raise of the units, the holds of a
// replay, the build, and then the readers of
// the numbers.
func (r Raiser[S]) atCommit(ctx context.Context, tx meta.Tx, p *pendingRaises[S]) error {
	for _, id := range slices.Sorted(maps.Keys(p.repos)) {
		pr := p.repos[id]
		var raised map[string]S
		if units := slices.Sorted(maps.Keys(pr.units)); len(units) > 0 {
			var err error
			if raised, err = r.Raise(ctx, tx, id, units); err != nil {
				return err
			}
		}
		if left := slices.Sorted(maps.Keys(pr.left)); len(left) > 0 {
			if err := putHolds(ctx, tx, id, left, r.RaiseAbove); err != nil {
				return err
			}
		}
		if pr.changed {
			if err := r.Enqueue(ctx, tx, id); err != nil {
				return err
			}
		}
		for _, fn := range pr.after {
			if err := fn(ctx, tx, raised); err != nil {
				return err
			}
		}
	}
	return nil
}
