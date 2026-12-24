//go:build integration

package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"filippo.io/age"
	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/create"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAK_021_ABackupOfTheCreatePipelineRestoresIntoAFreshInstallation is the round trip: the installation of the restore
// tests (seeded files, packages, jobs, sealed secrets) is backed up by `create` - not by the restore fixtures' hand-made exporter
// - and the backup is restored into an empty database and blob prefix. The data, the blobs and the sequences come back.
func TestR_BAK_021_ABackupOfTheCreatePipelineRestoresIntoAFreshInstallation(t *testing.T) {
	src, sourcePrint := createdBackup(t, 25, nil)
	m := src.m
	dst := src.destination()
	t.Run("R-BAK-034 the backup whose items file and manifest were replaced in the target is refused, and nothing is loaded", func(t *testing.T) {
		src, dst := src.at(t), dst.at(t)
		defer src.replaceItems()()
		_, err := dst.restore(backup.RestoreOptions{SkipRevocationJournal: true})
		wantExit(t, err, backup.ExitPrecondition, "check 1", "does not hold", "--accept-unauthenticated")
		if backup.ErrorCode(err) != backup.CodeNotAuthenticated || dst.relations() != 0 {
			t.Fatalf("code %s, the database holds %d relations", backup.ErrorCode(err), dst.relations())
		}
		// Every other check of the forged backup holds: the signature alone tells it from the genuine one (SR-002).
		rep, err := dst.restore(backup.RestoreOptions{SkipRevocationJournal: true, Check: true, AcceptUnauthenticated: true})
		if err != nil || rep.Signature != format.SignatureInvalid {
			t.Fatalf("with --accept-unauthenticated: %+v, %v", rep, err)
		}
	})
	rep, err := dst.restore(backup.RestoreOptions{SkipRevocationJournal: true})
	if err != nil {
		t.Fatalf("restore of a backup written by create: %v", err)
	}
	key, _ := signing()
	if got := dst.stack.Text("SELECT concat_ws(' ', details->>'signature', details->>'signatureKeyId', details->>'acceptedUnauthenticated') FROM audit_event WHERE action = 'system.restored'"); got != "verified "+key.Public().ID() {
		t.Errorf("system.restored names the signature %q, want verified and %s", got, key.Public().ID())
	}
	for _, tf := range m.Tables {
		if rep.Tables[tf.Name] != tf.Rows {
			t.Errorf("table %s: the restore loaded %d rows, the manifest says %d", tf.Name, rep.Tables[tf.Name], tf.Rows)
		}
	}
	restored := fingerprint(dst.stack, nil)
	for _, part := range []string{"itemsHash=", "blobsHash=", "pvHash="} {
		if pick(restored, part) != pick(sourcePrint, part) || pick(restored, part) == "" {
			t.Errorf("%s differs: restored %s, source %s", part, pick(restored, part), pick(sourcePrint, part))
		}
	}
	for d, content := range src.seed.blobs {
		if got := dst.blobObject(d); string(got) != string(content) {
			t.Fatalf("object %s = %q, want %q", d.Hex(), got, content)
		}
	}
}

// replaceItems does what whoever can write to the target can do: it empties the items file and puts the manifest that says so in the
// place of the genuine one. The function it returns puts both back.
func (s *source) replaceItems() func() {
	s.t.Helper()
	ctx := context.Background()
	swap := func(key string, body []byte) []byte {
		rc, _, err := s.target.Get(ctx, key)
		if err != nil {
			s.t.Fatal(err)
		}
		old, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			s.t.Fatal(err)
		}
		if _, err := s.target.Put(ctx, key, body, target.PutOptions{}); err != nil {
			s.t.Fatal(err)
		}
		return old
	}
	var empty bytes.Buffer
	zw, err := zstd.NewWriter(&empty)
	if err != nil {
		s.t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		s.t.Fatal(err)
	}
	m := *s.m
	m.Tables = slices.Clone(s.m.Tables)
	for i := range m.Tables {
		if tf := &m.Tables[i]; tf.Name == "items" {
			sum := sha256.Sum256(empty.Bytes())
			tf.Rows, tf.Bytes, tf.CompressedBytes, tf.SHA256 = 0, 0, int64(empty.Len()), hex.EncodeToString(sum[:])
		}
	}
	items := s.layout.Table(s.id, "items")
	oldItems := swap(items, empty.Bytes())
	oldManifest := swap(s.layout.Manifest(s.id), mustEncode(s.t, &m))
	return func() { swap(items, oldItems); swap(s.layout.Manifest(s.id), oldManifest) }
}

