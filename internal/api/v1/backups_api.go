package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/gauges"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The read-only API of the backup job (R-API-050, R-BAK-014): the runs from backup_run, the verifications from
// backup_verification (Q-BAK-85), the summary, one run. The replicas read only backup_run, backup_verification, system_state and
// their configuration; they never hold target credentials. The four operations are declared in api/openapi.yaml under "M5 backup"
// with the permission settings:read, which the authorization step checks before a handler runs. No operation writes: a manual
// run is a Job the operator creates (Q-API-10).

// BackupServices are the sources of the backup operations and of the backup block of GET /api/v1/system/info. A zero value
// answers the operations with 503 and the block with null.
type BackupServices struct {
	// Runs reads backup_run (backup.PGStore).
	Runs backup.RunReader
	// Verifications reads backup_verification (backup.PGStore).
	Verifications backup.VerificationReader
	// ExpectedInterval is backup.expected_interval: the threshold of the overdue mark.
	ExpectedInterval time.Duration
	// VerifyExpectedInterval is backup.verify_expected_interval: the threshold of the verification's overdue mark.
	VerifyExpectedInterval time.Duration
	// BackupLoginSeparate is database.backup_role set: only then can the backup not write the verifications' record (H-555).
	BackupLoginSeparate bool
	// TrustedKeyIDs are the IDs of backup.signing.trusted_keys as this replica has them: a backup a run found signed by a key that is not
	// among them is no longer said to be signed by a trusted one (R-BAK-034).
	TrustedKeyIDs []string
	// Namespace and CronJob are backup.manual_run, which the chart renders; "" is unset and shown as null.
	Namespace, CronJob string
	// RestoredFrom reads system_state restored_from; nil, or a nil answer, is an installation that was never restored.
	RestoredFrom func(ctx context.Context) (*gen.BackupRestoredFrom, error)
}

// listedRunsLookback is how many of the newest runs of one operation the summary inspects for the run that last listed the
// target (storedBackups, retention). A create with --no-prune records neither (R-BAK-016), so the newest run is not always
// the one; more than this many such runs in a row leave both null until the next listing run.
const listedRunsLookback = 25

// maxListedRefused is how many refused backups the summary lists, the newest: whoever may write to the target decides how many there are,
// and the screen reads the summary again while it is open. refusedTotal counts all, and quader backup list names them.
const maxListedRefused = 10

func (s *Server) backupRuns() (backup.RunReader, error) {
	if s.o.Backup.Runs == nil {
		return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "The backup runs are not available on this replica.")
	}
	return s.o.Backup.Runs, nil
}

// ListBackupRuns implements GET /api/v1/system/backups (R-API-050).
func (s *Server) ListBackupRuns(w http.ResponseWriter, r *http.Request, params gen.ListBackupRunsParams) {
	reader, err := s.backupRuns()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	lq, err := ParseList(r, ListSpec{
		Filters: []string{"operation", "state", "trigger", "startedFrom", "startedTo"}, Total: true,
	}, s.o.API.Paging)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	filter, err := backupFilter(lq, params)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	if len(lq.After) > 0 {
		cur, ok := decodeRunCursor(lq.After)
		if !ok {
			httpserver.Problem(w, r, invalidCursor())
			return
		}
		filter.After = &cur
	}
	filter.Limit = lq.FetchLimit()
	ctx := r.Context()
	runs, err := reader.List(ctx, filter)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listBackupRuns"))
		return
	}
	page := NewPage(lq, runs, func(run backup.Run) []string {
		return []string{run.StartedAt.UTC().Format(time.RFC3339Nano), run.ID}
	})
	now, err := backupNow(ctx, reader, page.Items)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listBackupRuns"))
		return
	}
	out := MapPage(page, func(run backup.Run) gen.BackupRun { return backupRunBody(run, now) })
	if lq.IncludeTotal {
		total, err := reader.Count(ctx, filter)
		if err != nil {
			httpserver.Problem(w, r, errs.Wrap(err, "api.listBackupRuns"))
			return
		}
		out = out.WithTotal(total)
	}
	WritePage(w, r, out)
}

