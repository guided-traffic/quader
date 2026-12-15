package blob_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
)

// The incarnation in a connection's marker (backup-and-restore.md R-BAK-025, Q-BAK-133 to Q-BAK-135): the start check refuses a marker
// of another incarnation, a restore's claim writes its own, a replica that still runs is fenced once it reads the claim, and its sign
// of life is what a resume of deletions is refused on. In-memory stores only; milliseconds.

const (
	fenceInstallation = "0b7c3f5e-0000-4000-8000-000000000001"
	oldIncarnation    = "inc-before-the-restore"
	newIncarnation    = "inc-of-the-restore"
)

func fenceConnection(id string, s object.Store) *blob.Connection {
	p := "quader"
	return blob.NewConnection(config.StorageConnection{ID: id, Bucket: "quader-blobs", Prefix: &p}.WithDefaults(), s)
}

func readMarker(t *testing.T, s object.Store) blob.Marker {
	t.Helper()
	m, found, err := blob.ReadMarker(context.Background(), s, "quader")
	if err != nil || !found {
		t.Fatalf("marker: found %v, %v", found, err)
	}
	return m
}

func TestR_BAK_025_TheMarkerNamesTheIncarnation(t *testing.T) {
	ctx := context.Background()
	opts := blob.StartCheckOptions{Installation: fenceInstallation, Incarnation: oldIncarnation, Replica: "unit"}
	t.Run("R-BAK-025 the start check writes the incarnation into a new marker and passes with it", func(t *testing.T) {
		m := blobtest.New()
		c := fenceConnection("archive", m)
		if _, err := blob.CheckConnection(ctx, c, nil, opts); err != nil {
			t.Fatal(err)
		}
		if got := readMarker(t, m); got.Incarnation != oldIncarnation || got.ClaimedAt != nil {
			t.Fatalf("marker %+v", got)
		}
		if _, err := blob.CheckConnection(ctx, c, nil, opts); err != nil {
			t.Fatalf("the own marker refused: %v", err)
		}
	})
	t.Run("R-BAK-025 a marker a restore claimed refuses the displaced installation's start, naming the restore and the way back", func(t *testing.T) {
		m := blobtest.New()
		c := fenceConnection("archive", m)
		if _, err := blob.CheckConnection(ctx, c, nil, opts); err != nil {
			t.Fatal(err)
		}
		claimed, err := blob.ClaimMarker(ctx, m, "quader", "", fenceInstallation, "archive", newIncarnation, time.Now())
		if err != nil || !claimed {
			t.Fatalf("claim: %v, %v", claimed, err)
		}
		_, err = blob.CheckConnection(ctx, c, nil, opts)
		if !errors.Is(err, blob.ErrDisplacedMarker) || object.IsTransient(err) || blob.CheckStep(err) != blob.StepMarker {
			t.Fatalf("the displaced start: %v", err)
		}
		for _, s := range []string{newIncarnation, oldIncarnation, "a restore wrote its marker", "must stay stopped", "delete the object quader/_connection"} {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("the refusal lacks %q: %v", s, err)
			}
		}
		restored := opts
		restored.Incarnation = newIncarnation
		if _, err := blob.CheckConnection(ctx, c, nil, restored); err != nil {
			t.Fatalf("the restored installation refused: %v", err)
		}
	})
	t.Run("R-BAK-025 a marker that names no incarnation refuses none", func(t *testing.T) {
		m := blobtest.New()
		m.Set("quader/_connection", []byte(`{"installationId":"`+fenceInstallation+`","connectionId":"archive"}`), time.Now())
		if _, err := blob.CheckConnection(ctx, fenceConnection("archive", m), nil, opts); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-BAK-025 the claim leaves an absent marker absent, refuses another installation's, and changes a marker once", func(t *testing.T) {
		m := blobtest.New()
		if claimed, err := blob.ClaimMarker(ctx, m, "quader", "", fenceInstallation, "archive", newIncarnation, time.Now()); err != nil || claimed {
			t.Fatalf("absent: %v, %v", claimed, err)
		}
		if _, ok := m.Data("quader/_connection"); ok {
			t.Fatal("the claim wrote a marker where there was none")
		}
		created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		data, _ := json.Marshal(blob.Marker{InstallationID: fenceInstallation, ConnectionID: "archive", Incarnation: oldIncarnation, CreatedAt: created})
		m.Set("quader/_connection", data, created)
		if _, err := blob.ClaimMarker(ctx, m, "quader", "", "another-installation", "archive", newIncarnation, time.Now()); err == nil {
			t.Fatal("another installation claimed the location")
		}
		if _, err := blob.ClaimMarker(ctx, m, "quader", "", fenceInstallation, "primary", newIncarnation, time.Now()); err == nil {
			t.Fatal("another connection claimed the location")
		}
		at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
		if claimed, err := blob.ClaimMarker(ctx, m, "quader", "", fenceInstallation, "archive", newIncarnation, at); err != nil || !claimed {
			t.Fatalf("claim: %v, %v", claimed, err)
		}
		got := readMarker(t, m)
		if got.Incarnation != newIncarnation || !got.CreatedAt.Equal(created) || got.ClaimedAt == nil || !got.ClaimedAt.Equal(at) {
			t.Fatalf("claimed marker %+v", got)
		}
		if claimed, err := blob.ClaimMarker(ctx, m, "quader", "", fenceInstallation, "archive", newIncarnation, at.Add(time.Hour)); err != nil || claimed {
			t.Fatalf("a second claim: %v, %v", claimed, err)
		}
	})
}