// TestR_BAK_027_AnEncryptedBackupRestoresWithItsIdentityOnly backs a small installation up with its table files encrypted to one
// age recipient, and restores it into an empty installation: refused without the identity (exit 6, naming the recipient), loaded
// with it.
func TestR_BAK_027_AnEncryptedBackupRestoresWithItsIdentityOnly(t *testing.T) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	rec, err := format.ParseRecipients(strings.NewReader(id.Recipient().String()))
	if err != nil {
		t.Fatal(err)
	}
	src, sourcePrint := createdBackup(t, 2, func(d *create.Deps) { d.Recipients = rec })
	if cs := src.m.Encryption.ClientSide; cs == nil || *cs != format.ClientSideAge {
		t.Fatalf("encryption = %+v", src.m.Encryption)
	}
	items, _ := src.m.Table("items")
	rc, _, err := src.target.Get(context.Background(), src.layout.Dir(src.id)+items.File)
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := io.ReadAll(rc)
	_ = rc.Close()
	if zr, err := zstd.NewReader(bytes.NewReader(stored)); err == nil {
		if _, err := io.ReadAll(zr); err == nil {
			t.Fatal("the stored items file decompresses without the identity")
		}
	}

	dst := src.destination()
	_, err = dst.restore(backup.RestoreOptions{SkipRevocationJournal: true})
	if backup.ExitCode(err) != backup.ExitPrecondition || !strings.Contains(err.Error(), format.ShortKeys(rec.Keys())) {
		t.Fatalf("restore without the identity: %v, want exit 6 naming the recipient", err)
	}
	ids, err := format.ParseIdentities(strings.NewReader(id.String()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dst.restore(backup.RestoreOptions{SkipRevocationJournal: true, Identities: ids}); err != nil {
		t.Fatalf("restore with the identity: %v", err)
	}
	restored := fingerprint(dst.stack, nil)
	for _, part := range []string{"itemsHash=", "blobsHash="} {
		if pick(restored, part) != pick(sourcePrint, part) || pick(restored, part) == "" {
			t.Errorf("%s differs: restored %s, source %s", part, pick(restored, part), pick(sourcePrint, part))
		}
	}
}

// createdBackup seeds a source installation with files, backs it up with the create pipeline (mutate changes its dependencies)
// into a target of its own, and points the source at that backup. It returns the source and its fingerprint before the backup.
func createdBackup(t *testing.T, files int, mutate func(*create.Deps)) (*source, string) {
	t.Helper()
	src := newSource(t, files)
	loaded, err := config.Load(config.Options{Environ: append(src.stack.Environ(), "QUADER_BACKUP_TARGET_BUCKET="+testenv.Get(t, "QUADER_TEST_S3_BUCKET_BACKUPS")), Command: config.CommandBackup})
	if err != nil {
		t.Fatal(err)
	}
	cfg := loaded.Config
	factory := outbound.New(cfg.Proxy.Outbound)
	client, err := s3.NewFromFactory(context.Background(), firstS3(cfg.Storage), factory)
	if err != nil {
		t.Fatal(err)
	}
	in := &install{pods: new(atomic.Int32), t: t, dbName: src.stack.Database(), dbCfg: cfg.Database, s3cfg: firstS3(cfg.Storage), obj: client, client: client, prefix: firstS3(cfg.Storage).Prefix}
	in.dbCfg.Preflight.AllowSuperuser = true

	// A target of its own, so that the backup under test is the pipeline's and not the fixture's.
	tc := targetConfig(t, testenv.Get(t, "QUADER_TEST_S3_BUCKET_BACKUPS"), "none")
	tgt := newTarget(t, tc)
	cleanup(t, tgt, tc.Target.Prefix+"/")
	r := &rig{cfg: in.backupConfig(t), tgt: tgt}
	r.cfg.Target = tc.Target
	// The fixture put its blobs into the pool only; the source's blob store holds them as in a running installation, each with
	// its copy row on the connection default, which the backup reads its copies from (R-BAK-030).
	s3cfg := firstS3(cfg.Storage)
	src.stack.Exec(`INSERT INTO storage_connections (id, bucket, prefix) VALUES ('default', $1, $2) ON CONFLICT DO NOTHING`, s3cfg.Bucket, s3cfg.Prefix)
	for d, content := range src.seed.blobs {
		src.stack.PutObject(t, d[:], content)
		h := d.Hex()
		src.stack.Exec(`INSERT INTO blob_copies (sha256, connection_id, object_key, stored_size, state) VALUES ($1, 'default', $2, $3, 'present')`,
			d[:], s3cfg.Prefix+"/sha256/"+h[0:2]+"/"+h[2:4]+"/"+h, int64(len(content)))
	}
	sourcePrint := fingerprint(src.stack, exportedTables(src))

	r.mutate = mutate
	res, err := in.run(context.Background(), r, backup.CreateOptions{NoPrune: true})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	m := manifestOf(t, tgt, r.cfg, res.BackupID)
	validateManifest(t, mustEncode(t, m))
	src.layout, src.tgtCfg, src.target, src.id, src.m = format.Layout{Prefix: tc.Target.Prefix}, tc, tgt, m.BackupID, m
	return src, sourcePrint
}
