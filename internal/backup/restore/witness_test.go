package restore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/backup/target/targettest"
	"github.com/guided-traffic/quader/internal/journal"
)

const replayMargin = 5 * time.Minute

// recordOf is the journal's entry of a completed backup as backup_record_event() builds it.
func recordOf(id format.ID, snapshot time.Time, digest string) journal.Object {
	entry, _ := json.Marshal(map[string]string{
		"backupId": string(id), "snapshotAt": snapshot.UTC().Format(time.RFC3339Nano), "manifestSha256": digest,
	})
	return journal.Object{ID: "5a1f8a0e-3f5c-4c55-9a55-000000000001", At: snapshot.Add(time.Minute), Event: audit.EventBackupCompleted, Entry: entry}
}

// own is the record of the rig's backup with the manifest the target holds.
func (e *env) own() journal.Object {
	raw, ok := e.mem.Data(e.layout.Manifest(e.id))
	if !ok {
		e.t.Fatal("the target holds no manifest")
	}
	return recordOf(e.id, e.m.SnapshotAt, sum(raw))
}

// later is the ID and the snapshot of a backup made n days after the rig's.
func (e *env) later(n int) (format.ID, time.Time) {
	at := e.id.Time().AddDate(0, 0, n)
	return format.ID(at.Format("20060102T150405Z") + "-00aa"), at.Add(time.Second)
}

func (e *env) laterRecord(n int) journal.Object {
	id, at := e.later(n)
	return recordOf(id, at, strings.Repeat("ab", 32))
}

// report runs the checks alone and returns the report.
func (e *env) report(opts backup.RestoreOptions) (*backup.RestoreReport, error) {
	opts.ID, opts.Check = e.id, true
	return e.restorer().Restore(context.Background(), opts)
}

func wantOutput(t *testing.T, e *env, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if !strings.Contains(e.out.String(), l) {
			t.Errorf("output lacks %q:\n%s", l, e.out.String())
		}
	}
}