// GetBackupRun implements GET /api/v1/system/backups/{runId} (R-API-050).
func (s *Server) GetBackupRun(w http.ResponseWriter, r *http.Request, runID openapi_types.UUID) {
	reader, err := s.backupRuns()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	run, ok, err := reader.Get(r.Context(), runID.String())
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getBackupRun"))
		return
	}
	if !ok {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No such backup run."))
		return
	}
	now, err := backupNow(r.Context(), reader, []backup.Run{run})
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getBackupRun"))
		return
	}
	writeJSON(w, r, http.StatusOK, backupRunBody(run, now))
}

// GetBackupSummary implements GET /api/v1/system/backups/summary (R-API-050).
func (s *Server) GetBackupSummary(w http.ResponseWriter, r *http.Request) {
	reader, err := s.backupRuns()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	ctx := r.Context()
	jobs, err := gauges.ReadJobs(ctx, reader)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getBackupSummary"))
		return
	}
	sv := s.o.Backup
	out := gen.BackupSummary{
		ExpectedIntervalSeconds: int64(sv.ExpectedInterval / time.Second),
		LastSuccessAt:           jobs.LastSuccessAt(),
		Overdue:                 jobs.Overdue(sv.ExpectedInterval),
		ManualRun:               gen.BackupManualRun{Namespace: nonEmpty(sv.Namespace), CronJob: nonEmpty(sv.CronJob)},
	}
	if f := jobs.LastFailure(); f != nil {
		out.LastFailure = &gen.BackupLastFailure{RunId: parseUUID(f.RunID), At: f.At, Code: nonEmpty(f.Code)}
	}
	if a := jobs.ActiveRun(); a != nil {
		out.Active = &gen.BackupActiveRun{
			Id: parseUUID(a.ID), Operation: string(a.Operation), State: string(a.State), StartedAt: a.StartedAt,
			LeaseExpired: a.LeaseExpired(jobs.Now),
		}
	}
	newest, err := reader.List(ctx, backup.ListFilter{Limit: 1})
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getBackupSummary"))
		return
	}
	if len(newest) > 0 {
		out.Target = nonEmpty(newest[0].Target)
	}
	out.Retention, out.StoredBackups, err = s.o.Backup.listedTarget(ctx, reader)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getBackupSummary"))
		return
	}
	if sv.RestoredFrom != nil {
		if out.RestoredFrom, err = sv.RestoredFrom(ctx); err != nil {
			httpserver.Problem(w, r, errs.Wrap(err, "api.getBackupSummary"))
			return
		}
	}
	if out.Verification, err = s.verificationStatus(ctx, jobs.Now); err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getBackupSummary"))
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

// verificationStatus is the verification block of the summary (Q-BAK-85): the newest verification that ended completed or failed,
// its overdue mark and the target's age at its end, under the rules of QuaderBackupVerifyStale and QuaderBackupTargetBehind. now is
// the database's clock.
func (s *Server) verificationStatus(ctx context.Context, now time.Time) (gen.BackupVerificationStatus, error) {
	sv := s.o.Backup
	out := gen.BackupVerificationStatus{
		ExpectedIntervalSeconds: int64(sv.VerifyExpectedInterval / time.Second), BackupLoginSeparate: sv.BackupLoginSeparate,
	}
	if sv.Verifications == nil {
		return out, nil
	}
	v, ok, err := sv.Verifications.LastVerification(ctx)
	if err != nil || !ok {
		return out, err
	}
	out.Overdue = gauges.VerificationOverdue(&v, now, sv.VerifyExpectedInterval)
	out.TargetBehind = gauges.TargetBehind(&v, sv.ExpectedInterval)
	out.Last = &gen.BackupVerificationLast{
		Id: parseUUID(v.ID), FinishedAt: v.FinishedAt, State: string(v.State), Trigger: string(v.Trigger), Pod: v.Pod,
		FindingsCount: v.FindingsCount, NewestBackup: verifiedBackupBody(v), Error: jsonObject(v.Error),
	}
	return out, nil
}

