package indexjob_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/jobs"
)

// declaredByTheTest is a kind declared as a format declares its index job.
var declaredByTheTest = indexjob.DeclareKind("indexjob-test")

// TestR_ARCH_016_AnIndexJobWaitsForTheStore: an index job waits for a full store and for one that is down without a bound, and for one whose
// calls fail while its circuit is closed for an hour; the units and the job name the same reasons, before a deadline the failed call holds.
// A run over several units ends with its first failure, or with the one the store is most surely at fault for. Unit tier, no data.
func TestR_ARCH_016_AnIndexJobWaitsForTheStore(t *testing.T) {
	full := &object.StoreError{Op: "put", Kind: object.KindFull}
	failed := &object.StoreError{Op: "put", Kind: object.KindTransient, Err: context.DeadlineExceeded}
	denied := &object.StoreError{Op: "put", Kind: object.KindConfig, Code: "AccessDenied"}
	for _, c := range []struct {
		name   string
		err    error
		want   jobs.Wait
		reason string
	}{
		{"full", full, jobs.Wait{Reason: "store_full"}, "store_full"},
		{"circuit open", object.ErrCircuitOpen, jobs.Wait{Reason: "store_unavailable"}, "store_unavailable"},
		{"failed call", failed, jobs.Wait{Reason: "store_unavailable", AtMost: time.Hour}, "store_unavailable"},
		{"denied", denied, jobs.Wait{}, "build_error"},
		{"cancelled", context.Canceled, jobs.Wait{}, "interrupted"},
	} {
		if got := declaredByTheTest.Spec().Waits(c.err); got != c.want || indexjob.Reason(c.err) != c.reason {
			t.Errorf("%s: waits %+v with the reason %s, want %+v and %s", c.name, got, indexjob.Reason(c.err), c.want, c.reason)
		}
	}
	own, second := errors.New("a file does not read"), errors.New("another does not read")
	for _, c := range []struct {
		name      string
		kept, err error
		want      error
	}{
		{"no failure", nil, nil, nil},
		{"the first", nil, own, own},
		{"a unit that was built after it", own, nil, own},
		{"two of its own", own, second, own},
		{"the store after its own", own, failed, failed},
		{"a full store after a failed call", failed, full, full},
		{"its own after the store", full, own, full},
	} {
		if got := indexjob.FirstFailure(c.kept, c.err); got != c.want { //nolint:errorlint // the same error is asked for
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
