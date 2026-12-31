package all

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/workmem"
)

// late is a memory guard that has room only after a while.
type late time.Duration

func (l late) ChargeWork(ctx context.Context, _ int64) (func(), error) {
	select {
	case <-time.After(time.Duration(l)):
		return func() {}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// R-SIG-013: signatures.check_timeout bounds the check and not its wait for room in the replica's memory: a check that waited longer than
// that still has its whole time, and one that takes longer than its time of its own ends as one that could not run. Unit tier, a clock
// of the test's own, no bytes.
func TestR_SIG_013_AWaitForRoomIsNotTheChecksTime(t *testing.T) {
	check := func(ctx context.Context, own time.Duration) error {
		out, err := run(ctx, scheme.Input{Role: signatures.RolePublisher, Limits: scheme.DefaultLimits()}, 5*time.Second,
			func(ctx context.Context, _ scheme.Input) (scheme.Output, error) {
				if _, err := workmem.Charge(ctx, 1); err != nil {
					return scheme.Output{}, err
				}
				select {
				case <-time.After(own):
				case <-ctx.Done():
					return scheme.Output{}, ctx.Err()
				}
				return scheme.Output{Result: signatures.Result{State: signatures.StateNoKey}}, nil
			})
		if err == nil && out.Result.State != signatures.StateNoKey {
			t.Errorf("the verdict %+v is not the verifier's", out.Result)
		}
		return err
	}
	for name, c := range map[string]struct {
		wait, own time.Duration
		ends      bool
		took      time.Duration
	}{
		"room at once":                     {own: 4 * time.Second, took: 4 * time.Second},
		"a wait past the time":             {wait: 20 * time.Second, own: 4 * time.Second, took: 24 * time.Second},
		"a check past its time":            {own: time.Minute, ends: true, took: 5 * time.Second},
		"a check past its time and a wait": {wait: 20 * time.Second, own: time.Minute, ends: true, took: 25 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				err := check(workmem.With(t.Context(), late(c.wait)), c.own)
				if ended := errors.Is(err, scheme.ErrTransient) && errors.Is(err, context.DeadlineExceeded); ended != c.ends || !ended && err != nil {
					t.Errorf("the check ended with %v, want a check past its time: %v", err, c.ends)
				}
				if took := time.Since(start).Round(100 * time.Millisecond); took != c.took {
					t.Errorf("the check took %s, want %s", took, c.took)
				}
			})
		})
	}
	t.Run("the end of the run ends the wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			if err := check(workmem.With(ctx, late(time.Hour)), 0); !errors.Is(err, scheme.ErrTransient) {
				t.Errorf("the check ended with %v, want one that could not run", err)
			}
		})
	})
}