// ListBackupVerifications implements GET /api/v1/system/backups/verifications (R-API-050, Q-BAK-85).
func (s *Server) ListBackupVerifications(w http.ResponseWriter, r *http.Request, _ gen.ListBackupVerificationsParams) {
	reader := s.o.Backup.Verifications
	if reader == nil {
		httpserver.Problem(w, r, errs.E(errs.Unavailable, errs.CodeUnavailable, "The backup verifications are not available on this replica."))
		return
	}
	lq, err := ParseList(r, ListSpec{Filters: []string{"state", "trigger"}, Total: true}, s.o.API.Paging)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	filter := backup.VerificationFilter{State: lq.First("state"), Trigger: lq.First("trigger")}
	if filter.State != "" && !inSet(filter.State, "completed", "failed", "interrupted") {
		httpserver.Problem(w, r, refusedParam(errs.NotOneOf("state", "completed", "failed", "interrupted")))
		return
	}
	if filter.Trigger != "" && !inSet(filter.Trigger, "schedule", "manual") {
		httpserver.Problem(w, r, refusedParam(errs.NotOneOf("trigger", "schedule", "manual")))
		return
	}
	if len(lq.After) > 0 {
		cur, ok := decodeRunCursor(lq.After)
		if !ok {
			httpserver.Problem(w, r, invalidCursor())
			return
		}
		filter.After = &backup.VerificationCursor{FinishedAt: cur.StartedAt, ID: cur.ID}
	}
	filter.Limit = lq.FetchLimit()
	ctx := r.Context()
	rows, err := reader.ListVerifications(ctx, filter)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.listBackupVerifications"))
		return
	}
	page := NewPage(lq, rows, func(v backup.Verification) []string {
		return []string{v.FinishedAt.UTC().Format(time.RFC3339Nano), v.ID}
	})
	out := MapPage(page, backupVerificationBody)
	if lq.IncludeTotal {
		total, err := reader.CountVerifications(ctx, filter)
		if err != nil {
			httpserver.Problem(w, r, errs.Wrap(err, "api.listBackupVerifications"))
			return
		}
		out = out.WithTotal(total)
	}
	WritePage(w, r, out)
}

// backupVerificationBody renders a verification in the names of R-API-003.
func backupVerificationBody(v backup.Verification) gen.BackupVerification {
	return gen.BackupVerification{
		Id: parseUUID(v.ID), Trigger: string(v.Trigger), Scope: string(v.Scope), Deep: v.Deep, Target: v.Target, Pod: v.Pod,
		JobName: nonEmpty(v.JobName), QuaderVersion: v.QuaderVersion, State: string(v.State), NewestBackup: verifiedBackupBody(v),
		CompleteBackups: v.CompleteBackups, FindingsCount: v.FindingsCount, Result: jsonObject(v.Result), Error: jsonObject(v.Error),
		Blobs: heldBlobsBody(v.Blobs), StartedAt: v.StartedAt, FinishedAt: v.FinishedAt,
	}
}

// heldBlobsBody renders the blobs a verification's findings name (R-UI-283): the size null where the installation no longer stores the
// blob, the first item null where none holds it.
func heldBlobsBody(bs []backup.HeldBlob) []gen.HeldBlob {
	out := make([]gen.HeldBlob, 0, len(bs))
	for _, b := range bs {
		h := gen.HeldBlob{Sha256: b.SHA256, ItemCount: b.Items}
		if b.Size >= 0 {
			h.Size = &b.Size
		}
		if b.First != nil {
			h.Item = &gen.DamagedBlobItem{Project: b.First.Project, Repository: b.First.Repository, Path: b.First.Path, Trashed: b.First.Trashed}
		}
		out = append(out, h)
	}
	return out
}

func verifiedBackupBody(v backup.Verification) *gen.BackupVerifiedBackup {
	if v.NewestBackupID == "" || v.NewestSnapshotAt == nil {
		return nil
	}
	return &gen.BackupVerifiedBackup{Id: v.NewestBackupID, SnapshotAt: *v.NewestSnapshotAt}
}

