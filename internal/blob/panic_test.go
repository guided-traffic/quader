package blob_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobcrypt"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
)

// R-ARCH-028, R-STOR-053: a panic in the write of an upload to a connection is the upload's internal error, for which no other connection
// is asked, whether the object goes up in one request or in parts; the next upload has its slots again. Unit tier, under 0.1 s, objects of
// 1 KiB.
func TestR_ARCH_028_APanicInAWriteIsTheUploadsInternalError(t *testing.T) {
	for op, mutate := range map[string]func(*config.Storage){
		"put": nil,
		"upload_part": func(c *config.Storage) {
			c.ObjectStore.Multipart.Threshold, c.ObjectStore.Multipart.PartSize, c.ObjectStore.Multipart.Concurrency = 256, 256, 1
			c.Spool.MemoryThreshold = 0
		},
	} {
		t.Run(op, func(t *testing.T) {
			x := newTwo(t, mutate)
			x.a.SetFault(panicOn(op, ""))
			d, err := x.upload(t, content(1024, 1))
			if e, ok := errs.As(err); !ok || e.Kind != errs.Internal {
				t.Fatalf("err = %v, want the internal error", err)
			}
			if n := x.b.Count("put") + x.b.Count("create_multipart"); n != 0 || x.db.status(d) != "" {
				t.Fatalf("the other connection was asked %d times, the blob reads %q", n, x.db.status(d))
			}
			x.a.SetFault(nil)
			if _, err := x.upload(t, content(1024, 2)); err != nil {
				t.Fatalf("the next upload: %v", err)
			}
		})
	}
}

// R-ARCH-028, R-STOR-006: a panic while a part of a multipart upload is prepared, or while the upload is completed, gives the part's slot
// back and aborts the upload as an error does, and the next upload goes through. Unit tier, under 0.1 s, objects of 1 KiB.
func TestR_ARCH_028_APanicOutsideAPartsRequestLeavesNoSlotAndNoUpload(t *testing.T) {
	for name, defect := range map[string]func(*two, *blob.Spooled){
		"a part is prepared":      func(_ *two, sp *blob.Spooled) { blob.CutSpool(sp, 300) },
		"the upload is completed": func(x *two, _ *blob.Spooled) { x.a.SetFault(panicOn("complete_multipart", "")) },
	} {
		t.Run(name, func(t *testing.T) {
			x := newTwo(t, func(c *config.Storage) {
				c.ObjectStore.Multipart.Threshold, c.ObjectStore.Multipart.PartSize, c.ObjectStore.Multipart.MaxConcurrentParts = 256, 256, 1
			})
			data := content(1024, 1)
			sp, err := x.store.Ingest(t.Context(), bytes.NewReader(data), blob.IngestOptions{ContentLength: int64(len(data))})
			if err != nil {
				t.Fatal(err)
			}
			defer sp.Close()
			defect(x, sp)
			_, err = x.store.Commit(t.Context(), sp, noLink)
			if e, ok := errs.As(err); !ok || e.Kind != errs.Internal {
				t.Errorf("err = %v, want the internal error", err)
			}
			if n := x.b.Count("put") + x.b.Count("create_multipart"); n != 0 {
				t.Errorf("the other connection was asked %d times", n)
			}
			if created, aborted := x.a.Count("create_multipart"), x.a.Count("abort_multipart"); created != 1 || aborted != 1 {
				t.Errorf("%d uploads begun and %d aborted, want 1 and 1", created, aborted)
			}
			x.a.SetFault(nil)
			if slots, taken := blob.PartSlots(x.store); slots != 1 || taken != 0 {
				t.Fatalf("%d of %d slots taken after the upload ended: the next upload would wait for good", taken, slots)
			}
			if _, err := x.upload(t, content(1024, 2)); err != nil {
				t.Fatalf("the next upload: %v", err)
			}
		})
	}
}

