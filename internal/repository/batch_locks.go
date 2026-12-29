package repository

import (
	"context"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The lock pass of a batch (R-REPO-014, Q-REPO-102370): a batch of updates or deletes takes the locks of all its entries before its first
// entry, in the order a single update or delete keeps. An entry still takes these rows in its turn: that of a repository lockWhole locks,
// the members' of a virtual update (lockMembers), those a detach rewrites (lockReferencing).

// heldLocks are the locks a batch's lock pass took for its entries. An entry asks it instead of the database: a lock that is held is
// granted, one that is not ends the run with meta.ErrConcurrentChange before anything is asked for, because a lock taken now would stand
// out of the order; the next run's pass takes it. Nil is a write of its own, which takes its locks itself.
type heldLocks struct {
	membership   bool    // the lock of virtual membership, (4, 1)
	repositories []int64 // the repository locks, category 5, exclusive
	settings     []int64 // the settings' locks, category 9, exclusive
}

// lockMembership is lockMembership for a write that may be an entry of a batch.
func (h *heldLocks) lockMembership(ctx context.Context, tx meta.Tx) error {
	if h == nil {
		return lockMembership(ctx, tx)
	}
	if !h.membership {
		return errBatchLocks()
	}
	return nil
}

// lockRepositories takes the repository locks of ids exclusively, for a write that may be an entry of a batch.
func (h *heldLocks) lockRepositories(ctx context.Context, tx meta.Tx, ids []int64, busy string) error {
	if h == nil {
		locks := make([]cluster.RepositoryLock, len(ids))
		for i, id := range ids {
			locks[i] = cluster.RepositoryLock{ID: id, Exclusive: true}
		}
		return cluster.LockRepositories(ctx, tx, locks, busy)
	}
	return holds(h.repositories, ids...)
}

// lockSettings takes the lock of the settings of the repository id exclusively, for a write that may be an entry of a batch.
func (h *heldLocks) lockSettings(ctx context.Context, tx meta.Tx, id int64, busy string) error {
	if h == nil {
		return cluster.LockSettings(ctx, tx, []int64{id}, true, busy)
	}
	return holds(h.settings, id)
}

func holds(held []int64, ids ...int64) error {
	for _, id := range ids {
		if !slices.Contains(held, id) {
			return errBatchLocks()
		}
	}
	return nil
}

// errBatchLocks is an entry that needs a lock its batch did not take: a repository was deleted, created or listed by a virtual repository
// between the pass's first read and the entry. The runner runs the batch again (meta.ErrConcurrentChange).
func errBatchLocks() error {
	return errConcurrent("The repositories of the batch changed while it locked them; try again.")
}

// batchEntry is an entry of a batch as the lock pass sees it: the key, and for an update its patch; a delete has none.
type batchEntry struct {
	key   string
	apply Patcher
}

// batchStore is what the lock pass reads and locks, in the batch's transaction (batchTx).
type batchStore interface {
	// identity reads the id, class and format of the repository key without a lock; no row when there is none.
	identity(ctx context.Context, key string) ([]q.RepositoryLockKeysRow, error)
	// listing reads the virtual repositories that list the repository key, without a lock.
	listing(ctx context.Context, key string) ([]int64, error)
	// added reads the members an update of the virtual repository key with the patch adds, under the lock of virtual membership.
	added(ctx context.Context, key string, apply Patcher) ([]int64, error)
	// above reads the virtual repositories above ids, under the lock of virtual membership.
	above(ctx context.Context, ids []int64) ([]int64, error)
	// The locks, in the order the pass takes them. project reports whether the project exists; rows takes the settings' locks of keys and
	// then their rows, each in id order, and returns the ids.
	lockMembership(ctx context.Context) error
	lockRepositories(ctx context.Context, ids []int64) error
	lockProject(ctx context.Context) (bool, error)
	lockRows(ctx context.Context, keys []string) ([]int64, error)
}

// lockBatch is the lock pass of a batch of updates or deletes: the lock of virtual membership when an entry is a virtual repository or a
// delete of one that a virtual repository lists; the repository locks of those virtual repositories, of the ones above them and of the
// members the updates add; the project; the settings' locks and the rows of the entries. An entry whose key names no repository is left
// out. So are, from the settings and the rows, the updates whole returns true for: they take the row FOR UPDATE when their turn comes
// (lockForUpdating).
//
// What is read before the lock of virtual membership can change until the entry runs, which then finds a lock missing (heldLocks). What is
// read under it stands to the commit: every change of a member list takes that lock.
func lockBatch(ctx context.Context, st batchStore, entries []batchEntry, whole func(Class, string) bool) (*heldLocks, error) {
	held := &heldLocks{}
	var found []batchEntry // the entries with a repository, by position beside virtual
	var virtual []int64    // the id of a virtual repository, 0 for another one
	var keys []string      // the entries whose settings and rows the pass takes
	var ids []int64        // the ids of keys
	for _, en := range entries {
		rows, err := st.identity(ctx, en.key)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			continue
		}
		r := rows[0]
		found = append(found, en)
		if Class(r.Class) == Virtual {
			held.membership = true
			virtual = append(virtual, r.ID)
		} else {
			virtual = append(virtual, 0)
			if en.apply == nil && !held.membership {
				by, err := st.listing(ctx, en.key)
				if err != nil {
					return nil, err
				}
				held.membership = len(by) > 0
			}
		}
		if en.apply == nil || !whole(Class(r.Class), r.Format) {
			keys, ids = append(keys, en.key), append(ids, r.ID)
		}
	}
	if held.membership {
		if err := st.lockMembership(ctx); err != nil {
			return nil, err
		}
		repos, err := batchRepositoryLocks(ctx, st, found, virtual)
		if err != nil {
			return nil, err
		}
		if err := st.lockRepositories(ctx, repos); err != nil {
			return nil, err
		}
		held.repositories = repos
	}
	if len(found) == 0 {
		return held, nil
	}
	if exists, err := st.lockProject(ctx); err != nil || !exists || len(keys) == 0 {
		return held, err
	}
	locked, err := st.lockRows(ctx, keys)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(locked, ascending(ids)) {
		return nil, errReplaced()
	}
	held.settings = locked
	return held, nil
}

