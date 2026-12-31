package v1

import (
	"context"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// KindIdempotencyCleanup is the job kind and task name that deletes the expired
// rows of api_idempotency_keys (R-API-014, R-OPS-019).
const KindIdempotencyCleanup = "idempotency-cleanup"

// idempotencyCleanupStep is the number of rows a step of the cleanup removes.
const idempotencyCleanupStep = 1000

// CleanupIdempotencyKeys deletes the expired rows of api_idempotency_keys in steps of at most step rows, until one removes fewer,
// and returns how many it deleted. Each step is one statement and its own transaction, so a request that claims an expired key
// again waits for no more than the step that removes it (R-API-014).
func CleanupIdempotencyKeys(ctx context.Context, db q.DBTX, step int32) (int64, error) {
	qs := q.New(db)
	var total int64
	for {
		n, err := qs.DeleteExpiredIdempotencyKeys(ctx, step)
		total += n
		if err != nil || n < int64(step) {
			return total, err
		}
	}
}

// The task is registered at initialisation like every package's kinds; the
// composition root copies the default registry into its own (jobs.Default).
func init() {
	jobs.RegisterKind(KindIdempotencyCleanup, jobs.KindSpec{
		Queue: "maintenance", DedupMode: jobs.Exclusive, MaxAttempts: 3,
		Handler: func(ctx context.Context, run *jobs.Run) error {
			n, err := CleanupIdempotencyKeys(ctx, run.DB(), idempotencyCleanupStep)
			if err == nil {
				err = run.SetResult(map[string]int64{"deleted": n})
			}
			return err
		},
	})
	jobs.RegisterTask(KindIdempotencyCleanup, jobs.TaskSpec{Schedule: "13 * * * *"})
}
