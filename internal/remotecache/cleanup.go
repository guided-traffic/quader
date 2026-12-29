// Package remotecache holds the task remote-cache-cleanup (storage.md R-STOR-045): it removes the cached files and the metadata entries
// of a remote repository that no client used for the repository's remote.cache.unusedRetentionHours (repositories-and-proxy.md
// R-REPO-046). A remote keeps everything by default (D11: what the upstream deleted stays served); only a repository whose period an
// operator set, or the product's fixed period of upstream/scanner-trivy (Q-VULN-175), loses unused content. What the upstream no longer
// has does not come back after its removal. Every batch reads the period again under the lock of the repository's settings; where it changed
// the run leaves the repository (architecture.md Q-ARCH-114060).
package remotecache

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/repository"
)

// TaskName is the task and the kind of its jobs.
const TaskName = "remote-cache-cleanup"

// Schedule is the task's default schedule, daily at 03:00 UTC; maintenance.tasks.remote-cache-cleanup overrides it (R-STOR-025).
const Schedule = "0 3 * * *"

// KindSpec is the registration of the kind: queue maintenance, one run at a time, three attempts; a run that stops continues from its
// checkpoint.
func KindSpec(h jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3, Handler: h}
}

// Actor is who the removals name in the audit trail.
var Actor = audit.Actor{Kind: "system", Name: TaskName}

// batchSize is the number of files, or of metadata entries, read and removed per transaction.
const batchSize = 500

// Remover removes files in the caller's transaction; *items.Store implements it.
type Remover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

// Documents drops, in the transaction that removed metadata entries of a repository, the rows the repository's format parsed from the
// removed documents (storage.md R-STOR-045, Q-STOR-787): paths and variants are the removed entries', in the same order; evidence is true
// when a setting the documents were checked with changed (DropDocuments). *formathost.Hooks implements it.
type Documents interface {
	OnDocumentsRemoved(ctx context.Context, tx meta.Tx, repo items.RepoRef, paths, variants []string, evidence bool) error
}

// Lister lists every repository with its resolved settings.
type Lister interface {
	List(ctx context.Context) ([]repository.Repository, error)
}

// Options configure [New].
type Options struct {
	DB meta.Runner
	// Repos lists the repositories with their resolved settings; *repository.SnapshotReader implements it.
	Repos Lister
	// Items gives the item store when a run starts (it is built after the task's registration); nil fails the run.
	Items func() Remover
	// Documents gives the format hooks when a run starts (they are built after the task's registration); nil fails the run.
	Documents func() Documents
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Batch is the number of files, or of metadata entries, per transaction; 0 is 500.
	Batch int
	// Removed is told how many files a batch removed, for the counter; nil is ignored.
	Removed func(n int)
	Log     *slog.Logger
}

// Cleaner runs the task.
type Cleaner struct{ o Options }