// backupInfo is the backup block of GET /api/v1/system/info (R-OPS-004): the short form of the summary under the same overdue
// rule. It is nil where the runs are not wired and, because the block is best effort like the other database facts of the
// answer, when they cannot be read.
func (s *Server) backupInfo(ctx context.Context) *gen.BackupInfo {
	reader := s.o.Backup.Runs
	if reader == nil {
		return nil
	}
	jobs, err := gauges.ReadJobs(ctx, reader)
	if err != nil {
		return nil
	}
	out := &gen.BackupInfo{
		ExpectedIntervalSeconds: int64(s.o.Backup.ExpectedInterval / time.Second),
		LastSuccessAt:           jobs.LastSuccessAt(),
		Overdue:                 jobs.Overdue(s.o.Backup.ExpectedInterval),
	}
	newest, err := reader.List(ctx, backup.ListFilter{Limit: 1})
	if err != nil {
		return nil
	}
	if len(newest) > 0 {
		state := string(newest[0].State)
		out.LastRunState = &state
	}
	return out
}

// listedTarget finds the run that last listed the target, a create or delete run whose result records the retention it
// applied, and returns what it recorded (R-BAK-016, Q-API-11): both are nil until such a run exists.
func (b BackupServices) listedTarget(ctx context.Context, reader backup.RunReader) (*gen.BackupRetention, *gen.StoredBackups, error) {
	var newest *backup.Run
	var result backup.Result
	for _, op := range []backup.Operation{backup.OpCreate, backup.OpDelete} {
		runs, err := reader.List(ctx, backup.ListFilter{Operation: string(op), Limit: listedRunsLookback})
		if err != nil {
			return nil, nil, err
		}
		for i := range runs {
			run := runs[i]
			if !run.State.Succeeded() || run.FinishedAt == nil || (newest != nil && !run.FinishedAt.After(*newest.FinishedAt)) {
				continue
			}
			var res backup.Result
			if json.Unmarshal(run.Result, &res) != nil || res.Retention == nil {
				continue
			}
			newest, result = &run, res
		}
	}
	if newest == nil {
		return nil, nil, nil
	}
	items := make([]gen.StoredBackup, 0, len(result.Retained))
	for _, r := range result.Retained {
		items = append(items, gen.StoredBackup{
			BackupId: r.BackupID, SnapshotAt: r.SnapshotAt, QuaderVersion: r.QuaderVersion, SchemaStep: r.SchemaStep,
			DatabaseBytes: r.DatabaseBytes, BlobCount: r.BlobCount, BlobBytes: r.BlobBytes, Damaged: r.Damaged,
			Signature: string(b.signatureNow(r.Signature, r.SignatureKeyID)), SignatureKeyId: nonEmpty(r.SignatureKeyID),
		})
	}
	// The scan, and so the record, is newest first.
	listed := result.Refused[:min(len(result.Refused), maxListedRefused)]
	refused := make([]gen.RefusedBackup, 0, len(listed))
	for _, r := range listed {
		refused = append(refused, gen.RefusedBackup{BackupId: r.BackupID, Signature: string(r.Signature), SignatureKeyId: nonEmpty(r.SignatureKeyID)})
	}
	return &gen.BackupRetention{KeepLast: result.Retention.KeepLast, KeepWithinSeconds: result.Retention.KeepWithinSeconds},
		&gen.StoredBackups{AsOf: *newest.FinishedAt, RunId: parseUUID(newest.ID), Items: items, Refused: refused, RefusedTotal: len(result.Refused)}, nil
}

// signatureNow is what a recorded signature is worth with the keys trusted now: a restore judges with these, so a backup whose key was
// taken out of them since the run is not called verified (R-BAK-034). Every other state stays as the run found it.
func (b BackupServices) signatureNow(recorded format.SignatureState, keyID string) format.SignatureState {
	switch {
	case recorded != format.SignatureVerified || slices.Contains(b.TrustedKeyIDs, keyID):
		return recorded
	case len(b.TrustedKeyIDs) == 0:
		return format.SignatureNotChecked
	}
	return format.SignatureUnknownKey
}

