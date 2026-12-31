package conda

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// The built classic index (formats/conda.md R-CONDA-018): the rows of conda_builds (migration 00305), the blobs they name, and the job
// conda-index that writes them. The job's handler is the composition root's (internal/app/wire_conda_index.go): it reads the members
// through the repository model and builds through the format's code; this file holds the queue's side and the rows.
//
// A build is transient (R-BAK-004, Q-CONDA-55): a restore brings back no row, and the next request builds again from the members.
func init() {
	tables.Register("conda_builds", tables.Transient, tables.Options{})
}

// IndexJobKind is the kind of every job of a Conda repository's indexes (queue index, coalesce, key "index:<repository id>", the key
// R-REPO-016 uses for a reindex): the build of a virtual repository's or a filtered remote's classic index of the subdirs its arguments
// name, and the reindex, which builds every subdir again and, for a local repository, writes every name's shard again.
const IndexJobKind = "conda-index"

// IndexDedupKey is the dedup key of a repository's index job: "index:<repository id>".
func IndexDedupKey(repoID int64) string { return "index:" + strconv.FormatInt(repoID, 10) }

// indexTimeout bounds one attempt: a build streams every member's classic index twice and holds no transaction meanwhile; the bound only
// stops a run that hangs.
const indexTimeout = 30 * time.Minute

// IndexKind declares conda-index, which the composition root registers with its handler: a format's data port enqueues it, also over
// the queue of a restore's replay, which writes only declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var IndexKind = jobs.DeclareKind(IndexJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: 5, Timeout: indexTimeout})

// IndexJobArgs are the arguments of a job of kind [IndexJobKind]. Subdirs are the subdirs a request found stale or without a build; a
// reindex names none and builds every subdir the repository has a build of.
type IndexJobArgs struct {
	Subdirs []string `json:"subdirs,omitempty"`
	// Reindex says that the job was asked for through the reindex endpoint (R-REPO-016): every subdir is built again whatever its state,
	// and a second reindex meets it as 409 reindex_running while it waits or runs.
	Reindex bool `json:"reindex,omitempty"`
}

// Jobs enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
	// Running returns the job that runs under a dedup key.
	Running(ctx context.Context, tx meta.Tx, key string) (jobs.Job, bool, error)
}

// BuildBlobs stores a build's bytes; *blob.Store implements it.
type BuildBlobs interface {
	Ingest(ctx context.Context, body io.Reader, o blob.IngestOptions) (*blob.Spooled, error)
	Commit(ctx context.Context, sp *blob.Spooled, link blob.LinkFunc) (blob.CommitResult, error)
}

// Builds is what the data port needs for the built classic index: the queue the requests enqueue the builds in, which takes the job
// conda-link-scripts too (scripts.go), the blob store the builds go to, and conda.virtual_index_interval. A process without them (the
// restore's) enqueues no job and stores no build.
type Builds struct {
	Jobs     Jobs
	Blobs    BuildBlobs
	Interval time.Duration
}

// BindBuilds sets what the built classic index needs. The composition root calls it once, before the port serves.
func (s *Store) BindBuilds(b Builds) { s.b = b }

// Update implements the port: fn in a transaction of its own.
func (s *Store) Update(ctx context.Context, fn func(tx meta.Tx) error) error {
	return s.o.DB.InTx(ctx, fn)
}

// IndexedNames implements the port.
func (s *Store) IndexedNames(ctx context.Context, repoID int64) ([]rows.IndexedName, error) {
	var out []rows.IndexedName
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CondaIndexedNames(ctx, repoID)
		out = make([]rows.IndexedName, 0, len(rs))
		for _, r := range rs {
			out = append(out, rows.IndexedName{Subdir: r.Subdir, Name: r.Name})
		}
		return err
	})
	return out, err
}

// Build implements the port.
func (s *Store) Build(ctx context.Context, repoID int64, subdir string) (rows.Build, bool, error) {
	var rs []q.CondaBuildRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		rs, err = qs.CondaBuild(ctx, q.CondaBuildParams{RepoID: repoID, Subdir: subdir})
		return err
	})
	if err != nil || len(rs) == 0 {
		return rows.Build{}, false, err
	}
	r := rs[0]
	b := rows.Build{
		RepoID: repoID, Subdir: subdir, Fingerprint: r.Fingerprint, Members: r.Members, Failed: r.FailedFingerprint, Failure: r.Failure,
	}
	if len(r.BlobSha256) == 32 && r.BuiltAt.Valid {
		b.Doc = rows.StoredDocument{Path: subdir + "/repodata.json.zst", SHA256: digest(r.BlobSha256), Size: r.Size}
		b.BuiltAt = r.BuiltAt.Time
	}
	return b, true, nil
}

// BuildSubdirs implements the port.
func (s *Store) BuildSubdirs(ctx context.Context, repoID int64) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.CondaBuildSubdirs(ctx, repoID)
		return err
	})
	return out, err
}

// PutBuild implements the port: the bytes write writes go to the blob store as they are written, and the row names them in the blob's
// commit, so a build is stored whole or not at all.
func (s *Store) PutBuild(ctx context.Context, b rows.Build, write func(io.Writer) error) error {
	if s.b.Blobs == nil {
		return errs.E(errs.Internal, errs.CodeInternal, "conda: the data port stores no build without the blob store")
	}
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	panics.Go(nil, "the writer of a built Conda index", func() {
		err := write(pw)
		_ = pw.CloseWithError(err)
		done <- err
	}, func(err error) {
		if err != nil {
			_ = pw.CloseWithError(err)
			done <- err
		}
	})
	sp, err := s.b.Blobs.Ingest(ctx, pr, blob.IngestOptions{ContentLength: -1})
	_ = pr.CloseWithError(errors.Join(err, io.ErrClosedPipe))
	werr := <-done
	if err != nil || werr != nil {
		return errors.Join(werr, err)
	}
	defer func() { _ = sp.Close() }()
	_, err = s.b.Blobs.Commit(ctx, sp, func(ctx context.Context, tx meta.Tx) error {
		return s.run(ctx, tx, func(qs *q.Queries) error {
			return qs.CondaPutBuild(ctx, q.CondaPutBuildParams{
				RepoID: b.RepoID, Subdir: b.Subdir, Fingerprint: b.Fingerprint, Members: slices.Clone(b.Members),
				BlobSha256: sp.SHA256.Bytes(), Size: sp.Size,
			})
		})
	})
	return err
}

