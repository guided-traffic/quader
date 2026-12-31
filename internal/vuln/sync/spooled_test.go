package sync

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_VULN_004_TheArchiveIsBoundedByItsOwnSizeLimit: the blob store that is the sync's spool takes uploads of 1 KiB, and an archive of up
// to max_archive_size, 2 KiB.
func TestR_VULN_004_TheArchiveIsBoundedByItsOwnSizeLimit(t *testing.T) {
	const n = 1 << 10
	prefix := "quader"
	conn := config.StorageConnection{ID: "primary", Bucket: "a", Prefix: &prefix}.WithDefaults()
	conns, err := blob.NewConnections(blob.NewConnection(conn, blobtest.New()))
	if err != nil {
		t.Fatal(err)
	}
	var storage config.Storage
	storage.Connections = []config.StorageConnection{conn}
	storage.Upload.MaxSize = n
	storage.Spool = config.StorageSpool{Dir: t.TempDir(), MaxBytes: 8 * n, WarnPercent: 100}
	store, err := blob.New(storage, conns, stubDB{})
	if err != nil {
		t.Fatal(err)
	}
	var cfg config.Vulnerabilities
	cfg.Sources.OSV.MaxArchiveSize = 2 * n
	s := &Service{o: Options{Spool: store, Config: cfg}, log: slog.New(slog.DiscardHandler)}

	for _, announced := range []int64{n + 1, -1} {
		ar, err := s.spooled(context.Background(), bytes.NewReader(make([]byte, n+1)), announced)
		if err != nil {
			t.Fatalf("an archive above the bound of an upload, announced as %d bytes: %v", announced, err)
		}
		_ = ar.sp.Close()
	}
	var f *failure
	if _, err := s.spooled(context.Background(), bytes.NewReader(make([]byte, 2*n+1)), 2*n+1); !errors.As(err, &f) || f.code != errs.CodeArchiveTooLarge {
		t.Fatalf("an archive above its own bound: %v", err)
	}
}
