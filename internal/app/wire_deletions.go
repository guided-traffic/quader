package app

import (
	"context"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/maintenance"
)

// The deletion pause of a replica (ha-and-helm.md R-HA-025, D-R1 of backup-and-restore.md R-BAK-025): the API's read and resume, and
// the gauge quader_deletions_paused_since_timestamp_seconds that every web and worker replica reads from PostgreSQL in the background.

// deletionsAPI is the pause behind GET /api/v1/system/maintenance/deletions and its resume; nil on a replica without a database or an
// audit recorder, which answers 503.
func (a *App) deletionsAPI() v1.DeletionPause {
	in := part[infra](a.parts)
	if in.db == nil || in.rec == nil {
		return nil
	}
	return maintenance.New(maintenance.Options{DB: in.db, Recorder: in.rec})
}

// registerDeletionsGauge adds the pause's gauge to the database gauges; it reads the pause with no audit recorder, which a read needs
// not.
func (a *App) registerDeletionsGauge() {
	a.tele.metrics.DBGauges().Add(maintenance.GaugeSource(func(ctx context.Context) (maintenance.Pause, error) {
		db := a.database()
		if db == nil {
			return maintenance.Pause{}, nil
		}
		return maintenance.New(maintenance.Options{DB: db}).State(ctx)
	}))
}
