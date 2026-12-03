package create

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
)

// The pool objects marked damaged at the unit tier (backup-and-restore.md R-BAK-032 item 8): the pipeline's fakes, blobs of a few
// hundred bytes, a mark of verify or a corrupt copy of the installation between two runs.

// fakeDamage is the port of the marks: verify's marks of a target, the copies found corrupt, and the marks a run ended.
type fakeDamage struct {
	marks    []backup.PoolMark
	corrupt  []backup.CorruptCopy
	cleared  []backup.PoolMark
	since    time.Time
	location string
}

func (f *fakeDamage) PoolMarks(_ context.Context, location string) ([]backup.PoolMark, error) {
	f.location = location
	return slices.Clone(f.marks), nil
}

func (f *fakeDamage) CorruptCopiesSince(_ context.Context, since time.Time) ([]backup.CorruptCopy, error) {
	f.since = since
	return slices.Clone(f.corrupt), nil
}

func (f *fakeDamage) ClearPoolMarks(_ context.Context, _ string, marks []backup.PoolMark) error {
	f.cleared = append(f.cleared, marks...)
	f.marks = slices.DeleteFunc(f.marks, func(m backup.PoolMark) bool { return slices.Contains(marks, m) })
	return nil
}

// poolKey is the target key of a digest's pool object.
func poolKey(d format.Digest, pool string) string {
	return "quader/" + format.Layout{}.PoolObject(format.BlobEntry{Digest: d, Pool: pool})
}

// spoil overwrites a pool object with other bytes of the same length, its metadata kept: what verify --deep finds as digest_mismatch.
func (e *env) spoil(key string) {
	e.t.Helper()
	ctx := context.Background()
	body, ok := e.mem.Data(key)
	if !ok {
		e.t.Fatalf("no pool object %s", key)
	}
	o, err := e.mem.Head(ctx, key)
	if err != nil {
		e.t.Fatal(err)
	}
	bad := slices.Clone(body)
	bad[len(bad)/2] ^= 1
	if _, err := e.mem.Put(ctx, key, bad, target.PutOptions{Metadata: o.Metadata}); err != nil {
		e.t.Fatal(err)
	}
}

