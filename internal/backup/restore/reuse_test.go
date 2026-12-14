package restore

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobcrypt"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	storagekeys "github.com/guided-traffic/quader/internal/blob/keys"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// The restore onto existing blob stores (R-BAK-025) at the unit tier: the env's in-memory target and fake blob stores, blobs of a few
// bytes, no database. What the walk records and the pause the finish sets run against PostgreSQL in
// test/integration/backup/restore_reuse_test.go.

var reuse = backup.RestoreOptions{ExistingBlobs: backup.ExistingBlobsReuse}

func reusedMarker(installation, connection string) *blob.Marker {
	return &blob.Marker{InstallationID: installation, ConnectionID: connection, Key: "quader/_connection"}
}

// oldObjects puts the pool's blobs on the env's first connection, as the old installation left them, with its marker.
func oldObjects(e *env) {
	for d, b := range e.pool {
		e.blobs.objs[d] = b
	}
	e.blobs.marker = reusedMarker("inst", "default")
}

func TestR_BAK_025_Checks(t *testing.T) {
	t.Run("R-BAK-025 reuse accepts this installation's marker with blobs, _journal/ and _uploads/, and --check reports the location reused", func(t *testing.T) {
		e := newEnv(t)
		oldObjects(e)
		e.blobs.tops = []string{"_journal/", "_uploads/"}
		opts := reuse
		opts.ID, opts.Check = e.id, true
		rep, err := e.restorer().Restore(context.Background(), opts)
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Connections) != 1 || rep.Connections[0] != (backup.RestoreConnection{ID: "default", Location: backup.LocationReused}) || rep.ExistingBlobs != "reuse" {
			t.Fatalf("report connections %+v, existingBlobs %q", rep.Connections, rep.ExistingBlobs)
		}
	})
	t.Run("R-BAK-025 an empty location passes with reuse and is reported empty", func(t *testing.T) {
		e := newEnv(t)
		opts := reuse
		opts.ID, opts.Check = e.id, true
		rep, err := e.restorer().Restore(context.Background(), opts)
		if err != nil || rep.Connections[0].Location != backup.LocationEmpty {
			t.Fatalf("report %+v, %v", rep, err)
		}
	})
	t.Run("R-BAK-025 without reuse a location with blobs fails check 5 and names the way out", func(t *testing.T) {
		e := newEnv(t)
		oldObjects(e)
		wantExit(t, e.check(backup.RestoreOptions{}), backup.ExitPrecondition, "check 5", "--existing-blobs reuse", "restore.existingBlobs: reuse", "is stopped")
	})
	t.Run("R-BAK-025 reuse refuses another installation's marker, and blobs without a marker", func(t *testing.T) {
		e := newEnv(t)
		oldObjects(e)
		e.blobs.marker = reusedMarker("other-inst", "default")
		wantExit(t, e.check(reuse), backup.ExitPrecondition, "check 5", "installation other-inst")

		e = newEnv(t)
		oldObjects(e)
		e.blobs.marker = nil
		wantExit(t, e.check(reuse), backup.ExitPrecondition, "check 5", "no marker", "not reused")
	})
	t.Run("R-BAK-025 reuse refuses a key outside the families of R-STOR-059", func(t *testing.T) {
		e := newEnv(t)
		oldObjects(e)
		e.blobs.tops = []string{"_journal/", "exports/"}
		wantExit(t, e.check(reuse), backup.ExitPrecondition, "check 5", "quader/exports/", "R-STOR-059")
	})
	t.Run("R-BAK-025 reuse refuses an encrypted connection the backup holds no storage key of", func(t *testing.T) {
		e := newEnv(t)
		second := &fakeBlobs{objs: map[format.Digest][]byte{{1}: []byte("x")}, marker: reusedMarker("inst", "secondary")}
		e.extra = []Connection{{ID: "secondary", Bucket: "b2", Prefix: "q2", Store: second, Encrypted: true, KeyedNames: true}}
		wantExit(t, e.check(reuse), backup.ExitPrecondition, "check 5", "connection 'secondary' is encrypted", "no storage key")
	})
	t.Run("R-BAK-025 reuse refuses a plain connection the backup holds storage keys of, and keyed names that disagree", func(t *testing.T) {
		e := newEnv(t)
		r := e.restorer()
		st := &state{keys: backup.SealedKeys{
			"sk": {ID: "sk", Connection: "archive", Kind: storagekeys.KindStorage, State: storagekeys.StateActive, Sealed: "x"},
			"nk": {ID: "nk", Connection: "archive", Kind: storagekeys.KindName, State: storagekeys.StateActive, Sealed: "x"},
		}}
		err := r.checkFixedProperties(st, Connection{ID: "archive"})
		wantExit(t, err, backup.ExitPrecondition, "check 5", "configured plain", "encrypted: true")
		err = r.checkFixedProperties(st, Connection{ID: "archive", Encrypted: true})
		wantExit(t, err, backup.ExitPrecondition, "check 5", "does not use keyed names", "keyed_names: true")
		if err := r.checkFixedProperties(st, Connection{ID: "archive", Encrypted: true, KeyedNames: true}); err != nil {
			t.Fatalf("the agreeing properties were refused: %v", err)
		}
		delete(st.keys, "nk")
		err = r.checkFixedProperties(st, Connection{ID: "archive", Encrypted: true, KeyedNames: true})
		wantExit(t, err, backup.ExitPrecondition, "check 5", "uses keyed names", "keyed_names: false")
	})
	t.Run("R-BAK-025 a resumed restore with another --existing-blobs than its marker's fails and names both", func(t *testing.T) {
		e := newEnv(t)
		e.sess.inspect.Anchor = string(e.id)
		e.sess.inspect.Marker = &postgres.RestoreMarker{BackupID: string(e.id), Phase: postgres.PhaseLoaded, ExistingBlobs: "reuse", Incarnation: "inc-restored"}
		wantExit(t, e.check(backup.RestoreOptions{}), backup.ExitPrecondition, "--existing-blobs reuse", "--existing-blobs refuse")

		e.sess.inspect.Marker.ExistingBlobs = ""
		wantExit(t, e.check(reuse), backup.ExitPrecondition, "--existing-blobs refuse", "--existing-blobs reuse")
		if err := e.check(backup.RestoreOptions{}); err != nil {
			t.Fatalf("a marker without the field is a restore that refused: %v", err)
		}
	})
	t.Run("R-BAK-025 an unknown --existing-blobs is a usage error", func(t *testing.T) {
		e := newEnv(t)
		wantExit(t, e.check(backup.RestoreOptions{ExistingBlobs: "keep"}), backup.ExitUsage, "refuse or reuse")
	})
}

