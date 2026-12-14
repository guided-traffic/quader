package support

import (
	"context"
	"io"
	"time"
)

// The cluster part (R-OPS-027 step 3), written by the collection job on a worker: what PostgreSQL and the configuration know of the
// whole installation. Each file has its source, a function of the composition root; a source that fails marks its file failed and the
// part goes on.

// Source reads one file's value.
type Source func(context.Context) (any, error)

// ClusterSources are the sources of the cluster part's files; a nil source leaves its file absent.
type ClusterSources struct {
	// SystemInfo is the installation's facts, as GET /api/v1/system/info names them (R-OPS-004), with every secret omitted.
	SystemInfo Source
	// EffectiveConfig is the collecting replica's effective configuration (R-OPS-028) with secret values redacted.
	EffectiveConfig Source
	// Replicas, Locks and BackupRuns are the replica registry (R-OPS-003), the advisory locks (R-OPS-026) and the backup runs of the
	// last 30 days from backup_run with their targets as stored (R-BAK-009).
	Replicas, Locks, BackupRuns Source
	// Tasks are the scheduled tasks (R-OPS-019); the failed jobs are read by the store itself.
	Tasks Source
	// Database is the schema version; the table sizes and Quader's sessions are read by the store itself.
	Database Source
}

// writeClusterPart writes the cluster part into w and returns its part list.
func writeClusterPart(ctx context.Context, w io.Writer, src ClusterSources, own clusterReads, in Include) ([]Item, error) {
	p := newPartWriter(w, ClusterPlan(in), time.Now().UTC())
	for _, f := range []struct {
		name string
		read Source
	}{
		{itemSystemInfo, src.SystemInfo},
		{itemEffectiveConfig, src.EffectiveConfig},
		{itemReplicas, src.Replicas},
		{itemLocks, src.Locks},
		{itemBackupRuns, src.BackupRuns},
		{itemTasks, src.Tasks},
		{itemFailedJobs, own.failedJobs},
		{itemDatabase, own.database(src.Database)},
		{itemSlowQueries, own.slowQueries},
	} {
		if err := p.source(ctx, f.name, f.read); err != nil {
			return nil, err
		}
	}
	if err := p.close(); err != nil {
		return nil, err
	}
	return p.items, nil
}
