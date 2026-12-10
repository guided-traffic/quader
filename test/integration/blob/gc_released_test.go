//go:build integration

package blob

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
)

// lockedBuffer is a log sink the collector's goroutines write to while the test reads it after the run.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buf.String() }

// releaseOne commits data on both connections, opens the secondary's circuit and runs a collection that releases the secondary's copy:
// the copy row goes, the object stays, and the copy is recorded by its name.
func releaseOne(t *testing.T, p *pgEnv, m *memConns, data []byte) blob.Digest {
	t.Helper()
	d := commit(t, m.seed, data)
	m.tripSecondary(t)
	res, err := m.collector().Run(context.Background(), blob.RunOptions{Mode: blob.GCFull})
	if err != nil || res.CopiesReleased != 1 {
		t.Fatalf("result %+v, %v: want one copy released", res, err)
	}
	if _, ok := m.b.Data(key(d)); !ok {
		t.Fatal("the released object is not on the secondary")
	}
	if p.count(t, "blob_released_copies WHERE connection_id = 'secondary' AND object_key = $1 AND sha256 = $2", key(d), d.Bytes()) != 1 {
		t.Fatal("the released copy is not recorded by its connection and key")
	}
	return d
}

// closeSecondary lifts the faults, moves the guards past their open duration and sends the secondary's probe, which closes its circuit.
func closeSecondary(t *testing.T, m *memConns) {
	t.Helper()
	m.closeCircuits()
	_, _ = m.gb.Head(context.Background(), "quader/_probe/close")
	if m.gb.Open() {
		t.Fatal("the secondary's circuit did not close")
	}
}