// New creates the cleaner.
func New(o Options) (*Cleaner, error) {
	if o.DB == nil || o.Repos == nil || o.Items == nil || o.Documents == nil {
		return nil, errors.New("remote-cache-cleanup: the task needs a database, the repositories, the item store and the format hooks")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Batch <= 0 {
		o.Batch = batchSize
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Cleaner{o: o}, nil
}

// Result is what a run records for the job API.
type Result struct {
	// Repositories is the number of remote repositories with a period the run walked; Removed the files it removed, Entries the metadata
	// entries.
	Repositories int `json:"repositories"`
	Removed      int `json:"removed"`
	Entries      int `json:"entries"`
	// Paused is set when the deletion pause (R-HA-025) stopped the run; the next run continues.
	Paused bool `json:"paused,omitempty"`
	// Held are the repositories the run left: a Bastion's downloads are not known (served.go), or the period changed during the run.
	Held []HeldRepository `json:"held,omitempty"`
}

// Checkpoint is where a run that stopped continues: the repository and the path after which the next batch starts.
type Checkpoint struct {
	Repo int64  `json:"repo"`
	Path string `json:"path"`
}

// Run is the handler of the kind.
func (c *Cleaner) Run(ctx context.Context, run *jobs.Run) error {
	var cp Checkpoint
	if _, err := run.LoadCheckpoint(&cp); err != nil {
		return err
	}
	res, err := c.Clean(ctx, cp, func(cp Checkpoint) error { return run.SaveCheckpoint(ctx, cp) })
	if serr := run.SetResult(res); err == nil {
		err = serr
	}
	return err
}

// Clean removes, repository by repository in the order of their IDs, the files and then the metadata entries unused for the repository's
// period, in batches of their own transactions. It reads the deletion pause before every batch and checkpoints after each batch of files,
// so that a drained run continues on another worker; the metadata entries need no checkpoint, since a removed one is no candidate any
// more. The replica's list chooses the repositories, the stored settings say their period. A repository that fails, or a file in it, does
// not keep the others from being cleaned; the run fails at its end.
func (c *Cleaner) Clean(ctx context.Context, from Checkpoint, save func(Checkpoint) error) (Result, error) {
	var res Result
	rm := c.o.Items()
	if rm == nil {
		return res, errors.New("remote-cache-cleanup: this replica has not wired the item store")
	}
	docs := c.o.Documents()
	if docs == nil {
		return res, errors.New("remote-cache-cleanup: this replica has not wired the format hooks")
	}
	repos, err := c.o.Repos.List(ctx)
	if err != nil {
		return res, err
	}
	repos = slices.Clone(repos)
	slices.SortFunc(repos, func(a, b repository.Repository) int { return cmp.Compare(a.NumericID(), b.NumericID()) })
	var failed []error
	for _, repo := range repos {
		if st, ok := repo.Remote(); !ok || st.Cache.UnusedRetentionHours <= 0 || repo.NumericID() < from.Repo {
			continue
		}
		p := &period{repo: repo}
		if p.hours, err = c.storedHours(ctx, repo.NumericID()); err != nil {
			if ctx.Err() != nil {
				return res, err
			}
			failed = append(failed, fmt.Errorf("repository %s: %w", repo.Name, err))
			continue
		}
		if p.hours <= 0 {
			continue
		}
		res.Repositories++
		after := ""
		if repo.NumericID() == from.Repo {
			after = from.Path
		}
		before := c.o.Now().Add(-time.Duration(p.hours) * time.Hour)
		why, err := c.servedHold(ctx, repo.NumericID(), before)
		if err == nil && why != "" {
			res.Held = append(res.Held, HeldRepository{Repository: repo.Name.String(), Reason: why})
			c.o.Log.Info("remote-cache-cleanup held a repository: a Bastion's downloads are not known", "repository", repo.Name.String(), "reason", why)
			continue
		}
		var n, m int
		var paused bool
		if err == nil {
			n, paused, err = c.cleanRepo(ctx, rm, p, before, after, save)
			if ctx.Err() == nil && !paused && !p.changed {
				// A document's recorded use trails its last use by up to proxy.UseLag (Q-REPO-600).
				var derr error
				m, paused, derr = c.cleanEntries(ctx, docs, p, before.Add(-proxy.UseLag))
				err = errors.Join(err, derr)
			}
			if p.changed {
				res.Held = append(res.Held, HeldRepository{Repository: repo.Name.String(), Reason: jobs.RetentionChanged})
				c.o.Log.Info("remote-cache-cleanup left a repository: its retention changed during the run", "repository", repo.Name.String())
			}
		}
		res.Removed += n
		res.Entries += m
		if paused {
			res.Paused = true
			return res, nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return res, err
			}
			failed = append(failed, fmt.Errorf("repository %s: %w", repo.Name, err))
		}
	}
	if res.Removed > 0 || res.Entries > 0 {
		c.o.Log.Info("remote-cache-cleanup removed unused cached content", "removed", res.Removed, "entries", res.Entries, "repositories", res.Repositories)
	}
	return res, errors.Join(failed...)
}

// period is a repository of a run with the period the run started it with.
type period struct {
	repo  repository.Repository
	hours int
	// changed is set when a batch found another period: the run removes nothing more in the repository.
	changed bool
}

// storedHours reads the repository's period in hours, 0 for none and for a repository that is gone.
func (c *Cleaner) storedHours(ctx context.Context, repoID int64) (int, error) {
	hours := 0
	err := c.o.DB.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		rows, err := q.New(ptx).RemoteCacheRetention(ctx, repoID)
		hours = hoursOf(rows)
		return err
	})
	return hours, err
}

// hoursOf is the period in rows, the rows of RemoteCacheRetention: 0 for none and for a repository that is gone.
func hoursOf(rows []int32) int {
	if len(rows) != 1 {
		return 0
	}
	return int(rows[0])
}

// samePeriod says whether rows, the rows of RemoteCacheRetention, still give the period in hours a run started the repository with.
func samePeriod(rows []int32, hours int) bool { return hoursOf(rows) == hours }

