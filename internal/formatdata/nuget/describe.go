package nuget

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The description of the versions a remote repository cached (formats/nuget.md R-NUGET-036, Q-NUGET-170): the job
// nuget-remote-describe reads the registration of one ID through the remote's engine and writes the deprecation it states of every
// version the remote holds. The fill of a .nupkg queues it in the fill's transaction, because a restore reads the flat container only and
// so fills no registration, whose fill would write it. What the documents say is decided by the format (nuget.DescribeCached, handed in
// by the composition root): this package holds no NuGet document parser.

// DescribeJobKind is the job that describes the cached versions of one ID of a remote repository (queue index, coalesce, key
// "nuget-describe:<repository id>:<lower id>", see [DescribeKey]).
const DescribeJobKind = "nuget-remote-describe"

// The bounds of one run: the attempts and the time of one attempt.
const (
	describeAttempts = 5
	describeTimeout  = 5 * time.Minute
)

// DescribeArgs are the arguments of the job nuget-remote-describe.
type DescribeArgs struct {
	RepoID int64  `json:"repoId"`
	ID     string `json:"id"`
}

// DescribeKey is the dedup key of the job of an ID of a remote repository.
func DescribeKey(repoID int64, lowerID string) string {
	return "nuget-describe:" + strconv.FormatInt(repoID, 10) + ":" + lowerID
}

// Background gives a job the upstream of one remote repository for one run: the egress, credential, share and throttling rules of a
// background request, without a mirror pass (Host.BackgroundUpstream, Q-REPO-272). The composition root implements it over the format host.
type Background interface {
	Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error)
}

// Describe is the format's work of one run: it reads the registration of the ID through up and writes, through the data port, the
// deprecation of every version the repository holds (nuget.DescribeCached).
type Describe func(ctx context.Context, up discover.Upstream, repoID int64, id string) error

// RegisterDescribeJob registers the kind nuget-remote-describe in the registry the composition root freezes; a nil handler answers the
// permanent failure of a job this replica cannot run.
func RegisterDescribeJob(r *jobs.Registry, describe jobs.Handler) {
	if describe == nil {
		describe = func(context.Context, *jobs.Run) error {
			return jobs.Permanent(errors.New("nuget-remote-describe: this replica has no NuGet data port"))
		}
	}
	r.Register(describeKind, describe)
}

// describeKind declares DescribeJobKind: a format's data port enqueues it, also over the queue of a restore's replay, which writes only
// declared kinds (jobs.DeclaredQueue, Q-ARCH-1513).
var describeKind = jobs.DeclareKind(DescribeJobKind, jobs.KindSpec{Queue: "index", DedupMode: jobs.Coalesce, MaxAttempts: describeAttempts, Timeout: describeTimeout})

// DescribeHandler is the handler of nuget-remote-describe: the upstream of the job's repository, and the format's work over it. A
// repository that is gone ends the job; an upstream that fails is an error, and the job tries again.
func DescribeHandler(bg Background, describe Describe) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a DescribeArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("nuget-remote-describe: the arguments do not read: %w", err))
		}
		up, err := bg.Upstream(ctx, a.RepoID, run.ID)
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return nil // the repository is gone, and its versions with it
		}
		if err != nil {
			return err
		}
		return describe(ctx, up, a.RepoID, a.ID)
	}
}

// QueueDescribe queues the job nuget-remote-describe of an ID of a remote repository in the transaction tx (R-NUGET-036).
func (s *Store) QueueDescribe(ctx context.Context, tx meta.Tx, repoID int64, lowerID string) error {
	_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, ID: lowerID}, DedupKey: DescribeKey(repoID, lowerID),
	})
	return err
}
