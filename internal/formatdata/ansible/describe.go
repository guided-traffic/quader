package ansible

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The upstream's deprecation of a collection a remote repository cached (formats/ansible.md R-ANS-060, Q-ANS-152): the job
// ansible-remote-describe reads the collection document through the remote's engine and records its flag. The fill of a collection
// archive queues it in the fill's transaction, because `ansible-galaxy collection install --no-cache` skips the collection document, whose
// fill would record the flag. What the document says is decided by the format (ansible.DescribeCached, handed in by the composition root).

// DescribeArgs are the arguments of the job ansible-remote-describe.
type DescribeArgs struct {
	RepoID int64  `json:"repoId"`
	Name   string `json:"name"`
}

// DescribeKey is the dedup key of the job of a collection of a remote repository.
func DescribeKey(repoID int64, name string) string {
	return "ansible-describe:" + strconv.FormatInt(repoID, 10) + ":" + name
}

// Describe is the format's work of one run: it reads the collection document through up and records, through the data port, the
// upstream's flag of the collection (ansible.DescribeCached).
type Describe func(ctx context.Context, up discover.Upstream, repoID int64, name string) error

// DescribeHandler is the handler of ansible-remote-describe: the upstream of the job's repository, and the format's work over it. A
// repository that is gone ends the job; an upstream that fails is an error, and the job tries again.
func DescribeHandler(bg Background, describe Describe) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a DescribeArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("ansible-remote-describe: the arguments do not read: %w", err))
		}
		up, err := bg.Upstream(ctx, a.RepoID, run.ID)
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return nil // the repository is gone, and its collections with it
		}
		if err != nil {
			return err
		}
		return describe(ctx, up, a.RepoID, a.Name)
	}
}

// QueueDescribe queues the job ansible-remote-describe of a collection of a remote repository in the transaction tx (R-ANS-060).
func (s deprecationStore) QueueDescribe(ctx context.Context, tx meta.Tx, repoID int64, name string) error {
	if s.o.Jobs == nil {
		return errNotBuilt("the queue of the deprecation's description")
	}
	_, err := s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: DescribeJobKind, Args: DescribeArgs{RepoID: repoID, Name: name}, DedupKey: DescribeKey(repoID, name),
	})
	return err
}
