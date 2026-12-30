//go:build integration

package backup

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/restore"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/blob/s3/s3target"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/secrets"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// source is an installation with seeded state and the backup taken of it, in a prefix of the stack's backup bucket.
type source struct {
	t      *testing.T
	stack  *testenv.Stack
	seed   *seeded
	layout format.Layout
	tgtCfg config.Backup
	target *s3target.Target
	id     format.ID
	m      *format.Manifest
}

// at is the source as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (s *source) at(t *testing.T) *source {
	if s == nil {
		return nil
	}
	c := *s
	c.t = t
	c.stack = s.stack.For(t)
	return &c
}

// newSource seeds an installation with files and with what more adds, and takes its backup.
func newSource(t *testing.T, files int, more ...func(*testenv.Stack)) *source {
	t.Helper()
	src := testenv.NewStack(t, testenv.StackOptions{Name: "bksrc"})
	ring, _ := keyRingOf(t, src, "2026-10", 42)
	seed := seedSource(t, src, files, ring)
	for _, add := range more {
		add(src)
	}
	cfg := targetConfig(t, testenv.Get(t, "QUADER_TEST_S3_BUCKET_BACKUPS"), "none")
	tgt := newTarget(t, cfg)
	cleanup(t, tgt, cfg.Target.Prefix+"/")
	layout := format.Layout{Prefix: cfg.Target.Prefix}
	m := exportBackup(t, src, tgt, layout, seed.blobs, exportOptions{})
	return &source{t: t, stack: src, seed: seed, layout: layout, tgtCfg: cfg, target: tgt, id: m.BackupID, m: m}
}

// rewriteManifest stores the edited manifest again.
func (s *source) rewriteManifest() {
	s.t.Helper()
	b, err := s.m.Encode()
	if err != nil {
		s.t.Fatal(err)
	}
	putManifest(s.t, s.target, s.layout, s.id, b)
}

// destination is an installation whose database is empty (schema created, no relation) with its own blob prefix.
type destination struct {
	t       *testing.T
	stack   *testenv.Stack
	src     *source
	environ []string
	cfg     *config.Config
}

// at is the destination as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (d *destination) at(t *testing.T) *destination {
	if d == nil {
		return nil
	}
	c := *d
	c.t = t
	c.stack = d.stack.For(t)
	c.src = d.src.at(t)
	return &c
}

func (s *source) destination(env ...string) *destination {
	s.t.Helper()
	return s.destinationFor(s.t, env...)
}

// restoreSlots bounds the restores of the package that run side by side (restoreSlot). A restore's load takes about 1,800 locks in
// one transaction (the TRUNCATE and the trigger switch of every table) and the server has room for 12,800 (64 a transaction for each
// of its 200 connections), so eight at once, CI's -parallel, could run out of it ("out of shared memory").
var restoreSlots = make(chan struct{}, 4)

// restoreSlot waits for one of restoreSlots and holds it until t and its cleanups end.
func restoreSlot(t *testing.T) {
	t.Helper()
	restoreSlots <- struct{}{}
	t.Cleanup(func() { <-restoreSlots })
}

// destinationFor is a destination of t, a subtest's: its stack is cleaned up and its failures are reported with t, so subtests that
// run side by side (t.Parallel) each restore into one of their own. A destination has its own database, blob prefix and key file,
// and a restore only reads the source's backup.
func (s *source) destinationFor(t *testing.T, env ...string) *destination {
	t.Helper()
	// An empty database, not a clone whose schema is dropped: the drop of a migrated schema takes 6,918 locks in one transaction, and
	// two side by side ran out of the server's lock table ("out of shared memory", 64 locks a transaction for each of 200 connections).
	dst := testenv.NewStack(t, testenv.StackOptions{Name: "bkdst", Empty: true})
	return s.destinationOn(t, dst, env...)
}