func TestR_BAK_025_ADisplacedReplicaWritesAndDeletesNothing(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*blobtest.Store, *blob.Fence, *blob.Guard, *blob.MarkerWatch) {
		t.Helper()
		m := blobtest.New()
		data, _ := json.Marshal(blob.Marker{InstallationID: fenceInstallation, ConnectionID: "archive", Incarnation: oldIncarnation})
		m.Set("quader/_connection", data, time.Now())
		fence := &blob.Fence{}
		g := blob.NewGuard(m, config.StorageS3Breaker{FailureThreshold: 1, OpenDuration: time.Minute}, blob.WithGuardConnection("archive"), blob.WithGuardFence(fence))
		conns, err := blob.NewConnections(fenceConnection("archive", g))
		if err != nil {
			t.Fatal(err)
		}
		w := blob.NewMarkerWatch(blob.MarkerWatchOptions{
			Connections: conns, Fence: fence, Installation: fenceInstallation, Incarnation: oldIncarnation, Replica: "web-0",
		})
		return m, fence, g, w
	}
	blobKey := "quader/sha256/ab/cd/abcd"
	t.Run("R-BAK-025 while the marker names the replica's incarnation the watch changes nothing and deletes pass", func(t *testing.T) {
		m, fence, g, w := setup(t)
		m.Set(blobKey, []byte("x"), time.Now())
		w.Tick(ctx)
		if _, displaced := fence.Displaced(); displaced || w.Check(ctx) != nil {
			t.Fatal("displaced by its own marker")
		}
		if err := g.Delete(ctx, blobKey); err != nil {
			t.Fatal(err)
		}
		if keys := m.Keys("quader/_probe/"); len(keys) != 0 {
			t.Fatalf("a replica that is not displaced wrote %v", keys)
		}
	})
	t.Run("R-BAK-025 once a restore claimed the marker the replica is displaced: writes and deletes are refused before a request, readiness fails, a sign of life is written", func(t *testing.T) {
		m, fence, g, w := setup(t)
		m.Set(blobKey, []byte("x"), time.Now())
		if _, err := blob.ClaimMarker(ctx, m, "quader", "", fenceInstallation, "archive", newIncarnation, time.Now()); err != nil {
			t.Fatal(err)
		}
		w.Tick(ctx)
		d, displaced := fence.Displaced()
		if !displaced || d.Connection != "archive" || d.Incarnation != newIncarnation {
			t.Fatalf("displacement %+v, %v", d, displaced)
		}
		err := g.Delete(ctx, blobKey)
		if !errors.Is(err, blob.ErrDisplaced) || !errors.Is(err, object.ErrCircuitOpen) {
			t.Fatalf("delete: %v", err)
		}
		if _, err := g.DeleteMany(ctx, []string{"quader/_probe/x", blobKey}); !errors.Is(err, blob.ErrDisplaced) {
			t.Fatalf("batch delete: %v", err)
		}
		if _, ok := m.Data(blobKey); !ok {
			t.Fatal("the displaced replica deleted the blob")
		}
		if g.Open() {
			t.Error("the refusal opened the circuit")
		}
		m.Set("quader/_probe/web-0", []byte("p"), time.Now())
		if err := g.Delete(ctx, "quader/_probe/web-0"); err != nil {
			t.Fatalf("a probe object was refused: %v", err)
		}
		if err := w.Check(ctx); !errors.Is(err, blob.ErrDisplaced) || !strings.Contains(err.Error(), newIncarnation) {
			t.Fatalf("readiness: %v", err)
		}
		// Q-BAK-137: every write outside _probe/ is refused too, an upload's object, its parts and a copy alike.
		upload := "quader/sha256/ef/01/ef01"
		puts := m.Count("put")
		if err := g.Put(ctx, upload, strings.NewReader("y"), 1, object.Checksum{}, nil); !errors.Is(err, blob.ErrDisplaced) || !errors.Is(err, object.ErrCircuitOpen) {
			t.Fatalf("put: %v", err)
		}
		if _, err := g.CreateMultipart(ctx, upload, "", nil); !errors.Is(err, blob.ErrDisplaced) {
			t.Fatalf("multipart: %v", err)
		}
		if _, err := g.UploadPart(ctx, upload, "u", 1, strings.NewReader("y"), 1, object.Checksum{}); !errors.Is(err, blob.ErrDisplaced) {
			t.Fatalf("part: %v", err)
		}
		if err := g.CompleteMultipart(ctx, upload, "u", nil); !errors.Is(err, blob.ErrDisplaced) {
			t.Fatalf("complete: %v", err)
		}
		if err := g.AbortMultipart(ctx, upload, "u"); !errors.Is(err, blob.ErrDisplaced) {
			t.Fatalf("abort: %v", err)
		}
		if err := g.Copy(ctx, blobKey, upload, 1, nil); !errors.Is(err, blob.ErrDisplaced) {
			t.Fatalf("copy: %v", err)
		}
		if _, ok := m.Data(upload); ok || m.Count("put") != puts {
			t.Fatal("the displaced replica wrote an object")
		}
		if err := g.Put(ctx, "quader/_probe/web-0", strings.NewReader("p"), 1, object.Checksum{}, nil); err != nil {
			t.Fatalf("the readiness probe's object was refused: %v", err)
		}
		sign, ok := m.Data(blob.PredecessorKey("quader", oldIncarnation))
		if !ok || !strings.Contains(string(sign), `"displacedBy":"`+newIncarnation+`"`) || !strings.Contains(string(sign), `"replica":"web-0"`) {
			t.Fatalf("sign of life %q, %v", sign, ok)
		}
	})
	t.Run("R-BAK-025 a replica that could not read its incarnation at its start asks each round and is fenced once it can", func(t *testing.T) {
		m := blobtest.New()
		data, _ := json.Marshal(blob.Marker{InstallationID: fenceInstallation, ConnectionID: "archive", Incarnation: newIncarnation})
		m.Set("quader/_connection", data, time.Now())
		conns, err := blob.NewConnections(fenceConnection("archive", m))
		if err != nil {
			t.Fatal(err)
		}
		asked, fence := 0, &blob.Fence{}
		w := blob.NewMarkerWatch(blob.MarkerWatchOptions{Connections: conns, Fence: fence, Identity: func(context.Context) (string, string, error) {
			if asked++; asked == 1 {
				return "", "", errors.New("the database does not answer")
			}
			return fenceInstallation, oldIncarnation, nil
		}})
		w.Tick(ctx)
		if _, displaced := fence.Displaced(); displaced {
			t.Fatal("displaced without knowing its incarnation")
		}
		w.Tick(ctx)
		if _, displaced := fence.Displaced(); !displaced || asked != 2 {
			t.Fatalf("displaced %v after %d questions", displaced, asked)
		}
	})
	t.Run("R-BAK-025 the fence stays when the marker goes back: only a new start decides", func(t *testing.T) {
		m, fence, _, w := setup(t)
		if _, err := blob.ClaimMarker(ctx, m, "quader", "", fenceInstallation, "archive", newIncarnation, time.Now()); err != nil {
			t.Fatal(err)
		}
		w.Tick(ctx)
		_ = m.Delete(ctx, "quader/_connection")
		w.Tick(ctx)
		if _, displaced := fence.Displaced(); !displaced {
			t.Fatal("the fence was lifted")
		}
	})
}

