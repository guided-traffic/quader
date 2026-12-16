//go:build integration

package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/maintenance"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The restore onto existing blob stores (R-BAK-025) against PostgreSQL of the stack and two prefixes of its blob bucket: the old
// installation's objects as its garbage collection and its uploads after the snapshot left them, four blobs of a few bytes.

// oldInstallation writes what a stopped installation leaves at a prefix: its marker of the connection and the objects given.
func oldInstallation(t *testing.T, c *s3.Client, prefix, installation, connection string, objects map[string][]byte) {
	t.Helper()
	m, err := json.Marshal(map[string]string{"installationId": installation, "connectionId": connection, "createdAt": "2026-11-01T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	objects[blob.MarkerKey(prefix)] = m
	for k, b := range objects {
		if err := c.Put(context.Background(), k, bytes.NewReader(b), int64(len(b)), object.Checksum{}, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func objectKey(prefix string, d format.Digest) string { return blob.Key(prefix, blob.Digest(d)) }

// reading is the object at key, nil when it is absent.
func reading(t *testing.T, c *s3.Client, key string) []byte {
	t.Helper()
	rc, _, err := c.Get(context.Background(), key, nil)
	if err != nil {
		return nil
	}
	defer func() { _ = rc.Close() }()
	var b bytes.Buffer
	if _, err := b.ReadFrom(rc); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestR_BAK_025_RestoreOntoAnExistingBlobStore(t *testing.T) {
	src := newSource(t, 4)
	ctx := context.Background()
	var ds []format.Digest
	for d := range src.seed.blobs {
		ds = append(ds, d)
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].Less(ds[j]) })
	content := src.seed.blobs

	dst := src.destination()
	first := dst.cfg.Storage.Connections[0].WithDefaults()
	second := first
	secondPrefix := first.KeyPrefix() + "-second"
	second.ID, second.Prefix = "secondary", &secondPrefix
	dst.cfg.Storage.Connections = append(dst.cfg.Storage.Connections, second)
	testenv.RemoveObjectsAtCleanup(t, second.Bucket, secondPrefix)
	// a short orphan age, so that the walk counts what was written seconds before it (min_age exceeds twice commit_deadline)
	dst.cfg.Storage.Upload.CommitDeadline, dst.cfg.Storage.Orphans.MinAge = 500*time.Millisecond, 1500*time.Millisecond
	c := dst.blobClient()
	orphan := []byte("uploaded after the snapshot")
	od := format.Digest(sha256.Sum256(orphan))
	inst := src.m.InstallationID
	// ds[0] and ds[1] lie as the snapshot knew them, ds[2] the old garbage collection deleted after it, ds[3] has another size, and
	// an upload after the snapshot left an object no restored row stands for; the second connection holds a copy of ds[0]
	oldInstallation(t, c, first.KeyPrefix(), inst, "default", map[string][]byte{
		objectKey(first.KeyPrefix(), ds[0]): content[ds[0]], objectKey(first.KeyPrefix(), ds[1]): content[ds[1]],
		objectKey(first.KeyPrefix(), ds[3]): content[ds[3]][:1], objectKey(first.KeyPrefix(), od): orphan,
	})
	oldInstallation(t, c, secondPrefix, inst, "secondary", map[string][]byte{objectKey(secondPrefix, ds[0]): content[ds[0]]})
	written := time.Now()

	t.Run("R-BAK-025 without --existing-blobs reuse the old prefix is refused and the way out named", func(t *testing.T) {
		dst := dst.at(t)
		r, _ := dst.restorer(restorerOptions{})
		_, err := r.Restore(ctx, backup.RestoreOptions{ID: src.id, Check: true, SkipRevocationJournal: true})
		if backup.ExitCode(err) != backup.ExitPrecondition || !strings.Contains(err.Error(), "--existing-blobs reuse") {
			t.Fatalf("err = %v", err)
		}
	})

	// The first pod finds an installation still writing: it copies ds[1] onto the second connection after step 3 ended (past the
	// margin, as the store's clock counts in seconds). The restore fails with exit 6 and finishes nothing.
	opts := backup.RestoreOptions{ID: src.id, SkipRevocationJournal: true, ExistingBlobs: backup.ExistingBlobsReuse}
	var loaded time.Time
	r, out := dst.restorer(restorerOptions{writerSkew: time.Second, claimSettle: 100 * time.Millisecond, hook: func(ev string) {
		switch ev {
		case "step5":
			loaded = time.Now()
		case "adopt":
			time.Sleep(time.Until(loaded.Add(2500 * time.Millisecond)))
			k := objectKey(secondPrefix, ds[1])
			if err := c.Put(ctx, k, bytes.NewReader(content[ds[1]]), int64(len(content[ds[1]])), object.Checksum{}, nil); err != nil {
				t.Error(err)
			}
		}
	}})
	_, err := r.Restore(ctx, opts)
	t.Run("R-BAK-025 an installation that still writes into the reused store fails the restore with exit 6", func(t *testing.T) {
		dst := dst.at(t)
		if backup.ExitCode(err) != backup.ExitPrecondition || backup.ErrorCode(err) != backup.CodeForeignWriter || !strings.Contains(err.Error(), "connection 'secondary': 1 objects") {
			t.Fatalf("a live writer: %v\n%s", err, out)
		}
		if n := dst.stack.Number("SELECT count(*) FROM system_state WHERE key = 'restore_in_progress'"); n != 1 {
			t.Fatal("the restore finished although an installation writes")
		}
	})

	// The writer stopped: the Job's next pod resumes with the same --existing-blobs and walks again from its own start, after the
	// orphan has passed min_age.
	r, out = dst.restorer(restorerOptions{writerSkew: time.Second, claimSettle: 100 * time.Millisecond, hook: func(ev string) {
		if ev == "adopt" {
			time.Sleep(time.Until(written.Add(3 * time.Second)))
		}
	}})
	rep, err := r.Restore(ctx, opts)
	if err != nil {
		t.Fatalf("the resumed restore: %v\n%s", err, out)
	}
	s := dst.stack

	t.Run("R-BAK-025 step 3 kept what is the blob and copied exactly the deleted object and the one of another size", func(t *testing.T) {
		for i, d := range ds {
			k := objectKey(first.KeyPrefix(), d)
			if got := reading(t, c, k); !bytes.Equal(got, content[d]) {
				t.Errorf("%s holds %q, want %q", d.Hex(), got, content[d])
			}
			info, err := c.Head(ctx, k)
			if err != nil {
				t.Fatal(err)
			}
			if kept := !info.LastModified.After(written); kept != (i < 2) {
				t.Errorf("%s written at %s, the old objects at %s: kept %v", d.Hex(), info.LastModified, written, kept)
			}
		}
	})
	t.Run("R-BAK-025 the walk adopts the second connection's objects and reports the orphan; nothing is deleted", func(t *testing.T) {
		s := s.For(t)
		// the first pod's walk adopted both before it failed on the writer; the resumed walk finds their rows and adopts nothing again
		if len(rep.Connections) != 2 || rep.Connections[0].Location != backup.LocationReused || rep.Connections[0].Orphans != 1 ||
			rep.Connections[0].OrphanBytes != int64(len(orphan)) || rep.Connections[1].Location != backup.LocationReused || rep.Connections[1].Adopted != 0 {
			t.Fatalf("connections %+v", rep.Connections)
		}
		if got := s.Number("SELECT count(*) FROM blob_copies WHERE connection_id = 'secondary' AND state = 'present' AND verified_at IS NULL"); got != 2 {
			t.Errorf("%d adopted copies on secondary, want 2 present and not verified", got)
		}
		if got := s.Number("SELECT count(*) FROM blob_copies WHERE connection_id = 'default' AND state = 'present'"); got != 4 {
			t.Errorf("%d present copies on default, want 4", got)
		}
		if reading(t, c, objectKey(first.KeyPrefix(), od)) == nil {
			t.Error("the orphan was deleted while deletions are paused")
		}
		if !strings.Contains(out.String(), "deletions are paused") {
			t.Errorf("the summary does not say that deletions are paused:\n%s", out)
		}
	})
	t.Run("R-BAK-025 the finish leaves the deletion pause set and records it in system.restored", func(t *testing.T) {
		s := s.For(t)
		if got := s.Text("SELECT value #>> '{}' FROM system_state WHERE key = 'deletions_paused_reason'"); !strings.Contains(got, "backup "+string(src.id)+" onto existing blob stores") {
			t.Errorf("pause reason %q", got)
		}
		if got := s.Text("SELECT details->>'existingBlobs' || '/' || (details->>'deletionsPaused') || '/' || (details->'connections'->0->>'orphans') FROM audit_event WHERE action = 'system.restored'"); got != "reuse/true/1" {
			t.Errorf("system.restored = %q", got)
		}
	})
	// The old installation and the restored one (Q-BAK-133 to Q-BAK-135): both connections' markers name the restored incarnation; the
	// old installation's next start is refused, a replica of it that still runs is fenced and writes its sign of life, and a resume
	// is refused while that sign is fresh.
	restored := s.Text("SELECT value #>> '{}' FROM system_state WHERE key = 'incarnation'")
	oldConns, err := blob.NewConnections(blob.NewConnection(first, c), blob.NewConnection(second, c))
	if err != nil {
		t.Fatal(err)
	}
	signsAt := time.Now
	predecessors := func(ctx context.Context) ([]maintenance.Predecessor, error) {
		seen, err := blob.Predecessors(ctx, oldConns.List(), restored, signsAt())
		out := make([]maintenance.Predecessor, 0, len(seen))
		for _, p := range seen {
			out = append(out, maintenance.Predecessor{Connection: p.Connection, Incarnation: p.Incarnation, SeenAt: p.SeenAt})
		}
		return out, err
	}
	resumer := func(t *testing.T, id string, predecessors func(context.Context) ([]maintenance.Predecessor, error)) *maintenance.Deletions {
		t.Helper()
		db, err := postgres.Open(ctx, s.DatabaseConfig(), id, meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		rec, err := audit.New(audit.Options{DB: db, Replica: id, Config: config.Audit{AsyncBuffer: 1000}, Log: testenv.Quiet(), AppLog: testenv.Quiet()})
		if err != nil {
			t.Fatal(err)
		}
		return maintenance.New(maintenance.Options{DB: db, Recorder: rec, Predecessors: predecessors})
	}
	t.Run("R-BAK-025 the restore claimed both locations; the old installation's start is refused, a replica of it still running is fenced, and the resume is refused while its sign is fresh", func(t *testing.T) {
		s := s.For(t)
		if restored == "" || restored == src.m.Incarnation {
			t.Fatalf("restored incarnation %q, the backup's %q", restored, src.m.Incarnation)
		}
		for _, p := range []string{first.KeyPrefix(), secondPrefix} {
			m, _, err := blob.ReadMarker(ctx, c, p)
			if err != nil || m.Incarnation != restored || m.ClaimedAt == nil || m.InstallationID != inst {
				t.Fatalf("marker below %s: %+v, %v", p, m, err)
			}
		}
		old := blob.StartCheckOptions{Installation: inst, Incarnation: src.m.Incarnation, Replica: "old-0"}
		if _, err := blob.CheckConnection(ctx, blob.NewConnection(first, c), nil, old); !errors.Is(err, blob.ErrDisplacedMarker) {
			t.Fatalf("the old installation's start check: %v", err)
		}
		fence := &blob.Fence{}
		blob.NewMarkerWatch(blob.MarkerWatchOptions{Connections: oldConns, Fence: fence, Installation: inst, Incarnation: src.m.Incarnation, Replica: "old-0"}).Tick(ctx)
		if _, displaced := fence.Displaced(); !displaced {
			t.Fatal("the old installation's running replica was not fenced")
		}
		d := resumer(t, "it-bak-refused", predecessors)
		st, err := d.State(ctx)
		if err != nil || len(st.Predecessors) != 2 || st.Predecessors[0].Incarnation != src.m.Incarnation {
			t.Fatalf("state %+v, %v", st, err)
		}
		_, err = d.ResumeAs(ctx, audit.Actor{Kind: "user", ID: "u-admin", Name: "admin"}, audit.Source{})
		var running *maintenance.PredecessorError
		if !errors.As(err, &running) || !strings.Contains(err.Error(), "Stop it") {
			t.Fatalf("the resume beside a running predecessor: %v", err)
		}
		unread := func(context.Context) ([]maintenance.Predecessor, error) { return nil, errors.New("store down") }
		if _, err := resumer(t, "it-bak-unread", unread).ResumeAs(ctx, audit.Actor{Kind: "user", ID: "u-admin", Name: "admin"}, audit.Source{}); !errors.Is(err, maintenance.ErrPredecessorsUnread) {
			t.Fatalf("the resume without an answer from the store: %v", err)
		}
		if n := s.Number("SELECT count(*) FROM system_state WHERE key = 'deletions_paused_at'"); n != 1 {
			t.Fatal("the refused resume cleared the pause")
		}
	})
	// The predecessor stopped: its last sign ages past PredecessorFresh, here by the clock of the read.
	signsAt = func() time.Time { return time.Now().Add(blob.PredecessorFresh + time.Minute) }
	t.Run("R-BAK-025 R-HA-025 the pause carries what the restore left for the sweep, the gauge reports it, and an administrator's resume clears both and is audited as them", func(t *testing.T) {
		s := s.For(t)
		if got := s.Text("SELECT value->>'backupId' || '/' || (value->>'orphans') || '/' || (value->>'orphanBytes') FROM system_state WHERE key = 'deletions_paused_restore'"); got != string(src.id)+"/1/"+strconv.Itoa(len(orphan)) {
			t.Errorf("deletions_paused_restore = %q", got)
		}
		db, err := postgres.Open(ctx, s.DatabaseConfig(), "it-bak-resume", meta.RoleWeb, testenv.Quiet())
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		rec, err := audit.New(audit.Options{DB: db, Replica: "it-bak-resume", Config: config.Audit{AsyncBuffer: 1000}, Log: testenv.Quiet(), AppLog: testenv.Quiet()})
		if err != nil {
			t.Fatal(err)
		}
		d := maintenance.New(maintenance.Options{DB: db, Recorder: rec, Predecessors: predecessors})
		st, err := d.State(ctx)
		if err != nil || !st.Set || st.Restore == nil || st.Restore.Orphans != 1 || st.Since().IsZero() {
			t.Fatalf("state %+v, %v", st, err)
		}
		if g, err := maintenance.GaugeSource(d.State).Collect(ctx); err != nil || len(g) != 1 {
			t.Fatalf("gauge %v, %v", g, err)
		}
		admin := audit.Actor{Kind: "user", ID: "u-admin", Name: "admin"}
		got, err := d.ResumeAs(ctx, admin, audit.Source{ClientAddr: "192.0.2.10"})
		if err != nil || !got.Changed || got.Restore == nil || got.Reason != st.Reason {
			t.Fatalf("resume %+v, %v", got, err)
		}
		if again, err := d.ResumeAs(ctx, admin, audit.Source{}); err != nil || again.Changed {
			t.Errorf("a second resume changed something: %+v, %v", again, err)
		}
		if after, err := d.State(ctx); err != nil || after.Set || after.Restore != nil {
			t.Errorf("after the resume %+v, %v", after, err)
		}
		if g, err := maintenance.GaugeSource(d.State).Collect(ctx); err != nil || len(g) != 0 {
			t.Errorf("the gauge has a series after the resume: %v, %v", g, err)
		}
		if got := s.Text("SELECT actor_name || '/' || (details->>'reason') FROM audit_event WHERE action = 'system.deletions_resumed'"); got != "admin/"+st.Reason {
			t.Errorf("system.deletions_resumed = %q", got)
		}
	})
	// What the orphan sweep does once deletions resume is R-STOR-026's own test (test/integration/blob/sweep_test.go).
}
