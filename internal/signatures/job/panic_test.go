package job

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/store"
)

// R-ARCH-028, R-SIG-011: a panic in one signature's check is a check that could not run: it spends an attempt and is due again after the
// back-off, failed at the bound, and the loop goes on with the other signatures. A deferral that panics as well is the run's error. Unit
// tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInACheckIsThatSignaturesFailure(t *testing.T) {
	panics := func(f *fakeStore) *work {
		last := due(3, 1, t0)
		last.Signature.Attempts = 2
		f.queue = []store.Check{due(1, 1, t0), due(2, 1, t0), last}
		j := newJob(t, f, Options{Concurrency: 1, MaxAttempts: 3})
		j.check = func(_ context.Context, in scheme.Input, _ time.Duration) (scheme.Output, error) {
			if in.ID != 2 {
				panic("a defect of the check")
			}
			return scheme.Output{Result: signatures.Result{State: signatures.StateUnsupported, Role: in.Role}}, nil
		}
		return &work{j: j, sc: buildScopes(store.TrustMaterial{}, scheme.Limits{}, j.o.Log)}
	}
	t.Run("the signature spends an attempt, the others are checked", func(t *testing.T) {
		f := newFake()
		n, more, err := panics(f).loop(t.Context(), time.Time{})
		if err != nil || more || n != 3 || len(f.results) != 1 {
			t.Fatalf("loop: %d, %v, %v, results %v; want three checks worked off and one verdict", n, more, err, f.results)
		}
		want := []store.Deferral{
			{ID: 1, Spend: 1, NotBefore: t0.Add(time.Minute), Due: true, State: signatures.StatePending},
			{ID: 3, Spend: 1, State: signatures.StateFailed},
		}
		if !slices.Equal(f.defers, want) {
			t.Fatalf("deferred %+v, want %+v", f.defers, want)
		}
	})
	t.Run("a deferral that panics as well is the run's error", func(t *testing.T) {
		f := newFake()
		w := panics(f)
		w.j.o.Store = panickingDefer{f}
		if _, _, err := w.loop(t.Context(), time.Time{}); err == nil || !strings.Contains(err.Error(), "panic in ") {
			t.Fatalf("err = %v, want the contained panic of the deferral", err)
		}
	})
}

// panickingDefer panics where a check that could not run is put off.
type panickingDefer struct{ *fakeStore }

func (panickingDefer) Defer(context.Context, meta.Tx, store.Deferral) (bool, error) {
	panic("a defect of the deferral")
}
