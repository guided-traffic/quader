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
				return &blob.StoreError{Op: "DeleteObject", Key: k, Code: "AccessDenied", Status: 403, Kind: blob.KindConfig}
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
