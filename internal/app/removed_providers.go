package app

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
)

// removedProviders repeats the end of the sessions and memberships of removed login providers once after the start of a worker
// (R-AUTH-009, Q-AUTH-20123). quader migrate ends them before the pods roll, and until the last older replica is gone that replica can
// still answer a sign-in through the removed provider; so the repeat waits until no live replica lists a provider this one does not.
// The same wait keeps a worker of an older configuration, restarted while a rollout adds a provider, from ending the sessions of the
// new one.
type removedProviders struct {
	// every is the pause between two looks: the heartbeat interval, at which the registry changes.
	every time.Duration
	// elsewhere names the providers other live replicas list and this one does not.
	elsewhere func(context.Context) ([]string, error)
	end       func(context.Context) error
	log       *slog.Logger
	cancel    context.CancelFunc
	wg        sync.WaitGroup
}

// startRemovedProviders starts the repeat on a replica that claims jobs.
func (a *App) startRemovedProviders(ctx context.Context, in infra) error {
	if !a.sub.JobLoops {
		return nil
	}
	log := a.log.With("component", "removed-providers")
	configured := slices.Sorted(maps.Keys(a.cfg.Auth.OIDC.Providers))
	return a.startComponent(ctx, &removedProviders{
		every: a.cfg.System.HeartbeatInterval, log: log,
		elsewhere: func(ctx context.Context) ([]string, error) {
			return cluster.LoginProvidersElsewhere(ctx, in.db.Main(), a.cfg.System, configured)
		},
		end: func(ctx context.Context) error {
			return endRemovedLoginProviders(ctx, in.db, in.changes, in.rec, a.cfg, log)
		},
	})
}

// Name implements Component.
func (*removedProviders) Name() string { return "removed-providers" }

// Start looks at once and then every interval until the end ran.
func (r *removedProviders) Start(ctx context.Context) error {
	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	r.cancel = cancel
	r.wg.Go(func() {
		waiting := false
		for {
			others, err := r.elsewhere(lctx)
			switch {
			case err == nil && len(others) == 0:
				if err = r.end(lctx); err == nil {
					return
				}
			case err == nil && !waiting:
				waiting = true
				r.log.Info("other replicas still list login providers this one does not; what those created ends when the replicas are gone", "providers", others)
			}
			if err != nil && lctx.Err() == nil {
				r.log.Warn("ending what removed login providers created failed; retrying", "error", err)
			}
			select {
			case <-lctx.Done():
				return
			case <-time.After(r.every):
			}
		}
	})
	return nil
}

// Stop ends the wait.
func (r *removedProviders) Stop(context.Context) error {
	if r.cancel != nil {
		r.cancel()
	}
	r.wg.Wait()
	return nil
}