// batchRepositoryLocks are the repositories whose repository locks a batch takes, ascending. It is read under the lock of virtual membership.
func batchRepositoryLocks(ctx context.Context, st batchStore, entries []batchEntry, virtual []int64) ([]int64, error) {
	var saved, added []int64 // the virtual repositories the batch saves, deletes or rewrites, and the members its updates add
	for i, en := range entries {
		switch {
		case virtual[i] != 0:
			saved = append(saved, virtual[i])
			if en.apply == nil {
				continue
			}
			ids, err := st.added(ctx, en.key, en.apply)
			if err != nil {
				return nil, err
			}
			added = append(added, ids...)
		case en.apply == nil:
			by, err := st.listing(ctx, en.key)
			if err != nil {
				return nil, err
			}
			saved = append(saved, by...)
		}
	}
	above, err := st.above(ctx, saved)
	if err != nil {
		return nil, err
	}
	return ascending(slices.Concat(saved, above, added)), nil
}

// ascending are ids in ascending order, each once.
func ascending(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

// batchTx is the batchStore of a batch in project in the transaction tx.
type batchTx struct {
	s       *Service
	tx      meta.Tx
	qs      *q.Queries
	project string
}

// batchBusy words a wait of the lock pass for the repository locks.
const batchBusy = "A repository of the batch, or one served together with it, is being written to"

func (b batchTx) identity(ctx context.Context, key string) ([]q.RepositoryLockKeysRow, error) {
	return b.qs.RepositoryLockKeys(ctx, q.RepositoryLockKeysParams{Project: b.project, Key: key})
}

func (b batchTx) listing(ctx context.Context, key string) ([]int64, error) {
	return b.qs.ReferencingVirtualIDs(ctx, q.ReferencingVirtualIDsParams{Project: b.project, Key: key})
}

// added applies the patch to the stored document and keeps of the result only which members it adds: the entry applies the patch again to
// the row it holds, and stores that. A patch that does not apply adds nothing here; the entry refuses it.
func (b batchTx) added(ctx context.Context, key string, apply Patcher) ([]int64, error) {
	rows, err := b.qs.GetRepositoryByName(ctx, q.GetRepositoryByNameParams{Project: b.project, Key: key})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	cur, _, err := b.s.document(ctx, b.qs, rows[0], b.project)
	if err != nil {
		return nil, fmt.Errorf("repository: stored document of %q: %w", b.project+"/"+key, err)
	}
	nd, err := patchedDocument(cur, apply)
	if err != nil || nd.Virtual == nil {
		return nil, nil //nolint:nilerr // the entry applies the patch again and answers its refusal
	}
	nd.Key = cur.Key // a patch does not change it (checkUpdate)
	a, err := readAddedMembers(ctx, b.qs, b.project, &nd, &cur)
	return a.locked, err
}

func (b batchTx) above(ctx context.Context, ids []int64) ([]int64, error) {
	rows, err := b.qs.VirtualsAbove(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.VirtualID
	}
	return out, nil
}

func (b batchTx) lockMembership(ctx context.Context) error { return lockMembership(ctx, b.tx) }

func (b batchTx) lockRepositories(ctx context.Context, ids []int64) error {
	var none *heldLocks
	return none.lockRepositories(ctx, b.tx, ids, batchBusy)
}

func (b batchTx) lockProject(ctx context.Context) (bool, error) {
	rows, err := shareProject(ctx, b.qs, b.project)
	return len(rows) > 0, err
}

func (b batchTx) lockRows(ctx context.Context, keys []string) ([]int64, error) {
	return lockRows(ctx, b.tx, b.qs, b.project, keys)
}

// lockEntries runs the lock pass for the entries of a batch in project.
func (s *Service) lockEntries(ctx context.Context, tx meta.Tx, project string, entries []batchEntry) (*heldLocks, error) {
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	return lockBatch(ctx, batchTx{s: s, tx: tx, qs: qs, project: project}, entries,
		func(class Class, format string) bool { return s.lockForUpdating(class, format) == lockWhole })
}
