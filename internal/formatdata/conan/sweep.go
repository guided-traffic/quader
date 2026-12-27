package conan

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/qname"
)

// The sweep of unfinished uploads (formats/conan.md R-CONAN-014, Q-CONAN-10490). A revision of a local repository whose manifest never
// arrived is served to nobody, and its files count in the quota. Once UnfinishedKeep has passed since its last file arrived, the sweep moves
// its files to the trash can, one deletion per revision, through the item store and with the system actor removal:
//
//	revisions by row ─▶ unfinished and old ─▶ one transaction: package, files, revision locked ─▶ still both ─▶ the trash can
//	                                                                                          └▶ a file arrived meanwhile: kept
//
// Every upload of a file locks the revision's row and notes the time, a repeated upload of the same bytes too, so an upload that goes on is
// never swept.

// SweepJobKind is the job of the sweep: queue maintenance, exclusive, once a day.
const SweepJobKind = "conan-sweep"

// SweepSchedule is the cron expression of the task, every day at 03:35; maintenance.tasks.conan-sweep overrides it (R-OPS-019).
const SweepSchedule = "35 3 * * *"

// UnfinishedKeep is how long an unfinished upload stays after its last file arrived. A constant: the trash can keeps what the sweep takes
// for its own time after that, and a retry of an upload comes within minutes.
const UnfinishedKeep = 7 * 24 * time.Hour

// MaxFilesPerRun bounds the files one run removes; the next run continues.
const MaxFilesPerRun = 10000

// sweepBatch is the number of revisions read per statement.
const sweepBatch = 1000

// systemRemoval is the actor of the removals the sweep makes: a removal no request asked for, as maven-sweep's.
var systemRemoval = audit.Actor{Kind: "system", Name: "removal"}

// SweepJobSpec is the registration of the kind. The composition root registers it with the handler of its sweeper, because the handler
// needs the item store and this package holds no package-level state (R-ARCH-032).
func SweepJobSpec(h jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3, Handler: h}
}

// Remover removes files in the transaction of the caller; *items.Store implements it.
type Remover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

// SweepOptions configure [NewSweeper].
type SweepOptions struct {
	Store *Store
	// DB opens the transaction of each revision.
	DB meta.Runner
	// Items gives the item store; the function is called when a run needs it, because the store is built after the sweeper. A nil answer
	// fails the run.
	Items func() Remover
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Batch is the number of revisions read per statement; 0 is 1000.
	Batch int
	// Removed counts the unfinished uploads a run removed, quader_conan_sweep_uploads_removed_total; nil is ignored. A dry run counts
	// nothing.
	Removed func(n int)
	Log     *slog.Logger
}

// Sweeper is the job conan-sweep.
type Sweeper struct{ o SweepOptions }

// NewSweeper creates the sweeper.
func NewSweeper(o SweepOptions) (*Sweeper, error) {
	if o.Store == nil || o.DB == nil || o.Items == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "conan-sweep: the sweeper needs the data port, a database and the item store")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Batch <= 0 {
		o.Batch = sweepBatch
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Removed == nil {
		o.Removed = func(int) {}
	}
	return &Sweeper{o: o}, nil
}

// SweepArgs are the arguments of a run, the body of POST /api/v1/system/tasks/conan-sweep/run; every member is optional.
type SweepArgs struct {
	// DryRun counts what the run would remove and changes nothing.
	DryRun bool `json:"dryRun"`
}

// SweepResult is what a run records for the job API. In a dry run the counts of removals are what the run would remove.
type SweepResult struct {
	DryRun bool `json:"dryRun"`
	// Unfinished is the number of unfinished uploads the run found, due or not.
	Unfinished int `json:"unfinished"`
	// UploadsRemoved and FilesRemoved count the unfinished uploads the run moved to the trash can and their files.
	UploadsRemoved int `json:"uploadsRemoved"`
	FilesRemoved   int `json:"filesRemoved"`
	// Bounded is set when the run stopped at MaxFilesPerRun; the next run continues.
	Bounded bool `json:"bounded"`
	// Paused is set when the deletion pause ended the run (ha-and-helm.md R-HA-025); the run after the pause does the rest.
	Paused bool `json:"paused,omitempty"`
}

// Run is the handler of the kind. It is idempotent, as every handler is: a run that stops halfway leaves the rest to the next one.
func (s *Sweeper) Run(ctx context.Context, run *jobs.Run) error {
	var args SweepArgs
	if len(run.Args) > 0 {
		if err := json.Unmarshal(run.Args, &args); err != nil {
			return errs.E(errs.Invalid, errs.CodeInvalid, "conan-sweep: the arguments are no {\"dryRun\": bool}")
		}
	}
	res, err := s.Sweep(ctx, args)
	if err != nil {
		_ = run.SetResult(res) // what a run that failed did remove is still recorded
		return err
	}
	return run.SetResult(res)
}

