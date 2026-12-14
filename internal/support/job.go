package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
)

// The collection job (R-OPS-027 steps 3 and 4) and the task support-bundle-expiry (R-OPS-019).

// pollEvery is how often the collection job looks whether the replicas' parts are in.
const pollEvery = time.Second

// Collection is the handler side of the job: the store, the blob store and the cluster part's sources.
type Collection struct {
	Store   *Store
	Blobs   Blobs
	Sources ClusterSources
	Log     *slog.Logger
}

// Run is one attempt of the job support-bundle-collect. It writes the cluster part, then waits until the bundle turned ready by the
// last replica's part or until its deadline, where it turns the bundle partial. It is idempotent: an attempt released at a drain
// resumes on another worker and writes the cluster part again, which replaces the first (an upsert on the bundle and the part's name).
// A cluster part that cannot be written is retried by the queue until the deadline, then the bundle turns failed.
func (c Collection) Run(ctx context.Context, run *jobs.Run) error {
	var args collectArgs
	if err := json.Unmarshal(run.Args, &args); err != nil || !validID(args.Bundle) {
		return jobs.Permanent(fmt.Errorf("support-bundle-collect: the arguments name no bundle: %s", run.Args))
	}
	b, err := c.Store.Get(ctx, args.Bundle)
	if errors.Is(err, ErrNotFound) {
		return nil // deleted while it waited
	}
	if err != nil {
		return err
	}
	if b.State != StateCollecting {
		return run.SetResult(map[string]any{"state": b.State})
	}
	if !collected(b, ClusterPart) {
		if err := c.writeCluster(ctx, b); err != nil {
			if time.Now().Before(b.CollectUntil) {
				return err
			}
			if _, ferr := c.Store.finish(context.WithoutCancel(ctx), b.ID, StateFailed); ferr != nil {
				return errors.Join(err, ferr)
			}
			return jobs.Permanent(err)
		}
	}
	state, err := c.wait(ctx, run, b)
	if err != nil {
		return err
	}
	return run.SetResult(map[string]any{"state": state})
}

// writeCluster writes the cluster part.
func (c Collection) writeCluster(ctx context.Context, b Bundle) error {
	ctx, cancel := context.WithDeadline(ctx, b.CollectUntil)
	defer cancel()
	_, err := upload(ctx, c.Log, c.Blobs, b.ID, ClusterPart, func(w io.Writer) ([]Item, error) {
		return writeClusterPart(ctx, w, c.Sources, clusterReads{s: c.Store}, b.Include)
	})
	return err
}

// wait waits for the parts until the bundle ended or its deadline passed; at the deadline it turns the bundle partial. A drain of the
// worker releases the job, and another worker waits on.
func (c Collection) wait(ctx context.Context, run *jobs.Run, b Bundle) (string, error) {
	t := time.NewTicker(pollEvery)
	defer t.Stop()
	for {
		if err := c.Store.complete(ctx, b.ID); err != nil {
			return "", err
		}
		cur, err := c.Store.Get(ctx, b.ID)
		switch {
		case errors.Is(err, ErrNotFound):
			return "deleted", nil
		case err != nil:
			return "", err
		case cur.State != StateCollecting:
			return cur.State, nil
		case !time.Now().Before(cur.CollectUntil):
			if _, err := c.Store.finish(ctx, b.ID, StatePartial); err != nil {
				return "", err
			}
			return StatePartial, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-run.Draining():
			return "", fmt.Errorf("%w: the worker drains while bundle %s collects", jobs.ErrReleased, b.ID)
		case <-t.C:
		}
	}
}

// Expire is one run of the task support-bundle-expiry: it deletes the bundles past their expiry, and garbage collection removes their
// blobs once nothing references them (R-STOR-024).
func (c Collection) Expire(ctx context.Context, run *jobs.Run) error {
	n, err := c.Store.Expire(ctx)
	if err != nil {
		return err
	}
	return run.SetResult(map[string]any{"deleted": n})
}
