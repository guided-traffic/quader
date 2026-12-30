// Package platform verifies the platform protection that R-HA-023 declares: the point-in-time recovery of PostgreSQL and the
// versioning of the blob bucket. It reports, and changes nothing. The task backup-check runs it daily and stores the result;
// every replica exports it as the gauge quader_backup_check_ok{check,connection}, which the alert QuaderBackupCheckFailed reads. `quader
// admin backup check` runs the same checks on demand.
//
// A check exists only for what the operator declared: with backup.recovery_window and backup.object_versioning at their
// defaults nothing is checked and the gauge has no series, so an installation that relies on quader's own backup alone is not
// alerted for the absence of a protection it never claimed. A setting the credential may not read is unknown and has no
// series either ("otherwise unknown", R-HA-023); it is neither a pass nor an alarm. The base backups of PostgreSQL are unknown on every
// installation (Q-HA-35010): only the archive or the backup tool knows them, and the chart's alerts read the tool's metrics.
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobcrypt"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The checks, the values of the label check.
const (
	CheckArchiveMode      = "archive_mode"
	CheckArchiveOutcome   = "archive_outcome"
	CheckBaseBackup       = "base_backup" // always unknown, so never a series: it names what the checks do not see
	CheckObjectVersioning = "object_versioning"
	CheckNoncurrentExpiry = "noncurrent_expiry"
	CheckGracePeriod      = "grace_period"
)

// StateKey is the system_state key that holds the newest result, so that every replica exports it, not only the worker that
// ran the task.
const StateKey = "backup_check"

// Status of a check.
type Status string

// The statuses.
const (
	StatusOK      Status = "ok"
	StatusFailed  Status = "failed"
	StatusUnknown Status = "unknown"
)

// Result is the outcome of one check.
type Result struct {
	Check string `json:"check"`
	// Connection is the connection whose bucket a bucket check read (R-HA-023: each connection, the label connection); empty
	// for the checks of the database and the configuration.
	Connection string `json:"connection,omitempty"`
	Status     Status `json:"status"`
	Detail     string `json:"detail"`
}

// Report is what one run found, and when.
type Report struct {
	At      time.Time `json:"at"`
	Results []Result  `json:"results"`
}

// Settings are the declarations the checks hold the platform to.
type Settings struct {
	// RecoveryWindow is backup.recovery_window; 0 is undeclared.
	RecoveryWindow time.Duration
	// ObjectVersioning is backup.object_versioning.
	ObjectVersioning bool
	// GracePeriod is storage.gc.grace_period.
	GracePeriod time.Duration
}

// Bucket reads the protection settings of the blob bucket. *s3.Client implements it.
type Bucket interface {
	VersioningStatus(ctx context.Context) (string, error)
	NoncurrentExpiries(ctx context.Context) ([]s3.NoncurrentExpiry, error)
}

// ConnectionBucket is the bucket of one object-store connection, which the bucket checks read (R-HA-023, backup-and-restore.md
// R-BAK-030).
type ConnectionBucket struct {
	Connection string
	// Prefix is the connection's key prefix, without a slash at its end; empty is the bucket's root.
	Prefix string
	Bucket Bucket
}

// restoredKeys are the prefixes of the keys a restore to an earlier point may need an older version of: the connection's blobs
// (storage.md R-STOR-001, R-STOR-086) and its revocation journal (R-HA-054). Staging objects and probes are not among them.
func (b ConnectionBucket) restoredKeys() []string {
	journalKeys := journal.Dir + "/"
	if b.Prefix != "" {
		journalKeys = b.Prefix + "/" + journalKeys
	}
	return []string{blob.KeyPrefix(b.Prefix), blobcrypt.KeyedPrefix(b.Prefix), journalKeys}
}

// shortestExpiry returns the rule that expires noncurrent versions of the connection's restored keys first; ok is false when no
// rule matches one of them. A rule matches when its prefix contains such a family of keys or lies within one.
func (b ConnectionBucket) shortestExpiry(rules []s3.NoncurrentExpiry) (first s3.NoncurrentExpiry, ok bool) {
	for _, r := range rules {
		reaches := slices.ContainsFunc(b.restoredKeys(), func(k string) bool {
			return strings.HasPrefix(k, r.Prefix) || strings.HasPrefix(r.Prefix, k)
		})
		if reaches && (!ok || r.Days < first.Days) {
			first, ok = r, true
		}
	}
	return first, ok
}