func TestR_BAK_025_KeepRules(t *testing.T) {
	run := func(e *env, deep bool) (*Restorer, error) {
		r := e.restorer()
		r.deep = deep
		return r, r.stepBlobs(context.Background(), &state{id: e.id, m: e.m}, &postgres.RestoreMarker{Phase: postgres.PhaseBlobs})
	}
	alpha, beta := format.Digest(sha256.Sum256([]byte("alpha"))), format.Digest(sha256.Sum256([]byte("beta")))
	t.Run("R-BAK-025 plain: an object of the right size is kept, one of another size and a missing one are written", func(t *testing.T) {
		e := newEnv(t)
		e.blobs.objs[alpha] = []byte("alpha")
		e.blobs.objs[beta] = []byte("be")
		r, err := run(e, false)
		if err != nil {
			t.Fatal(err)
		}
		if *r.counts != (backup.RestoreBlobCounts{Kept: 1, Copied: 1}) || string(e.blobs.objs[beta]) != "beta" {
			t.Fatalf("counts %+v, beta %q", *r.counts, e.blobs.objs[beta])
		}
		if r.streamedAll {
			t.Error("a kept object that was not read is recorded verified")
		}
	})
	t.Run("R-BAK-025 --deep writes again an object of the right size with other bytes, and the copies count as hashed", func(t *testing.T) {
		e := newEnv(t)
		e.blobs.objs[alpha] = []byte("alphX")
		e.blobs.objs[beta] = []byte("beta")
		r, err := run(e, true)
		if err != nil {
			t.Fatal(err)
		}
		if *r.counts != (backup.RestoreBlobCounts{Kept: 1, Rewritten: 1}) || string(e.blobs.objs[alpha]) != "alpha" || e.blobs.deepReads != 2 {
			t.Fatalf("counts %+v, alpha %q, deep reads %d", *r.counts, e.blobs.objs[alpha], e.blobs.deepReads)
		}
		if !r.streamedAll {
			t.Error("every object was streamed and hashed or read and hashed, and the copies are not verified (Q-BAK-72)")
		}
		e.blobs.objs[alpha] = []byte("alphX")
		r, err = run(e, false)
		if err != nil || *r.counts != (backup.RestoreBlobCounts{Kept: 2}) || r.streamedAll {
			t.Fatalf("without --deep: counts %+v, verified %v, %v", *r.counts, r.streamedAll, err)
		}
	})
	t.Run("R-BAK-025 encrypted: an object under the key the fix-up records is kept, one under an older generation is written again", func(t *testing.T) {
		e := newEnv(t)
		alphaD, gen1 := sealedBackup(t, e)
		gen1Key, nameKey, gen2 := secondGeneration(t, e, gen1)
		s := encryptedSink(e, "archive")
		r, err := stepThree(t, e)
		if err != nil {
			t.Fatal(err)
		}
		if *r.counts != (backup.RestoreBlobCounts{Copied: 2}) {
			t.Fatalf("first run: %+v", *r.counts)
		}
		// beta is written again under the older generation, as an installation would have left it before the rotation
		p := "quader"
		old := blob.NewConnection(config.StorageConnection{ID: "archive", Bucket: "sink", Prefix: &p, Encrypted: true}.WithDefaults(), s)
		ks := blobtest.NewKeys()
		ks.Add("archive", gen1Key, &nameKey.Key)
		old.UseKeys(ks)
		cw, err := old.WriteSealedStream(context.Background(), blob.Digest(beta), 4, strings.NewReader("beta"), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.MetadataOf(cw.Key)[blobcrypt.MetaKey]; got != gen1 {
			t.Fatalf("beta's object is under %s, want the older generation %s", got, gen1)
		}
		r, err = stepThree(t, e)
		if err != nil {
			t.Fatal(err)
		}
		if *r.counts != (backup.RestoreBlobCounts{Kept: 1, Rewritten: 1}) {
			t.Fatalf("second run: %+v", *r.counts)
		}
		if got := s.MetadataOf(cw.Key)[blobcrypt.MetaKey]; got != gen2 {
			t.Errorf("beta's object is under %s after the restore, want the active key %s", got, gen2)
		}
		name, _ := e.sinkConn.Writer.Name(blob.Digest(alphaD))
		if got := s.MetadataOf(name)[blobcrypt.MetaKey]; got != gen1 {
			t.Errorf("alpha, written as the pool holds it, is under %s, want %s", got, gen1)
		}
	})
}

// secondGeneration makes the sink's storage key of sealedBackup the retired generation 1 and adds an active generation 2: the backup of
// an installation that rotated the connection's key (storage.md R-STOR-095). It returns generation 1 and the name key opened, and
// generation 2's identifier.
func secondGeneration(t *testing.T, e *env, gen1 string) (*blobcrypt.StorageKey, *blobcrypt.StorageKey, string) {
	t.Helper()
	file := e.layout.Table(e.id, backup.StorageKeysTable)
	z, _ := e.mem.Data(file)
	dec, err := zstd.NewReader(bytes.NewReader(z))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(dec)
	dec.Close()
	if err != nil {
		t.Fatal(err)
	}
	var gen1Key, nameKey *blobcrypt.StorageKey
	var lines []string
	for _, l := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		f := strings.Split(l, "\t")
		k, err := storagekeys.OpenStorageKey(e.ring, f[0], f[4])
		if err != nil {
			t.Fatal(err)
		}
		if f[0] == gen1 {
			gen1Key = k
			f[5], f[7] = storagekeys.StateRetired, "2026-10-15 00:00:00+00"
		} else {
			nameKey = k
		}
		lines = append(lines, strings.Join(f, "\t"))
	}
	k, err := blobcrypt.NewKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	gen2, err := storagekeys.NewKeyID(storagekeys.KindStorage, "archive", 2, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := storagekeys.SealStorageKey(e.ring, gen2, k)
	if err != nil {
		t.Fatal(err)
	}
	lines = append(lines, gen2+"\tarchive\tstorage\t2\t"+sealed+"\tactive\t2026-10-15 00:00:00+00\t\\N")
	rows := strings.Join(lines, "\n") + "\n"
	nz := zstdBytes(t, []byte(rows))
	e.mem.Set(file, nz)
	for i := range e.m.Tables {
		if e.m.Tables[i].Name == backup.StorageKeysTable {
			e.m.Tables[i].Rows, e.m.Tables[i].Bytes, e.m.Tables[i].CompressedBytes, e.m.Tables[i].SHA256 = 3, int64(len(rows)), int64(len(nz)), sum(nz)
		}
	}
	e.m.StorageKeys.Sealed = append(e.m.StorageKeys.Sealed, gen2)
	e.putManifest()
	return gen1Key, nameKey, gen2
}

func TestR_BAK_025_Finish(t *testing.T) {
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	adopter := func(objs map[string][]object.Info, res AdoptReport) func(context.Context, AdoptEnv) (AdoptReport, error) {
		return func(_ context.Context, env AdoptEnv) (AdoptReport, error) {
			for conn, list := range objs {
				for _, o := range list {
					env.Observe(conn, o)
				}
			}
			return res, nil
		}
	}
	walked := AdoptReport{Connections: []blob.SweepConnectionResult{
		{Connection: "default", OrphansFound: 1, OrphanBytes: 7},
		{Connection: "secondary", Adopted: 2, CopiesMarked: 1, ForeignKeys: 1},
	}}
	setup := func(t *testing.T, objs map[string][]object.Info) (*env, *Restorer, *state, *backup.RestoreReport) {
		t.Helper()
		e := newEnv(t)
		e.extra = []Connection{{ID: "secondary", Bucket: "b2", Prefix: "q2", Store: &fakeBlobs{objs: map[format.Digest][]byte{}}}}
		r := e.restorer()
		r.d.Adopt = adopter(objs, walked)
		r.started, r.step3Done = at.Add(-time.Hour), at
		r.counts = &backup.RestoreBlobCounts{Kept: 3, Copied: 1}
		st := &state{id: e.id, m: e.m, locations: map[string]string{"default": backup.LocationReused, "secondary": backup.LocationReused}}
		rep := &backup.RestoreReport{BackupID: e.id, Journal: "skipped", Connections: r.reportConnections(st)}
		return e, r, st, rep
	}
	t.Run("R-BAK-025 the walk's counts reach the report, the finish leaves deletions paused, the summary says how they resume", func(t *testing.T) {
		e, r, st, rep := setup(t, map[string][]object.Info{
			// older than step 3's end, and within the clock-skew margin after it: no evidence of a writer
			"secondary": {{Key: "q2/sha256/aa/bb/x", LastModified: at.Add(-48 * time.Hour)}, {Key: "q2/sha256/aa/bb/y", LastModified: at.Add(4 * time.Minute)}},
		})
		if err := r.stepAdopt(context.Background(), st, reuse, rep); err != nil {
			t.Fatal(err)
		}
		if err := r.stepFinish(context.Background(), st, reuse, rep); err != nil || !e.sess.called("finish") {
			t.Fatalf("finish: %v, calls %v", err, e.sess.calls)
		}
		want := []backup.RestoreConnection{
			{ID: "default", Location: "reused", Orphans: 1, OrphanBytes: 7},
			{ID: "secondary", Location: "reused", Adopted: 2, Marked: 1, ForeignKeys: 1},
		}
		if len(rep.Connections) != 2 || rep.Connections[0] != want[0] || rep.Connections[1] != want[1] || !rep.DeletionsPaused || rep.Blobs == nil || rep.Blobs.Kept != 3 {
			t.Fatalf("report %+v", rep)
		}
		r.summary(st, rep)
		wants := []string{
			"3 kept, 1 copied", "deletions are paused", "Resume deletions", "quader admin maintenance resume-deletions", "old installation is stopped",
			"connection secondary (reused): 2 objects adopted",
		}
		for _, s := range wants {
			if !strings.Contains(e.out.String(), s) {
				t.Errorf("the summary lacks %q:\n%s", s, e.out.String())
			}
		}
	})
	t.Run("R-BAK-025 an object written after step 3 and the margin is a live writer: exit 6, and the restore does not finish", func(t *testing.T) {
		e, r, st, rep := setup(t, map[string][]object.Info{
			"secondary": {{Key: "q2/sha256/cc/dd/z", LastModified: at.Add(10 * time.Minute)}, {Key: "q2/sha256/cc/dd/w", LastModified: at.Add(6 * time.Minute)}},
		})
		err := r.stepAdopt(context.Background(), st, reuse, rep)
		wantExit(t, err, backup.ExitPrecondition, "an installation writes", "connection 'secondary': 2 objects since 2026-12-07T10:00:00Z", "first q2/sha256/cc/dd/w", "stop it")
		if f := backup.ErrorCode(err); f != backup.CodeForeignWriter {
			t.Errorf("failure %q", f)
		}
		if e.sess.called("finish") {
			t.Error("finished")
		}
	})
	t.Run("R-BAK-025 without reuse there is no walk and no pause", func(t *testing.T) {
		_, r, st, rep := setup(t, nil)
		r.d.Adopt = nil
		if err := r.stepAdopt(context.Background(), st, backup.RestoreOptions{}, rep); err != nil {
			t.Fatal(err)
		}
		if err := r.stepFinish(context.Background(), st, backup.RestoreOptions{}, rep); err != nil || rep.DeletionsPaused {
			t.Fatalf("paused %v, %v", rep.DeletionsPaused, err)
		}
	})
	t.Run("R-BAK-025 a walk that could not finish a connection ends temporarily, the next pod walks again", func(t *testing.T) {
		_, r, st, rep := setup(t, nil)
		r.d.Adopt = adopter(nil, AdoptReport{Skipped: []blob.SweepSkip{{Connection: "secondary", Reason: "unavailable"}}})
		wantExit(t, r.stepAdopt(context.Background(), st, reuse, rep), backup.ExitTemporary, "secondary", "walks again")
	})
}

func TestR_BAK_025_TheRestoreClaimsTheLocations(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*env, *Restorer, *state, *fakeBlobs) {
		t.Helper()
		e := newEnv(t)
		oldObjects(e)
		empty := &fakeBlobs{objs: map[format.Digest][]byte{}}
		e.extra = []Connection{{ID: "secondary", Bucket: "b2", Prefix: "q2", Store: empty}}
		r := e.restorer()
		r.d.ClaimSettle = 30 * time.Millisecond
		st := &state{id: e.id, m: e.m, locations: map[string]string{"default": backup.LocationReused, "secondary": backup.LocationEmpty}}
		return e, r, st, empty
	}
	marker := &postgres.RestoreMarker{BackupID: "b", Phase: postgres.PhaseBlobs, Incarnation: "inc-restored"}
	t.Run("R-BAK-025 the restore writes its incarnation into a reused location's marker and waits for a running predecessor to read it", func(t *testing.T) {
		e, r, st, empty := setup(t)
		start := time.Now()
		if err := r.stepClaim(ctx, st, marker); err != nil {
			t.Fatal(err)
		}
		if e.blobs.marker.Incarnation != "inc-restored" || e.blobs.marker.ClaimedAt == nil || e.blobs.claims != 1 {
			t.Fatalf("reused marker %+v, claims %d", e.blobs.marker, e.blobs.claims)
		}
		if empty.marker != nil {
			t.Fatal("a marker was written where there was none")
		}
		if waited := time.Since(start); waited < r.d.ClaimSettle {
			t.Fatalf("waited %s, want at least %s", waited, r.d.ClaimSettle)
		}
		r.marker = marker
		if got := r.fixupEnv(st).NewIncarnation; got != "inc-restored" {
			t.Fatalf("the fix-up's incarnation %q, want the claimed one", got)
		}
	})
	t.Run("R-BAK-025 a resumed restore claims nothing again and does not wait", func(t *testing.T) {
		e, r, st, _ := setup(t)
		e.blobs.marker.Incarnation = "inc-restored"
		r.d.ClaimSettle = time.Hour
		if err := r.stepClaim(ctx, st, marker); err != nil || e.blobs.claims != 0 {
			t.Fatalf("claims %d, %v", e.blobs.claims, err)
		}
	})
	t.Run("R-BAK-025 a restore_in_progress without an incarnation exits 6", func(t *testing.T) {
		_, r, st, _ := setup(t)
		wantExit(t, r.stepClaim(ctx, st, &postgres.RestoreMarker{Phase: postgres.PhaseBlobs}), backup.ExitPrecondition, "no incarnation")
	})
}
