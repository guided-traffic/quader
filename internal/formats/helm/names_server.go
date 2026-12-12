package helm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

var _ formats.NameServer = remoteAdapter{}

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member (R-HELM-015, Q-HELM-20): a chart
// repository has no document per chart, so the check reads the rows of the remote's stored index, and the versions the remote holds that
// the upstream no longer lists (R-REPO-029). A name is compared as written, case and all (R-HELM-003). A remote that holds no index yet
// is unknown: the fill of its index is queued, so that a retry decides, and the caller without manage gets shadow_check_unavailable
// until then.
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (served, known bool, err error) {
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return false, false, err
	}
	served, known, err = st.RemoteServesName(ctx, q.Remote.ID, q.Name)
	if err != nil || known || served {
		return served, known, err
	}
	return false, false, st.QueueIndexFill(ctx, q.Remote.ID)
}

// FillIndex is the work of the job that fills a remote's index in the background (R-HELM-015): the stored index through up, fetched or
// revalidated when stale, its fill writing the rows the shadowing check reads.
func FillIndex(ctx context.Context, up discover.Upstream) error {
	_, _, err := up.Document(ctx, fileIndex, "")
	return err
}
