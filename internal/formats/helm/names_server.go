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
// is unknown: the fill of its index is queued, and the engine asks again until the fill has read it (R-REPO-048, at most 10 s). An offline
// remote fetches nothing and serves only what it stores: without an index it does not serve the name, and nothing is queued
// (Q-ARCH-1470). An answer that the name is not served rests on the stored index, which the engine renews first when it is due.
// A question of stored rows alone queues nothing (formats.NameQuery.StoredOnly).
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return formats.NameAnswer{}, err
	}
	served, known, err := st.RemoteServesName(ctx, q.Remote.ID, q.Name)
	switch {
	case err != nil:
		return formats.NameAnswer{}, err
	case served:
		return formats.NameAnswer{Served: true, Known: true}, nil
	case q.Offline:
		return formats.NameAnswer{Known: true}, nil
	case known:
		return formats.NameAnswer{Known: true, Rests: []formats.Path{{Path: fileIndex}}}, nil
	case q.StoredOnly:
		return formats.NameAnswer{}, nil
	}
	return formats.NameAnswer{}, st.QueueIndexFill(ctx, q.Remote.ID)
}

// FillIndex is the work of the job that fills a remote's index in the background (R-HELM-015): the stored index through up, fetched or
// revalidated when stale, its fill writing the rows the shadowing check reads.
func FillIndex(ctx context.Context, up discover.Upstream) error {
	_, _, err := up.Document(ctx, fileIndex, "")
	return err
}