// destinationOn restores into the database of an existing installation.
func (s *source) destinationOn(t *testing.T, dst *testenv.Stack, env ...string) *destination {
	t.Helper()
	d := &destination{t: t, stack: dst, src: s}
	tg := s.tgtCfg.Target
	d.environ = append(dst.Environ(),
		"QUADER_BACKUP_TARGET_ENDPOINT="+tg.Endpoint, "QUADER_BACKUP_TARGET_REGION="+tg.Region, "QUADER_BACKUP_TARGET_BUCKET="+tg.Bucket,
		"QUADER_BACKUP_TARGET_PREFIX="+tg.Prefix, "QUADER_BACKUP_TARGET_FORCE_PATH_STYLE=true", "QUADER_BACKUP_TARGET_CA_FILE="+tg.CAFile,
		"QUADER_BACKUP_TARGET_CREDENTIALS_SOURCE=static",
		"QUADER_BACKUP_TARGET_CREDENTIALS_ACCESS_KEY_ID_FILE="+tg.Credentials.AccessKeyIDFile,
		"QUADER_BACKUP_TARGET_CREDENTIALS_SECRET_ACCESS_KEY_FILE="+tg.Credentials.SecretAccessKeyFile,
		"QUADER_BACKUP_TARGET_SSE_MODE=none", "QUADER_BACKUP_DATABASE_MIGRATION_WAIT=2s", "QUADER_BACKUP_STALL_TIMEOUT=5m",
		"QUADER_BACKUP_COPY_CONCURRENCY=4", "QUADER_BACKUP_TARGET_ALLOW_SAME_BUCKET=false")
	key, _ := signing()
	d.environ = append(d.environ, `QUADER_BACKUP_SIGNING_TRUSTED_KEYS=["`+key.Public().String()+`"]`)
	d.environ = append(d.environ, env...)
	loaded, err := config.Load(config.Options{Environ: d.environ, Command: config.CommandBackup})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	d.cfg = loaded.Config
	return d
}

// testJournal is a revocation journal that lists and replays nothing.
type testJournal struct{ reach error }

func (j testJournal) Check(context.Context, journal.ReplayOptions) (journal.CheckResult, error) {
	return journal.CheckResult{}, j.reach
}

func (testJournal) Replay(context.Context, journal.ReplayOptions) (*journal.Summary, error) {
	return &journal.Summary{}, nil
}

// restorerOptions vary a restore of the rig.
type restorerOptions struct {
	hook  func(string)
	steps fs.FS
	ring  *secrets.KeyRing
	jrn   restore.Journal
	// journalFn builds the journal from what the restore tells it (the real replay of cmd/quader), instead of the fixed jrn.
	journalFn func(context.Context, restore.JournalEnv) (restore.Journal, error)
	// targetEndpoint replaces the target's endpoint in the copy source, so that the blob store sees another store.
	targetEndpoint string
	// writerSkew replaces the 5 minutes of the writer check of a restore onto existing blob stores (R-BAK-025).
	writerSkew time.Duration
	// claimSettle replaces the wait after a reused location was claimed (restore.DefaultClaimSettle, Q-BAK-133).
	claimSettle time.Duration
}