// R-ARCH-028, R-STOR-081: a panic while a session's staging object is streamed into its content object aborts the upload it was writing.
// Unit tier, milliseconds, no data: the first read of the staging object panics.
func TestR_ARCH_028_APanicInTheStreamOfAStagingObjectAbortsItsUpload(t *testing.T) {
	f := newSealedFixture(t, nil, nil)
	key, err := blobcrypt.NewKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f.archive.SetFault(panicOn("get", ""))
	sp := blob.StagedSealed("archive", blob.Digests{Size: 16, SHA256: blob.Digest{1}}, "quader/_uploads/s/data", key, nil)
	err = panics.Try(nil, "the commit", func() error { _, err := f.store.Commit(t.Context(), sp, noLink); return err })
	if created, aborted := f.archive.Count("create_multipart"), f.archive.Count("abort_multipart"); err == nil || created != 1 || aborted != 1 {
		t.Fatalf("err = %v, %d uploads begun and %d aborted; want an error, 1 and 1", err, created, aborted)
	}
}

// R-ARCH-028, R-STOR-033: a panic in the probe of an open circuit ends the probe: the next call is the probe again, and its answer closes
// the circuit. Unit tier, microseconds.
func TestR_ARCH_028_APanicInTheProbeOfACircuitEndsTheProbe(t *testing.T) {
	now, mem := time.Now(), blobtest.New()
	g := blob.NewGuard(mem, config.StorageS3Breaker{FailureThreshold: 1, OpenDuration: time.Minute}, blob.WithGuardClock(func() time.Time { return now }))
	head := func() error { _, err := g.Head(t.Context(), "k"); return err }
	mem.SetFault(func(op, _ string) error { return &object.StoreError{Op: op, Status: 503, Kind: object.KindTransient} })
	if err := head(); !object.IsTransient(err) || !g.Open() {
		t.Fatalf("err = %v, open %v; want the circuit open", err, g.Open())
	}
	now = now.Add(2 * time.Minute)
	mem.SetFault(panicOn("head", ""))
	var p *panics.Error
	if err := panics.Try(nil, "the probe", head); !errors.As(err, &p) {
		t.Fatalf("err = %v, want the panic to go on to the caller", err)
	}
	if !g.Open() {
		t.Fatal("a probe that panicked closed the circuit")
	}
	mem.SetFault(nil)
	if err := head(); !errors.Is(err, object.ErrNotFound) || g.Open() {
		t.Fatalf("the next call: %v, open %v; want the store's answer and the circuit closed", err, g.Open())
	}
}

// R-ARCH-028, R-STOR-081: a panic in the verification of a staging object is its verdict, and the write into the stream ends with it. Unit
// tier, microseconds.
func TestR_ARCH_028_APanicInTheVerificationOfAStagingObjectIsItsVerdict(t *testing.T) {
	wrote, verdict := blob.VerifyStream([]byte("part"), func(io.Reader) error { panic("a defect of the verification") })
	var p *panics.Error
	if !errors.As(wrote, &p) || !errors.As(verdict, &p) {
		t.Fatalf("the write ended with %v, the verdict is %v; want the contained panic of both", wrote, verdict)
	}
}

// R-ARCH-028, R-STOR-060: a panic in a connection's start check is that check's error: it ends the start, and a draining connection's
// changes nothing. Unit tier, under 0.1 s.
func TestR_ARCH_028_APanicInAStartCheckIsItsError(t *testing.T) {
	p := "quader"
	bad := blobtest.New()
	bad.SetFault(panicOn("get", ""))
	for _, drain := range []bool{false, true} {
		conns, err := blob.NewConnections(
			blob.NewConnection(config.StorageConnection{ID: "one", Bucket: "a", Prefix: &p}.WithDefaults(), blobtest.New()),
			blob.NewConnection(config.StorageConnection{ID: "two", Bucket: "b", Prefix: &p, Drain: drain}.WithDefaults(), bad))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		err = blob.AwaitConnections(ctx, conns, blob.StartCheckOptions{Installation: "0b7c3f5e-0000-4000-8000-000000000001", Replica: "unit"})
		cancel()
		if drain && err != nil || !drain && (err == nil || !strings.Contains(err.Error(), "connection two")) {
			t.Errorf("draining %v: err = %v", drain, err)
		}
	}
}
