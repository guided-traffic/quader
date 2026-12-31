package app

import (
	"context"
	"fmt"

	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// debBackground gives the jobs of the Debian remote class the upstream of a repository for one run (Host.BackgroundUpstream,
// Q-REPO-272). It asks the mirror host's builder when a run needs it: the host exists in the roles that run jobs and is built on its
// first use (wire_mirror_host.go).
type debBackground struct{ a *App }

var _ debdata.Background = debBackground{}

// Upstream implements [debdata.Background].
func (b debBackground) Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error) {
	mh, err := b.host()
	if err != nil {
		return nil, err
	}
	return mh.Background(formathost.WithJobID(ctx, jobID), repoID)
}

// host is the process's mirror host.
func (b debBackground) host() (*formathost.MirrorHost, error) {
	area := part[mirrorEngineArea](b.a.parts)
	if area.b == nil {
		return nil, fmt.Errorf("formats: this process has no remote engine for the background fetches of the remote class")
	}
	return area.b.get()
}

// checkFills is debBackground for the runs a name server queues for the shadowing check (Host.CheckFillUpstream, Q-REPO-142090): the
// parse of a Debian or an RPM remote, the fill of a Helm or a CRAN index. Every other run takes debBackground.
type checkFills struct{ a *App }

var _ debdata.Background = checkFills{}

// Upstream implements [debdata.Background].
func (b checkFills) Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error) {
	mh, err := debBackground(b).host()
	if err != nil {
		return nil, err
	}
	return mh.CheckFill(formathost.WithJobID(ctx, jobID), repoID)
}

// startDebRemote builds the runtime of the jobs of the Debian remote class on a replica that claims jobs (R-DEB-021, R-DEB-023):
// the parse of an index, the re-verification and housekeeping of a remote, and the remote part of the periodic task.
func (a *App) startDebRemote(ports map[formats.ID]any) error {
	st, ok := ports[debformat.ID].(*debdata.Store)
	if !ok {
		return fmt.Errorf("formats: the Debian data port is not the PostgreSQL store")
	}
	parses := a.tele.metrics.NewCounterVec("quader_deb_remote_parse_total",
		"Runs of the job deb-remote-parse by outcome: parsed, skipped or failed (R-DEB-033).", "outcome")
	a.debRemote.set(&debdata.RemoteJobs{
		Store: st, Background: debBackground{a}, Fills: checkFills{a}, ByHashKeep: a.cfg.Deb.ByHashKeep,
		Log:        a.log.With("component", "deb-remote"),
		CountParse: func(outcome string) { parses.WithLabelValues(outcome).Inc() },
		Items: func() debdata.Remover {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
	})
	return nil
}

// debHandlers are the handlers of the Debian jobs and the replica's index builder; they find the runtime when a job runs.
func (a *App) debHandlers() debdata.Handlers {
	return debdata.Handlers{
		Indexer: func() *debdata.Indexer { x, _ := a.debIndexer.get(); return x },
		Parse: a.debRemote.handler("Debian remote parse", func(ctx context.Context, j *debdata.RemoteJobs, run *jobs.Run) error {
			return j.RunParse(ctx, run)
		}),
		Index: a.debRemote.handler("Debian remote housekeeping", func(ctx context.Context, j *debdata.RemoteJobs, run *jobs.Run) error {
			return j.RunIndex(ctx, run)
		}),
		// A replica without the runtime claims no job; the periodic task runs where jobs run, so it does nothing there.
		Refresh: func(ctx context.Context, run *jobs.Run) error {
			j, ok := a.debRemote.get()
			if !ok {
				return nil
			}
			return j.Refresh(ctx, run)
		},
	}
}