// FailBuild implements the port.
func (s *Store) FailBuild(ctx context.Context, repoID int64, subdir, fingerprint, reason string) error {
	return s.run(ctx, nil, func(qs *q.Queries) error {
		return qs.CondaFailBuild(ctx, q.CondaFailBuildParams{RepoID: repoID, Subdir: subdir, Fingerprint: fingerprint, Failure: reason})
	})
}

// RequestBuild implements the port: the job of the repository is enqueued for the subdir, after the delay that keeps
// conda.virtual_index_interval since the subdir's last build. A job that waits under the key takes the subdir into its arguments and moves
// to the earlier run time; a running one is not touched, and the new job waits behind it. Without a queue it does nothing.
func (s *Store) RequestBuild(ctx context.Context, repoID int64, subdir string) error {
	if s.b.Jobs == nil {
		return nil
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		delay, err := qs.CondaBuildDelay(ctx, q.CondaBuildDelayParams{IntervalUs: s.b.Interval.Microseconds(), RepoID: repoID, Subdir: subdir})
		if err != nil {
			return err
		}
		merge := func(waiting json.RawMessage) (json.RawMessage, bool) {
			var a IndexJobArgs
			_ = json.Unmarshal(waiting, &a) //nolint:errcheck // arguments we wrote; a malformed one takes the subdir alone
			if a.Reindex || slices.Contains(a.Subdirs, subdir) {
				return waiting, false
			}
			a.Subdirs = append(a.Subdirs, subdir)
			out, _ := json.Marshal(a) //nolint:errcheck // a struct of strings and a boolean marshals
			return out, true
		}
		_, err = s.b.Jobs.Enqueue(ctx, tx, indexSpec(repoID, time.Duration(delay)*time.Microsecond, IndexJobArgs{Subdirs: []string{subdir}}, merge, ""))
		return err
	})
}

func indexSpec(repoID int64, delay time.Duration, args IndexJobArgs, merge func(json.RawMessage) (json.RawMessage, bool), by string) jobs.EnqueueSpec {
	return jobs.EnqueueSpec{
		Kind: IndexJobKind, DedupKey: IndexDedupKey(repoID), Args: args, Delay: delay, MergeArgs: merge,
		TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10), CreatedBy: by,
	}
}

// ClaimsFingerprint implements the port.
func (s *Store) ClaimsFingerprint(ctx context.Context) (string, error) {
	var out string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.CondaClaimsFingerprint(ctx)
		return err
	})
	return out, err
}

// ReindexKind is the kind of every job of a Conda repository's indexes, the requested builds and the reindex (R-REPO-016). It implements
// api/v1.Reindexer.
func (s *Store) ReindexKind() string { return IndexJobKind }

// KeepsIndex reports that a local Conda repository keeps its shards and a virtual one its built classic index (R-CONDA-018), which their
// reindex builds again (R-REPO-016, Q-REPO-668, Q-REPO-681); a remote's build under delivery rules follows its upstream by itself. It
// implements api/v1.OwnIndexer.
func (s *Store) KeepsIndex(r *repository.Repository) bool {
	return r.Class == repository.Local || r.Class == repository.Virtual
}

// Reindex enqueues the reindex the endpoint asks for (R-REPO-016, Q-ARCH-384), in the caller's transaction: a waiting job is upgraded to
// the reindex and moved to now, and the job it returns is that one; a reindex that meets a reindex that waits or runs enqueues nothing and
// reports the conflict with that job; a build that runs does not conflict, the reindex waits as the one job behind it.
func (s *Store) Reindex(ctx context.Context, tx meta.Tx, repoID int64, by string) (job jobs.Job, conflict bool, err error) {
	if s.b.Jobs == nil {
		return jobs.Job{}, false, errs.E(errs.Unavailable, errs.CodeUnavailable, "The reindex of a Conda repository is not available on this replica.")
	}
	if j, ok, err := s.b.Jobs.Running(ctx, tx, IndexDedupKey(repoID)); err != nil {
		return jobs.Job{}, false, err
	} else if ok {
		var a IndexJobArgs
		_ = json.Unmarshal(j.Args, &a) //nolint:errcheck // arguments we wrote; a malformed one is no reindex
		if a.Reindex {
			return j, true, nil
		}
	}
	waitingReindex := false
	merge := func(waiting json.RawMessage) (json.RawMessage, bool) {
		var a IndexJobArgs
		_ = json.Unmarshal(waiting, &a) //nolint:errcheck // arguments we wrote; a malformed one is upgraded like a requested build
		if a.Reindex {
			waitingReindex = true
			return waiting, false
		}
		out, _ := json.Marshal(IndexJobArgs{Reindex: true}) //nolint:errcheck // a boolean marshals
		return out, true
	}
	res, err := s.b.Jobs.Enqueue(ctx, tx, indexSpec(repoID, 0, IndexJobArgs{Reindex: true}, merge, by))
	if err != nil {
		return jobs.Job{}, false, err
	}
	return res.Job, !res.Created && waitingReindex, nil
}