func TestR_BAK_025_ThePredecessorsSignOfLife(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	m := blobtest.New()
	conns := []*blob.Connection{fenceConnection("archive", m)}
	m.Set(blob.PredecessorKey("quader", "fresh"), []byte("{}"), now.Add(-3*time.Minute))
	m.Set(blob.PredecessorKey("quader", "stale"), []byte("{}"), now.Add(-blob.PredecessorFresh-time.Second))
	m.Set(blob.PredecessorKey("quader", newIncarnation), []byte("{}"), now)
	m.Set("quader/_probe/web-0", []byte("p"), now)
	got, err := blob.Predecessors(ctx, conns, newIncarnation, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Connection != "archive" || got[0].Incarnation != "fresh" || !got[0].SeenAt.Equal(now.Add(-3*time.Minute)) {
		t.Fatalf("R-BAK-025 the fresh sign of another incarnation is listed, a stale one, the own one and a probe are not: %+v", got)
	}
	m.SetFault(func(op, _ string) error {
		if op == "list" {
			return errors.New("the store does not answer")
		}
		return nil
	})
	if _, err := blob.Predecessors(ctx, conns, newIncarnation, now); err == nil {
		t.Fatal("R-BAK-025 a connection that cannot be listed passed as one without a sign")
	}
}
