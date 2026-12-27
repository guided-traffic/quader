package repository

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// takeRepository runs lock, which takes locks a write of a repository needs and so waits for what is open in it, and answers a wait
// that ran out on a request with repository_busy; subject names what is being written to. PostgreSQL waits for the holders of a row one
// after the other, each a wait of its own for lock_timeout, so the wait ends at the session's lock_timeout (55P03) or, over them all,
// at the request's statement bound (57014). Both are the wait: the statement finds its rows by key and does nothing else. In a job,
// which has no such bound, the error is returned as it is (Q-ARCH-41250).
func takeRepository(ctx context.Context, subject string, lock func() error) error {
	start := time.Now()
	err := lock()
	if _, request := meta.StatementTimeout(ctx); !request || ctx.Err() != nil || !postgres.IsStatementTimeout(err) {
		return err
	}
	return repositoryBusy(err, subject, time.Since(start))
}

// repositoryBusy is the answer to a lock wait that ran out after waited. The cause keeps the database's words without its error: a lock
// timeout in the chain is read as the claim of an Idempotency-Key that another request holds (postgres.IsLockTimeout), and the delete
// of a repository takes such a key.
func repositoryBusy(err error, subject string, waited time.Duration) error {
	return errs.E(errs.Unavailable, errs.CodeRepositoryBusy,
		subject+" is being written to, so the change could not be made within "+strconv.FormatFloat(waited.Seconds(), 'f', 1, 64)+
			" s. Nothing was stored; try again in a moment.",
		errs.WithRetryAfter(time.Second), errs.WithCause(errors.New(err.Error())))
}

// servedTogether is the subject of takeRepository for the repository locks of a virtual save or of a delete (lockVirtualSaves): the first
// publishes that hold them are into a repository below one of the virtual repositories the write changes.
func servedTogether(name qname.Repo) string {
	return "The repository " + name.String() + ", or one served together with it,"
}

// lockRow locks the row of the repository name FOR UPDATE for its save or its delete; no row when it does not exist.
func lockRow(ctx context.Context, qs *q.Queries, name qname.Repo) (rows []q.Repository, err error) {
	err = takeRepository(ctx, "The repository "+name.String(), func() error {
		rows, err = qs.LockRepositoryByName(ctx, q.LockRepositoryByNameParams{Project: name.Project, Key: name.Key})
		return err
	})
	return rows, err
}
