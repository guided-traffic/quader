package verify

import (
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
)

func TestR_BAK_034_VerifyReportsABackupNoTrustedKeySigned(t *testing.T) {
	e := newEnv(t)
	key, trusted := fixture.SigningKey(t)
	e.v.Trusted = trusted
	older, good, forged := fixture.ID(1), fixture.ID(2), fixture.ID(3)
	e.put(t, fixture.Spec{ID: older, Blobs: []string{"a"}})
	e.put(t, fixture.Spec{ID: good, Blobs: []string{"a"}, SigningKey: key})
	// The forged one is damaged as well: nothing of it is read, so nothing but its signature is reported.
	e.put(t, fixture.Spec{ID: forged, Blobs: []string{"b"}})
	e.mem.Remove(e.l.Pool(fixture.Digest("b")))
	finding := func(id format.ID) string { return "backup_not_authenticated " + string(id) + " " + e.l.Manifest(id) }

	rep, err := e.verify(backup.VerifyOptions{All: true})
	if backup.ExitCode(err) != backup.ExitFindings || len(rep.Verified) != 3 || rep.CompleteBackups != 1 {
		t.Fatalf("--all: exit %d (%v), %+v", backup.ExitCode(err), err, rep)
	}
	wantFindings(t, rep, finding(forged), finding(older))
	// --latest takes the newest backup that counts and reports what lies above it, so a forged one cannot hide it and is not missed.
	rep, err = e.verify(backup.VerifyOptions{Latest: true})
	if backup.ExitCode(err) != backup.ExitFindings || len(rep.Verified) != 2 || rep.NewestBackup == nil || rep.NewestBackup.ID != good || rep.CompleteBackups != 1 {
		t.Fatalf("--latest: exit %d (%v), %+v", backup.ExitCode(err), err, rep)
	}
	wantFindings(t, rep, finding(forged))
	rep, err = e.verify(backup.VerifyOptions{ID: forged})
	if backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("by ID: exit %d (%v)", backup.ExitCode(err), err)
	}
	wantFindings(t, rep, finding(forged))
}
