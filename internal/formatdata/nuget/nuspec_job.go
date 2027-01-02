package nuget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formats/nuget/nupkg"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// NuspecJobKind is the job that stores the .nuspec of a copied version out of its .nupkg (formats/nuget.md Q-NUGET-193): a copy from a
// remote takes the .nupkg alone and reads no byte, so the target's flat container would answer the version's .nuspec with 404. Queue
// index, exclusive per version (dedup key NuspecJobKind + ":" + version id, R-ARCH-016), enqueued in the copy's transaction; the copy's
// request extracts its first versions itself once it committed (nuspec_now.go).
const NuspecJobKind = "nuget-nuspec-extract"

// Job states the job records as its result.
const (
	// NuspecGone: the version, its package or its .nupkg left before the job ended.
	NuspecGone = "gone"
	// NuspecHeld: a live item holds the version's .nuspec already.
	NuspecHeld = "held"
	// NuspecStored: this run stored the .nuspec and linked it to the version.
	NuspecStored = "stored"
	// NuspecUnreadable: the stored .nupkg no longer reads within the reader's limits; the version stays without a .nuspec.
	NuspecUnreadable = "unreadable"
)

// NuspecArgs are the arguments of the job.
type NuspecArgs struct {
	VersionID    int64 `json:"version_id"`
	RepositoryID int64 `json:"repository_id"`
}

// NuspecResult is what the job records (jobs.Run.SetResult) for the job API.
type NuspecResult struct {
	State string `json:"state"`
}

// NuspecDedupKey is the dedup key of the job of one version: "nuget-nuspec-extract:<version id>".
func NuspecDedupKey(versionID int64) string {
	return NuspecJobKind + ":" + strconv.FormatInt(versionID, 10)
}

// nuspecActor is who the job's write is in the audit and the origin of the item: the system, not the copy's caller, whose request has
// ended.
var nuspecActor = audit.Actor{Kind: "system", Name: NuspecJobKind}

// RegisterNuspecJob registers the kind nuget-nuspec-extract with the handler the composition root builds on a replica that claims jobs
// ([NuspecExtractor.Run]); a nil handler answers the permanent failure of a job this replica cannot run.
func RegisterNuspecJob(r *jobs.Registry, run jobs.Handler) {
	if run == nil {
		run = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("nuget-nuspec-extract: this replica does not store extracted .nuspec files"))
		}
	}
	r.Register(nuspecKind, run)
}

// nuspecKind declares NuspecJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513). Nothing queues it again for a version, so it waits for the object store
// (Q-STOR-15330).
var nuspecKind = jobs.DeclareKind(NuspecJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Exclusive, Waits: indexjob.WaitsForStore})

// queueNuspec enqueues the job of a copied version in the copy's transaction, so that it exists exactly if the copy commits. With an
// extractor bound, the version is noted for the request's own extraction and the job queued the request's budget later, so that it
// normally finds the .nuspec held.
func (s *Store) queueNuspec(ctx context.Context, tx meta.Tx, versionID, repoID int64) error {
	var delay time.Duration
	if s.now != nil {
		delay = nowBudget
		s.noteNuspec(ctx, tx, versionID)
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: NuspecJobKind, DedupKey: NuspecDedupKey(versionID), Args: NuspecArgs{VersionID: versionID, RepositoryID: repoID}, Delay: delay,
	})
	return err
}

// NuspecItemStore is what the job writes through: the spool of the replica and the commit of an ordinary item, whose storage hook links it
// to the version (the format's OnCommit with rows.ExtractedNuspec). *items.Store implements it.
type NuspecItemStore interface {
	Spool(ctx context.Context, body io.Reader, o items.IngestOptions) (*items.Spooled, error)
	Commit(ctx context.Context, spec items.CommitSpec) (items.CommitResult, error)
}

// NuspecExtractor is the handler of nuget-nuspec-extract on a replica that claims jobs.
type NuspecExtractor struct {
	Store *Store
	// Items is the item store; a func, because the composition root builds it after the job kinds.
	Items func() NuspecItemStore
	// Limits are the package reader's (nuget.archive), the push's.
	Limits nupkg.Limits
	Log    *slog.Logger
}

var errNoVersion = errors.New("the arguments name no version")

// Run stores the .nuspec of one copied version (Q-NUGET-193): it reads the stored .nupkg with ranged reads (the central directory, then
// the .nuspec entry) and commits the entry's bytes, as the archive holds them, as the ordinary item a push writes at
// {id}/{version}/{id}.nuspec, linked to the version by the format's hook in the commit's transaction. A version that left, one whose
// .nuspec is held already and a path that holds other content end the job; a .nupkg that no longer reads is logged and ends it too, the
// version staying without a .nuspec; an object store or a spool that fails for now fails the attempt, and the queue retries it.
func (x *NuspecExtractor) Run(ctx context.Context, run *jobs.Run) error {
	var args NuspecArgs
	if err := json.Unmarshal(run.Args, &args); err != nil || args.VersionID <= 0 {
		return jobs.Permanent(fmt.Errorf("nuget-nuspec-extract: the arguments do not read: %w", errors.Join(err, errNoVersion)))
	}
	res, err := x.extract(ctx, args.VersionID, nil)
	if err != nil {
		return err
	}
	return run.SetResult(res)
}

