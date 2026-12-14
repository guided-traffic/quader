package app

import (
	"context"
	"errors"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/blob"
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
	return maintenance.New(maintenance.Options{DB: in.db, Recorder: in.rec, Predecessors: a.predecessors})
}

// predecessors lists the fresh signs of life of installations a restore displaced on this replica's connections (backup-and-restore.md
// Q-BAK-135): one listing per connection, read only while the pause is set. A replica whose blob area or incarnation is not wired yet
// cannot tell, and says so, which refuses a resume.
func (a *App) predecessors(ctx context.Context) ([]maintenance.Predecessor, error) {
	conns, ok := a.objectStores.get()
	facts, known := a.systemFacts()
	if !ok || !known {
		return nil, errors.New("this replica has not read its object-store connections or its incarnation yet")
	}
	seen, err := blob.Predecessors(ctx, conns.List(), facts.Incarnation, time.Now())
	if err != nil {
		return nil, err
	}
	out := make([]maintenance.Predecessor, 0, len(seen))
	for _, p := range seen {
		out = append(out, maintenance.Predecessor{Connection: p.Connection, Incarnation: p.Incarnation, SeenAt: p.SeenAt})
	}
	return out, nil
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
