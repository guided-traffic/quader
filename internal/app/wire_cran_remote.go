package app

import (
	"context"

	crandata "github.com/guided-traffic/quader/internal/formatdata/cran"
	"github.com/guided-traffic/quader/internal/formats"
	cranformat "github.com/guided-traffic/quader/internal/formats/cran"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// startCranRemote builds the handler of the job cran-remote-index (formats/cran.md R-CRAN-019) on a replica that claims jobs: the fill of
// a CRAN remote's source index and of its lost lists through the remote's background upstream, which the shadowing check queues for a
// remote that stores no source index or a list whose bytes are lost.
// The kind is registered earlier (registerFormatJobs), with a handler that finds this one when a run starts.
func (a *App) startCranRemote(ports map[formats.ID]any) {
	st, ok := ports[cranformat.ID].(*crandata.Store)
	if !ok {
		return
	}
	a.cranIndexFill.set(st.IndexFillHandler(cranBackground{a}, cranformat.FillIndex))
}

// cranBackground gives the job cran-remote-index the upstream of a remote repository for one run (Host.CheckFillUpstream, Q-REPO-272,
// Q-REPO-142090).
type cranBackground struct{ a *App }

var _ crandata.Background = cranBackground{}

// Upstream implements [crandata.Background].
func (b cranBackground) Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error) {
	return checkFills(b).Upstream(ctx, repoID, jobID)
}
