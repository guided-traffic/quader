package cran

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// A CRAN remote's package lists for the shadowing check (formats/cran.md R-CRAN-019, Q-CRAN-77; repositories-and-proxy.md R-REPO-048): the
// stored PACKAGES.gz, else PACKAGES, of each contrib directory, by its blob, and the job that fetches lists in the background when the
// check finds no source list stored or a stored list's bytes lost.
//
//	shadowing check ─▶ RemoteIndexes: no source list, or a list lost ─▶ QueueIndexFill ─▶ job cran-remote-index ─▶ the lists through the remote, stored

// IndexFillJobKind fetches a remote's source index and the lists whose bytes are lost in the background (queue index, coalesced per
// repository): the shadowing check of a remote that stores no source index or a lost list queues it and waits for it (R-CRAN-019,
// R-REPO-048).
const IndexFillJobKind = "cran-remote-index"

// The bounds of one run: indexes of at most 64 MiB each, fetched one after the other; a failing upstream is tried again a few times.
const (
	indexFillAttempts = 5
	indexFillTimeout  = 5 * time.Minute
)

// BlobReader opens a stored blob by its digest, verified as it is read.
type BlobReader interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// Jobs enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// IndexFillArgs are the arguments of a job of kind [IndexFillJobKind].
type IndexFillArgs struct {
	RepoID int64 `json:"repoId"`
}

// IndexFillKey is the dedup key of the job of a repository.
func IndexFillKey(repoID int64) string { return IndexFillJobKind + ":" + strconv.FormatInt(repoID, 10) }

// Background gives a job the upstream of one remote repository for one run (Host.BackgroundUpstream, Q-REPO-272); the composition root
// implements it.
type Background interface {
	Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error)
}

// RegisterIndexFillJob registers the kind cran-remote-index in the registry the composition root freezes; a nil handler answers the
// permanent failure of a job this replica cannot run.
func RegisterIndexFillJob(r *jobs.Registry, fill jobs.Handler) {
	if fill == nil {
		fill = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("cran-remote-index: this replica has no CRAN data port"))
		}
	}
	r.Register(indexFillKind, fill)
}

// indexFillKind declares IndexFillJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var indexFillKind = jobs.DeclareKind(IndexFillJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: indexFillAttempts, Timeout: indexFillTimeout})

// IndexFillHandler is the handler of cran-remote-index: the upstream of the job's repository, and the fill of the directories that lack a
// readable list through it (cran.FillIndex): the sources where no source list is stored, and each whose list's bytes are lost. A remote
// that stores them all by the time the job runs has nothing to fill. A repository that is gone ends the job; an upstream that fails is an
// error, and the job tries again what is left.
func (s *Store) IndexFillHandler(bg Background, fill func(ctx context.Context, up discover.Upstream, dirs []string) error) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a IndexFillArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("cran-remote-index: the arguments do not read: %w", err))
		}
		lists, err := s.RemoteIndexes(ctx, a.RepoID)
		if err != nil {
			return err
		}
		dirs := dirsToFill(lists)
		if len(dirs) == 0 {
			return nil
		}
		up, err := bg.Upstream(ctx, a.RepoID, run.ID)
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return nil
		}
		if err != nil {
			return err
		}
		return fill(ctx, up, dirs)
	}
}

// dirsToFill are the contrib directories of a remote whose list the shadowing check lacks, given the lists it stores.
func dirsToFill(lists []rows.StoredDocument) []string {
	var dirs []string
	if len(lists) == 0 || !lists[0].Source() {
		dirs = append(dirs, rows.SourceDir)
	}
	for _, d := range lists {
		if d.Lost {
			dirs = append(dirs, path.Dir(d.Path))
		}
	}
	return dirs
}

// QueueIndexFill implements the port. The shadowing check asks it at each of its questions while it waits (R-REPO-048), so the enqueue
// keeps the run time of a fill that failed and waits for its retry (EnqueueSpec.KeepRetry): an upstream that keeps failing is asked on the
// job's backoff, not once per question.
func (s *Store) QueueIndexFill(ctx context.Context, repoID int64) error {
	if s.o.Jobs == nil {
		return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "cran: the data port has no job queue to fill a remote's index")
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
			Kind: IndexFillJobKind, Args: IndexFillArgs{RepoID: repoID}, DedupKey: IndexFillKey(repoID),
			TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10), KeepRetry: true,
		})
		return err
	})
}

// RemoteIndexes implements the port.
func (s *Store) RemoteIndexes(ctx context.Context, repoID int64) ([]rows.StoredDocument, error) {
	var got []q.CranRemoteIndexesRow
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		got, err = qs.CranRemoteIndexes(ctx, repoID)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]rows.StoredDocument, len(got))
	for i, r := range got {
		out[i] = rows.StoredDocument{Path: r.Path, Size: r.Size, Lost: r.Lost}
		copy(out[i].SHA256[:], r.BlobSha256)
	}
	return out, nil
}

// OpenDocument implements the port: a stored index as it is stored, verified against its digest as it is read.
func (s *Store) OpenDocument(ctx context.Context, d rows.StoredDocument) (io.ReadCloser, error) {
	if s.o.Blobs == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "cran: the data port reads no stored document without the blob store")
	}
	return s.o.Blobs.Open(ctx, d.SHA256, d.Size)
}
