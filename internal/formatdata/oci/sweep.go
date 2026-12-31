package oci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
)

// SweepJobKind is the periodic job of the local OCI repositories' unused content (R-OCI-018, R-OCI-019, Q-OCI-71): queue maintenance,
// exclusive, every hour. Its first phase removes the manifests no tag reached for the untagged-manifest retention (sweep_untagged.go),
// its second the blob items no manifest of their image name references. The blob object itself is collected by the garbage
// collection (R-STOR-024) once no item references it.
const SweepJobKind = "oci-sweep"

// SweepSchedule is the cron expression of the task, every hour at minute 0; maintenance.tasks.oci-sweep overrides it (R-STOR-025).
const SweepSchedule = "0 * * * *"

// SweepJobSpec is the registration of the kind. The composition root registers it with the handler of its sweeper, because the
// handler needs the item store and this package holds no package-level state (R-ARCH-032).
func SweepJobSpec(h jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3, Handler: h}
}

// SweepOptions configure [NewSweeper].
type SweepOptions struct {
	Store *Store
	// DB opens the transaction of each removal.
	DB meta.Runner
	// Items gives the item store; the function is called when a run needs it, because the store is built after the sweeper.
	// A nil answer fails the run.
	Items func() layersweep.Remover
	// Grace is oci.unreferenced_blob_grace: the age a blob item needs before it is swept.
	Grace time.Duration
	// Retention gives the installation's retention of untagged manifests at the start of a run (Store.UntaggedRetention); a
	// repository's own value wins over it, and each removal reads both again (untaggedRepo.unchanged). Nil leaves the manifest phase out.
	Retention func(ctx context.Context) (UntaggedRetention, error)
	// Now is the clock; nil is time.Now. A test sets it to age a blob without waiting.
	Now func() time.Time
	// Batch is the number of blob candidates read per statement; 0 is [layersweep.Batch].
	Batch int
	// Roots is the number of untagged roots of a name removed per transaction; 0 is 100.
	Roots int
	// Removed is told how many blob items a run removed in one repository, for the counter
	// quader_oci_sweep_blobs_removed_total (R-OCI-034); nil is ignored.
	Removed func(n int)
	// ManifestsRemoved is told how many manifests a transaction of the manifest phase removed, for the counter
	// quader_oci_sweep_manifests_removed_total; nil is ignored.
	ManifestsRemoved func(n int)
	Log              *slog.Logger
	// Record writes the row of a stored manifest again that lost it (Q-OCI-362); nil leaves the name to a person.
	Record layersweep.Record
}

// Sweeper is the job oci-sweep.
type Sweeper struct{ o SweepOptions }

// NewSweeper creates the sweeper.
func NewSweeper(o SweepOptions) (*Sweeper, error) {
	switch {
	case o.Store == nil || o.DB == nil || o.Items == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "oci-sweep: the sweeper needs the data port, a database and the item store")
	case o.Grace <= 0:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "oci-sweep: the grace period must be positive")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Roots <= 0 {
		o.Roots = untaggedRootsPerTx
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Sweeper{o: o}, nil
}

// SweepArgs are the arguments of a run, the body of POST /api/v1/system/tasks/oci-sweep/run; every member is optional.
type SweepArgs struct {
	// DryRun counts what the run would mark and remove and changes nothing: the operator's look before the first runs on an
	// installation that holds untagged manifests for long (W-82, R3).
	DryRun bool `json:"dryRun"`
}

// SweepResult is what a run records for the job API. In a dry run every count is what the run would have done.
type SweepResult struct {
	DryRun bool `json:"dryRun"`
	// Scanned is the number of blob candidates the run read, Removed the number of blob items it removed.
	Scanned int `json:"scanned"`
	Removed int `json:"removed"`
	// Kept is the number of blob candidates a manifest, an upload session or a concurrent change took out of the sweep between the scan
	// and the removal, and of those in a name the run left (Held).
	Kept int `json:"kept"`
	// ManifestsUnreachable is the number of manifests no tag reaches, marked or not; ManifestsMarked those the run marked for the
	// first time; ManifestsRemoved those it removed, cascade included; ManifestsKept the unreachable roots marked for longer than the
	// window that stay because they were pulled by digest, or created, within it (R-OCI-018).
	ManifestsUnreachable int `json:"manifestsUnreachable"`
	ManifestsMarked      int `json:"manifestsMarked"`
	ManifestsRemoved     int `json:"manifestsRemoved"`
	ManifestsKept        int `json:"manifestsKept"`
	// Bounded is set when the run stopped removing at MaxManifestsPerRun; the next run continues.
	Bounded bool `json:"bounded"`
	// Held are the repositories the run left in part, each with the reason: a Bastion's pulls by digest are not known (served.go), the
	// retention changed during the run (Q-ARCH-114060), or a name holds a manifest without its row (Q-OCI-71).
	Held []layersweep.HeldRepository `json:"held,omitempty"`
	// Paused is set when the deletion pause ended the run (ha-and-helm.md R-HA-025); the run after the pause does the rest.
	Paused bool `json:"paused,omitempty"`
}

func (r *SweepResult) add(o SweepResult) {
	r.Scanned += o.Scanned
	r.Removed += o.Removed
	r.Kept += o.Kept
	r.ManifestsUnreachable += o.ManifestsUnreachable
	r.ManifestsMarked += o.ManifestsMarked
	r.ManifestsRemoved += o.ManifestsRemoved
	r.ManifestsKept += o.ManifestsKept
	r.Bounded = r.Bounded || o.Bounded
	r.Held = append(r.Held, o.Held...)
	r.Paused = r.Paused || o.Paused
}

