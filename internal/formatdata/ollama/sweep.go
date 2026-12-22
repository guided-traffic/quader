package ollama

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

// SweepJobKind is the periodic job of the local Ollama repositories' unused files (R-OLL-020, Q-OLL-80): queue maintenance, exclusive,
// every hour. It removes the configs, the layers and the list's children that no manifest of their model name names, one in the trash can
// included: what the last deletion of two models that shared a layer left, and what a push left that broke off before its manifest. The
// blob object itself is collected by the garbage collection (R-STOR-024) once no item references it.
const SweepJobKind = "ollama-sweep"

// SweepSchedule is the cron expression of the task, every hour at minute 45 (oci-sweep runs at minute 0, maven-sweep at 30);
// maintenance.tasks.ollama-sweep overrides it (R-STOR-025).
const SweepSchedule = "45 * * * *"

// SweepJobSpec is the registration of the kind. The composition root registers it with the handler of its sweeper, because the handler
// needs the item store and this package holds no package-level state (R-ARCH-032).
func SweepJobSpec(h jobs.Handler) jobs.KindSpec {
	return jobs.KindSpec{Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3, Handler: h}
}

// SweepOptions configure [NewSweeper].
type SweepOptions struct {
	Store *Store
	// DB opens the transaction of each removal.
	DB meta.Runner
	// Items gives the item store; the function is called when a run needs it, because the store is built after the sweeper. A nil answer
	// fails the run.
	Items func() layersweep.Remover
	// Grace is oci.unreferenced_blob_grace, which holds for both registries (Q-OLL-80): the age a file needs before it is swept.
	Grace time.Duration
	// Now is the clock; nil is time.Now. A test sets it to age a file without waiting.
	Now func() time.Time
	// Batch is the number of candidates read per statement; 0 is [layersweep.Batch].
	Batch int
	// Removed is told how many files a run removed in one repository, for the counter quader_ollama_sweep_blobs_removed_total; nil is
	// ignored. A dry run counts nothing.
	Removed func(n int)
	Log     *slog.Logger
	// Record writes the row of a stored manifest again that lost it (Q-OCI-362); nil leaves the name to a person.
	Record layersweep.Record
}

// Sweeper is the job ollama-sweep.
type Sweeper struct{ o SweepOptions }