// Checker runs the checks.
type Checker struct {
	// ArchiveMode returns SHOW archive_mode; ArchiveModeOf builds it over a connection.
	ArchiveMode func(ctx context.Context) (string, error)
	// Archiver returns what pg_stat_archiver says of the archive command's attempts; ArchiverOf builds it over a connection.
	// Nil checks no outcome.
	Archiver func(ctx context.Context) (Archiver, error)
	// Buckets are the buckets of every connection of the configuration, in its order: the bucket checks report each.
	Buckets  []ConnectionBucket
	Settings Settings
	Now      func() time.Time
}

// Run runs the checks of the declared protection. A failure to read a setting that is not "may not read" is an error: the
// run did not complete and stores nothing.
func (c Checker) Run(ctx context.Context) (Report, error) {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	s := c.Settings
	rep := Report{At: now().UTC(), Results: []Result{}}
	add := func(check string, st Status, format string, a ...any) {
		rep.Results = append(rep.Results, Result{Check: check, Status: st, Detail: fmt.Sprintf(format, a...)})
	}

	if s.RecoveryWindow > 0 {
		mode, err := c.ArchiveMode(ctx)
		if err != nil {
			return Report{}, fmt.Errorf("SHOW archive_mode: %w", err)
		}
		if m := strings.ToLower(mode); m == "on" || m == "always" {
			add(CheckArchiveMode, StatusOK, "archive_mode is %s", mode)
			if c.Archiver != nil {
				st, format, args, err := archiveOutcome(ctx, c.Archiver)
				if err != nil {
					return Report{}, fmt.Errorf("pg_stat_archiver: %w", err)
				}
				add(CheckArchiveOutcome, st, format, args...)
			}
			add(CheckBaseBackup, StatusUnknown, "Quader cannot see PostgreSQL's base backups, only the archive and the backup tool know them: the chart's alerts QuaderDatabaseBaseBackupStale, QuaderDatabaseRecoveryWindowShort and QuaderDatabaseBaseBackupUnwatched read the backup tool's metrics (metrics.prometheusRule)")
		} else {
			add(CheckArchiveMode, StatusFailed, "archive_mode is %s: PostgreSQL archives no WAL, so a restore to a point in time within the recovery window %s is not possible", mode, s.RecoveryWindow)
		}
		if s.ObjectVersioning || s.GracePeriod >= s.RecoveryWindow {
			add(CheckGracePeriod, StatusOK, "storage.gc.grace_period %s, recovery window %s, object_versioning %t", s.GracePeriod, s.RecoveryWindow, s.ObjectVersioning)
		} else {
			add(CheckGracePeriod, StatusFailed, "storage.gc.grace_period %s is shorter than the recovery window %s and object_versioning is off: a restored database could reference a deleted object (R-HA-024)", s.GracePeriod, s.RecoveryWindow)
		}
	}

	if s.ObjectVersioning {
		for _, b := range c.Buckets {
			results, err := checkBucket(ctx, b, s)
			if err != nil {
				return Report{}, fmt.Errorf("connection %s: %w", b.Connection, err)
			}
			rep.Results = append(rep.Results, results...)
		}
	}
	return rep, nil
}

// checkBucket runs the bucket checks of one connection: its versioning and, with a declared window, the expiry of its
// noncurrent versions.
func checkBucket(ctx context.Context, b ConnectionBucket, s Settings) ([]Result, error) {
	var out []Result
	add := func(check string, st Status, format string, a ...any) {
		out = append(out, Result{Check: check, Connection: b.Connection, Status: st, Detail: "connection " + b.Connection + ": " + fmt.Sprintf(format, a...)})
	}
	status, err := b.Bucket.VersioningStatus(ctx)
	switch {
	case errors.Is(err, s3.ErrProtectionUnknown):
		add(CheckObjectVersioning, StatusUnknown, "the credential may not read the bucket's versioning")
	case err != nil:
		return nil, err
	case status == "Enabled":
		add(CheckObjectVersioning, StatusOK, "bucket versioning is Enabled")
	default:
		if status == "" {
			status = "not enabled"
		}
		add(CheckObjectVersioning, StatusFailed, "bucket versioning is %s, but backup.object_versioning asserts it", status)
	}
	if s.RecoveryWindow > 0 {
		rules, err := b.Bucket.NoncurrentExpiries(ctx)
		switch {
		case errors.Is(err, s3.ErrProtectionUnknown):
			add(CheckNoncurrentExpiry, StatusUnknown, "the credential may not read the bucket's lifecycle rules")
			return out, nil
		case err != nil:
			return nil, err
		}
		rule, limited := b.shortestExpiry(rules)
		where := ""
		if rule.Prefix != "" {
			where = " below " + rule.Prefix
		}
		switch {
		case !limited:
			add(CheckNoncurrentExpiry, StatusOK, "no lifecycle rule expires noncurrent versions of the connection's blobs or journal")
		case time.Duration(rule.Days)*24*time.Hour >= s.RecoveryWindow:
			add(CheckNoncurrentExpiry, StatusOK, "noncurrent versions%s expire after %d days, the recovery window is %s", where, rule.Days, s.RecoveryWindow)
		default:
			add(CheckNoncurrentExpiry, StatusFailed, "noncurrent versions%s expire after %d days, before the recovery window of %s ends", where, rule.Days, s.RecoveryWindow)
		}
	}
	return out, nil
}

