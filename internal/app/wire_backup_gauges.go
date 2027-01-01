package app

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/gauges"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
)

// The wiring of what a replica shows of the backup job (R-BAK-014, R-API-050, R-OPS-004, R-OPS-007): the gauges of the job and
// of the revocation journal, read from PostgreSQL in the background, and the sources of the read-only API.

// backupMetrics holds the families of the lane on this replica's registry, registered once (the registry panics on a second
// registration of a name).
type backupMetrics struct {
	once sync.Once
	bak  *backup.Metrics
	jrnl *journal.Metrics
}

func (a *App) laneMetrics() *backupMetrics {
	a.backupMx.once.Do(func() {
		a.backupMx.bak = backup.NewMetrics(a.tele.metrics)
		a.backupMx.jrnl = journal.NewMetrics(a.tele.metrics)
	})
	return &a.backupMx
}

// registerBackupGauges registers the families and adds the source that sets them. The source has no descriptors of its own: the
// values live in the families, and a scrape reads memory. The evaluation runs once per metrics.db_gauge_interval and reuses
// its result for 30 seconds (gauges.Reuse), so a replica adds one evaluation per interval to the database, whatever the
// scrape rate.
func (a *App) registerBackupGauges() {
	m := a.laneMetrics()
	expected, verifyExpected := a.cfg.Backup.ExpectedInterval, a.cfg.Backup.VerifyExpectedInterval
	m.bak.ExpectedInterval.Set(expected.Seconds())
	m.bak.VerifyExpectedInterval.Set(verifyExpected.Seconds())
	var col *gauges.Collector
	a.tele.metrics.DBGauges().Add(observability.GaugeSource{
		Name: "backup",
		Collect: func(ctx context.Context) ([]prometheus.Metric, error) {
			db := a.database()
			if db == nil {
				return nil, nil
			}
			if col == nil {
				store := backup.NewPGStore(db)
				col = gauges.New(gauges.Options{
					Reader: store, Verifications: store, Backup: m.bak, Journal: m.jrnl, ExpectedInterval: expected,
					VerifyExpectedInterval: verifyExpected, JournalConnections: journalConnections(a.cfg.Storage.Connections),
				})
			}
			if err := col.Refresh(ctx); err != nil {
				return nil, err
			}
			return nil, db.Read(ctx, func(c q.DBTX) error { return exportBackupCheck(ctx, c, m.bak) })
		},
	})
}

// backupAPI is the sources of the backup operations and of the backup block of the system information. A replica without a
// database answers them with 503 and null.
func (a *App) backupAPI() v1.BackupServices {
	b := a.cfg.Backup
	out := v1.BackupServices{
		ExpectedInterval: b.ExpectedInterval, VerifyExpectedInterval: b.VerifyExpectedInterval, BackupLoginSeparate: a.cfg.Database.BackupRole != "",
		Namespace: b.ManualRun.Namespace, CronJob: b.ManualRun.CronJob,
	}
	// The chart gives the replicas and the backup's Jobs one configuration file, so these are the keys the next run and a restore trust.
	// With a list the backup refuses to start with, the replica trusts none and calls no backup verified.
	if trusted, err := format.ParseTrustedKeys(b.Signing.TrustedKeys); err != nil {
		a.log.Warn("backup.signing.trusted_keys cannot be read, so no stored backup is shown as signed by a trusted key", "error", err)
	} else {
		out.TrustedKeyIDs = trusted.IDs()
	}
	if db := a.database(); db != nil {
		store := backup.NewPGStore(db)
		out.Runs, out.Verifications = store, store
		out.RestoredFrom = restoredFrom(db)
	}
	return out
}

// restoredFrom reads system_state restored_from, the backup a restore recorded (R-BAK-022); nil for an installation that was
// never restored, and after a platform restore, which came from no backup.
func restoredFrom(db *postgres.DB) func(context.Context) (*gen.BackupRestoredFrom, error) {
	return func(ctx context.Context) (*gen.BackupRestoredFrom, error) {
		var out *gen.BackupRestoredFrom
		err := db.Read(ctx, func(c q.DBTX) error {
			out = nil
			row, err := q.New(c).GetSystemState(ctx, "restored_from")
			if postgres.IsNoRows(err) {
				return nil //nolint:nilerr // no row is an installation that was never restored
			}
			if err != nil {
				return err
			}
			var v gen.BackupRestoredFrom
			if err := json.Unmarshal(row.Value, &v); err != nil {
				return fmt.Errorf("system_state restored_from is not the object of R-BAK-022: %w", err)
			}
			if v.BackupId != "" {
				out = &v
			}
			return nil
		})
		return out, err
	}
}