// restorer builds the Restorer the way cmd/quader does.
func (d *destination) restorer(o restorerOptions) (*restore.Restorer, *bytes.Buffer) {
	d.t.Helper()
	ctx := context.Background()
	cfg := d.cfg
	f := outbound.New(cfg.Proxy.Outbound)
	tgt, err := s3target.NewTarget(ctx, cfg.Backup, f)
	if err != nil {
		d.t.Fatal(err)
	}
	resolved, err := config.ResolveConnections(cfg.Storage.Connections, nil)
	if err != nil {
		d.t.Fatal(err)
	}
	var conns []restore.Connection
	for i, el := range resolved {
		cc := config.ClientConfig(i, el, cfg.Storage.ObjectStore)
		client, err := s3.NewFromFactory(ctx, cc, f)
		if err != nil {
			d.t.Fatal(err)
		}
		conns = append(conns, restore.Connection{ID: el.ID, Bucket: el.Bucket, Prefix: el.KeyPrefix(), Drain: el.Drain, Store: s3target.NewBlobSink(client, cc, int64(cfg.Backup.Copy.PartSize))})
	}
	ring := o.ring
	if ring == nil {
		if ring, err = secrets.Load(cfg.Secrets); err != nil {
			d.t.Fatal(err)
		}
	}
	session, err := postgres.OpenRestoreSession(ctx, cfg.Database, postgres.MigrateOptions{
		Instance: "restore-pod", Migrate: cfg.Migrate, Version: "0.1.0", Log: testenv.Quiet(), Steps: o.steps,
	})
	if err != nil {
		d.t.Fatal(err)
	}
	trusted, err := format.ParseTrustedKeys(cfg.Backup.Signing.TrustedKeys)
	if err != nil {
		d.t.Fatal(err)
	}
	endpoint := tgt.Endpoint()
	if o.targetEndpoint != "" {
		endpoint = o.targetEndpoint
	}
	var out bytes.Buffer
	jrn := o.jrn
	if jrn == nil {
		jrn = testJournal{}
	}
	journalFn := func(context.Context, restore.JournalEnv) (restore.Journal, error) { return jrn, nil }
	if o.journalFn != nil {
		journalFn = o.journalFn
	}
	return restore.New(restore.Deps{
		Session: session, Target: tgt, Layout: d.src.layout, TargetEndpoint: endpoint, TargetBucket: tgt.Bucket(),
		Connections: conns, Keys: ring, Trusted: trusted,
		Items:   app.RestoreItems(cfg, testenv.Quiet()),
		Journal: journalFn,
		Adopt:   app.RestoreAdopt(cfg, ring, testenv.Quiet()), WriterSkew: o.writerSkew, ClaimSettle: o.claimSettle,
		Config: cfg.Backup, Log: testenv.Quiet(), Out: &out, Pod: "restore-pod", Hook: o.hook,
	}), &out
}

// blobClient is the destination's blob store, for the assertions on its objects.
func (d *destination) blobClient() *s3.Client {
	d.t.Helper()
	c, err := s3.NewFromFactory(context.Background(), firstS3(d.cfg.Storage), outbound.New(d.cfg.Proxy.Outbound))
	if err != nil {
		d.t.Fatal(err)
	}
	return c
}

// blobObject reads the object of a digest from the destination's blob store, nil when it is absent.
func (d *destination) blobObject(dg format.Digest) []byte {
	d.t.Helper()
	h := dg.Hex()
	key := firstS3(d.cfg.Storage).Prefix + "/sha256/" + h[0:2] + "/" + h[2:4] + "/" + h
	rc, _, err := d.blobClient().Get(context.Background(), key, nil)
	if err != nil {
		return nil
	}
	defer func() { _ = rc.Close() }()
	b, _ := io.ReadAll(rc)
	return b
}

// relations is the number of relations the destination's schema holds.
func (d *destination) relations() int64 {
	return d.stack.Number("SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'quader' AND c.relkind IN ('r','p','v','S')")
}

// editedSteps is the embedded migrations with step n changed by a trailing comment: the binary of a later build in which a
// migration file was edited (R-BAK-023).
func editedSteps(t *testing.T, n int) fs.FS {
	t.Helper()
	emb := postgres.EmbeddedFS()
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(emb, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := fs.ReadFile(emb, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if len(e.Name()) > 5 && e.Name()[:5] == leftPad(n) {
			b = append(b, []byte("\n-- edited after the backup was taken\n")...)
		}
		out[e.Name()] = &fstest.MapFile{Data: b}
	}
	return out
}

func leftPad(n int) string {
	s := strconv.Itoa(n)
	for len(s) < 5 {
		s = "0" + s
	}
	return s
}
