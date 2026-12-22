package helm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/textfold"
)

// A Helm remote's charts by name (formats/helm.md R-HELM-014 to R-HELM-016): the names the mirror lists and the search finds over the rows
// of the upstream's index, whether a remote serves a name for the shadowing check, and the job that fills a remote's index in the
// background when the check finds none stored.
//
//	shadowing check ─▶ RemoteServesName: no index stored ─▶ QueueIndexFill ─▶ job helm-remote-index ─▶ Fill(index.yaml) ─▶ the rows

// IndexFillJobKind fills a remote's upstream index in the background (queue index, coalesced per repository): the shadowing check of a
// remote that holds no index queues it and waits for it (R-HELM-015, R-REPO-048).
const IndexFillJobKind = "helm-remote-index"

// The bounds of one run: an index of at most 32 MiB, fetched and parsed once; a failing upstream is tried again a few times.
const (
	indexFillAttempts = 5
	indexFillTimeout  = 5 * time.Minute
)

// Jobs enqueues a job in the caller's transaction; *jobs.Queue implements it.
type Jobs interface {
	Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error)
}

// IndexFillArgs are the arguments of a job of kind [IndexFillJobKind].
type IndexFillArgs struct {
	RepoID int64 `json:"repoId"`
}

// IndexFillKey is the dedup key of the job of a repository.
func IndexFillKey(repoID int64) string { return "helm-remote-index:" + strconv.FormatInt(repoID, 10) }

// Background gives a job the upstream of one remote repository for one run (Host.BackgroundUpstream, Q-REPO-272); the composition root
// implements it.
type Background interface {
	Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error)
}

// RegisterIndexFillJob registers the kind helm-remote-index in the registry the composition root freezes; a nil handler answers the
// permanent failure of a job this replica cannot run.
func RegisterIndexFillJob(r *jobs.Registry, fill jobs.Handler) {
	if fill == nil {
		fill = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("helm-remote-index: this replica has no Helm data port"))
		}
	}
	r.Register(indexFillKind, fill)
}

// indexFillKind declares IndexFillJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var indexFillKind = jobs.DeclareKind(IndexFillJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: indexFillAttempts, Timeout: indexFillTimeout})

// IndexFillHandler is the handler of helm-remote-index: the upstream of the job's repository, and the fill of its index through it
// (helm.FillIndex). A remote that holds its index by the time the job runs has nothing to fill: a retry of the check queued the job again
// while an earlier one ran, and the background upstream would read the index again. A repository that is gone ends the job; an upstream
// that fails is an error, and the job tries again.
func (s *Store) IndexFillHandler(bg Background, fill func(ctx context.Context, up discover.Upstream) error) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a IndexFillArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("helm-remote-index: the arguments do not read: %w", err))
		}
		if _, known, err := s.RemoteServesName(ctx, a.RepoID, ""); err != nil || known {
			return err
		}
		up, err := bg.Upstream(ctx, a.RepoID, run.ID)
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return nil
		}
		if err != nil {
			return err
		}
		return fill(ctx, up)
	}
}

// QueueIndexFill implements the port. The shadowing check asks it at each of its questions while it waits (R-REPO-048), so the enqueue
// keeps the run time of a fill that failed and waits for its retry (EnqueueSpec.KeepRetry, Q-HELM-20): an upstream that keeps failing is
// asked on the job's backoff, not once per question.
func (s *Store) QueueIndexFill(ctx context.Context, repoID int64) error {
	if s.o.Jobs == nil {
		return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "helm: the data port has no job queue to fill a remote's index")
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
			Kind: IndexFillJobKind, Args: IndexFillArgs{RepoID: repoID}, DedupKey: IndexFillKey(repoID),
			TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10), KeepRetry: true,
		})
		return err
	})
}

// RemoteServesName implements the port.
func (s *Store) RemoteServesName(ctx context.Context, repoID int64, name string) (served, known bool, err error) {
	err = s.run(ctx, nil, func(qs *q.Queries) error {
		r, err := qs.HelmRemoteServesName(ctx, q.HelmRemoteServesNameParams{RepoID: repoID, Name: name})
		served, known = r.Served, r.Known
		return err
	})
	return served, known, err
}

// RemoteChartNames implements the port.
func (s *Store) RemoteChartNames(ctx context.Context, repoID int64, after string, limit int) ([]string, error) {
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.HelmRemoteChartNames(ctx, q.HelmRemoteChartNamesParams{RepoID: repoID, After: after, Lim: lim(limit)})
		return err
	})
	return out, err
}

// RemoteSearch implements the port. Each word is matched as textfold.Pattern makes it: Quader folds the case, the database compares the
// code points it is given (R-HA-013).
func (s *Store) RemoteSearch(ctx context.Context, repoID int64, words []string, namesOnly bool, after string, limit int) ([]string, error) {
	patterns := make([]string, 0, len(words))
	for _, w := range words {
		if p := textfold.Pattern(w); p != "" {
			patterns = append(patterns, p)
		}
	}
	var out []string
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.HelmRemoteSearch(ctx, q.HelmRemoteSearchParams{
			RepoID: repoID, After: after, Patterns: patterns, NamesOnly: namesOnly, Lim: lim(limit),
		})
		return err
	})
	return out, err
}

// lim is a page size as the statements take it.
func lim(n int) int32 {
	return int32(min(max(n, 0), math.MaxInt32)) //nolint:gosec // G115: clamped to the int32 range
}
