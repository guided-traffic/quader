package apk

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.NameServer = remoteAdapter{}

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member of a virtual repository
// (R-APK-019): an apk tree has no document per package, so the check reads what the remote holds of the name, the rows of the indexes it
// stored in any directory and the packages it stored. An upstream directory the remote never fetched is not asked (H-4036): apk names
// no list of a tree's directories, and probing every one a name could be in is no bounded request. The answer is always known.
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (served, known bool, err error) {
	st, err := hostPort(h)
	if err != nil {
		return false, false, err
	}
	es, err := st.RemoteNameEntries(ctx, q.Remote.ID, q.Name, nil)
	if err != nil || len(es) > 0 {
		return len(es) > 0, true, err
	}
	stored, err := st.StoredVersions(ctx, q.Remote.ID, q.Name, 1)
	return len(stored) > 0, true, err
}