// NewSweeper creates the sweeper.
func NewSweeper(o SweepOptions) (*Sweeper, error) {
	switch {
	case o.Store == nil || o.DB == nil || o.Items == nil:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "ollama-sweep: the sweeper needs the data port, a database and the item store")
	case o.Grace <= 0:
		return nil, errs.E(errs.Internal, errs.CodeInternal, "ollama-sweep: the grace period must be positive")
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Removed == nil {
		o.Removed = func(int) {}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Sweeper{o: o}, nil
}

// SweepArgs are the arguments of a run, the body of POST /api/v1/system/tasks/ollama-sweep/run; every member is optional.
type SweepArgs struct {
	// DryRun counts what the run would remove and changes nothing.
	DryRun bool `json:"dryRun"`
}

// SweepResult is what a run records for the job API. In a dry run Removed is what the run would remove.
type SweepResult struct {
	DryRun bool `json:"dryRun"`
	// Scanned is the number of candidates the run read, Removed the number of files it removed; a list's child it removed takes its own
	// layers along, which are not counted.
	Scanned int `json:"scanned"`
	Removed int `json:"removed"`
	// Kept is the number of candidates a manifest, an upload session or a concurrent change took out of the sweep between the scan and the
	// removal, and of those in a name the run left (Held).
	Kept int `json:"kept"`
	// Held are the repositories where the run left the files of a name, because a model stored there has no row (Q-OLL-80).
	Held []layersweep.HeldRepository `json:"held,omitempty"`
	// Paused is set when the deletion pause ended the run (ha-and-helm.md R-HA-025); the run after the pause does the rest.
	Paused bool `json:"paused,omitempty"`
}

// Run is the handler of the kind. It is idempotent, as every handler is: a run that stops halfway leaves the rest to the next one.
func (s *Sweeper) Run(ctx context.Context, run *jobs.Run) error {
	var args SweepArgs
	if len(run.Args) > 0 {
		if err := json.Unmarshal(run.Args, &args); err != nil {
			return errs.E(errs.Invalid, errs.CodeInvalid, "ollama-sweep: the arguments are no {\"dryRun\": bool}")
		}
	}
	res, err := s.Sweep(ctx, args)
	if err != nil {
		_ = run.SetResult(res) // what a run that failed did remove is still recorded
		return err
	}
	return run.SetResult(res)
}

// Sweep runs the frame internal/formatdata/layersweep in every local Ollama repository. A repository that fails does not keep the others
// from being swept; the run fails at its end with every error, and the next run tries again.
func (s *Sweeper) Sweep(ctx context.Context, args SweepArgs) (SweepResult, error) {
	total := SweepResult{DryRun: args.DryRun}
	rm := s.o.Items()
	if rm == nil {
		return total, errs.E(errs.Internal, errs.CodeInternal, "ollama-sweep: this replica has not wired the item store")
	}
	before := s.o.Now().Add(-s.o.Grace)
	var repos []q.OllamaSweepRepositoriesRow
	if err := s.o.Store.read(ctx, nil, func(qs *q.Queries) (err error) {
		repos, err = qs.OllamaSweepRepositories(ctx)
		return err
	}); err != nil {
		return total, err
	}
	var failed []error
	for _, r := range repos {
		ref := items.RepoRef{ID: r.ID, Name: qname.Repo{Project: r.ProjectKey, Key: r.RepoKey}, Class: "local", Format: "ollama"}
		holds := &layersweep.Holds{Source: s.o.Store, Repo: ref, Task: SweepJobKind, Thing: "model", Log: s.o.Log, Record: s.o.Record}
		got, err := layersweep.Sweep{
			DB: s.o.DB, Items: rm, Source: s.o.Store, Referenced: errs.CodeOllamaReferenced, Holds: holds, Batch: s.o.Batch,
		}.Run(ctx, ref, before, args.DryRun)
		if !args.DryRun && !got.Paused {
			holds.Heal(ctx)
		}
		total.Held = append(total.Held, holds.Held()...)
		total.Scanned += got.Scanned
		total.Removed += got.Removed
		total.Kept += got.Kept
		if !args.DryRun {
			s.o.Removed(got.Removed)
		}
		if err != nil {
			if ctx.Err() != nil {
				return total, err
			}
			failed = append(failed, fmt.Errorf("repository %s: %w", ref.Name, err))
		}
		if total.Paused = got.Paused; total.Paused {
			s.o.Log.Info("ollama-sweep paused: deletions are paused")
			break
		}
	}
	if total.Removed > 0 {
		s.o.Log.Info("ollama-sweep", "dryRun", args.DryRun, "removed", total.Removed, "scanned", total.Scanned, "kept", total.Kept)
	}
	return total, errors.Join(failed...)
}

var _ layersweep.Source = (*Store)(nil)

// UnnamedLayers implements [layersweep.Source]: the blob items of the repository that no manifest of their model name names, live or in the
// trash can, and that are older than before (R-OLL-020).
func (s *Store) UnnamedLayers(ctx context.Context, repoID int64, before time.Time, after string, limit int) ([]layersweep.Layer, error) {
	var out []layersweep.Layer
	err := s.read(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.OllamaUnnamedBlobs(ctx, q.OllamaUnnamedBlobsParams{
			RepoID: repoID, AfterPath: after, Before: before.UTC().Format(time.RFC3339Nano), MaxRows: int32(limit), //nolint:gosec // bounded by the caller
		})
		if err != nil {
			return err
		}
		out = make([]layersweep.Layer, 0, len(rs))
		for _, r := range rs {
			if len(r.Digest) == 32 {
				out = append(out, layersweep.Layer{Name: r.Name, Digest: [32]byte(r.Digest), Path: r.Path})
			}
		}
		return nil
	})
	return out, err
}

// Unrecorded implements [layersweep.Source].
func (s *Store) Unrecorded(ctx context.Context, tx meta.Tx, repoID int64, name string, trash bool) (out []layersweep.Manifest, err error) {
	err = s.read(ctx, tx, func(qs *q.Queries) error {
		rs, err := qs.OllamaUnrecordedManifests(ctx, q.OllamaUnrecordedManifestsParams{RepoID: repoID, Name: name, Trash: trash})
		out = make([]layersweep.Manifest, len(rs))
		for i, r := range rs {
			out[i] = layersweep.Manifest(r)
		}
		return err
	})
	return out, err
}

// StillUnnamed implements [layersweep.Source].
func (s *Store) StillUnnamed(ctx context.Context, tx meta.Tx, repoID int64, l layersweep.Layer, before time.Time) (bool, error) {
	qs, err := txQueries(tx)
	if err != nil {
		return false, err
	}
	return qs.OllamaBlobStillUnnamed(ctx, q.OllamaBlobStillUnnamedParams{
		RepoID: repoID, Name: l.Name, Digest: l.Digest[:], Path: l.Path, Before: before.UTC().Format(time.RFC3339Nano),
	})
}
