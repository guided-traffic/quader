package app

import (
	"context"
	"log/slog"
	"math"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/observability/health"
	"github.com/guided-traffic/quader/internal/workmem"
)

// R-ARCH-005 step 4 (Q-ARCH-179560): what a job reads is charged to the memory guard of its process, one with client endpoints and one
// without, and the end of the run gives back what its reader did not. A worker without a known limit says that nothing bounds its jobs.
// Unit tier, milliseconds; a charge is a number.
func TestR_ARCH_005_AJobsRunChargesItsReading(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(before) })
	tracer, err := observability.Tracing(config.Tracing{})
	if err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	start := func(role string, limit config.ByteSize) *App {
		debug.SetMemoryLimit(math.MaxInt64)
		log.Reset()
		a := &App{cfg: &config.Config{}, log: slog.New(slog.NewTextHandler(&log, nil))}
		a.id.Role, a.cfg.Runtime = role, config.Runtime{MemoryLimitRatio: 0.85, MemoryLimitBytes: limit}
		a.tele = &telemetry{metrics: observability.NewMetrics(role)}
		a.health = health.New(config.Health{})
		if role == config.RoleAll {
			a.eps = []*endpointRuntime{{}}
		}
		ctx, stop := context.WithCancel(t.Context())
		a.memGuard = a.startMemoryGuard(ctx)
		stop()
		a.bg.Wait() // the sampling ends before the log is read
		return a
	}
	for _, role := range []string{config.RoleWorker, config.RoleAll} {
		a := start(role, 1<<30)
		if a.memGuard == nil {
			t.Fatalf("%s: no memory guard", role)
		}
		err := jobRunWrap(tracer, a.memGuard)(t.Context(), jobs.Job{Kind: "test"}, func(ctx context.Context) error {
			if _, err := workmem.Charge(ctx, 1<<20); err != nil {
				return err
			}
			if a.memGuard.InUse() == 0 {
				t.Errorf("%s: the guard does not count what a job charges", role)
			}
			return nil
		})
		if err != nil || a.memGuard.InUse() != 0 {
			t.Errorf("%s: the run ended with %v and left %d slots charged", role, err, a.memGuard.InUse())
		}
	}
	if a := start(config.RoleWorker, 0); a.memGuard != nil || !strings.Contains(log.String(), "no memory limit is known") {
		t.Errorf("a worker without a known limit: guard %v, log %s", a.memGuard, log.String())
	}
}
