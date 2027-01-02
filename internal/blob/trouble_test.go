package blob_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/blobtest"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_036_TheTroubleOfAFailure: what of an error is the store's state is read from the whole of it, as a Guard and the commit leave it
// and wherever a join or a wrapper put it: full, its circuit open (the failure that opened it and a probe that failed included), a call
// that failed. A rejected credential, a missing bucket, a project's quota, the spool's refusals and the same code without the store's
// error are none. Unit tier, no data.
func TestR_STOR_036_TheTroubleOfAFailure(t *testing.T) {
	se := func(kind object.ErrorKind, code string) error {
		return &object.StoreError{Op: "put", Code: code, Kind: kind, Connection: "default"}
	}
	full, failed, denied := se(object.KindFull, "XMinioStorageFull"), se(object.KindTransient, "SlowDown"), se(object.KindConfig, "AccessDenied")
	// guarded is what a Guard returns while the store answers with err: after n calls, and after its open duration once more.
	guarded := func(err error, calls int, probe bool) error {
		now, mem := time.Now(), blobtest.New()
		g := blob.NewGuard(mem, config.StorageS3Breaker{FailureThreshold: 2, OpenDuration: 10 * time.Second}, blob.WithGuardClock(func() time.Time { return now }))
		mem.SetFault(func(string, string) error { return err })
		var last error
		for range calls {
			_, last = g.Head(context.Background(), "k")
		}
		if probe {
			now = now.Add(11 * time.Second)
			_, last = g.Head(context.Background(), "k")
		}
		return last
	}
	for _, c := range []struct {
		name string
		err  error
		want blob.Trouble
	}{
		{"no error", nil, blob.NoTrouble},
		{"a full store", guarded(full, 1, false), blob.TroubleFull},
		{"a full store as a commit answers it", blob.MapStoreErr(full), blob.TroubleFull},
		{"a failed call", guarded(failed, 1, false), blob.TroubleCallFailed},
		{"the failure that opens the circuit", guarded(failed, 2, false), blob.TroubleCircuitOpen},
		{"a call while it is open", blob.MapStoreErr(guarded(failed, 3, false)), blob.TroubleCircuitOpen},
		{"a probe that failed", blob.MapStoreErr(guarded(failed, 2, true)), blob.TroubleCircuitOpen},
		{"behind another store's answer and two wrappers", fmt.Errorf("the index: %w", errors.Join(denied, errs.Wrap(blob.MapStoreErr(full), "op"))), blob.TroubleFull},
		{"two troubles at once", errors.Join(failed, full, object.ErrCircuitOpen), blob.TroubleFull},
		{"a denied access", blob.MapStoreErr(denied), blob.NoTrouble},
		{"a missing bucket", se(object.KindConfig, "NoSuchBucket"), blob.NoTrouble},
		{"a rejected credential that opens the circuit", guarded(se(object.KindConfig, "InvalidAccessKeyId"), 2, false), blob.NoTrouble},
		{"another answer", se(object.KindOther, "InvalidRange"), blob.NoTrouble},
		{"an object that is not there", object.ErrNotFound, blob.NoTrouble},
		{"a project's quota", errs.E(errs.InsufficientStorage, errs.CodeQuotaExceeded, "the project"), blob.NoTrouble},
		{"a full spool", blob.ErrSpoolFull, blob.NoTrouble},
		{"a body beyond the spool", blob.ErrBeyondSpool, blob.NoTrouble},
		{"the code alone", errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "no store"), blob.NoTrouble},
		{"the caller's deadline", context.DeadlineExceeded, blob.NoTrouble},
	} {
		if got := blob.TroubleOf(c.err); got != c.want {
			t.Errorf("%s: %d, want %d: %v", c.name, got, c.want, c.err)
		}
	}
}
