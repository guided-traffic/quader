package backup

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The record of a verification (R-BAK-019, Q-BAK-85): one row of backup_verification, written once at the end of `quader backup
// verify` with the replicas' runtime login, which the backup's own login may read but not write (H-555). It is no backup_run: a
// verification holds no slot, no lease and no hold, so a killed one records nothing and QuaderBackupVerifyStale reports the gap.

// VerifyScope is what a verification checked: the newest complete backup, every one, or one by its ID.
type VerifyScope string

// The scopes.
const (
	ScopeLatest VerifyScope = "latest"
	ScopeAll    VerifyScope = "all"
	ScopeBackup VerifyScope = "backup"
)

// MaxStoredFindings is how many findings a verification's record keeps (Q-BAK-85): the command prints every finding, the record the
// first ones, findings_count the number.
const MaxStoredFindings = 1000

// NewVerification is what a verification records at its end.
type NewVerification struct {
	ID            string
	Trigger       Trigger
	Scope         VerifyScope
	Deep          bool
	Target        string
	Pod           string
	JobName       string
	QuaderVersion string
	// State is completed (the verification ran to its end, with or without findings), failed or interrupted.
	State State
	// NewestBackupID and NewestSnapshotAt name the newest complete backup the target's listing held; empty when it held none or
	// the run did not get as far as the listing.
	NewestBackupID   string
	NewestSnapshotAt *time.Time
	CompleteBackups  int
	FindingsCount    int64
	// Result is the stored report (verified IDs, the first [MaxStoredFindings] findings); Error the problem object of a failed or
	// interrupted run.
	Result, Error json.RawMessage
	// Duration is how long the run took by the pod's monotonic clock: the record's times are the database's.
	Duration time.Duration
}

// Verification is one row of backup_verification.
type Verification struct {
	ID               string
	Trigger          Trigger
	Scope            VerifyScope
	Deep             bool
	Target           string
	Pod              string
	JobName          string
	QuaderVersion    string
	State            State
	NewestBackupID   string
	NewestSnapshotAt *time.Time
	CompleteBackups  int
	FindingsCount    int64
	Result, Error    json.RawMessage
	StartedAt        time.Time
	FinishedAt       time.Time
	// Blobs are the blobs the stored findings name, as the installation holds them when the row is read (R-UI-283): a screen names a
	// blob by the files that hold it, its digest a detail. Filled by ListVerifications, in the order of the digests.
	Blobs []HeldBlob
}

// HeldBlob is a blob a verification's finding names, as the installation holds it now: Size is -1 when it no longer stores the blob,
// Items how many items hold it, First the first of them (nil for none).
type HeldBlob struct {
	SHA256 string
	Size   int64
	Items  int64
	First  *BlobItem
}

// BlobItem is an item that holds a blob: its project, its repository's key, its path, and whether it lies in the trash.
type BlobItem struct {
	Project, Repository, Path string
	Trashed                   bool
}

// findingDigests are the blobs a stored report's findings name, each once, in their order: a pool object is named by the hex of its
// SHA-256, with ".<pool>" after it for an encrypted connection's copy (format.BlobEntry.PoolName); the target's other objects (the
// marker, a backup's files) name none.
func findingDigests(result json.RawMessage) [][]byte {
	var report struct {
		Findings []struct {
			Object string `json:"object"`
		} `json:"findings"`
	}
	if len(result) == 0 || json.Unmarshal(result, &report) != nil {
		return nil
	}
	seen := map[string]bool{}
	var out [][]byte
	for _, f := range report.Findings {
		name := strings.TrimPrefix(f.Object, "sha256:")
		if len(name) < 64 || (len(name) > 64 && name[64] != '.') {
			continue
		}
		d, err := hex.DecodeString(name[:64])
		if err != nil || seen[name[:64]] {
			continue
		}
		seen[name[:64]] = true
		out = append(out, d)
	}
	return out
}

