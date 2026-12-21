package blob_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_STOR_013_AFileNoLargerThanTheHoldBackIsCheckedBeforeItsFirstByte: the hold-back keeps every byte of such a file back until
// its digest matched, so Open reads and checks it whole before it returns (Q-STOR-232). A copy of its length with other bytes falls
// over to the next copy like a copy of another size, and with every copy damaged the read answers ErrCorrupt before any byte, so the
// client gets blob_unreadable instead of a connection closed before the status line (storage.md Q-STOR-846). The charge on the
// request's memory is given back once.
func TestR_STOR_013_AFileNoLargerThanTheHoldBackIsCheckedBeforeItsFirstByte(t *testing.T) {
	data := content(1024, 7)
	swap := func(m *blobtest.Store, sp *blob.Spooled) {
		k := blob.Key("quader", sp.SHA256)
		b, _ := m.Data(k)
		b = bytes.Clone(b)
		b[len(b)/2] ^= 0xff
		m.Set(k, b, m.Now())
	}

	t.Run("R-STOR-055 a copy of its length with other bytes falls over before the first byte, is marked and counted read_fallover digest", func(t *testing.T) {
		s := newTwoStores(t, 2)
		sp, _ := s.commit(t, data)
		swap(s.one, sp)
		r, err := s.store.Open(context.Background(), sp.SHA256, sp.Size, blob.OpenOptions{})
		if err != nil {
			t.Fatalf("Open: %v, want the second copy", err)
		}
		got, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("read %d bytes: %v", len(got), err)
		}
		if got := s.db.marked(); !slices.Contains(got, "one corrupt download digest") {
			t.Fatalf("marks %v", got)
		}
		if got := s.sink.counted(); !slices.Contains(got, "one read_fallover digest 0") {
			t.Fatalf("counted %v", got)
		}
	})

	t.Run("R-STOR-110 every copy of its length with other bytes: ErrCorrupt from Open, both marked, counted read_unavailable corrupt", func(t *testing.T) {
		s := newTwoStores(t, 2)
		sp, _ := s.commit(t, data)
		swap(s.one, sp)
		swap(s.two, sp)
		if r, err := s.store.Open(context.Background(), sp.SHA256, sp.Size, blob.OpenOptions{}); !errors.Is(err, blob.ErrCorrupt) || r != nil {
			t.Fatalf("Open: %v", err)
		}
		if got := s.db.marked(); !slices.Contains(got, "one corrupt download digest") || !slices.Contains(got, "two corrupt download digest") {
			t.Fatalf("marks %v", got)
		}
		if got := s.sink.counted(); !slices.Contains(got, "two read_unavailable corrupt 1024") {
			t.Fatalf("counted %v", got)
		}
	})

	t.Run("R-ARCH-005 the memory of a checked read is charged until its reader is closed, and a refused one gives it back once", func(t *testing.T) {
		open := 0
		f := newFixture(t, func(c *config.Storage) { c.Download.HoldBack = 64 << 10 }, blob.WithMemory(func(context.Context, int64) func() {
			open++
			return func() { open-- }
		}))
		sp := f.ingest(t, data)
		if _, err := f.store.Commit(context.Background(), sp, noLink); err != nil {
			t.Fatal(err)
		}
		r, err := f.store.Open(context.Background(), sp.SHA256, sp.Size, blob.OpenOptions{})
		if err != nil || open != 1 {
			t.Fatalf("Open: %v, %d charged", err, open)
		}
		_ = r.Close()
		if open != 0 {
			t.Fatalf("%d charged after Close", open)
		}
		swap(f.mem, sp)
		if _, err := f.store.Open(context.Background(), sp.SHA256, sp.Size, blob.OpenOptions{}); !errors.Is(err, blob.ErrCorrupt) || open != 0 {
			t.Fatalf("Open: %v, %d charged", err, open)
		}
	})

	t.Run("R-STOR-082 a small file whose encrypted copy fails its segment falls over to the plain copy before its first byte", func(t *testing.T) {
		f := newSealedFixture(t, func(c *config.Storage) { c.Replication.MinCopies = 2 }, nil)
		sp := f.commit(t, data)
		name := f.name(t, sp.SHA256)
		stored, _ := f.archive.Data(name)
		md := f.archive.MetadataOf(name)
		b := bytes.Clone(stored)
		b[len(b)/2] ^= 1
		f.archive.Set(name, b, f.archive.Now())
		f.archive.SetMetadata(name, md)
		r, err := f.store.Open(context.Background(), sp.SHA256, sp.Size, blob.OpenOptions{})
		if err != nil {
			t.Fatalf("Open: %v, want the plain copy", err)
		}
		got, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("read %d bytes: %v", len(got), err)
		}
		if cp, _ := f.db.copyOf(sp.SHA256, "archive"); cp.State != blob.CopyCorrupt {
			t.Fatalf("the encrypted copy is %s", cp.State)
		}
		if n := counter(t, f.metrics, "quader_storage_reads_fallen_over_total", map[string]string{"connection": "archive", "reason": "record"}); n != 1 {
			t.Fatalf("fall-overs %v", n)
		}
	})
}
