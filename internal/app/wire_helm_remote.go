package app

import (
	"context"

	helmdata "github.com/guided-traffic/quader/internal/formatdata/helm"
	"github.com/guided-traffic/quader/internal/formats"
	helmformat "github.com/guided-traffic/quader/internal/formats/helm"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// startHelmRemote builds the handler of the job helm-remote-index (formats/helm.md R-HELM-015) on a replica that claims jobs: the fill of
// a Helm remote's index through the remote's background upstream, which the shadowing check queues for a remote that holds none. The kind
// is registered earlier (registerFormatJobs), with a handler that finds this one when a run starts.
func (a *App) startHelmRemote(ports map[formats.ID]any) {
	st, ok := ports[helmformat.ID].(*helmdata.Store)
	if !ok {
		return
	}
	a.helmIndexFill.set(st.IndexFillHandler(helmBackground{a}, helmformat.FillIndex))
}

// helmBackground gives the job helm-remote-index the upstream of a remote repository for one run (Host.CheckFillUpstream, Q-REPO-272,
// Q-REPO-142090).
type helmBackground struct{ a *App }

var _ helmdata.Background = helmBackground{}

// Upstream implements [helmdata.Background].
func (b helmBackground) Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error) {
	return checkFills(b).Upstream(ctx, repoID, jobID)
}
