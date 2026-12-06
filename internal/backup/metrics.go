package backup

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/observability"
)

// The metric families of the backup lane (R-BAK-014, operations-and-observability.md R-OPS-008). The gauges are read from
// PostgreSQL by every web and worker replica with single-row queries on backup_run and backup_verification, reused for 30 seconds,
// so every replica reports the same value and dashboards use max. A backup or verify pod opens no listener (Q-BAK-85): every family
// comes from the replicas. The names are the contract of the alert rules in the chart (R-HA-045). The families that carry a
// timestamp of an event that may never have happened (the last success, the last failure, the snapshot of the newest verified
// backup) have no series until it did, so a rule can tell "never" from a value.
const (
	MetricLastSuccess      = "quader_backup_last_success_timestamp_seconds"
	MetricLastFailure      = "quader_backup_last_failure_timestamp_seconds"
	MetricExpectedInterval = "quader_backup_expected_interval_seconds"
	MetricLastDuration     = "quader_backup_last_duration_seconds"
	MetricLastDatabase     = "quader_backup_last_database_bytes"
	MetricLastBlob         = "quader_backup_last_blob_bytes"
	MetricLastCopied       = "quader_backup_last_copied_bytes"
	MetricRunning          = "quader_backup_running"
	MetricRunningSeconds   = "quader_backup_running_seconds"
	MetricGCHold           = "quader_backup_gc_hold"
	MetricPinnedBlobs      = "quader_backup_pinned_blobs"
	MetricSnapshotOpen     = "quader_backup_snapshot_open_seconds"
	MetricSourceDamaged    = "quader_backup_source_blobs_damaged"
	MetricLastVerify       = "quader_backup_last_verify_timestamp_seconds"
	MetricLastVerifyFinds  = "quader_backup_last_verify_findings"
	MetricVerifiedSnapshot = "quader_backup_verified_snapshot_timestamp_seconds"
	MetricVerifyExpected   = "quader_backup_verify_expected_interval_seconds"
	MetricCheckOK          = "quader_backup_check_ok"
)

// Metrics holds the families. Build it once per process with NewMetrics; a nil *Metrics records nothing.
type Metrics struct {
	// LastSuccess and LastFailure have no series until a run succeeded or failed (Q-OPS-180); the alert expressions
	// handle the absence.
	LastSuccess, LastFailure                 *prometheus.GaugeVec
	ExpectedInterval, LastDuration           prometheus.Gauge
	LastDatabase, LastBlob, LastCopied       prometheus.Gauge
	Running                                  *prometheus.GaugeVec // operation, state
	RunningSeconds                           prometheus.Gauge
	GCHold                                   *prometheus.GaugeVec // mode
	PinnedBlobs, SnapshotOpen, SourceDamaged prometheus.Gauge
	LastVerify, LastVerifyFindings           prometheus.Gauge
	// VerifiedSnapshot has no series while no verification found a backup in the target (Q-BAK-85).
	VerifiedSnapshot       *prometheus.GaugeVec
	VerifyExpectedInterval prometheus.Gauge
	// CheckOK is the result of the platform checks of R-HA-023, set from the stored report of the task backup-check
	// (internal/backup/platform); a check that is not declared or not readable has no series.
	CheckOK *prometheus.GaugeVec // check, connection (empty for the checks of the database and the configuration)
}

// NewMetrics registers the families on m. It panics when called twice for one registry, like every registration in
// internal/observability.
func NewMetrics(m *observability.Metrics) *Metrics {
	g := func(name, help string) prometheus.Gauge { return m.NewGaugeVec(name, help).WithLabelValues() }
	return &Metrics{
		LastSuccess:        m.NewGaugeVec(MetricLastSuccess, "finished_at of the newest completed or completed_with_warnings create run; absent until one exists."),
		LastFailure:        m.NewGaugeVec(MetricLastFailure, "The newest failed or abandoned create run, or a create run in an active state whose lease expired; interrupted runs do not count; absent until one exists."),
		ExpectedInterval:   g(MetricExpectedInterval, "backup.expected_interval of this replica's configuration: the threshold of QuaderBackupStale."),
		LastDuration:       g(MetricLastDuration, "Duration of the newest successful create run."),
		LastDatabase:       g(MetricLastDatabase, "Database bytes of the newest successful create run."),
		LastBlob:           g(MetricLastBlob, "Referenced blob bytes of the newest successful create run."),
		LastCopied:         g(MetricLastCopied, "Bytes copied by the newest successful create run."),
		Running:            m.NewGaugeVec(MetricRunning, "1 for the operation and state of the active run with a valid lease, if any.", "operation", "state"),
		RunningSeconds:     g(MetricRunningSeconds, "Age of the active create or delete run with a valid lease, else 0."),
		GCHold:             m.NewGaugeVec(MetricGCHold, "1 while a valid garbage-collection hold of that mode exists.", "mode"),
		PinnedBlobs:        g(MetricPinnedBlobs, "Pins left, from the active run's progress."),
		SnapshotOpen:       g(MetricSnapshotOpen, "Age of the active run's open snapshot, else 0."),
		SourceDamaged:      g(MetricSourceDamaged, "Damaged blobs recorded by the newest successful create run."),
		LastVerify:         g(MetricLastVerify, "Finish time of the newest verification that ended completed or failed (backup_verification)."),
		LastVerifyFindings: g(MetricLastVerifyFinds, "Findings of the newest verification that ended completed or failed; an empty target is one."),
		VerifiedSnapshot: m.NewGaugeVec(MetricVerifiedSnapshot,
			"snapshotAt of the newest complete backup the newest verification found in the target; absent while none was found."),
		VerifyExpectedInterval: g(MetricVerifyExpected, "backup.verify_expected_interval of this replica's configuration: the threshold of QuaderBackupVerifyStale."),
		CheckOK:                m.NewGaugeVec(MetricCheckOK, "1 when a declared platform protection (R-HA-023) holds, 0 when it does not; no series for a check that is not declared or that the credential may not read. connection names the connection of a bucket check.", "check", "connection"),
	}
}
