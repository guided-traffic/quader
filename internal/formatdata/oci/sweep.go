package oci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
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

// sweepBatch is the number of candidates read per statement, and the most blobs of one image name removed in a transaction.
const sweepBatch = 200

// systemSweep is the actor of the removals the sweep makes: a removal that no request asked for (Q-OCI-24).
var systemSweep = audit.Actor{Kind: "system", Name: "removal"}

// Remover removes files in the transaction of the caller; *items.Store implements it. The removal runs the storage hook of the
// format, so a blob the sweep removes goes through the same refusals as one removed by hand (R-OCI-018).
type Remover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

// SweepOptions configure [NewSweeper].
type SweepOptions struct {
	Store *Store
	// DB opens the transaction of each removal.
	DB meta.Runner
	// Items gives the item store; the function is called when a run needs it, because the store is built after the sweeper.
	// A nil answer fails the run.
	Items func() Remover
	// Grace is oci.unreferenced_blob_grace: the age a blob item needs before it is swept.
	Grace time.Duration
	// Retention gives the installation's retention of untagged manifests at the start of a run (Store.UntaggedRetention); a
	// repository's own value wins over it. Nil leaves the manifest phase out.
	Retention func(ctx context.Context) (UntaggedRetention, error)
	// Now is the clock; nil is time.Now. A test sets it to age a blob without waiting.
	Now func() time.Time
	// Batch is the number of candidates read per statement; 0 is 200.
	Batch int
	// Removed is told how many blob items a run removed in one repository, for the counter
	// quader_oci_sweep_blobs_removed_total (R-OCI-034); nil is ignored.
	Removed func(n int)
	// ManifestsRemoved is told how many manifests a transaction of the manifest phase removed, for the counter
	// quader_oci_sweep_manifests_removed_total; nil is ignored.
	ManifestsRemoved func(n int)
	Log              *slog.Logger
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
	if o.Batch <= 0 {
		o.Batch = sweepBatch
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
	// and the removal.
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
	// Held are the repositories whose untagged images the run did not remove, because a Bastion's pulls by digest are not known (served.go).
	Held []HeldRepository `json:"held,omitempty"`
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
// (sweep_untagged.go, R-OCI-018), then the blob items older than the grace that no manifest of their name references (R-OCI-019). The
// blobs of one image name go in a transaction that first locks the package row of the name, as a manifest push does, and
// reads again whether a manifest references each and an upload session holds it: a push that committed a manifest between the scan
// and the removal keeps its blobs. The transaction writes one entry of the revocation journal for all of them, so a restored backup does not
// serve a layer the sweep took (Q-OCI-359). A repository that fails does not keep the others from being swept; the run fails at its end.
func (s *Sweeper) Sweep(ctx context.Context, args SweepArgs) (SweepResult, error) {
	rm := s.o.Items()
	if rm == nil {
		return SweepResult{DryRun: args.DryRun}, errs.E(errs.Internal, errs.CodeInternal, "oci-sweep: this replica has not wired the item store")
	}
	before := s.o.Now().Add(-s.o.Grace)
	var instance UntaggedRetention
	if s.o.Retention != nil {
		var err error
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
		ref := items.RepoRef{ID: r.ID, Name: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, Class: "local", Format: "oci"}
		var err error
		if s.o.Retention != nil {
			window := instance.Window()
			if r.RetentionDays >= 1 && r.RetentionDays <= MaxUntaggedRetentionDays {
				window = time.Duration(r.RetentionDays) * 24 * time.Hour
			}
			var why string
			if why, err = s.servedHold(ctx, ref.ID, window); err == nil && why != "" {
				total.Held = append(total.Held, HeldRepository{Repository: ref.Name.String(), Reason: why})
				s.o.Log.Info("oci-sweep held the untagged images of a repository: a Bastion's pulls are not known", "repository", ref.Name.String(), "reason", why)
			} else if err == nil {
				var got SweepResult
				got, err = s.sweepUntagged(ctx, rm, ref, window, args.DryRun, budget)
				total.add(got)
			}
		}
		if err == nil {
			var got SweepResult
			got, err = s.sweepRepo(ctx, rm, ref, before, args.DryRun)
			total.add(got)
			if got.Removed > 0 && s.o.Removed != nil && !args.DryRun {
				s.o.Removed(got.Removed)
			}
		}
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
	return total, errors.Join(failed...)
}

func (s *Sweeper) sweepRepo(ctx context.Context, rm Remover, ref items.RepoRef, before time.Time, dry bool) (SweepResult, error) {
	var res SweepResult
	after := ""
	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		batch, err := s.o.Store.UnreferencedBlobsAfter(ctx, ref.ID, before, after, s.o.Batch)
		if err != nil {
			return res, err
		}
		res.Scanned += len(batch)
		if dry {
			res.Removed += len(batch) // what the run would remove, without the re-check under the lock
		}
		for i := 0; i < len(batch) && !dry; {
			n := i + 1
			for n < len(batch) && batch[n].Name == batch[i].Name {
				n++
			}
			removed, err := s.removeBlobs(ctx, rm, ref, batch[i:n], before)
			if err != nil {
				return res, err
			}
			res.Removed += removed
			res.Kept += n - i - removed
			i = n
		}
		if len(batch) > 0 {
			after = batch[len(batch)-1].Path
		}
		if len(batch) < s.o.Batch {
			return res, nil
		}
	}
}

// removeBlobs removes blob items of one image name in a transaction, under the lock of the name's package row, and says how many went.
func (s *Sweeper) removeBlobs(ctx context.Context, rm Remover, ref items.RepoRef, blobs []rows.Blob, before time.Time) (int, error) {
	removed := 0
	err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		removed = 0
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		// The lock every writer of the name takes first (R-OCI-007): a manifest push that references this blob either committed its
		// references before this point or waits for the removal and finds the blob gone, which it answers with MANIFEST_BLOB_UNKNOWN.
		// A name that holds only blobs has no package row, and none is made for it (a row without a version is a row nobody reads): the blob
		// rows arbitrate there. A push holds the rows of its layers FOR SHARE until its own rows are written, so the removal below waits
		// for it, and the hook then reads the references it committed and refuses (R-OCI-007, Q-OCI-61).
		if _, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: ref.ID, Name: blobs[0].Name}); err != nil {
			return err
		}
		var paths []string
		for _, b := range blobs {
			still, err := s.o.Store.StillUnreferenced(ctx, tx, b, before)
			if err != nil {
				return err
			}
			if still {
				paths = append(paths, b.Path)
			}
		}
		if len(paths) == 0 {
			return nil
		}
		if err := rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: ref, Paths: paths, Actor: systemSweep, Journal: true}); err != nil {
			return err
		}
		removed = len(paths)
		return nil
	})
	var refused *errs.Error
	if errors.As(err, &refused) && refused.Code == errs.CodeOCIReferenced {
		if len(blobs) == 1 {
			// The hook of the removal found a reference a push committed while the removal waited for its blob row: the blob stays.
			return 0, nil
		}
		total := 0
		for i := range blobs { // one of them is referenced now; the others go on their own
			n, err := s.removeBlobs(ctx, rm, ref, blobs[i:i+1], before)
			if total += n; err != nil {
				return total, err
			}
		}
		return total, nil
	}
	return removed, err
}
