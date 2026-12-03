//go:build integration

package backup

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/create"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/backup/verify"
	"github.com/guided-traffic/quader/internal/blob"
)

// TestR_BAK_032_APoolObjectVerifyMarkedDamagedIsWrittenAgainAndRestores is R-BAK-032 item 8's case: an installation with one blob of
// 1 KiB on its encrypted connection is backed up; the pool object loses a bit at the target; verify --deep --key-ring marks it in the
// database; the next backup does not inherit it but copies the connection's copy again into the pool, ends the mark, and a restore of that
// backup downloads the blob.
func TestR_BAK_032_APoolObjectVerifyMarkedDamagedIsWrittenAgainAndRestores(t *testing.T) {
	ctx := context.Background()
	in := newSealedInstall(t)
	data := bytes.Repeat([]byte{'m'}, 1024)
	d, err := in.upload(ctx, in.repo, "marked", data)
	if err != nil {
		t.Fatal(err)
	}
	r := in.newRig(t)
	sources := in.sources(false)
	r.mutate = func(dp *create.Deps) {
		sources(dp)
		dp.Damage = dp.BlobState.(*backup.PGFacts)
	}
	first, err := in.run(ctx, r, backup.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pool := poolObjects(t, r)
	if len(pool) != 1 {
		t.Fatalf("pool objects %v", pool)
	}
	var victim target.Object
	for _, o := range pool {
		victim = o
	}
	rc, _, err := r.tgt.Get(ctx, victim.Key)
	if err != nil {
		t.Fatal(err)
	}
	good, _ := io.ReadAll(rc)
	_ = rc.Close()
	bad := bytes.Clone(good)
	bad[40] ^= 1
	if _, err := r.tgt.Put(ctx, victim.Key, bad, target.PutOptions{Metadata: victim.Metadata}); err != nil {
		t.Fatal(err)
	}

	v := &verify.Verifier{
		Store: r.tgt, Layout: format.Layout{Prefix: r.cfg.Target.Prefix}, Log: quiet,
		Marks: backup.NewPGFacts(in.web, in.dbCfg.Schema), Location: r.cfg.Target.Location(),
	}
	rep, err := v.Verify(ctx, backup.VerifyOptions{Latest: true, Deep: true, KeyRing: in.ring})
	if backup.ExitCode(err) != backup.ExitFindings || len(rep.Findings) != 1 || rep.Findings[0].Kind != backup.FindingDigestMismatch {
		t.Fatalf("verify of the damaged object: %+v, %v", rep, err)
	}
	if n := in.number(`SELECT count(*) FROM quader.backup_pool_damage WHERE kind = 'digest_mismatch' AND location = $1`, r.cfg.Target.Location()); n != 1 {
		t.Fatalf("%d marks, want 1", n)
	}

	second, err := in.run(ctx, r, backup.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if second.Repaired != 1 || second.BlobsCopied != 1 || second.DamagedBlobs != 0 || second.Outcome != string(backup.StateCompleted) {
		t.Fatalf("second %+v", second)
	}
	rc, _, err = r.tgt.Get(ctx, victim.Key)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := io.ReadAll(rc)
	_ = rc.Close()
	if !bytes.Equal(again, good) {
		t.Fatal("the pool object was not written again from the connection's copy")
	}
	if n := in.number(`SELECT count(*) FROM quader.backup_pool_damage`); n != 0 {
		t.Fatalf("%d marks left after the backup that wrote the object again", n)
	}
	if rep, err := v.Verify(ctx, backup.VerifyOptions{ID: format.ID(second.BackupID), Deep: true, KeyRing: in.ring}); err != nil || len(rep.Findings) != 0 {
		t.Fatalf("verify of the second backup: %+v, %v", rep, err)
	}
	if first.BackupID == second.BackupID {
		t.Fatal("one backup")
	}
	db, el := in.restoreInto(t, r, second.BackupID, "archive")
	in.downloads(t, db, el, map[blob.Digest][]byte{d: data})
}