// extract stores the .nuspec of one version; bound, when set, charges the reads of the package to the request's bound (nuspec_now.go), and
// a read it refuses ends the extraction with errReadBound.
func (x *NuspecExtractor) extract(ctx context.Context, versionID int64, bound *readBound) (NuspecResult, error) {
	t, found, err := x.target(ctx, versionID)
	switch {
	case err != nil:
		return NuspecResult{}, err
	case !found:
		return NuspecResult{State: NuspecGone}, nil
	case t.HasNuspec:
		return NuspecResult{State: NuspecHeld}, nil
	}
	st := x.Items()
	if st == nil || x.Store.o.Blobs == nil {
		return NuspecResult{}, errs.E(errs.Unavailable, errs.CodeUnavailable, "nuget-nuspec-extract: the item store is not wired on this replica yet")
	}
	return x.keep(ctx, st, t, versionID, bound)
}

// keep reads the .nuspec of the version t describes and stores it: [NuspecUnreadable] for a package the reader refuses, an error for a
// store that fails for now.
func (x *NuspecExtractor) keep(ctx context.Context, st NuspecItemStore, t q.NuGetNuspecTargetRow, versionID int64, bound *readBound) (NuspecResult, error) {
	data, err := x.read(ctx, t, bound)
	switch {
	case bound.isSpent():
		return NuspecResult{}, errReadBound // the reader turns a refused read into a damaged archive
	case bound != nil && ctx.Err() != nil:
		return NuspecResult{}, ctx.Err() // the request's budget ran out, not the package
	}
	if nupkg.IsRefusal(err) {
		x.unreadable(ctx, t, err, bound != nil)
		return NuspecResult{State: NuspecUnreadable}, nil
	}
	if err != nil {
		return NuspecResult{}, err
	}
	return x.store(ctx, st, t, versionID, data)
}

// target reads what the job needs of the version.
func (x *NuspecExtractor) target(ctx context.Context, versionID int64) (q.NuGetNuspecTargetRow, bool, error) {
	var rs []q.NuGetNuspecTargetRow
	err := x.Store.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := queries(tx)
		if err != nil {
			return err
		}
		rs, err = qs.NuGetNuspecTarget(ctx, versionID)
		return err
	})
	if err != nil || len(rs) == 0 || !rs[0].Size.Valid {
		return q.NuGetNuspecTargetRow{}, false, err
	}
	return rs[0], true, nil
}

// read reads the .nuspec entry of the stored .nupkg within the reader's limits, and within bound where one is set. An object store that
// fails during the read is that failure, which the archive reader reports as a damaged archive.
func (x *NuspecExtractor) read(ctx context.Context, t q.NuGetNuspecTargetRow, bound *readBound) ([]byte, error) {
	lim := x.Limits.WithDefaults()
	ctx, cancel := context.WithTimeout(ctx, lim.Deadline)
	defer cancel()
	size := t.Size.Int64
	from := &notedReader{r: x.Store.o.Blobs.ReaderAt(ctx, t.BlobSha256, size)}
	var data []byte
	a, err := nupkg.Open(ctx, bound.wrap(from), size, lim)
	if err == nil {
		data, err = a.Read(ctx, a.NuspecEntry(), lim.MaxNuspecBytes)
	}
	if from.err != nil {
		return nil, from.err
	}
	return data, err
}

// store commits the .nuspec as the version's item.
func (x *NuspecExtractor) store(ctx context.Context, st NuspecItemStore, t q.NuGetNuspecTargetRow, versionID int64, data []byte) (NuspecResult, error) {
	sp, err := st.Spool(ctx, bytes.NewReader(data), items.IngestOptions{ContentLength: int64(len(data)), MaxSize: int64(len(data))})
	if err != nil {
		return NuspecResult{}, err
	}
	defer func() { _ = sp.Close() }()
	repo := repository.Repository{
		ID: strconv.FormatInt(t.RepositoryID, 10), Name: qname.Repo{Project: t.ProjectKey, Key: t.RepositoryKey},
		Class: repository.Class(t.RepositoryClass), Format: "nuget",
	}
	path := t.LowerID + "/" + t.LowerVersion + "/" + t.LowerID + ".nuspec"
	_, err = st.Commit(ctx, items.CommitSpec{
		Repo: repo, Path: repository.Cleaned{Path: path}, Spooled: sp, MediaType: "application/xml", Origin: items.OriginUpload,
		Actor: nuspecActor, Payload: &rows.ExtractedNuspec{VersionID: versionID, LowerID: t.LowerID, LowerVersion: t.LowerVersion},
	})
	var denied *items.OverwriteDeniedError
	switch e, ok := errs.As(err); {
	case errors.As(err, &denied):
		return NuspecResult{State: NuspecHeld}, nil // a write took the path meanwhile
	case ok && e.Kind == errs.Conflict:
		return NuspecResult{State: NuspecGone}, nil // the hook found the version gone
	case err != nil:
		return NuspecResult{}, err
	}
	return NuspecResult{State: NuspecStored}, nil
}

// unreadable logs a .nupkg the reader refuses. The job, which decides the version stays without a .nuspec, warns; the request leaves the
// version to the queued job and logs it at debug with its own logger, so that one package warns once (Q-NUGET-193).
func (x *NuspecExtractor) unreadable(ctx context.Context, t q.NuGetNuspecTargetRow, err error, inRequest bool) {
	attrs := []any{
		"repo", qname.Repo{Project: t.ProjectKey, Key: t.RepositoryKey}.String(), "package", t.LowerID, "version", t.LowerVersion, "error", err,
	}
	if inRequest {
		observability.LoggerFrom(ctx).Debug("nuget: the .nupkg of a copied version does not read in the request; the queued job decides", attrs...)
		return
	}
	x.log(ctx).Warn("the .nupkg of a copied NuGet version no longer reads; it stays without a .nuspec", attrs...)
}

func (x *NuspecExtractor) log(ctx context.Context) *slog.Logger {
	if x.Log != nil {
		return x.Log
	}
	return observability.LoggerFrom(ctx)
}
