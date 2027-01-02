package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/malware"
)

// answersAt is a read that fails until its n-th call and answers v from there on.
func answersAt[T any](n int, v T) func(context.Context) (T, error) {
	calls := 0
	return func(context.Context) (T, error) {
		if calls++; calls < n {
			var none T
			return none, errors.New("the database does not answer")
		}
		return v, nil
	}
}

// TestR_MAL_019_AReplicaServesOnceItHasReadTheSwitch: Start returns with the installation's switch read, and a switch that is on is on from
// the first download. A switch that cannot be read ends the start with an error that names the setting.
func TestR_MAL_019_AReplicaServesOnceItHasReadTheSwitch(t *testing.T) {
	x := &malwareSwitch{settings: answersAt(2, malware.Settings{OnlyChecked: true}), log: slog.New(slog.DiscardHandler)}
	x.register(nil)
	x.first = cache.FirstRead{Pause: time.Millisecond}
	if err := x.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	on := x.get()
	if err := x.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !on {
		t.Error("the replica started without the switch")
	}
	away := &malwareSwitch{settings: answersAt(1<<30, malware.Settings{}), log: x.log, first: cache.FirstRead{Pause: time.Millisecond, Within: 5 * time.Millisecond}}
	if err := away.Start(t.Context()); err == nil || !strings.Contains(err.Error(), "Only checked artifacts") {
		t.Errorf("a start without the switch: %v", err)
	}
}

// TestR_LIM_013_AReplicaServesOnceItHasReadTheLimits: Start returns with an index of the download limits.
func TestR_LIM_013_AReplicaServesOnceItHasReadTheLimits(t *testing.T) {
	reg := prometheus.NewRegistry()
	x := newLimitsIndex(answersAt(2, limits.Snapshot{}), slog.New(slog.DiscardHandler), reg, limits.NewMetrics(reg))
	x.register(nil)
	x.first = cache.FirstRead{Pause: time.Millisecond}
	if err := x.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	idx := x.get()
	if err := x.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if idx == nil {
		t.Error("the replica started without the limits")
	}
}
