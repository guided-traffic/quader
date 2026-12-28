package app

import (
	"context"
	"io"
	"log/slog"
	"net/netip"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/limits/usage"
	"github.com/guided-traffic/quader/internal/qname"
)

// modeGauge reads quader_limits_mode from reg; -1 when the family is not there.
func modeGauge(t *testing.T, reg *prometheus.Registry) float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() == "quader_limits_mode" && len(f.GetMetric()) == 1 {
			return f.GetMetric()[0].GetGauge().GetValue()
		}
	}
	return -1
}

// TestR_LIM_030_TheFirstIndexSetsTheModeGauge: quader_limits_mode shows the mode of the index the replica installed from its
// first load on, not from the first reload a minute later, and the reload loop reads nothing the wiring still writes (the hook
// was set after the index had started, so a change arriving during the wiring raced with it). The loop is kicked while the test
// reads; run with -race. Milliseconds, no data, no database: the snapshot is a function.
func TestR_LIM_030_TheFirstIndexSetsTheModeGauge(t *testing.T) {
	reg := prometheus.NewRegistry()
	snapshot := func(context.Context) (limits.Snapshot, error) {
		return limits.Snapshot{Settings: limits.Settings{Mode: limits.ModeEnforce}}, nil
	}
	idx := newLimitsIndex(snapshot, slog.New(slog.NewTextHandler(io.Discard, nil)), reg, limits.NewMetrics(reg))
	idx.register(nil)
	if err := idx.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = idx.Stop(context.Background()) })
	if got := modeGauge(t, reg); got != 1 {
		t.Fatalf("quader_limits_mode after the first load = %v, want 1 (enforce)", got)
	}
	// A change arrives while the replica is still being wired: the loop installs again.
	deadline := time.Now().Add(50 * time.Millisecond)
	for time.Now().Before(deadline) {
		idx.reload()
		if got := modeGauge(t, reg); got != 1 {
			t.Fatalf("quader_limits_mode after a reload = %v, want 1", got)
		}
	}
}

// TestR_AUTH_038_TheRevocationByValueSpendsABudgetOfItsOwn: the management API's revocation by value takes auth.token_revocations,
// so a budget it has used up leaves the sign-in's auth.flow_starts of the same address untouched.
func TestR_AUTH_038_TheRevocationByValueSpendsABudgetOfItsOwn(t *testing.T) {
	ls, err := kv.NewLimiterSet(kv.LimiterOptions{Registry: prometheus.NewRegistry(), LiveReplicas: func() int { return 1 }})
	if err != nil {
		t.Fatal(err)
	}
	lim := limitsArea{
		flowStarts:       ls.NewLimiter("auth.flow_starts", kv.ScopeCluster, 1.0/60, 1),
		tokenRevocations: ls.NewLimiter("auth.token_revocations", kv.ScopeCluster, 1.0/60, 1),
	}
	a := &App{cfg: &config.Config{}, parts: &wiring{}}
	a.parts.put(reflect.ValueOf(lim))
	svc := a.authServices()
	if svc.TokenRevocations == nil {
		t.Fatal("the revocation by value has no limiter")
	}
	ctx, bucket := t.Context(), "addr:203.0.113.7"
	if ok, _ := svc.TokenRevocations.Allow(ctx, bucket); !ok {
		t.Fatal("the first revocation was refused")
	}
	if ok, _ := svc.TokenRevocations.Allow(ctx, bucket); ok {
		t.Fatal("the revocation budget of one was not used up")
	}
	if ok, _ := (takeLimiter{lim.flowStarts}).Allow(ctx, bucket); !ok {
		t.Fatal("a used-up revocation budget refused the sign-in of the same address")
	}
}

// usageChan is a usage sink that hands on what a round of the charge buffer records.
type usageChan chan limits.UsageDelta

func (c usageChan) Add(d limits.UsageDelta) { c <- d }

// R-LIM-017, R-LIM-028, R-ARCH-024: the first act of a shutdown ends the start-up context while the replica still serves, so both loops
// of the download limits run on until their stop: a charge goes out with the next round and its usage with the next interval. Unit, on
// the test's own clock, one charge in memory.
func TestR_LIM_017_R_LIM_028_ADrainingReplicaKeepsFlushingItsLimits(t *testing.T) {
	// startUp starts c with a start-up context and ends that context, as Shutdown does before it drains.
	startUp := func(t *testing.T, c Component) {
		ctx, cancel := context.WithCancel(t.Context())
		if err := c.Start(ctx); err != nil {
			t.Fatal(err)
		}
		cancel()
		synctest.Wait()
	}
	stop := func(t *testing.T, c Component) {
		if err := c.Stop(t.Context()); err != nil {
			t.Error(err)
		}
	}
	t.Run("the charge buffer", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sent := make(usageChan, 4)
			c := engineComponent{limits.NewEngine(limits.Options{Store: kv.NewMemoryLimits(), Usage: sent})}
			startUp(t, c)
			c.e.FailedCredential(limits.Caller{Client: netip.MustParseAddr("203.0.113.7")}, qname.Repo{Project: "web", Key: "npm-local"})
			select {
			case d := <-sent:
				if d.Requests != 1 || d.Refused != 1 {
					t.Errorf("the round recorded %+v, want the one refused request", d)
				}
			case <-time.After(5 * time.Second):
				t.Error("no round ran between the end of the start-up context and the stop")
			}
			stop(t, c)
		})
	})
	t.Run("the usage buffer", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			run := &slowCommits{entered: make(chan struct{}, 4), release: make(chan struct{})}
			close(run.release)
			c := usageComponent{usage.NewBuffer(usage.Options{Runner: run})}
			startUp(t, c)
			c.b.Add(limits.UsageDelta{At: time.Now(), Subject: limits.Subject{Kind: limits.KindAnonymous, Ref: "203.0.113.7"}, Place: limits.InstancePlace(), Requests: 1})
			select {
			case <-run.entered:
			case <-time.After(time.Minute):
				t.Error("nothing was written between the end of the start-up context and the stop")
			}
			stop(t, c)
			if n := run.committed.Load(); n != 1 {
				t.Errorf("%d batches committed, want 1", n)
			}
		})
	})
}
