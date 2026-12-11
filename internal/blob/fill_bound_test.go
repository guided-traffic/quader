package blob_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// unread is a body that counts its reads: a refusal at admission reads none.
type unread struct {
	r     io.Reader
	reads int
}

func (u *unread) Read(p []byte) (int, error) { u.reads++; return u.r.Read(p) }

// TestR_STOR_114_AFillIsBoundedByItsRemotesLimitAndTheSpool: storage.upload.max_size bounds an upload and not a remote's fill,
// which its own limit and the spool bound; a body the whole spool can never hold is refused at once and for good, naming the size,
// the budget and the chart's value, never with the 503 of a spool that is full for now. A size is a declared length: no body is
// larger than 72 KiB.
func TestR_STOR_114_AFillIsBoundedByItsRemotesLimitAndTheSpool(t *testing.T) {
	const budget = 64 << 10
	plenty := blob.WithFreeBytes(func(string) (uint64, error) { return 1 << 50, nil })
	f := newFixture(t, func(c *config.Storage) {
		c.Upload.MaxSize = 1 << 10
		c.Spool.MaxBytes = budget
		c.Spool.MemoryThreshold = 1 << 10
	},
		blob.WithSpoolOptions(plenty, blob.WithBudgetSetting("packages.spool.sizeLimit")))
	ctx := context.Background()
	body := content(8<<10, 3)

	t.Run("a fill above upload.max_size and within its remote's limit is admitted", func(t *testing.T) {
		sp, err := f.store.Ingest(ctx, bytes.NewReader(body), blob.IngestOptions{ContentLength: int64(len(body)), MaxSize: 16 << 10, Fill: true})
		if err != nil {
			t.Fatalf("a fill of 8 KiB on an upload limit of 1 KiB: %v", err)
		}
		_ = sp.Close()
	})
	t.Run("a fill above its remote's limit is refused 413", func(t *testing.T) {
		_, err := f.store.Ingest(ctx, bytes.NewReader(body), blob.IngestOptions{ContentLength: int64(len(body)), MaxSize: 4 << 10, Fill: true})
		if !errors.Is(err, blob.ErrTooLarge) || errors.Is(err, blob.ErrBeyondSpool) || errs.KindOf(err) != errs.TooLarge {
			t.Fatalf("a fill of 8 KiB on a remote's limit of 4 KiB: %v", err)
		}
	})
	t.Run("an upload stays bounded by upload.max_size", func(t *testing.T) {
		_, err := f.store.Ingest(ctx, bytes.NewReader(body), blob.IngestOptions{ContentLength: int64(len(body)), MaxSize: 16 << 10})
		if !errors.Is(err, blob.ErrTooLarge) || errors.Is(err, blob.ErrBeyondSpool) || !strings.Contains(err.Error(), "1024 bytes") {
			t.Fatalf("an upload of 8 KiB on an upload limit of 1 KiB: %v", err)
		}
	})
	t.Run("a fill that declares more than the whole budget is refused before its first byte", func(t *testing.T) {
		for _, declared := range []int64{128 << 10, 50_000_000_000} {
			r := &unread{r: bytes.NewReader(body)}
			_, err := f.store.Ingest(ctx, r, blob.IngestOptions{ContentLength: declared, Fill: true})
			var be *blob.BeyondSpoolError
			if !errors.Is(err, blob.ErrBeyondSpool) || errors.Is(err, blob.ErrSpoolFull) || !errors.As(err, &be) || errs.KindOf(err) != errs.TooLarge {
				t.Fatalf("a fill declaring %d bytes on a budget of %d: %v", declared, budget, err)
			}
			if be.Size != declared || be.Budget != budget || r.reads != 0 {
				t.Fatalf("refusal %+v after %d reads, want the declared %d and the budget %d before any read", be, r.reads, declared, budget)
			}
			ee, _ := errs.As(err)
			if ee.RetryAfter != 0 || !strings.Contains(ee.Detail, "packages.spool.sizeLimit") || !strings.Contains(ee.Detail, "65536") {
				t.Fatalf("the refusal is retryable or names neither the budget nor the chart's value: %+v", ee)
			}
		}
		if f.store.Spool().Reserved() != 0 {
			t.Fatalf("a refused fill holds %d bytes of the budget", f.store.Spool().Reserved())
		}
	})
	t.Run("a fill of unknown length is refused as it crosses the whole budget", func(t *testing.T) {
		_, err := f.store.Ingest(ctx, bytes.NewReader(content(budget+8<<10, 5)), blob.IngestOptions{ContentLength: -1, Fill: true})
		var be *blob.BeyondSpoolError
		if !errors.As(err, &be) || be.Size != -1 || errors.Is(err, blob.ErrSpoolFull) {
			t.Fatalf("a chunked fill of 72 KiB on a budget of 64 KiB: %v", err)
		}
		if n := f.store.Spool().Reserved(); n != 0 || len(spoolFiles(t, f.dir)) != 0 {
			t.Fatalf("the refused fill left %d bytes reserved and the files %v", n, spoolFiles(t, f.dir))
		}
	})
	t.Run("a body that fits the budget but not its free part stays 503", func(t *testing.T) {
		held, err := f.store.Ingest(ctx, bytes.NewReader(content(40<<10, 7)), blob.IngestOptions{ContentLength: -1, Fill: true})
		if err != nil {
			t.Fatal(err)
		}
		defer held.Close()
		_, err = f.store.Ingest(ctx, bytes.NewReader(content(40<<10, 9)), blob.IngestOptions{ContentLength: 40 << 10, Fill: true})
		if !errors.Is(err, blob.ErrSpoolFull) || errors.Is(err, blob.ErrBeyondSpool) {
			t.Fatalf("a fill of 40 KiB beside one of 40 KiB on a budget of 64 KiB: %v", err)
		}
	})
}

// TestR_STOR_114_AFillOfFiftyGigabytesIsAdmittedOnASpoolThatHoldsIt: on a budget that holds it, a fill that declares 50 GB passes the
// admission of a store whose upload limit is the default 10 GiB; the body ends after 4 KiB, so the spool refuses the length, not the
// size, and returns the budget.
func TestR_STOR_114_AFillOfFiftyGigabytesIsAdmittedOnASpoolThatHoldsIt(t *testing.T) {
	plenty := blob.WithFreeBytes(func(string) (uint64, error) { return 1 << 50, nil })
	f := newFixture(t, func(c *config.Storage) { c.Spool.MaxBytes = 64 << 30 }, blob.WithSpoolOptions(plenty))
	_, err := f.store.Ingest(context.Background(), bytes.NewReader(content(4<<10, 1)), blob.IngestOptions{ContentLength: 50_000_000_000, Fill: true})
	if !errors.Is(err, blob.ErrLengthMismatch) {
		t.Fatalf("a fill declaring 50 GB with 4 KiB of body: %v, want the length refused after the admission", err)
	}
	if n := f.store.Spool().Reserved(); n != 0 {
		t.Fatalf("%d bytes stay reserved", n)
	}
	_, err = f.store.Ingest(context.Background(), bytes.NewReader(content(4<<10, 1)), blob.IngestOptions{ContentLength: 50_000_000_000})
	if !errors.Is(err, blob.ErrTooLarge) {
		t.Fatalf("an upload declaring 50 GB: %v, want 413 by upload.max_size", err)
	}
}

func spoolFiles(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}