// backupNow is the database's clock when a run in the answer is in an active state, the only case in which a lease is
// compared; otherwise it costs no query. The comparison never uses the replica's clock where the database's is at hand.
func backupNow(ctx context.Context, reader backup.RunReader, runs []backup.Run) (time.Time, error) {
	for _, run := range runs {
		if run.State.Active() {
			_, now, err := reader.ActiveRuns(ctx)
			return now, err
		}
	}
	return time.Time{}, nil
}

// backupFilter reads the filters of the list. An unknown operation, state or trigger is refused, not an empty list.
func backupFilter(lq ListQuery, params gen.ListBackupRunsParams) (backup.ListFilter, error) {
	f := backup.ListFilter{Operation: lq.First("operation"), State: lq.First("state"), Trigger: lq.First("trigger")}
	if f.Operation != "" && !inSet(f.Operation, "create", "delete") {
		return f, refusedParam(errs.NotOneOf("operation", "create", "delete"))
	}
	if f.Trigger != "" && !inSet(f.Trigger, "schedule", "manual") {
		return f, refusedParam(errs.NotOneOf("trigger", "schedule", "manual"))
	}
	states := []string{
		"starting", "snapshot", "copying", "finalizing", "pruning", "completed", "completed_with_warnings", "failed", "interrupted", "abandoned",
	}
	if f.State != "" && !inSet(f.State, states...) {
		return f, refusedParam(errs.NotOneOf("state", states...))
	}
	if params.StartedFrom != nil {
		f.StartedFrom = *params.StartedFrom
	}
	if params.StartedTo != nil {
		f.StartedTo = *params.StartedTo
	}
	return f, nil
}

func inSet(v string, set ...string) bool {
	for _, s := range set {
		if v == s {
			return true
		}
	}
	return false
}

func decodeRunCursor(key []string) (backup.RunCursor, bool) {
	if len(key) != 2 {
		return backup.RunCursor{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, key[0])
	if err != nil {
		return backup.RunCursor{}, false
	}
	var id openapi_types.UUID
	if id.UnmarshalText([]byte(key[1])) != nil {
		return backup.RunCursor{}, false
	}
	return backup.RunCursor{StartedAt: at, ID: id.String()}, true
}

// backupRunBody renders a run in the names of R-API-003. now is the database's clock for the lease; it is the zero time when
// no run of the answer is active, which leaves leaseExpired false for the runs that are not.
func backupRunBody(run backup.Run, now time.Time) gen.BackupRun {
	out := gen.BackupRun{
		Id: parseUUID(run.ID), Operation: string(run.Operation), BackupId: nonEmpty(run.BackupID), State: string(run.State),
		Trigger: string(run.Trigger), Pod: run.Pod, QuaderVersion: run.QuaderVersion, Target: run.Target,
		StartedAt: run.StartedAt, HeartbeatAt: run.HeartbeatAt, LeaseExpired: run.LeaseExpired(now),
		FinishedAt: run.FinishedAt, SnapshotAt: run.SnapshotAt, Progress: backupProgressBody(run.Progress),
		Result: jsonObject(run.Result), Error: jsonObject(run.Error),
	}
	return out
}

func backupProgressBody(p backup.Progress) gen.BackupProgress {
	out := gen.BackupProgress{SnapshotOpenSince: p.SnapshotOpenSince}
	if p.Phase != "" {
		out.Phase = &p.Phase
	}
	if p.TablesDone != 0 {
		out.TablesDone = &p.TablesDone
	}
	if p.TablesTotal != 0 {
		out.TablesTotal = &p.TablesTotal
	}
	if p.BlobsToCopy != 0 {
		out.BlobsToCopy = &p.BlobsToCopy
	}
	if p.BlobsCopied != 0 {
		out.BlobsCopied = &p.BlobsCopied
	}
	if p.BytesCopied != 0 {
		out.BytesCopied = &p.BytesCopied
	}
	if p.PinsLeft != 0 {
		out.PinsLeft = &p.PinsLeft
	}
	return out
}