// Run is the handler of the kind. It is idempotent, as every handler is: a run that stops halfway leaves the rest to the next one.
func (s *Sweeper) Run(ctx context.Context, run *jobs.Run) error {
	var args SweepArgs
	if len(run.Args) > 0 {
		if err := json.Unmarshal(run.Args, &args); err != nil {
			return errs.E(errs.Invalid, errs.CodeInvalid, "oci-sweep: the arguments are no {\"dryRun\": bool}")
		}
	}
	res, err := s.Sweep(ctx, args)
	if err != nil {
		_ = run.SetResult(res) // what a run that failed did remove is still recorded
		return err
	}
	return run.SetResult(res)
}

// Sweep runs both phases in every local OCI repository: first the manifests no tag reached for the repository's retention
// (sweep_untagged.go, R-OCI-018), then the blob items older than the grace that no manifest of their name references (R-OCI-019), which the
// frame internal/formatdata/layersweep removes. While deletions are paused the run removes nothing and ends (ha-and-helm.md R-HA-025). A
// repository that fails, or a name in it, does not keep the others from being swept, nor the first phase the second; the run fails at its
// end.
func (s *Sweeper) Sweep(ctx context.Context, args SweepArgs) (SweepResult, error) {
	rm := s.o.Items()
	if rm == nil {
		return SweepResult{DryRun: args.DryRun}, errs.E(errs.Internal, errs.CodeInternal, "oci-sweep: this replica has not wired the item store")
	}
	before := s.o.Now().Add(-s.o.Grace)
	var instance UntaggedRetention
	if s.o.Retention != nil {
		var err error
		if !args.DryRun {
			err = s.o.Store.keepUntaggedRetention(ctx)
		}
		if err != nil {
			return SweepResult{DryRun: args.DryRun}, err
		}
		if instance, err = s.o.Retention(ctx); err != nil {
			return SweepResult{DryRun: args.DryRun}, err
		}
	}
	var repos []q.OCIUntaggedRepositoriesRow
	if err := s.o.Store.read(ctx, nil, func(qs *q.Queries) error {
		var err error
		repos, err = qs.OCIUntaggedRepositories(ctx)
		return err
	}); err != nil {
		return SweepResult{DryRun: args.DryRun}, err
	}
	total := SweepResult{DryRun: args.DryRun}
	budget := &untaggedBudget{left: MaxManifestsPerRun}
	var failed []error
	for _, r := range repos {
		if total.Paused {
			break
		}
		ref := items.RepoRef{ID: r.ID, Name: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, Class: "local", Format: "oci"}
		holds := &layersweep.Holds{Source: s.o.Store, Repo: ref, Task: SweepJobKind, Thing: "image", Log: s.o.Log, Record: s.o.Record}
		var err error
		if s.o.Retention != nil {
			ur := &untaggedRepo{ref: ref, instance: instance, window: untaggedWindow(int(r.RetentionDays), instance)}
			var why string
			if why, err = s.servedHold(ctx, ref.ID, ur.window); err == nil && why != "" {
				total.Held = append(total.Held, layersweep.HeldRepository{Repository: ref.Name.String(), Reason: why})
				s.o.Log.Info("oci-sweep held the untagged images of a repository: a Bastion's pulls are not known", "repository", ref.Name.String(), "reason", why)
			} else if err == nil {
				var got SweepResult
				got, err = s.sweepUntagged(ctx, rm, ur, holds, args.DryRun, budget)
				total.add(got)
			}
			if ur.left {
				total.Held = append(total.Held, layersweep.HeldRepository{Repository: ref.Name.String(), Reason: jobs.RetentionChanged})
				s.o.Log.Info("oci-sweep left the untagged images of a repository: its retention changed during the run", "repository", ref.Name.String())
			}
		}
		if ctx.Err() == nil && !total.Paused {
			got, lerr := layersweep.Sweep{
				DB: s.o.DB, Items: rm, Source: s.o.Store, Referenced: errs.CodeOCIReferenced, Holds: holds, Batch: s.o.Batch,
			}.Run(ctx, ref, before, args.DryRun)
			err = errors.Join(err, lerr)
			total.add(SweepResult{Scanned: got.Scanned, Removed: got.Removed, Kept: got.Kept, Paused: got.Paused})
			if got.Removed > 0 && s.o.Removed != nil && !args.DryRun {
				s.o.Removed(got.Removed)
			}
		}
		if !args.DryRun && !total.Paused {
			holds.Heal(ctx)
		}
		total.Held = append(total.Held, holds.Held()...)
		if err != nil {
			if ctx.Err() != nil {
				return total, err
			}
			// One repository that fails (a refusal of the hook, a lock timeout) does not keep the others from being swept; the run fails
			// at its end with every error, and the next run tries again.
			failed = append(failed, fmt.Errorf("repository %s: %w", ref.Name, err))
		}
	}
	if total.Removed > 0 || total.ManifestsRemoved > 0 || total.ManifestsMarked > 0 {
		s.o.Log.Info("oci-sweep", "dryRun", args.DryRun, "blobsRemoved", total.Removed, "blobsScanned", total.Scanned, "blobsKept", total.Kept,
			"manifestsUnreachable", total.ManifestsUnreachable, "manifestsMarked", total.ManifestsMarked,
			"manifestsRemoved", total.ManifestsRemoved, "manifestsKept", total.ManifestsKept, "bounded", total.Bounded)
	}
	if total.Paused {
		s.o.Log.Info("oci-sweep paused: deletions are paused")
	}
	return total, errors.Join(failed...)
}