// batch runs remove in a transaction of its own, unless deletions are paused or the repository's period changed: it shares the lock of the
// repository's settings to the end of the transaction and reads the period in the next statement, so a save that comes later waits for the
// batch. It answers whether deletions are paused; a changed period is kept in p.
func (c *Cleaner) batch(ctx context.Context, p *period, remove func(tx meta.Tx, qs *q.Queries) error) (bool, error) {
	paused, changed := false, false
	err := c.o.DB.InTx(ctx, func(tx meta.Tx) error {
		paused, changed = false, false
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		qs := q.New(ptx)
		at, err := qs.DeletionsPaused(ctx)
		if err != nil {
			return err
		}
		if paused = len(at) > 0; paused {
			return nil
		}
		if err := cluster.LockSettings(ctx, tx, []int64{p.repo.NumericID()}, false, "The settings of the repository are being changed"); err != nil {
			return err
		}
		rows, err := qs.RemoteCacheRetention(ctx, p.repo.NumericID())
		if err != nil {
			return err
		}
		if changed = !samePeriod(rows, p.hours); changed {
			return nil
		}
		return remove(tx, qs)
	})
	p.changed = err == nil && changed
	return paused, err
}

var errForeignTx = errors.New("remote-cache-cleanup: the transaction is not one of internal/meta/postgres")

// cleanRepo removes the unused files of one repository. The files of a batch that fails are tried one by one, so that one file its format
// refuses to let go stays alone; the walk goes on and fails at its end.
func (c *Cleaner) cleanRepo(ctx context.Context, rm Remover, p *period, before time.Time, after string, save func(Checkpoint) error) (int, bool, error) {
	removed, single := 0, 0
	var failed jobs.Failures
	for {
		rows := c.o.Batch
		if single > 0 {
			rows = 1
			single--
		}
		if err := ctx.Err(); err != nil {
			return removed, false, err
		}
		var paths []string
		paused, err := c.batch(ctx, p, func(tx meta.Tx, qs *q.Queries) error {
			var err error
			paths, err = qs.RemoteCacheUnused(ctx, q.RemoteCacheUnusedParams{
				RepoID: p.repo.NumericID(), AfterPath: after, Before: before.UTC().Format(time.RFC3339Nano), MaxRows: int32(rows), //nolint:gosec // bounded by the option
			})
			if err != nil || len(paths) == 0 {
				return err
			}
			return rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: items.RepoOf(p.repo), Paths: paths, Actor: Actor})
		})
		switch {
		case paused || p.changed || (err == nil && len(paths) == 0):
			return removed, paused, failed.Err()
		case err != nil && len(paths) > 1 && ctx.Err() == nil:
			single = len(paths)
			continue
		case err != nil && (len(paths) == 0 || !failed.Add(ctx, fmt.Errorf("%s: %w", paths[0], err))):
			return removed, false, err
		case err != nil:
			after = paths[0]
			continue
		}
		removed += len(paths)
		if c.o.Removed != nil {
			c.o.Removed(len(paths))
		}
		after = paths[len(paths)-1]
		if err := save(Checkpoint{Repo: p.repo.NumericID(), Path: after}); err != nil {
			return removed, false, err
		}
		if len(paths) < rows {
			return removed, false, failed.Err()
		}
	}
}

// cleanEntries removes the metadata entries of the repository unused since before, in batches of their own transactions, each read
// after the deletion pause. An entry is a cache entry only: its removal is no artifact's, so it writes no audit event, and the blob of its
// document is collected by R-STOR-024 once nothing else references it. The rows the format parsed from the removed documents go in the
// batch's transaction (docs, storage.md R-STOR-045): a format's failure rolls the batch back, and the entries stay for the next run.
func (c *Cleaner) cleanEntries(ctx context.Context, docs Documents, p *period, before time.Time) (int, bool, error) {
	removed := 0
	for {
		if err := ctx.Err(); err != nil {
			return removed, false, err
		}
		var gone []q.RemoteCacheUnusedEntriesDeleteRow
		paused, err := c.batch(ctx, p, func(tx meta.Tx, qs *q.Queries) error {
			var err error
			gone, err = qs.RemoteCacheUnusedEntriesDelete(ctx, q.RemoteCacheUnusedEntriesDeleteParams{
				RepoID: p.repo.NumericID(), Before: before.UTC().Format(time.RFC3339Nano), MaxRows: int32(c.o.Batch), //nolint:gosec // bounded by the option
			})
			if err != nil || len(gone) == 0 {
				return err
			}
			paths, variants := make([]string, len(gone)), make([]string, len(gone))
			for i, g := range gone {
				paths[i], variants[i] = g.Path, g.Variant
			}
			return docs.OnDocumentsRemoved(ctx, tx, items.RepoOf(p.repo), paths, variants, false)
		})
		if err != nil || paused || p.changed {
			return removed, paused, err
		}
		removed += len(gone)
		if len(gone) < c.o.Batch {
			return removed, false, nil
		}
	}
}
