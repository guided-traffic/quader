package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Load is what the workers run now (operations-and-observability.md R-OPS-003, Q-OPS-503, Q-OPS-504).
type Load struct {
	// Workers are the live replicas that run jobs of a long queue, the longest running first.
	Workers []WorkerLoad
	// Waiting are the jobs whose time has come and that wait for a slot, by long queue.
	Waiting map[string]int64
}

// WorkerLoad is one worker's part.
type WorkerLoad struct {
	Name, Node, Pool, State string
	// Max is the most jobs of each long queue it runs, from its registry row; Busy the jobs it runs now.
	Max, Busy map[string]int
	// BytesPerSecond is the speed of its downloads together and Downloads how many run, as it published them last; 0 without a fresh
	// publication.
	BytesPerSecond int64
	Downloads      int
}

// LoadReader reads the load from PostgreSQL.
type LoadReader struct {
	DB interface {
		Read(ctx context.Context, fn func(q.DBTX) error) error
	}
	// StaleAfter is system.heartbeat_stale_after: a replica without a newer heartbeat is lost and not listed. FreshAfter is how old a
	// published speed may be, three publications (R-OPS-050).
	StaleAfter, FreshAfter time.Duration
}

// WorkerLoad reads the live workers, the jobs they run and the jobs that wait: three statements on one connection.
func (r LoadReader) WorkerLoad(ctx context.Context) (Load, error) {
	out := Load{Waiting: map[string]int64{}}
	err := r.DB.Read(ctx, func(db q.DBTX) error {
		qs := q.New(db)
		reps, err := qs.WorkerLoadReplicas(ctx, q.WorkerLoadReplicasParams{FreshSecs: r.FreshAfter.Seconds(), StaleSecs: r.StaleAfter.Seconds()})
		if err != nil {
			return err
		}
		runs, err := qs.WorkerLoadBusy(ctx, config.LongQueues())
		if err != nil {
			return err
		}
		waiting, err := qs.WorkerLoadWaiting(ctx, config.LongQueues())
		if err != nil {
			return err
		}
		busy := map[string]map[string]int{}
		for _, b := range runs {
			if busy[b.InstanceUid] == nil {
				busy[b.InstanceUid] = map[string]int{}
			}
			busy[b.InstanceUid][b.Queue] = int(b.Busy)
		}
		for _, w := range waiting {
			out.Waiting[w.Queue] = w.Waiting
		}
		for _, rep := range reps {
			w := WorkerLoad{
				Name: rep.Name, Node: rep.Node, Pool: rep.Pool, State: rep.State, Busy: busy[rep.InstanceUid],
				BytesPerSecond: rep.BytesPerSecond, Downloads: int(rep.Downloads),
			}
			if err := json.Unmarshal([]byte(rep.JobSlots), &w.Max); err != nil {
				return fmt.Errorf("replica %s: job_slots: %w", rep.Name, err)
			}
			out.Workers = append(out.Workers, w)
		}
		return nil
	})
	if err != nil {
		return Load{}, fmt.Errorf("reading the load of the workers: %w", err)
	}
	return out, nil
}

// Maxima is the greatest maximum per long queue among the workers: what an instance administrator chooses up to. A queue no worker
// runs has none.
func (l Load) Maxima() map[string]int {
	out := map[string]int{}
	for _, w := range l.Workers {
		for name, n := range w.Max {
			out[name] = max(out[name], n)
		}
	}
	return out
}
