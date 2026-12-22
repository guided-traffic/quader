package helm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The README and values of a stored chart version (formats/helm.md R-HELM-021, Q-HELM-42): read once from the archive and kept with the
// version's row, so that the version's page never opens the archive.
//
//	upload ─────────────▶ the walk that reads Chart.yaml reads them too ─▶ HelmPutVersion with chart_files
//	remote's fill, copy ─▶ QueueDescribe (row unread) ─▶ job helm-describe ─▶ blob store ─▶ chartarchive.ReadDocs ─▶ HelmPutChartFiles
//	task describe ──────▶ QueueUndescribed: every live row still unread (a job that ended after its attempts, a row stored before)
//
// The job reads only what the repository holds, never an upstream, holds no transaction while it reads, and logs nothing of the files.

// DescribeJobKind is the job that reads the README and values of one stored chart version (queue index, coalesce, key
// "helm-describe:<repository id>:<name>:<version>", see [DescribeKey]).
const DescribeJobKind = "helm-describe"

// The bounds of one run: the attempts and the time of one attempt. A read is a walk of at most 256 MiB declared.
const (
	describeAttempts = 5
	describeTimeout  = 2 * time.Minute
)

// BlobOpener opens a stored blob by its SHA-256 and size, verified as it is read.
type BlobOpener interface {
	Open(ctx context.Context, sha256 [32]byte, size int64) (io.ReadCloser, error)
}

// DescribeArgs are the arguments of the job helm-describe: the version by its repository, its chart's name as written and its canonical
// form.
type DescribeArgs struct {
	RepoID  int64  `json:"repoId"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// DescribeKey is the dedup key of the job of a chart version of a repository.
func DescribeKey(repoID int64, name, version string) string {
	return "helm-describe:" + strconv.FormatInt(repoID, 10) + ":" + name + ":" + version
}

// RegisterDescribeJob registers the kind helm-describe in the registry the composition root freezes; a nil handler answers the permanent
// failure of a job this replica cannot run.
func RegisterDescribeJob(r *jobs.Registry, describe jobs.Handler) {
	if describe == nil {
		describe = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("helm-describe: this replica has no Helm data port"))
		}
	}
	r.Register(describeKind, describe)
}

// describeKind declares DescribeJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var describeKind = jobs.DeclareKind(DescribeJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: describeAttempts, Timeout: describeTimeout})

// DescribeHandler is the handler of helm-describe over the data port.
func DescribeHandler(s *Store) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a DescribeArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("helm-describe: the arguments do not read: %w", err))
		}
		return s.Describe(ctx, a.RepoID, a.Name, a.Version)
	}
}

// Describe reads the README and values of a live version's archive whose row holds none, and records them while the row still holds that
// archive. A version read, gone or unknown is done. A blob store that fails is an error, and the job tries again; a blob that is lost is
// permanent; whatever the archive's content decides (a bound crossed, a refused structure) is recorded as such and not read again.
func (s *Store) Describe(ctx context.Context, repoID int64, name, version string) error {
	if s.o.Blobs == nil {
		return jobs.Permanent(errors.New("helm-describe: this replica reads no blob"))
	}
	var target q.HelmDescribeTargetRow
	var found bool
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HelmDescribeTarget(ctx, q.HelmDescribeTargetParams{RepoID: repoID, Name: name, Version: version})
		if len(rs) > 0 {
			target, found = rs[0], true
		}
		return err
	})
	if err != nil || !found || len(target.Sha256) != 32 {
		return err
	}
	docs, err := s.readDocs(ctx, digest(target.Sha256), target.Size)
	if err != nil {
		return describeErr(err)
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		return qs.HelmPutChartFiles(ctx, q.HelmPutChartFilesParams{
			ChartFiles: docs.JSON(), RepoID: repoID, Name: name, Version: version, Sha256: target.Sha256,
		})
	})
}

// readDocs reads the README and values of the stored archive with the digest and size.
func (s *Store) readDocs(ctx context.Context, sum [32]byte, size int64) (chartarchive.Docs, error) {
	body, err := s.o.Blobs.Open(ctx, sum, size)
	if err != nil {
		return chartarchive.Docs{}, err
	}
	defer body.Close()
	return chartarchive.ReadDocs(ctx, body)
}

// describeErr classifies an error of a read: a stored object that is lost or refused is permanent (a second read does not change it);
// a blob store that is unavailable and an error nobody classified are returned as they came, and the job tries again.
func describeErr(err error) error {
	if e, ok := errs.As(err); ok && e.Kind != errs.Unavailable {
		return jobs.Permanent(fmt.Errorf("helm-describe: %w", err))
	}
	return err
}

// QueueDescribe implements the port: the job helm-describe of a live version whose README and values are not read, in tx. A data port
// without a queue queues nothing; the task describe reads the version then.
func (s *Store) QueueDescribe(ctx context.Context, tx meta.Tx, repoID int64, name, version string) error {
	if s.o.Jobs == nil {
		return nil
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	unread, err := qs.HelmFilesUnread(ctx, q.HelmFilesUnreadParams{RepoID: repoID, Name: name, Version: version})
	if err != nil || !unread {
		return err
	}
	_, err = s.queueDescribe(ctx, tx, repoID, name, version, 0)
	return err
}

// queueDescribe queues helm-describe of a version in tx; it reports whether a job was created (one that waits already is not queued
// again).
func (s *Store) queueDescribe(ctx context.Context, tx meta.Tx, repoID int64, name, version string, priority int) (bool, error) {
	r, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, Name: name, Version: version},
		DedupKey: DescribeKey(repoID, name, version), Priority: priority,
	})
	return r.Created, err
}

// QueueUndescribed queues helm-describe for at most limit live versions after the cursor (the version's id) whose README and values are
// not read, at the priority given, in one transaction (the task describe). It returns the cursor of the last version read, how many it
// queued, and done when it read fewer than limit.
func (s *Store) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		next, queued, done = after, 0, false
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		list, err := qs.HelmUndescribedVersions(ctx, q.HelmUndescribedVersionsParams{After: after, RowLimit: lim(limit)})
		if err != nil {
			return err
		}
		done = len(list) < limit
		for _, v := range list {
			if s.o.Jobs != nil {
				created, err := s.queueDescribe(ctx, tx, v.RepoID, v.Name, v.Version, priority)
				if err != nil {
					return err
				}
				if created {
					queued++
				}
			}
			next = v.ID
		}
		return nil
	})
	return next, queued, done, err
}

// HasUndescribed reports whether a live version's README and values are left to read (the start of the task describe).
func (s *Store) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		left, err = qs.HelmHasUndescribed(ctx)
		return err
	})
	return left, err
}