// Tier: integration in process (PostgreSQL of the stack, two in-memory stores, objects of 1 KiB); each case a few seconds, most of it
// the settle waits of delete_settle (1 s).
func TestR_STOR_057_AReleasedCopyIsDeletedWhenItsConnectionAnswersAgain(t *testing.T) {
	ctx := context.Background()

	t.Run("R-STOR-057 the circuit's close enqueues a run that deletes the released object, without the orphan sweep", func(t *testing.T) {
		p := newPG(t)
		m := newMemConns(t, p, 1)
		enqueued := make(chan struct{}, 4)
		sig := blob.NewReleasedSignal(p.db, func(context.Context) error { enqueued <- struct{}{}; return nil }, quiet)
		if err := sig.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = sig.Stop(ctx) })
		m.transition = sig.Circuit
		d := releaseOne(t, p, m, memData(1024, 11))

		closeSecondary(t, m)
		select {
		case <-enqueued:
		case <-time.After(5 * time.Second):
			t.Fatal("the close of the secondary's circuit enqueued no collection run")
		}
		res, err := m.collector().Run(ctx, blob.RunOptions{Mode: blob.GCIncremental})
		if err != nil {
			t.Fatal(err)
		}
		if res.ReleasedDeleted != 1 || res.Deleted != 0 || res.ReleasedRefused != 0 {
			t.Fatalf("result %+v: want the one released copy deleted, counted apart from collected blobs", res)
		}
		if _, ok := m.b.Data(key(d)); ok {
			t.Fatal("the released object is still on the secondary")
		}
		if p.count(t, "blob_released_copies") != 0 {
			t.Fatal("the record outlived the delete")
		}
		if _, _, ok := p.state(t, d); ok || p.count(t, "blob_copies WHERE sha256 = $1", d.Bytes()) != 0 {
			t.Fatal("the claim of the delete left a blob row or a copy row behind the run's settle")
		}
	})

	t.Run("R-STOR-057 a delete the store refuses is named with its key, keeps the record, holds no upload back and is tried once per run", func(t *testing.T) {
		p := newPG(t)
		m := newMemConns(t, p, 1)
		d := releaseOne(t, p, m, memData(1024, 12))
		closeSecondary(t, m)
		var mu sync.Mutex
		deletes := 0
		m.b.SetFault(func(op, k string) error {
			if (op == "delete" || op == "delete_many") && k == key(d) {
				mu.Lock()
				deletes++
				mu.Unlock()
				return &object.StoreError{Op: "DeleteObject", Key: k, Code: "AccessDenied", Status: 403, Kind: object.KindConfig}
			}
			return nil
		})
		var logs lockedBuffer
		for i := 1; i <= 2; i++ {
			res, err := m.collector(blob.WithCollectorLogger(slog.New(slog.NewTextHandler(&logs, nil)))).Run(ctx, blob.RunOptions{Mode: blob.GCIncremental})
			if err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			n := deletes
			mu.Unlock()
			if res.ReleasedRefused != 1 || res.ReleasedDeleted != 0 || n != i {
				t.Fatalf("run %d: result %+v, %d deletes sent: want one refusal and one delete per run", i, res, n)
			}
			if p.count(t, "blob_released_copies WHERE object_key = $1", key(d)) != 1 {
				t.Fatalf("run %d: the refused record went", i)
			}
			if _, _, ok := p.state(t, d); ok {
				t.Fatalf("run %d: the claim of a refused delete stayed; an upload of the content would wait for it", i)
			}
		}
		if out := logs.String(); !strings.Contains(out, "key="+key(d)) || !strings.Contains(out, "AccessDenied") {
			t.Fatalf("the warning does not name the key and the refusal:\n%s", out)
		}
		m.b.SetFault(nil)
		res, err := m.collector().Run(ctx, blob.RunOptions{Mode: blob.GCIncremental})
		if err != nil || res.ReleasedDeleted != 1 {
			t.Fatalf("once the store accepts it: %+v, %v", res, err)
		}
		if _, ok := m.b.Data(key(d)); ok || p.count(t, "blob_released_copies") != 0 {
			t.Fatal("the object or its record remains")
		}
	})

	t.Run("R-STOR-057 a record whose content was uploaded again ends without a delete of the live blob's object", func(t *testing.T) {
		p := newPG(t)
		m := newMemConns(t, p, 1)
		data := memData(1024, 13)
		d := releaseOne(t, p, m, data)
		closeSecondary(t, m)
		if commit(t, m.seed, data) != d { // the upload writes both connections again
			t.Fatal("another digest")
		}
		res, err := m.collector().Run(ctx, blob.RunOptions{Mode: blob.GCIncremental})
		if err != nil || res.ReleasedDeleted != 0 {
			t.Fatalf("result %+v, %v", res, err)
		}
		if _, ok := m.b.Data(key(d)); !ok {
			t.Fatal("the object of the live blob was deleted")
		}
		if p.count(t, "blob_released_copies") != 0 {
			t.Fatal("the record of content that is live again stayed")
		}
		if st, _, ok := p.state(t, d); !ok || st != "live" ||
			p.count(t, "blob_copies WHERE sha256 = $1 AND connection_id = 'secondary' AND state = 'present'", d.Bytes()) != 1 {
			t.Fatal("the live blob lost its row or its copy on the secondary")
		}
	})

	t.Run("R-STOR-051 forget-connection lists the released copies it leaves behind and drops their records", func(t *testing.T) {
		p := newPG(t)
		m := newMemConns(t, p, 1)
		d := releaseOne(t, p, m, memData(1024, 14))
		rep, err := blob.ForgetConnection(ctx, p.db, "secondary", time.Minute, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Released) != 1 || rep.Released[0].Key != key(d) || rep.Released[0].SHA256 != d.Hex() || rep.Released[0].ReleasedAt.IsZero() {
			t.Fatalf("released %+v", rep.Released)
		}
		if p.count(t, "blob_released_copies") != 0 {
			t.Fatal("the records outlived their connection")
		}
		if _, ok := m.b.Data(key(d)); !ok {
			t.Fatal("forget-connection deleted an object")
		}
	})
}

// refuse makes s answer every batch delete, and every single delete of k, with the 403 AccessDenied of an Object Lock, and counts them.
func refuse(s *blobtest.Store, k string) func() int {
	var mu sync.Mutex
	n := 0
	s.SetFault(func(op, key string) error {
		if op == "delete_many" || op == "delete" && key == k {
			mu.Lock()
			n++
			mu.Unlock()
			return &object.StoreError{Op: "DeleteObject", Key: k, Code: "AccessDenied", Status: 403, Kind: object.KindConfig}
		}
		return nil
	})
	return func() int { mu.Lock(); defer mu.Unlock(); return n }
}

