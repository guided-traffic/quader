package repository

import (
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// The locks a write of a repository waits for, each taken by a function that words a wait that runs out on a request
// (postgres.LockWait, Q-ARCH-41250, Q-ARCH-48850). The advisory locks word theirs in internal/cluster.

// repositoriesInUse words the wait for the repository locks of a first publish's step, which wait for the changes and the publishes of
// what is served together with its repository.
const repositoriesInUse = "The repository, or one served together with it, is being written to or changed"

// servedTogether words the wait for the repository locks of a virtual save or of a delete (lockVirtualSaves): the first publishes that
// hold them are into a repository below one of the virtual repositories the write changes.
func servedTogether(name qname.Repo) string {
	return "The repository " + name.String() + ", or one served together with it, is being written to"
}

// changing is the wait for the row of the repository name in a lock that only other changes of it stand in the way of.
func changing(name qname.Repo) postgres.LockWait {
	return postgres.RepositoryWait("The repository " + name.String() + " is being changed")
}

// settingsChanging words the wait of a first publish's step for the settings it decides by, which a save or a delete holds.
const settingsChanging = "The settings of the repository, or of one served together with it, are being changed"

// rowLock is how a write locks its repository.
type rowLock int

const (
	// lockToSave takes the lock of the settings exclusively, then the row FOR NO KEY UPDATE: the write waits for the first publishes'
	// steps and the fills that decided by the settings, goes before those that come after it, and waits for nobody who only stores
	// something in the repository.
	lockToSave rowLock = iota
	// lockToRemove takes the lock of the settings, then the row FOR UPDATE, which the removal of the row in this transaction needs.
	lockToRemove
	// lockWhole takes the row FOR UPDATE and not the lock of the settings: the write waits for every open transaction that stores a row
	// naming the repository. Who shares the lock of the settings holds the row FOR KEY SHARE too, so the row alone orders the two.
	lockWhole
)

// lockRow locks the repository name for a write of its row, in the locks as chooses by its class and format; nil chooses lockToSave. The
// settings come before the row in every transaction that takes both (Q-ARCH-97070); held has them for an entry of a batch. No row when the
// repository does not exist.
func lockRow(ctx context.Context, tx meta.Tx, qs *q.Queries, held *heldLocks, name qname.Repo, as func(class Class, format string) rowLock) ([]q.Repository, error) {
	keys, err := qs.RepositoryLockKeys(ctx, q.RepositoryLockKeysParams{Project: name.Project, Key: name.Key})
	if err != nil || len(keys) == 0 {
		return nil, err
	}
	mode := lockToSave
	if as != nil {
		mode = as(Class(keys[0].Class), keys[0].Format)
	}
	busy := "The repository " + name.String() + " is being written to"
	if mode != lockWhole {
		if err := held.lockSettings(ctx, tx, keys[0].ID, busy); err != nil {
			return nil, err
		}
	}
	rows, err := postgres.TakeRows(ctx, postgres.RepositoryWait(busy), func() ([]q.Repository, error) {
		if mode == lockToSave {
			return qs.LockRepositoryForSave(ctx, q.LockRepositoryForSaveParams{Project: name.Project, Key: name.Key})
		}
		return qs.LockRepositoryByName(ctx, q.LockRepositoryByNameParams{Project: name.Project, Key: name.Key})
	})
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 && rows[0].ID != keys[0].ID {
		return nil, errReplaced()
	}
	return rows, nil
}

// lockForDeletion is how a delete locks its repository: a virtual one's row goes in the same transaction, every other delete only marks
// the row.
func lockForDeletion(class Class, _ string) rowLock {
	if class == Virtual {
		return lockToRemove
	}
	return lockToSave
}

// lockForUpdating is how an update locks its repository: a local one of a format whose writes hold a setting they read in their own
// transaction, in the body or in a pre-commit step (catalog.Facts.WritesHoldSettings), as a whole, because a change of that setting waits
// for every open write. Such a write shares the lock of the settings only at its commit, so an update that held that lock while it waits
// for the write would close a cycle.
func (s *Service) lockForUpdating(class Class, format string) rowLock {
	if info, ok := s.cat.Lookup(format); ok && info.WritesHoldSettings && class == Local {
		return lockWhole
	}
	return lockToSave
}

// lockRows locks the repositories of a project that keys name to save them, all their settings and then all their rows in id order, and
// returns their ids.
func lockRows(ctx context.Context, tx meta.Tx, qs *q.Queries, project string, keys []string) ([]int64, error) {
	ids, err := qs.RepositoryIDsByKeys(ctx, q.RepositoryIDsByKeysParams{Project: project, Keys: keys, UpstreamKeys: []string{}})
	if err != nil {
		return nil, err
	}
	busy := "A repository of the project " + project + " is being written to"
	if err := cluster.LockSettings(ctx, tx, ids, true, busy); err != nil {
		return nil, err
	}
	locked, err := postgres.TakeRows(ctx, postgres.RepositoryWait(busy), func() ([]int64, error) {
		return qs.LockRepositoriesForWrite(ctx, q.LockRepositoriesForWriteParams{Project: project, Keys: keys})
	})
	if err != nil {
		return nil, err
	}
	if !slices.Equal(ids, locked) {
		return nil, errReplaced()
	}
	return locked, nil
}

// errReplaced is a write whose repository was deleted, or created again, between the read of its id and the lock of its row: the
// settings' lock it holds is another repository's, and the runner runs the write again (meta.ErrConcurrentChange).
func errReplaced() error {
	return errConcurrent("The repository was deleted or created again while this change locked it; try again.")
}

// errConcurrent is a write that found what it locked changed: the runner runs it again (meta.ErrConcurrentChange), up to its bound, and
// then the caller reads detail.
func errConcurrent(detail string) error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, detail, errs.WithRetryAfter(time.Second), errs.WithCause(meta.ErrConcurrentChange))
}

// lockReferencing locks the rows of the virtual repositories that list the repository id, called name, and returns them.
func lockReferencing(ctx context.Context, qs *q.Queries, id int64, name qname.Repo) ([]q.ListReferencingVirtualsRow, error) {
	return postgres.TakeRows(ctx, postgres.RepositoryWait("A virtual repository that lists "+name.String()+" is being written to"),
		func() ([]q.ListReferencingVirtualsRow, error) { return qs.ListReferencingVirtuals(ctx, id) })
}

// HoldForWrite takes the row of the repository id FOR KEY SHARE for a write that locks a name's ownership row without holding a row
// of the repository or of a package: the removal of the repository takes its row first and the ownership rows of its domain last,
// and so does the write. A repository that has gone is 404.
func HoldForWrite(ctx context.Context, tx meta.Tx, id int64, name qname.Repo) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	rows, err := postgres.TakeRows(ctx, changing(name), func() ([]int64, error) { return qs.RepositoryKeyShare(ctx, id) })
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return notFound(name)
	}
	return nil
}

// shareProject locks the row of the project key FOR SHARE; no row when it does not exist.
func shareProject(ctx context.Context, qs *q.Queries, key string) ([]q.RepositoryProjectShareRow, error) {
	return postgres.TakeRows(ctx, postgres.ProjectWait(key), func() ([]q.RepositoryProjectShareRow, error) {
		return qs.RepositoryProjectShare(ctx, key)
	})
}