// VerificationStore is what the verify pod writes.
type VerificationStore interface {
	// Record inserts the row. The backup's own login fails with SQLSTATE 42501 (H-555).
	Record(ctx context.Context, v NewVerification) error
	// PruneVerifications deletes the rows older than the history (backup.run_history).
	PruneVerifications(ctx context.Context, older time.Duration) (int64, error)
}

// VerificationFilter selects verifications for the API (R-API-050). Empty fields do not filter.
type VerificationFilter struct {
	State, Trigger string
	// After is the keyset position of the previous page; nil for the first page.
	After *VerificationCursor
	Limit int
}

// VerificationCursor is the position after a verification: its (finished_at, id).
type VerificationCursor struct {
	FinishedAt time.Time
	ID         string
}

// VerificationReader is what the replicas read: the API, the summary and the gauges. It never writes.
type VerificationReader interface {
	ListVerifications(ctx context.Context, f VerificationFilter) ([]Verification, error)
	CountVerifications(ctx context.Context, f VerificationFilter) (int64, error)
	// LastVerification returns the newest verification that ended completed or failed: an interrupted one says nothing about the
	// target.
	LastVerification(ctx context.Context) (Verification, bool, error)
}

// VerificationNotRecorded gives a failure to record a verification its exit code (Q-BAK-85): a login that may not write the record is
// a configuration error (exit 2), the backup's own login by design (H-555); a database that does not answer is temporary (exit 75).
func VerificationNotRecorded(err error) error {
	switch {
	case postgres.IsState(err, "42501"):
		return Failf(ExitUsage, CodeRecordRefused,
			"the database login of this pod may not write backup_verification (%v): a verification records with the replicas' login, which the chart mounts into <fullname>-backup-verify; the backup's own login (database.backup_role) cannot write it, so a backup cannot record that its target is fine (H-555)", err)
	case postgres.IsUnavailable(err):
		return Fail(ExitTemporary, CodeTemporary, fmt.Errorf("the verification could not be recorded: %w", err))
	}
	return Fail(ExitFailed, CodeInternal, fmt.Errorf("the verification could not be recorded: %w", err))
}

var (
	_ VerificationStore  = (*PGStore)(nil)
	_ VerificationReader = (*PGStore)(nil)
)

// Record implements VerificationStore. The report and the error pass the log scrubber, as a run's do.
func (s *PGStore) Record(ctx context.Context, v NewVerification) error {
	result, runErr, err := scrubbedRecord(v.Result, v.Error)
	if err != nil {
		return err
	}
	arg := q.InsertBackupVerificationParams{
		ID: v.ID, Trigger: string(v.Trigger), Scope: string(v.Scope), Deep: v.Deep, Target: v.Target, Pod: v.Pod, JobName: v.JobName,
		QuaderVersion: v.QuaderVersion, State: string(v.State), NewestBackupID: v.NewestBackupID,
		CompleteBackups: int32(min(v.CompleteBackups, 1<<31-1)), //nolint:gosec // bounded just above
		FindingsCount:   v.FindingsCount, Result: string(result), Error: string(runErr), DurationSecs: max(v.Duration.Seconds(), 0),
	}
	if v.NewestSnapshotAt != nil {
		arg.NewestSnapshotAt = v.NewestSnapshotAt.UTC().Format(time.RFC3339Nano)
	}
	return s.write(ctx, func(qs *q.Queries) error { return qs.InsertBackupVerification(ctx, arg) })
}

// PruneVerifications implements VerificationStore.
func (s *PGStore) PruneVerifications(ctx context.Context, older time.Duration) (n int64, err error) {
	err = s.write(ctx, func(qs *q.Queries) (e error) { n, e = qs.DeleteOldBackupVerifications(ctx, older.Seconds()); return })
	return n, err
}

