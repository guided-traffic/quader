package conda

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// pendingShards are the shards of local repositories that an upload, a copy, a move, a removal or a restore owes, per repository, each
// with whether the step charges its memory. The hooks run once per version or unit and note what they touched; the transaction's last step raises each
// repository's revision once and writes each shard once, after every package row of the transaction (R-CONDA-010, Q-CONDA-87330). They live
// in the attempt's value slot and in that step, so a retried attempt starts empty, and they rewind with a savepoint (meta.Rewindable): a
// refused version owes nothing.
type pendingShards struct {
	repos map[int64]map[rows.IndexedName]bool
	// waits says that a registered step has yet to run and will write them.
	waits bool
}

type pendingShardsKey struct{}

// Checkpoint implements meta.Rewindable.
func (p *pendingShards) Checkpoint() func() {
	saved := make(map[int64]map[rows.IndexedName]bool, len(p.repos))
	for id, names := range p.repos {
		saved[id] = maps.Clone(names)
	}
	waits := p.waits
	return func() { p.repos, p.waits = saved, waits }
}

// noteShards notes in tx that the shards of a name in the subdirs are to be written, charged by the step or not. The first note registers
// the step, and so does the first one after a step has run. The stages give the order of the rows: the locks of a first publish are taken
// at the stage before the step's (meta.StageWork, R-REPO-023), and the raise of the automatic claim is registered while that stage runs,
// so after every note of a hook (Q-CONDA-87330).
func noteShards(tx formats.Tx, st Store, repoID int64, name string, subdirs []string, charged bool) {
	p, _ := tx.Value(pendingShardsKey{}).(*pendingShards)
	if p == nil {
		p = &pendingShards{repos: map[int64]map[rows.IndexedName]bool{}}
		tx.SetValue(pendingShardsKey{}, p)
	}
	if !p.waits {
		p.waits = true
		st.BeforeRevision(tx, func(ctx context.Context, tx formats.Tx) error { return p.write(ctx, tx, st) })
	}
	shards := p.repos[repoID]
	if shards == nil {
		shards = map[rows.IndexedName]bool{}
		p.repos[repoID] = shards
	}
	for _, s := range subdirs {
		at := rows.IndexedName{Subdir: s, Name: name}
		shards[at] = shards[at] || charged
	}
}

// write is the step: per repository in the order of the ids, one raise of the revision, each shard by name and subdir, and the removal of
// the shards replaced more than seven days ago (Q-CONDA-36). It holds a shard to no bound: fitsShard refused the version that passed it.
func (p *pendingShards) write(ctx context.Context, tx formats.Tx, st Store) error {
	repos := p.repos
	p.repos, p.waits = map[int64]map[rows.IndexedName]bool{}, false
	for _, id := range slices.Sorted(maps.Keys(repos)) {
		rev, err := st.RaiseRevision(ctx, tx, id)
		if err != nil {
			return err
		}
		shards := repos[id]
		for _, at := range slices.SortedFunc(maps.Keys(shards), func(a, b rows.IndexedName) int {
			return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Subdir, b.Subdir))
		}) {
			if err := writePending(ctx, tx, st, id, at, shards[at], rev.ChangedAt); err != nil {
				return err
			}
		}
		if _, err := st.PruneShards(ctx, tx, id, rev.ChangedAt.Add(-shardKeep)); err != nil {
			return err
		}
	}
	return nil
}

func writePending(ctx context.Context, tx formats.Tx, st Store, repoID int64, at rows.IndexedName, charged bool, now time.Time) error {
	if charged {
		files, size, err := st.NameSize(ctx, tx, repoID, at.Subdir, at.Name)
		if err != nil {
			return err
		}
		release, err := chargeNow(ctx, at.Name, files, size)
		if err != nil {
			return err
		}
		defer release()
	}
	return writeShard(ctx, tx, st, repoID, at.Subdir, at.Name, now)
}

// fitsShard refuses with 409 conda_name_full a name whose records in a subdir make a shard past within (Q-CONDA-1591). It runs in the
// version's savepoint, under the name's package row lock, so that a full name refuses its version alone. What the records can make at
// most is counted first; only a name for which that passes the bound is made into its shard and discarded. charge charges that shard; an
// upload, which holds the charge of it already (chargeShard), takes no second one.
func fitsShard(ctx context.Context, tx formats.Tx, st Store, repoID int64, subdir, name string, within untrusted.Limits, charge bool) error {
	files, size, err := st.NameSize(ctx, tx, repoID, subdir, name)
	if err != nil {
		return err
	}
	l := untrusted.DefaultLimits().Tighten(within)
	if shardAtMost(files, size) <= l.Bound() && valuesAtMost(files, size) <= int64(l.JSONMembers) {
		return nil
	}
	if charge {
		release, err := chargeNow(ctx, name, files, size)
		if err != nil {
			return err
		}
		defer release()
	}
	_, err = makeShard(ctx, tx, st, repoID, subdir, name, &within)
	return err
}

// shardAtMost is what the shard of files records, bytes together, holds at most before its compression. The bytes of the records are no
// bound of it, since a short number can be longer in MessagePack; three times them is, with what a file adds beside its record.
func shardAtMost(files, bytes int64) int64 { return 3*bytes + 512*(files+1) }

// valuesAtMost is how many values the same shard holds at most: each value of a record takes a byte of its JSON or more, and a file adds
// its name.
func valuesAtMost(files, bytes int64) int64 { return bytes + 16*(files+1) }

// chargeNow charges what the shard of a name holds to the replica's memory guard, as an upload's commit does before its transaction
// (Q-CONDA-20050). A copy or a restore knows the size only in its transaction, which must not wait for memory while it holds a connection
// and the name's lock: a replica without room now refuses it with 503 server_busy, and nothing is changed.
func chargeNow(ctx context.Context, name string, files, size int64) (release func(), err error) {
	release, ok := workmem.ChargeNow(ctx, shardCharge(files, size))
	if !ok {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy,
			"The replica's memory has no room for the index of "+name+" now; nothing was changed. Try again.", errs.WithRetryAfter(time.Second))
	}
	return release, nil
}
