//go:build integration

package backup

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/gauges"
	"github.com/guided-traffic/quader/internal/backup/verify"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/observability"
)

// TestR_BAK_019_AScheduledVerificationIsRecordedWhereTheBackupLoginCannotWrite (Q-BAK-85, H-555): a scheduled verification records
// its row in backup_verification with the replicas' login; the backup's own login (database.backup_role) may read the table and
// not write it, so its verification fails with exit 2 and records nothing; the gauges read the row. One tiny backup, about 4 s.
func TestR_BAK_019_AScheduledVerificationIsRecordedWhereTheBackupLoginCannotWrite(t *testing.T) {
	ctx := context.Background()
	maint := dialDB(t, "postgres")
	role := createRole(t, maint, "v")
	in := newInstall(t)
	in.exec(`GRANT CONNECT ON DATABASE ` + in.dbName + ` TO ` + role)
	in.exec(`GRANT USAGE ON SCHEMA quader TO ` + role)
	in.migrateWithRole(t, in.dbCfg, role)
	in.mustUpload(in.repo, "a", "alpha-content")
	r := in.newRig(t)
	res, err := in.run(ctx, r, backup.CreateOptions{NoPrune: true})
	if err != nil {
		t.Fatal(err)
	}
	if !in.can(role, `SELECT has_table_privilege($1, 'quader.backup_verification', 'SELECT')`) ||
		in.can(role, `SELECT has_table_privilege($1, 'quader.backup_verification', 'INSERT')`) ||
		in.can(role, `SELECT has_table_privilege($1, 'quader.backup_verification', 'DELETE')`) {
		t.Fatal("the backup login must read backup_verification and must not write it")
	}

	n := 0
	verifier := func(db *postgres.DB) *verify.Verifier {
		return &verify.Verifier{
			Store: r.tgt, Layout: format.Layout{Prefix: r.cfg.Target.Prefix}, Record: backup.NewPGStore(db), Stall: time.Minute, RunHistory: time.Hour,
			Target: "s3://it/" + r.cfg.Target.Prefix, Pod: "it-verify", JobName: "quader-backup-verify-1", QuaderVersion: "0.1.0", Log: quiet,
			NewID: func() string {
				n++
				return []string{"", "0193a000-0000-7000-8000-0000000000a1", "0193a000-0000-7000-8000-0000000000a2"}[n]
			},
		}
	}

	as := in.dbCfg
	dir := t.TempDir()
	as.UsernameFile, as.PasswordFile = secretFile(t, dir, "u", role), secretFile(t, dir, "p", "pw")
	as.Preflight.AllowSuperuser = false
	backupDB, err := postgres.Open(ctx, as, "it-verify-backup-login", meta.RoleBackup, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(backupDB.Close)
	_, err = verifier(backupDB).Verify(ctx, backup.VerifyOptions{Latest: true, Trigger: backup.TriggerSchedule})
	if exit(err) != backup.ExitUsage || backup.ErrorCode(err) != backup.CodeRecordRefused {
		t.Fatalf("with the backup login: exit %d code %s: %v", exit(err), backup.ErrorCode(err), err)
	}
	if rows := in.number(`SELECT count(*) FROM quader.backup_verification`); rows != 0 {
		t.Fatalf("%d rows after a refused record", rows)
	}

	if _, err := verifier(in.web).Verify(ctx, backup.VerifyOptions{Latest: true, Trigger: backup.TriggerSchedule}); err != nil {
		t.Fatalf("with the replicas' login: %v", err)
	}
	store := backup.NewPGStore(in.web)
	last, ok, err := store.LastVerification(ctx)
	m := manifestOf(t, r.tgt, r.cfg, res.BackupID)
	if err != nil || !ok || last.ID != "0193a000-0000-7000-8000-0000000000a2" || last.Trigger != backup.TriggerSchedule || last.Scope != backup.ScopeLatest ||
		last.State != backup.StateCompleted || last.NewestBackupID != res.BackupID || last.NewestSnapshotAt == nil || !last.NewestSnapshotAt.Equal(m.SnapshotAt) ||
		last.CompleteBackups != 1 || last.FindingsCount != 0 || last.JobName != "quader-backup-verify-1" || last.FinishedAt.Before(last.StartedAt) {
		t.Fatalf("the record = %+v, %v, %v", last, ok, err)
	}

	reg := observability.NewMetrics("worker")
	col := gauges.New(gauges.Options{Reader: store, Verifications: store, Backup: backup.NewMetrics(reg), ExpectedInterval: time.Hour, VerifyExpectedInterval: time.Hour})
	if err := col.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	fams, err := reg.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, f := range fams {
		for _, mt := range f.GetMetric() {
			got[f.GetName()] = mt.GetGauge().GetValue()
		}
	}
	if math.Abs(got[backup.MetricVerifiedSnapshot]-float64(m.SnapshotAt.UnixNano())/1e9) > 1e-3 ||
		math.Abs(got[backup.MetricLastVerify]-float64(last.FinishedAt.UnixNano())/1e9) > 1e-3 || got[backup.MetricLastVerifyFinds] != 0 {
		t.Fatalf("gauges = %v", got)
	}
}
