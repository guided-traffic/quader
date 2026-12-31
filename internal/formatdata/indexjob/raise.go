package indexjob

import (
	"context"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/cluster"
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
	// Settle holds the write of tx to the settings of a repository named to [Raiser.GoesBy], under their shared lock; nil in a format whose
	// raise reads them.
	Settle func(ctx context.Context, tx meta.Tx, repoID int64) error
	// Count writes, in tx, what every change of the transaction makes the units' rows count, once and before the first raise: the triggers
	// of a format that counts with them, which would run at the commit; nil in a format that counts in Go.
	Count func(ctx context.Context, tx meta.Tx) error
	// share takes the shared locks of the settings; nil is shareSettings, which a unit test without a database replaces.
	share func(ctx context.Context, tx meta.Tx, repoIDs []int64) error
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

// GoesBy says that the write of tx goes by a setting of the repository. Before the units are raised the transaction shares the lock of the
// settings to its commit (cluster.LockSettings), so a save has committed before that, and is read by [Raiser.Settle] and by the raise, or
// waits for this commit (Q-ARCH-180850). A transaction that holds the repository's row more strongly than FOR KEY SHARE, or a unit's row
// a save raises, must not call it: the save holds the lock while it waits for either. A call after meta.StageRepositorySettings panics: the
// locks are taken by then, and the write would go by a setting it does not hold.
func (r Raiser[S]) GoesBy(tx meta.Tx, repoID int64) {
	key := settingsKey{r.Slot}
	p, _ := tx.Value(key).(*goneBy)
	if p == nil {
		p = &goneBy{repos: map[int64]bool{}}
		tx.SetValue(key, p)
		tx.BeforeAt(meta.StageRepositorySettings, func(ctx context.Context, tx meta.Tx) error { return r.settle(ctx, tx, p) })
	}
	if p.settled {
		panic("indexjob: a write goes by a repository's settings after their locks were taken")
	}
	p.repos[repoID] = true
}

type settingsKey struct{ name string }

// goneBy are the repositories whose settings a transaction attempt goes by. They rewind with a savepoint (meta.Rewindable), so a copy's
// refused unit holds no setting of its target; settled, which says that their locks were taken, does not.
type goneBy struct {
	repos   map[int64]bool
	settled bool
}

// Checkpoint implements meta.Rewindable.
func (g *goneBy) Checkpoint() func() {
	saved := maps.Clone(g.repos)
	return func() { g.repos = saved }
}

func shareSettings(ctx context.Context, tx meta.Tx, repoIDs []int64) error {
	return cluster.LockSettings(ctx, tx, repoIDs, false, "The settings of the repository are being changed")
}

// settle takes the locks of all the repositories in one call, in the order of their ids, and then holds the write to each one's settings,
// read in a later statement than the lock.
func (r Raiser[S]) settle(ctx context.Context, tx meta.Tx, p *goneBy) error {
	p.settled = true
	ids := slices.Sorted(maps.Keys(p.repos))
	if len(ids) == 0 {
		return nil
	}
	share := r.share
	if share == nil {
		share = shareSettings
	}
	if err := share(ctx, tx, ids); err != nil || r.Settle == nil {
		return err
	}
	for _, id := range ids {
		if err := r.Settle(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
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

// atCommit is the pre-commit step: the count of the format's triggers, and then per repository in the order of its id one raise of the
// units, the holds of a replay, the build and the readers of the numbers.
func (r Raiser[S]) atCommit(ctx context.Context, tx meta.Tx, p *pendingRaises[S]) error {
	if r.Count != nil {
		if err := r.Count(ctx, tx); err != nil {
			return err
		}
	}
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