// Tier: integration in process (PostgreSQL of the stack, two in-memory stores, objects of 1 KiB); each case a few seconds, most of it
// the settle waits of delete_settle (1 s).
func TestR_STOR_057_ACollectedBlobWhoseDeleteTheStoreRefusesIsNoLongerClaimed(t *testing.T) {
	ctx := context.Background()

	t.Run("R-STOR-057 a blob whose every delete is refused leaves no claim, so its content is uploaded again at once, and its copies are recorded", func(t *testing.T) {
		p := newPG(t)
		// a short wait for a deleting row: a claim left behind fails the upload below at once with 503 instead of after 10 s
		m := newMemConns(t, p, 1, func(c *config.Storage) { c.Upload.BlobWaitTimeout = 500 * time.Millisecond })
		data := memData(1024, 21)
		d := commit(t, m.seed, data)
		refuse(m.a, key(d))
		refuse(m.b, key(d))
		var logs lockedBuffer
		res, err := m.collector(blob.WithCollectorLogger(slog.New(slog.NewTextHandler(&logs, nil)))).Run(ctx, blob.RunOptions{Mode: blob.GCFull})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, ok := p.state(t, d); ok || p.count(t, "blob_copies WHERE sha256 = $1", d.Bytes()) != 0 {
			t.Error("the refused delete left its claim")
		}
		m.a.SetFault(nil)
		m.b.SetFault(nil)
		if err := upload(m.seed, data); err != nil {
			t.Fatalf("an upload of the content after the refusal: %v", err)
		}
		if st, _, ok := p.state(t, d); !ok || st != "live" {
			t.Fatal("the content uploaded again is not live")
		}
		if res.Refused != 2 || res.Deleted != 0 || res.CopiesReleased != 0 || res.Errors != 0 {
			t.Fatalf("result %+v: want both copies refused, none deleted or released", res)
		}
		if p.count(t, "blob_released_copies WHERE object_key = $1 AND sha256 = $2", key(d), d.Bytes()) != 2 {
			t.Fatal("the refused copies are not recorded on both connections")
		}
		if out := logs.String(); strings.Count(out, "key="+key(d)) != 2 || !strings.Contains(out, "AccessDenied") ||
			!strings.Contains(out, "connection=primary") || !strings.Contains(out, "connection=secondary") {
			t.Fatalf("the warnings do not name connection, key and the refusal:\n%s", out)
		}
	})

	t.Run("R-STOR-057 a refused copy beside a deleted one is sent once per run until the store accepts it, and its duty ends then", func(t *testing.T) {
		p := newPG(t)
		m := newMemConns(t, p, 1, func(c *config.Storage) {
			off := false
			for i := range c.Connections {
				c.Connections[i].BatchDelete = &off
			}
		})
		d := commit(t, m.seed, memData(1024, 22))
		deletes := refuse(m.b, key(d))
		res, err := m.collector().Run(ctx, blob.RunOptions{Mode: blob.GCFull})
		if err != nil || res.Deleted != 1 || res.Refused != 1 || deletes() != 1 {
			t.Fatalf("result %+v, %v, %d deletes: want the blob collected with one refused copy", res, err, deletes())
		}
		if _, _, ok := p.state(t, d); ok {
			t.Fatal("the blob row outlived the run's settle")
		}
		if _, ok := m.a.Data(key(d)); ok {
			t.Fatal("the accepted delete did not happen")
		}
		for i := 2; i <= 3; i++ {
			res, err = m.collector().Run(ctx, blob.RunOptions{Mode: blob.GCIncremental})
			if err != nil || res.ReleasedRefused != 1 || deletes() != i {
				t.Fatalf("run %d: result %+v, %v, %d deletes: want the delete sent once more and refused", i, res, err, deletes())
			}
			if p.count(t, "blob_released_copies WHERE connection_id = 'secondary' AND object_key = $1", key(d)) != 1 {
				t.Fatalf("run %d: the duty to delete went", i)
			}
		}
		m.b.SetFault(nil)
		res, err = m.collector().Run(ctx, blob.RunOptions{Mode: blob.GCIncremental})
		if err != nil || res.ReleasedDeleted != 1 {
			t.Fatalf("once the store accepts: %+v, %v", res, err)
		}
		if _, ok := m.b.Data(key(d)); ok || p.count(t, "blob_released_copies") != 0 {
			t.Fatal("the object or its record remains")
		}
		if _, _, ok := p.state(t, d); ok {
			t.Fatal("the delete of the record left a blob row")
		}
	})
}
