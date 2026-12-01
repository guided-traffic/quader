package virtual_test

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/virtual"
)

func wantInternal(t *testing.T, err error) {
	t.Helper()
	if e, ok := errs.As(err); !ok || e.Kind != errs.Internal || e.Code != errs.CodeInternal {
		t.Fatalf("err = %v, want the internal error a handler's panic answers", err)
	}
}

// R-ARCH-028: the member slots of a merge and the probes of the shadowing check run on goroutines of their own, outside the recovery
// of the format route. A panic there, the format's code of a remote member included, is the request's internal error (500), never the
// end of the replica. Unit tier, milliseconds, no data: a remote member whose read panics.
func TestR_ARCH_028_APanicInAVirtualRepositorysFanOutIsTheRequestsFailure(t *testing.T) {
	t.Run("R-ARCH-028 a panic in a member slot of a merge fails the merge with the internal error", func(t *testing.T) {
		w := newWorld(t)
		w.rows.Publish(idLocal, "lodash", "1.0.0")
		upstream(w, "lodash", time.Hour, "4.17.21")
		w.remote.OnMetadata = func(virtual.RemoteCall) { panic("a format's code panicked on an upstream's document") }
		_, err := w.metadata(alice, "lodash")
		wantInternal(t, err)
	})
	t.Run("R-ARCH-028 a panic in a probe of the shadowing check fails the check with the internal error", func(t *testing.T) {
		w := shadowWorld(t)
		w.remote.OnProbe = func(virtual.RemoteCall) { panic("a format's code panicked on an upstream's document") }
		_, err := w.shadow(ciBot, "react")
		wantInternal(t, err)
	})
}