// Archiver is the part of pg_stat_archiver the outcome check reads: the times of the newest archived and the newest failed WAL
// segment, nil when there was none since the statistics were reset (a fresh primary after a failover has neither).
type Archiver struct {
	LastArchivedAt *time.Time
	LastFailedAt   *time.Time
}

// errArchiverUnreadable is an Archiver's answer when the role may not read the view: the outcome is unknown.
var errArchiverUnreadable = errors.New("pg_stat_archiver is not readable")

// archiveOutcome is the check archive_outcome (R-HA-023): failed when the newest attempt of the archive command failed, ok when
// it succeeded, unknown when nothing was attempted yet or the view may not be read.
func archiveOutcome(ctx context.Context, read func(ctx context.Context) (Archiver, error)) (Status, string, []any, error) {
	a, err := read(ctx)
	switch {
	case errors.Is(err, errArchiverUnreadable):
		return StatusUnknown, "the database role may not read pg_stat_archiver", nil, nil
	case err != nil:
		return "", "", nil, err
	case a.LastFailedAt != nil && (a.LastArchivedAt == nil || a.LastFailedAt.After(*a.LastArchivedAt)):
		last := "none"
		if a.LastArchivedAt != nil {
			last = a.LastArchivedAt.UTC().Format(time.RFC3339)
		}
		return StatusFailed, "the archive command failed at %s and has not succeeded since (last success %s): WAL is not archived, so the recovery window is not kept",
			[]any{a.LastFailedAt.UTC().Format(time.RFC3339), last}, nil
	case a.LastArchivedAt == nil:
		return StatusUnknown, "no WAL segment was archived since the statistics were reset (a fresh primary archives its first segment soon)", nil, nil
	}
	return StatusOK, "the newest WAL segment was archived at %s", []any{a.LastArchivedAt.UTC().Format(time.RFC3339)}, nil
}

// ArchiverOf reads pg_stat_archiver over a database connection; a role that may not read it answers unknown.
func ArchiverOf(db q.DBTX) func(ctx context.Context) (Archiver, error) {
	return func(ctx context.Context) (Archiver, error) {
		var a Archiver
		err := db.QueryRow(ctx, "SELECT last_archived_time, last_failed_time FROM pg_catalog.pg_stat_archiver").Scan(&a.LastArchivedAt, &a.LastFailedAt)
		if postgres.IsPrivilegeError(err) {
			return a, errArchiverUnreadable
		}
		return a, err
	}
}

// ArchiveModeOf reads archive_mode over a database connection.
func ArchiveModeOf(db q.DBTX) func(ctx context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		var mode string
		err := db.QueryRow(ctx, "SELECT current_setting('archive_mode')").Scan(&mode)
		return mode, err
	}
}

// Store writes the report to system_state.
func Store(ctx context.Context, db q.DBTX, rep Report) error {
	raw, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	return q.New(db).UpsertSystemState(ctx, q.UpsertSystemStateParams{Key: StateKey, Value: raw})
}

// Load reads the stored report; ok is false when no run has stored one.
func Load(ctx context.Context, db q.DBTX) (rep Report, ok bool, err error) {
	row, err := q.New(db).GetSystemState(ctx, StateKey)
	if postgres.IsNoRows(err) {
		return Report{}, false, nil
	}
	if err != nil {
		return Report{}, false, err
	}
	if err := json.Unmarshal(row.Value, &rep); err != nil {
		return Report{}, false, fmt.Errorf("system_state %s is not a check report: %w", StateKey, err)
	}
	return rep, true, nil
}

// Export sets quader_backup_check_ok{check,connection} from a report: 1 for ok, 0 for failed, and no series for unknown or
// undeclared; connection is empty for the checks of the database and the configuration. It first removes every series, so a
// check that is no longer declared, or a connection that is gone, leaves the gauge.
func Export(g *prometheus.GaugeVec, rep Report) {
	g.Reset()
	for _, r := range rep.Results {
		switch r.Status {
		case StatusOK:
			g.WithLabelValues(r.Check, r.Connection).Set(1)
		case StatusFailed:
			g.WithLabelValues(r.Check, r.Connection).Set(0)
		case StatusUnknown:
		}
	}
}