// Sweep walks the revisions of every local Conan repository by row, a batch per statement, until the run's budget of files is spent. While
// deletions are paused the run removes nothing and ends (ha-and-helm.md R-HA-025). A revision that fails does not keep the next one from its
// turn; the walk fails at its end.
func (s *Sweeper) Sweep(ctx context.Context, args SweepArgs) (SweepResult, error) {
	total := SweepResult{DryRun: args.DryRun}
	rm := s.o.Items()
	if rm == nil {
		return total, errs.E(errs.Internal, errs.CodeInternal, "conan-sweep: this replica has not wired the item store")
	}
	before := s.o.Now().Add(-UnfinishedKeep)
	var failed jobs.Failures
	after, last := int64(0), false
	for !last && !total.Bounded && !total.Paused {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		var rs []q.ConanSweepRevisionsRow
		if err := s.o.Store.run(ctx, nil, func(qs *q.Queries) (err error) {
			rs, err = qs.ConanSweepRevisions(ctx, q.ConanSweepRevisionsParams{
				Before: stamp(before), Manifest: manifest.FileName, AfterID: after, MaxRows: atMost(s.o.Batch),
			})
			return err
		}); err != nil {
			return total, err
		}
		if last = len(rs) < s.o.Batch; len(rs) > 0 {
			after = rs[len(rs)-1].ID
		}
		if err := s.sweepBatch(ctx, rm, rs, before, &total, &failed); err != nil {
			return total, err
		}
	}
	if total.Paused {
		s.o.Log.Info("conan-sweep paused: deletions are paused")
	}
	if total.FilesRemoved > 0 {
		s.o.Log.Info("conan-sweep", "dryRun", args.DryRun, "unfinished", total.Unfinished, "uploadsRemoved", total.UploadsRemoved,
			"filesRemoved", total.FilesRemoved, "bounded", total.Bounded)
	}
	return total, failed.Err()
}

// sweepBatch sweeps the unfinished uploads among the revisions of one statement.
func (s *Sweeper) sweepBatch(ctx context.Context, rm Remover, rs []q.ConanSweepRevisionsRow, before time.Time, total *SweepResult, failed *jobs.Failures) error {
	for _, r := range rs {
		if !r.Unfinished {
			continue
		}
		total.Unfinished++
		if !r.Old {
			continue
		}
		if err := s.sweepRevision(ctx, rm, r, before, total); err != nil {
			err = fmt.Errorf("repository %s/%s: %s/%s: %w", r.ProjectKey, r.RepoKey, r.Name, r.Version, err)
			if !failed.Add(ctx, err) {
				return err
			}
		}
		if total.Bounded || total.Paused {
			return nil
		}
	}
	return nil
}

// sweepRevision moves the files of one unfinished upload to the trash can in one transaction. It locks the package's row, the files and the
// revision's row, in the order every removal takes them, and decides again under the locks: an upload that stored a file meanwhile, or
// finished the revision, keeps it. A dry run reads without a lock and removes nothing.
func (s *Sweeper) sweepRevision(ctx context.Context, rm Remover, r q.ConanSweepRevisionsRow, before time.Time, total *SweepResult) error {
	var files int
	var bounded, paused bool
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		files, bounded, paused = 0, false, false
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		var paths []string
		if total.DryRun {
			fs, err := qs.ConanFiles(ctx, r.ID)
			for _, f := range fs {
				paths = append(paths, f.Stored)
			}
			if err != nil {
				return err
			}
		} else {
			if paused, err = layersweep.Paused(ctx, tx); err != nil || paused {
				return err
			}
			if paths, err = unfinishedLocked(ctx, qs, r, before); err != nil {
				return err
			}
		}
		if total.FilesRemoved > 0 && total.FilesRemoved+len(paths) > MaxFilesPerRun {
			bounded = true
			return nil
		}
		if files = len(paths); total.DryRun || files == 0 {
			return nil
		}
		ref := items.RepoRef{ID: r.RepoID, Name: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, Class: "local", Format: "conan"}
		return rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: ref, Paths: paths, Actor: systemRemoval, Trash: true, Cause: items.CauseUnfinished})
	})
	if err != nil {
		return err
	}
	total.Bounded, total.Paused = bounded, paused
	if files == 0 {
		return nil
	}
	total.UploadsRemoved++
	total.FilesRemoved += files
	if !total.DryRun {
		s.o.Removed(1)
	}
	return nil
}

// unfinishedLocked locks the package's row, the live files of the revision and its row, and returns the paths of the files, none when the
// revision is held by now or a file of it arrived since before.
func unfinishedLocked(ctx context.Context, qs *q.Queries, r q.ConanSweepRevisionsRow, before time.Time) ([]string, error) {
	if _, err := packages.Insert(ctx, qs, r.RepoID, r.Name, r.Name); err != nil {
		return nil, err
	}
	if _, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: r.RepoID, Name: r.Name}); err != nil {
		return nil, err
	}
	paths, err := qs.ConanSweepLockFiles(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	still, err := qs.ConanSweepLockRevision(ctx, q.ConanSweepLockRevisionParams{ID: r.ID, Before: stamp(before)})
	if err != nil || len(still) == 0 {
		return nil, err
	}
	now, found, err := revision(ctx, qs, rows.Key{
		RepoID: r.RepoID, Name: r.Name, Version: r.Version, RRev: r.Rrev, PackageID: r.PackageID, PRev: r.Prev,
	})
	if err != nil || !found || now.Held {
		return nil, err
	}
	return paths, nil
}

// stamp is a time as the statements take it.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
