package app

import (
	"context"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/releasecheck"
)

// The look-up of the newest released version (operations-and-observability.md R-OPS-1080): the task release-check, the check after the
// first start of another version, and the wake-up of the switch (sysstate, WakeReleaseCheck).

// wireReleaseCheck sets the checker of a replica that claims jobs and asks for a check when another version of Quader made the last
// one. A failure to ask is logged: the task's next slot asks anyway.
func (a *App) wireReleaseCheck(ctx context.Context, in infra) {
	log := a.log.With("component", "release-check")
	a.releaseCheck.set(releasecheck.Checker{
		Store: in.sys, Client: in.out.Client(outbound.PurposeReleaseCheck), URL: a.cfg.System.ReleaseIndexURL,
		Running: a.versionString(), Log: log, Now: time.Now,
	})
	if err := in.sys.WakeReleaseCheckOf(ctx, a.versionString()); err != nil {
		log.WarnContext(ctx, "the check for newer versions after the start was not queued", "error", err)
	}
}

// registerReleaseCheck registers the task: queue maintenance, exclusive, daily, not mutating, so it runs in read-only maintenance mode
// too. While the configuration says never, the task is off; while an administrator switched the check off, a run fetches nothing.
func (a *App) registerReleaseCheck(r *jobs.Registry) {
	r.Register(releasecheck.Kind, a.releaseCheck.handler("the check for newer versions",
		func(ctx context.Context, c releasecheck.Checker, run *jobs.Run) error {
			res, ran, err := c.Run(ctx)
			switch {
			case err != nil:
				return err
			case !ran:
				return run.SetResult(map[string]string{"skipped": "the check is turned off"})
			case res.Reason != "":
				return run.SetResult(map[string]string{"failed": res.Reason})
			}
			return run.SetResult(map[string]string{"newest": res.Newest.Version})
		}))
	task := jobs.TaskSpec{Schedule: releasecheck.Schedule}
	if c, ok := a.cfg.Maintenance.Tasks[releasecheck.Task]; ok && c.Schedule != "" {
		task.Schedule, task.Disabled = c.Schedule, !c.Enabled
	}
	task.Disabled = task.Disabled || a.cfg.System.ReleaseCheck == config.ReleaseCheckNever
	r.RegisterTask(releasecheck.Task, task)
}