func TestR_BAK_032_APoolObjectMarkedDamagedIsCopiedAgain(t *testing.T) {
	content := strings.Repeat("a blob whose pool object is damaged ", 10)
	t.Run("R-BAK-032 a plain pool object verify marked damaged is not inherited: the next run writes it again from the connection's copy and ends the mark", func(t *testing.T) {
		e := newEnv(t)
		e.damage = &fakeDamage{}
		d := e.addBlob(content)
		first, err := e.create(backup.CreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		key := poolKey(d, format.PoolPlain)
		e.spoil(key)
		mark := backup.PoolMark{Digest: d, Pool: format.PoolPlain, Kind: backup.FindingDigestMismatch, FoundAt: e.now}
		e.damage.marks = []backup.PoolMark{mark}
		second, err := e.create(backup.CreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := e.mem.Data(key); string(got) != content {
			t.Fatal("the damaged pool object was not written again")
		}
		if second.Repaired != 1 || second.BlobsCopied != 1 || second.DamagedBlobs != 0 || second.Outcome != string(backup.StateCompleted) {
			t.Fatalf("second %+v", second)
		}
		if len(e.damage.cleared) != 1 || e.damage.cleared[0] != mark || e.damage.location != e.cfg.Target.Location() {
			t.Fatalf("cleared %+v at %q", e.damage.cleared, e.damage.location)
		}
		if !e.damage.since.Equal(e.manifest(first.BackupID).SnapshotAt) {
			t.Fatalf("the corrupt copies were read since %v, the previous snapshot is %v", e.damage.since, e.manifest(first.BackupID).SnapshotAt)
		}
		third, err := e.create(backup.CreateOptions{})
		if err != nil || third.Repaired != 0 || third.BlobsCopied != 0 {
			t.Fatalf("a run after the mark ended copies again: %+v, %v", third, err)
		}
	})
	t.Run("R-BAK-032 an encrypted pool object marked damaged is copied from another write before the write it was taken from", func(t *testing.T) {
		e := newEnv(t)
		e.damage = &fakeDamage{}
		d := e.addBlob(content)
		delete(e.src.data, d)
		e.src.rows[d] = nil
		first := e.sealedCopy(content, "default") // server-side, tried first
		if _, err := e.create(backup.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		e.spoil(poolKey(d, first))
		second := e.sealedCopy(content, "secondary")
		e.damage.marks = []backup.PoolMark{{Digest: d, Pool: first, Kind: backup.FindingDigestMismatch, FoundAt: e.now}}
		heads := e.src.heads["secondary"]
		res, err := e.create(backup.CreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if l := e.list(res.BackupID); len(l) != 1 || l[0].Pool != second || res.Repaired != 1 || e.src.heads["secondary"] != heads+1 {
			t.Fatalf("result %+v, list %+v", res, l)
		}
		if got, _ := e.mem.Data(poolKey(d, second)); string(got) != string(e.src.objects("secondary")[d]) {
			t.Fatal("the new pool object is not the other write as stored")
		}
		if len(e.damage.cleared) != 0 {
			t.Fatalf("the mark of the damaged object ended although no run wrote it again: %+v", e.damage.cleared)
		}
	})
	t.Run("R-BAK-032 a marked pool object no connection gives again is listed damaged, and the result names it with verify's finding", func(t *testing.T) {
		e := newEnv(t)
		e.damage = &fakeDamage{}
		d := e.addBlob(content)
		if _, err := e.create(backup.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		delete(e.src.data, d)
		e.damage.marks = []backup.PoolMark{{Digest: d, Pool: format.PoolPlain, Kind: backup.FindingDigestMismatch, Detail: "the content hashes to 00", RunID: "run-7", FoundAt: e.now}}
		res, err := e.create(backup.CreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		m := e.manifest(res.BackupID)
		if res.DamagedBlobs != 1 || res.Repaired != 0 || res.Outcome != string(backup.StateCompletedWithWarning) || len(m.Blobs.Damaged) != 1 ||
			m.Blobs.Damaged[0] != (format.DamagedBlob{SHA256: d.Hex(), Status: "corrupt"}) {
			t.Fatalf("result %+v, damaged %+v", res, m.Blobs.Damaged)
		}
		if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], d.Hex()) || !strings.Contains(res.Warnings[0], "digest_mismatch") ||
			!strings.Contains(res.Warnings[0], "run-7") || !strings.Contains(res.Warnings[0], "the content hashes to 00") {
			t.Fatalf("warnings %q", res.Warnings)
		}
		if len(e.damage.cleared) != 0 {
			t.Fatalf("cleared %+v", e.damage.cleared)
		}
	})
	t.Run("R-BAK-032 a copy found corrupt since the previous backup makes the pool object it may have given suspect: copied again, or kept with a warning when no copy is left", func(t *testing.T) {
		e := newEnv(t)
		e.damage = &fakeDamage{}
		d := e.addBlob(content)
		if _, err := e.create(backup.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		e.damage.corrupt = []backup.CorruptCopy{{Digest: d, Connection: "secondary", Source: "scrub", Reason: "digest", DetectedAt: e.now}}
		res, err := e.create(backup.CreateOptions{})
		if err != nil || res.Repaired != 1 || res.BlobsCopied != 1 {
			t.Fatalf("a corrupt copy on a plain connection: %+v, %v", res, err)
		}
		e.src.rows[d] = nil
		kept, err := e.create(backup.CreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if l := e.list(kept.BackupID); l[0].Pool != format.PoolPlain || kept.DamagedBlobs != 0 || kept.Repaired != 0 || len(kept.Warnings) != 1 ||
			!strings.Contains(kept.Warnings[0], "the scrub found the copy on connection secondary corrupt") || !strings.Contains(kept.Warnings[0], "keeps the object") {
			t.Fatalf("kept %+v, list %+v", kept, l)
		}
		if m := e.manifest(kept.BackupID); len(m.Blobs.Damaged) != 0 {
			t.Fatalf("a suspect object was listed damaged: %+v", m.Blobs.Damaged)
		}
	})
	t.Run("R-BAK-032 a target that keeps existing keys refuses the write over a marked object: the run completes with the blob listed damaged, the refusal named, and the mark kept", func(t *testing.T) {
		e := newEnv(t)
		e.damage = &fakeDamage{}
		d := e.addBlob(content)
		if _, err := e.create(backup.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		e.spoil(poolKey(d, format.PoolPlain))
		e.mem.RefuseOverwrite = true // an object lock: every write over an existing key is refused
		e.damage.marks = []backup.PoolMark{{Digest: d, Pool: format.PoolPlain, Kind: backup.FindingDigestMismatch, RunID: "run-9", FoundAt: e.now}}
		for i, run := range []string{"the run after the mark", "the run after that"} { // the second inherits the blob as damaged, a new pin
			res, err := e.create(backup.CreateOptions{})
			if err != nil {
				t.Fatalf("%s failed: %v", run, err)
			}
			m := e.manifest(res.BackupID)
			if res.Outcome != string(backup.StateCompletedWithWarning) || res.DamagedBlobs != 1 || res.Repaired != 0 || len(m.Blobs.Damaged) != 1 ||
				m.Blobs.Damaged[0] != (format.DamagedBlob{SHA256: d.Hex(), Status: "corrupt"}) {
				t.Fatalf("%s: result %+v, damaged %+v", run, res, m.Blobs.Damaged)
			}
			if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], d.Hex()) || !strings.Contains(res.Warnings[0], "refused the write over it") ||
				!strings.Contains(res.Warnings[0], "object lock") {
				t.Fatalf("%s: warnings %q", run, res.Warnings)
			}
			if i == 0 && !strings.Contains(res.Warnings[0], "run-9") {
				t.Fatalf("the warning does not name verify's run: %q", res.Warnings[0])
			}
			if len(e.damage.marks) != 1 || len(e.damage.cleared) != 0 {
				t.Fatalf("%s: marks %+v, cleared %+v", run, e.damage.marks, e.damage.cleared)
			}
		}
	})
}
