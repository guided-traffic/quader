package v1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/backup"
)

// Tests of the verifications' record in the API (R-API-050, Q-BAK-85) over the in-memory record of runstoretest. The SQL behind
// backup.VerificationReader is the integration package test/integration/backup's.

func bakVerification(n int, st backup.State, trig backup.Trigger, ago time.Duration) backup.Verification {
	return backup.Verification{
		ID: bakID(n), Trigger: trig, Scope: backup.ScopeLatest, Target: "s3://quader-backups/quader", Pod: fmt.Sprintf("quader-backup-verify-%d", n),
		QuaderVersion: "0.4.0", State: st, StartedAt: bakNow.Add(-ago - time.Minute), FinishedAt: bakNow.Add(-ago),
	}
}

func TestR_API_050_TheVerificationsOfTheTarget(t *testing.T) {
	val := newValidator(t)
	list := func(t *testing.T, e bakEnv, q string) gen.BackupVerificationList {
		t.Helper()
		var l gen.BackupVerificationList
		if w := e.json(t, "/api/v1/system/backups/verifications?"+q, &l); w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body.String())
		}
		return l
	}

	t.Run("R-API-050 the verifications newest first with their columns, filters and cursor", func(t *testing.T) {
		e := newBakEnv(t, val, nil, nil)
		snap := bakNow.Add(-5 * time.Hour)
		clean := bakVerification(1, backup.StateCompleted, backup.TriggerSchedule, 3*time.Hour)
		clean.NewestBackupID, clean.NewestSnapshotAt, clean.CompleteBackups, clean.JobName = "20261107T070000Z-7f3a", &snap, 7, "quader-backup-verify-29886180"
		clean.Result = json.RawMessage(`{"verified":["20261107T070000Z-7f3a"],"findings":[],"findingsTruncated":false,"notAuthenticated":0,"superseded":[]}`)
		failed := bakVerification(2, backup.StateFailed, backup.TriggerManual, 2*time.Hour)
		failed.Error = json.RawMessage(`{"code":"temporary","message":"the target did not answer"}`)
		e.ver.Add(clean)
		e.ver.Add(failed)
		e.ver.Add(bakVerification(3, backup.StateInterrupted, backup.TriggerSchedule, time.Hour))

		all := list(t, e, "includeTotal=true")
		if len(all.Items) != 3 || all.Total == nil || *all.Total != 3 || all.Items[0].Id.String() != bakID(3) || all.Items[2].Id.String() != bakID(1) {
			t.Fatalf("list = %+v", all)
		}
		got := all.Items[2]
		if got.NewestBackup == nil || got.NewestBackup.Id != "20261107T070000Z-7f3a" || !got.NewestBackup.SnapshotAt.Equal(snap) ||
			got.CompleteBackups != 7 || got.JobName == nil || got.Result == nil || got.Error != nil || got.Scope != "latest" || got.Trigger != "schedule" {
			t.Errorf("the clean verification = %+v", got)
		}
		if f := all.Items[1]; f.NewestBackup != nil || f.JobName != nil || f.Error == nil || (*f.Error)["code"] != "temporary" {
			t.Errorf("the failed verification = %+v", f)
		}
		if l := list(t, e, "state=failed"); len(l.Items) != 1 || l.Items[0].Id.String() != bakID(2) {
			t.Errorf("state=failed: %+v", l.Items)
		}
		if l := list(t, e, "trigger=schedule"); len(l.Items) != 2 {
			t.Errorf("trigger=schedule: %+v", l.Items)
		}
		first := list(t, e, "limit=2")
		if len(first.Items) != 2 || first.NextCursor == nil {
			t.Fatalf("first page = %+v", first)
		}
		if rest := list(t, e, "limit=2&cursor="+*first.NextCursor); len(rest.Items) != 1 || rest.Items[0].Id.String() != bakID(1) || rest.NextCursor != nil {
			t.Errorf("second page = %+v", rest)
		}
		for q, want := range map[string]int{"state=running": 422, "trigger=cron": 422, "operation=verify": 400} {
			if w := e.get("/api/v1/system/backups/verifications?" + q); w.Code != want {
				t.Errorf("%s: %d, want %d", q, w.Code, want)
			}
		}
	})

	t.Run("R-UI-283 the blobs a verification's findings name come with the file that holds them, the digest a detail", func(t *testing.T) {
		e := newBakEnv(t, val, nil, nil)
		v := bakVerification(1, backup.StateCompleted, backup.TriggerSchedule, time.Hour)
		held, gone := strings.Repeat("a1", 32), strings.Repeat("0b", 32)
		v.Blobs = []backup.HeldBlob{
			{SHA256: held, Size: 18_432, Items: 2, First: &backup.BlobItem{Project: "web", Repository: "npm-local", Path: "inventory/-/inventory-0.3.0.tgz"}},
			{SHA256: gone, Size: -1},
		}
		e.ver.Add(v)
		got := list(t, e, "").Items[0].Blobs
		if len(got) != 2 || got[0].Sha256 != held || got[0].Size == nil || *got[0].Size != 18_432 || got[0].ItemCount != 2 ||
			got[0].Item == nil || got[0].Item.Path != "inventory/-/inventory-0.3.0.tgz" || got[0].Item.Repository != "npm-local" {
			t.Errorf("the held blob = %+v", got)
		}
		if len(got) == 2 && (got[1].Size != nil || got[1].Item != nil || got[1].ItemCount != 0) {
			t.Errorf("a blob the installation no longer stores = %+v", got[1])
		}
	})

	t.Run("R-API-050 a replica without the record answers 503", func(t *testing.T) {
		e := newBakEnvWith(t, val, nil, nil, func(b *BackupServices) { b.Verifications = nil })
		if w := e.get("/api/v1/system/backups/verifications"); w.Code != http.StatusServiceUnavailable {
			t.Errorf("%d", w.Code)
		}
	})
}

