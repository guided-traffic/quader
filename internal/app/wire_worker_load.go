package app

import (
	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/fills"
	"github.com/guided-traffic/quader/internal/jobs"
)

// workerLoad is the reader of what the workers run (operations-and-observability.md R-OPS-003) over the replica's database; nil on a
// role without one answers it with 503.
func (a *App) workerLoad() v1.WorkerLoadReader {
	db := part[infra](a.parts).db
	if db == nil {
		return nil
	}
	return jobs.LoadReader{
		DB: db, StaleAfter: a.cfg.System.HeartbeatStaleAfter,
		FreshAfter: fills.FreshIntervals * a.cfg.Proxy.UpstreamDownloads.PublishInterval,
	}
}
