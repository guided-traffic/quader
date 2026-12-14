package app

import (
	"context"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// AreaLogLevels is the follower of the temporary log-level override (operations-and-observability.md R-OPS-012): every serving role
// reads the stored override at start, again on its note in the change area cache, and puts it in force on the replica's logging,
// which reverts it locally at its expiry.
const AreaLogLevels Area = "log_levels"

// logLevelsArea is the result of the step.
type logLevelsArea struct {
	follower *sysstate.LogLevelFollower
}

// wireLogLevels builds and starts the follower over the replica's system-state store.
func (a *App) wireLogLevels(ctx context.Context, in infra) (logLevelsArea, error) {
	if err := requireInputs(AreaLogLevels, given("system state", in.sys), given("cache registry", in.caches)); err != nil {
		return logLevelsArea{}, err
	}
	f := sysstate.NewLogLevelFollower(sysstate.LogLevelFollowerOptions{
		Store: in.sys, Applier: a.tele.logging, Caches: in.caches, Log: a.log.With("component", observability.LogLevelsComponent),
	})
	if err := a.startComponent(ctx, f); err != nil {
		return logLevelsArea{}, err
	}
	return logLevelsArea{follower: f}, nil
}

// lockReader is the reader of the lock diagnostics over the replica's database; nil on a role without one answers them with 503.
func (a *App) lockReader() v1.LockReader {
	db := part[infra](a.parts).db
	if db == nil {
		return nil
	}
	return cluster.LockSource{DB: db, Sys: a.cfg.System}
}