func TestR_API_050_TheSummarysVerification(t *testing.T) {
	val := newValidator(t)
	status := func(t *testing.T, e bakEnv) gen.BackupVerificationStatus {
		t.Helper()
		var s gen.BackupSummary
		if w := e.json(t, "/api/v1/system/backups/summary", &s); w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return s.Verification
	}

	t.Run("R-API-050 never verified: no last verification, the marks unknown, the interval and the login", func(t *testing.T) {
		s := status(t, newBakEnv(t, val, nil, nil))
		if s.Last != nil || s.Overdue != nil || s.TargetBehind != nil || s.ExpectedIntervalSeconds != 86400 || !s.BackupLoginSeparate {
			t.Errorf("status = %+v", s)
		}
	})

	t.Run("R-API-050 the newest ended verification, overdue after 1.5 intervals, the target behind after 1.5 backup intervals", func(t *testing.T) {
		e := newBakEnv(t, val, nil, nil)
		snap := bakNow.Add(-40 * time.Hour)
		v := bakVerification(1, backup.StateCompleted, backup.TriggerSchedule, 37*time.Hour)
		v.NewestBackupID, v.NewestSnapshotAt, v.FindingsCount = "20261105T200000Z-1c9e", &snap, 2
		e.ver.Add(v)
		e.ver.Add(bakVerification(2, backup.StateInterrupted, backup.TriggerSchedule, time.Hour)) // a drain says nothing
		s := status(t, e)
		if s.Last == nil || s.Last.Id.String() != bakID(1) || s.Last.FindingsCount != 2 || s.Last.NewestBackup == nil || s.Last.Pod != v.Pod {
			t.Fatalf("last = %+v", s.Last)
		}
		// 37 hours old: overdue; the newest backup was 3 hours old at the verification's end: not behind.
		if s.Overdue == nil || !*s.Overdue || s.TargetBehind == nil || *s.TargetBehind {
			t.Errorf("overdue %v, behind %v", s.Overdue, s.TargetBehind)
		}

		behind := bakVerification(3, backup.StateCompleted, backup.TriggerSchedule, time.Hour)
		old := bakNow.Add(-40 * time.Hour)
		behind.NewestBackupID, behind.NewestSnapshotAt = "20261105T200000Z-1c9e", &old
		e.ver.Add(behind)
		s = status(t, e)
		if s.Overdue == nil || *s.Overdue || s.TargetBehind == nil || !*s.TargetBehind {
			t.Errorf("overdue %v, behind %v", s.Overdue, s.TargetBehind)
		}
	})

	t.Run("R-API-050 without database.backup_role the backup could write the record, and the summary says so", func(t *testing.T) {
		e := newBakEnvWith(t, val, nil, nil, func(b *BackupServices) { b.BackupLoginSeparate = false })
		if s := status(t, e); s.BackupLoginSeparate {
			t.Errorf("status = %+v", s)
		}
	})
}