// ListVerifications implements VerificationReader.
func (s *PGStore) ListVerifications(ctx context.Context, f VerificationFilter) ([]Verification, error) {
	arg := q.ListBackupVerificationsParams{
		State: f.State, Trigger: f.Trigger,
		RowLimit: int32(max(f.Limit, 1)), //nolint:gosec // a page size, bounded by the caller
	}
	if f.After != nil {
		arg.HasCursor, arg.CursorAt, arg.CursorID = true, f.After.FinishedAt.UTC().Format(time.RFC3339Nano), f.After.ID
	} else {
		arg.CursorAt, arg.CursorID = "1970-01-01T00:00:00Z", "00000000-0000-0000-0000-000000000000"
	}
	var rows []q.BackupVerification
	if err := s.read(ctx, func(qs *q.Queries) (err error) { rows, err = qs.ListBackupVerifications(ctx, arg); return }); err != nil {
		return nil, err
	}
	out := make([]Verification, len(rows))
	for i, r := range rows {
		out[i] = toVerification(r)
	}
	return out, s.heldBlobs(ctx, out)
}

// heldBlobs fills the blobs the findings of a page name, in one read for the whole page.
func (s *PGStore) heldBlobs(ctx context.Context, page []Verification) error {
	per := make([][][]byte, len(page))
	var all [][]byte
	for i, v := range page {
		per[i] = findingDigests(v.Result)
		all = append(all, per[i]...)
	}
	if len(all) == 0 {
		return nil
	}
	var rows []q.VerificationBlobHoldersRow
	if err := s.read(ctx, func(qs *q.Queries) (err error) { rows, err = qs.VerificationBlobHolders(ctx, all); return }); err != nil {
		return err
	}
	held := make(map[string]HeldBlob, len(rows))
	for _, r := range rows {
		b := HeldBlob{SHA256: hex.EncodeToString(r.Sha256), Size: r.Size, Items: r.ItemCount}
		if r.ItemCount > 0 {
			b.First = &BlobItem{Project: r.ProjectKey, Repository: r.RepoKey, Path: r.Path, Trashed: r.Trashed}
		}
		held[b.SHA256] = b
	}
	for i := range page {
		for _, d := range per[i] {
			if b, ok := held[hex.EncodeToString(d)]; ok {
				page[i].Blobs = append(page[i].Blobs, b)
			}
		}
	}
	return nil
}

// CountVerifications implements VerificationReader.
func (s *PGStore) CountVerifications(ctx context.Context, f VerificationFilter) (n int64, err error) {
	arg := q.CountBackupVerificationsParams{State: f.State, Trigger: f.Trigger}
	err = s.read(ctx, func(qs *q.Queries) (e error) { n, e = qs.CountBackupVerifications(ctx, arg); return })
	return n, err
}

// LastVerification implements VerificationReader.
func (s *PGStore) LastVerification(ctx context.Context) (Verification, bool, error) {
	var rows []q.BackupVerification
	if err := s.read(ctx, func(qs *q.Queries) (err error) { rows, err = qs.LastBackupVerification(ctx); return }); err != nil || len(rows) == 0 {
		return Verification{}, false, err
	}
	return toVerification(rows[0]), true, nil
}

func toVerification(r q.BackupVerification) Verification {
	v := Verification{
		ID: r.ID.String(), Trigger: Trigger(r.Trigger), Scope: VerifyScope(r.Scope), Deep: r.Deep, Target: r.Target, Pod: r.Pod,
		QuaderVersion: r.QuaderVersion, State: State(r.State), CompleteBackups: int(r.CompleteBackups), FindingsCount: r.FindingsCount,
		Result: r.Result, Error: r.Error, StartedAt: r.StartedAt.Time, FinishedAt: r.FinishedAt.Time,
	}
	if r.JobName.Valid {
		v.JobName = r.JobName.String
	}
	if r.NewestBackupID.Valid {
		v.NewestBackupID = r.NewestBackupID.String
	}
	if r.NewestSnapshotAt.Valid {
		t := r.NewestSnapshotAt.Time
		v.NewestSnapshotAt = &t
	}
	return v
}
