package authz

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// panickingEpochs is a source whose read of the epochs panics.
type panickingEpochs struct{ Source }

func (panickingEpochs) Epochs(context.Context) (Label, error) {
	panic("the read of the epochs panicked")
}

// R-ARCH-028: the shared read of the epochs runs on a goroutine of its own, outside the recovery of the request. A panic there is the
// internal error of every caller waiting for it, and the next read starts afresh; the replica runs on. Unit tier, milliseconds, no data.
func TestR_ARCH_028_APanickingEpochReadIsItsCallersInternalError(t *testing.T) {
	r := newEpochReader(panickingEpochs{}, 0, time.Second)
	for range 2 { // the second read finds no read in flight: the first one released it
		_, err := r.read(t.Context(), time.Now())
		if e, ok := errs.As(err); !ok || e.Kind != errs.Internal || e.Code != errs.CodeInternal {
			t.Fatalf("err = %v, want the internal error a handler's panic answers", err)
		}
	}
}