func TestR_BAK_020_ARestoreComparesTheBackupWithItsRecord(t *testing.T) {
	other := strings.Repeat("cd", 32)
	t.Run("R-BAK-020 the record of the same manifest is one line", func(t *testing.T) {
		e := newEnv(t)
		e.jrn.records = []journal.Object{e.own(), e.own()}
		rep, err := e.report(backup.RestoreOptions{})
		if err != nil || rep.BackupRecord != backup.RecordSame || rep.NewerBackups == nil || rep.NewerBackups.Count != 0 {
			t.Fatalf("report = %+v, err = %v", rep, err)
		}
		if want := "Backup " + string(e.id) + " is recorded in the source's revocation journal with this manifest.\n"; e.out.String() != want {
			t.Errorf("output = %q, want %q", e.out.String(), want)
		}
	})
	t.Run("R-BAK-020 a backup without a record is restored with a warning", func(t *testing.T) {
		e := newEnv(t)
		rep, err := e.report(backup.RestoreOptions{})
		if err != nil || rep.BackupRecord != backup.RecordNone {
			t.Fatalf("report = %+v, err = %v", rep, err)
		}
		wantOutput(t, e, "WARNING: backup "+string(e.id)+" is not recorded in the source's revocation journal.")
	})
	for name, records := range map[string]func(e *env) []journal.Object{
		"another manifest":        func(e *env) []journal.Object { return []journal.Object{recordOf(e.id, e.m.SnapshotAt, other)} },
		"two records that differ": func(e *env) []journal.Object { return []journal.Object{e.own(), recordOf(e.id, e.m.SnapshotAt, other)} },
	} {
		t.Run("R-BAK-020 R-BAK-035 "+name+" refuses before anything is written, and the flag restores with the difference printed", func(t *testing.T) {
			e := newEnv(t)
			e.jrn.records = records(e)
			_, err := e.restorer().Restore(context.Background(), backup.RestoreOptions{ID: e.id})
			wantExit(t, err, backup.ExitPrecondition, "restore check 8 (backup record) failed", other, "--accept-unauthenticated")
			if backup.ErrorCode(err) != backup.CodeRecordMismatch || e.sess.called("anchor") || e.jrn.replay != 0 {
				t.Errorf("code %s, calls %v, %d replays; want %s and nothing written", backup.ErrorCode(err), e.sess.calls, e.jrn.replay, backup.CodeRecordMismatch)
			}
			e.out.Reset()
			rep, err := e.report(backup.RestoreOptions{AcceptUnauthenticated: true})
			if err != nil || rep.BackupRecord != backup.RecordDifferent {
				t.Fatalf("with the flag: report = %+v, err = %v", rep, err)
			}
			wantOutput(t, e, "WARNING: the source's revocation journal records backup "+string(e.id)+" with another manifest", other)
		})
	}
	t.Run("R-BAK-020 a record that does not read is named and counts for nothing", func(t *testing.T) {
		e := newEnv(t)
		bad := e.own()
		for _, entry := range []string{
			`[]`, `{}`, `{"backupId":"` + string(e.id) + `"}`,
			strings.Replace(string(bad.Entry), `"manifestSha256":"`, `"manifestSha256":"A`, 1),
			strings.Replace(string(bad.Entry), `{`, `{"further":1,`, 1),
		} {
			o := bad
			o.Entry = json.RawMessage(entry)
			e.jrn.records = append(e.jrn.records, o)
		}
		rep, err := e.report(backup.RestoreOptions{})
		if err != nil || rep.BackupRecord != backup.RecordNone {
			t.Fatalf("report = %+v, err = %v", rep, err)
		}
		if n := strings.Count(e.out.String(), "cannot be read and counts for nothing"); n != 5 {
			t.Errorf("%d warnings of an unreadable record, want 5:\n%s", n, e.out.String())
		}
	})
	t.Run("R-BAK-020 a manifest that names no journal gets the warning, too", func(t *testing.T) {
		e := newEnv(t)
		e.m.Source.RevocationJournal = false
		e.putManifest()
		e.jrn.records = []journal.Object{e.own()}
		rep, err := e.report(backup.RestoreOptions{})
		if err != nil || rep.BackupRecord != backup.RecordNone || rep.NewerBackups != nil {
			t.Fatalf("report = %+v, err = %v", rep, err)
		}
		wantOutput(t, e, "is not recorded in the source's revocation journal")
	})
	t.Run("R-BAK-020 --skip-revocation-journal reads no record", func(t *testing.T) {
		e := newEnv(t)
		e.jrn.records = []journal.Object{recordOf(e.id, e.m.SnapshotAt, other), e.laterRecord(1)}
		rep, err := e.report(backup.RestoreOptions{SkipRevocationJournal: true})
		if err != nil || rep.BackupRecord != "" || rep.NewerBackups != nil || e.out.Len() != 0 {
			t.Fatalf("report = %+v, err = %v, output %q", rep, err, e.out.String())
		}
	})
	t.Run("R-BAK-020 the window reaches back to the time the backup's ID names", func(t *testing.T) {
		e := newEnv(t)
		e.m.SnapshotAt = e.id.Time().AddDate(0, 0, 7)
		e.putManifest()
		if _, err := e.report(backup.RestoreOptions{}); err != nil {
			t.Fatal(err)
		}
		if got, want := e.jrn.checked.RestoredTo, e.id.Time().Add(replayMargin); !got.Equal(want) {
			t.Errorf("check 8 reads the journal from %s, want %s", got, want)
		}
	})
}

// headCounter counts the questions for the manifests of other backups and answers one of them with an error.
type headCounter struct {
	*targettest.Mem
	own   string
	heads int
	fail  error
}

func (c *headCounter) Head(ctx context.Context, key string) (target.Object, error) {
	if strings.HasSuffix(key, "/manifest.json") && !strings.HasPrefix(key, c.own) {
		c.heads++
		if c.fail != nil {
			return target.Object{}, c.fail
		}
	}
	return c.Mem.Head(ctx, key)
}

func TestR_BAK_020_ARestoreNamesTheNewerBackupsTheJournalRecords(t *testing.T) {
	t.Run("R-BAK-020 newer backups are counted and the newest is named as missing", func(t *testing.T) {
		e := newEnv(t)
		e.jrn.records = []journal.Object{e.laterRecord(1), e.own(), e.laterRecord(2), e.laterRecord(2), e.laterRecord(-1)}
		rep, err := e.report(backup.RestoreOptions{})
		if err != nil {
			t.Fatal(err)
		}
		id, at := e.later(2)
		n := rep.NewerBackups
		if n == nil || n.Count != 2 || n.Missing != 2 || n.Newest == nil || n.Newest.ID != id || !n.Newest.SnapshotAt.Equal(at) || n.Newest.InTarget {
			t.Fatalf("newer = %+v", n)
		}
		wantOutput(t, e, "WARNING: 2 newer backups were completed. The newest is "+string(id)+" of "+at.Format(time.RFC3339)+"; the target does not hold it.",
			"2 of the 2 newer ones looked at are not in the target")
	})
	t.Run("R-BAK-020 one newer backup that the target holds is named without a missing one", func(t *testing.T) {
		e := newEnv(t)
		id, _ := e.later(1)
		e.mem.Set(e.layout.Manifest(id), []byte("{}"))
		e.jrn.records = []journal.Object{e.own(), e.laterRecord(1)}
		rep, err := e.report(backup.RestoreOptions{})
		if err != nil || rep.NewerBackups.Missing != 0 || !rep.NewerBackups.Newest.InTarget {
			t.Fatalf("report = %+v, err = %v", rep, err)
		}
		wantOutput(t, e, "WARNING: 1 newer backup was completed: "+string(id), "the target holds it.")
		if strings.Contains(e.out.String(), "looked at") {
			t.Errorf("output names missing backups:\n%s", e.out.String())
		}
	})
	t.Run("R-BAK-020 the target is asked for the newest 20 and the rest is counted", func(t *testing.T) {
		e := newEnv(t)
		e.jrn.records = []journal.Object{e.own()}
		for n := 1; n <= maxNewerLooked+3; n++ {
			e.jrn.records = append(e.jrn.records, e.laterRecord(n))
		}
		c := &headCounter{Mem: e.mem, own: e.layout.Dir(e.id)}
		r := e.restorer()
		r.d.Target = c
		rep, err := r.Restore(context.Background(), backup.RestoreOptions{ID: e.id, Check: true})
		if err != nil || rep.NewerBackups.Count != maxNewerLooked+3 || rep.NewerBackups.Missing != maxNewerLooked || c.heads != maxNewerLooked {
			t.Fatalf("newer = %+v after %d questions, err = %v", rep.NewerBackups, c.heads, err)
		}
	})
	t.Run("R-BAK-020 a target that does not answer fails the check", func(t *testing.T) {
		e := newEnv(t)
		e.jrn.records = []journal.Object{e.own(), e.laterRecord(1)}
		r := e.restorer()
		r.d.Target = &headCounter{Mem: e.mem, own: e.layout.Dir(e.id), fail: errors.New("down")}
		if _, err := r.Restore(context.Background(), backup.RestoreOptions{ID: e.id, Check: true}); err == nil || !strings.Contains(err.Error(), "down") {
			t.Fatalf("err = %v, want the target's", err)
		}
	})
}

func TestR_BAK_014_TheRestoredEventNamesTheRecordAndTheNewerBackups(t *testing.T) {
	e := newEnv(t)
	st := &state{id: e.id, m: e.m, record: backup.RecordDifferent, newer: &backup.NewerBackups{Count: 3}}
	d := restoredDetails(st, backup.RestoreOptions{}, &backup.RestoreReport{Journal: "replayed"})
	if got := fmt.Sprint(d["backupRecord"], " ", d["newerBackups"]); got != "different 3" {
		t.Errorf("details = %v", d)
	}
	d = restoredDetails(&state{id: e.id, m: e.m}, backup.RestoreOptions{}, &backup.RestoreReport{Journal: "skipped"})
	if _, has := d["backupRecord"]; has || d["newerBackups"] != nil {
		t.Errorf("without a record read: details = %v", d)
	}
}
