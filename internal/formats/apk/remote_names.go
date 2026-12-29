package apk

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
)

var (
	_ formats.NameServer  = remoteAdapter{}
	_ formats.NameIndexer = remoteAdapter{}
)

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member of a virtual repository
// (R-APK-019): an apk tree has no document per package, so the check reads what the remote holds of the name, the rows of the indexes it
// stored in any directory and the packages it stored. A name neither has is open while the remote stores no index of the publish's own
// directory: the check then has the remote fetch it (NameIndexes, Q-APK-53340). Another directory the remote never fetched is not asked
// (H-4036): apk names no list of a tree's directories. An offline remote serves what it stores, and a question without a path names no
// directory.
func (ra remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (served, known bool, err error) {
	st, err := hostPort(h)
	if err != nil {
		return false, false, err
	}
	es, err := st.RemoteNameEntries(ctx, q.Remote.ID, q.Name, nil)
	if err != nil || len(es) > 0 {
		return len(es) > 0, true, err
	}
	stored, err := st.StoredVersions(ctx, q.Remote.ID, q.Name, 1)
	if err != nil || len(stored) > 0 {
		return len(stored) > 0, true, err
	}
	unread, err := ra.NameIndexes(ctx, h, q)
	return false, err == nil && len(unread) == 0, err
}

// NameIndexes implements [formats.NameIndexer]: the indexes of the directory a package is published to, in the order a package file's
// fetch reads them (Q-APK-38), where the remote stores none of them; none for a path that is no package's and for an offline remote.
func (remoteAdapter) NameIndexes(ctx context.Context, h formats.Host, q formats.NameQuery) ([][]formats.Path, error) {
	ap, ok := parsePath(q.Path)
	if q.Offline || !ok || ap.kind != kindPackage {
		return nil, nil
	}
	st, err := hostPort(h)
	if err != nil {
		return nil, err
	}
	var set []formats.Path
	for _, ix := range directoryIndexes(ap.dir) {
		if _, found, err := st.RemoteIndex(ctx, nil, q.Remote.ID, ix); err != nil || found {
			return nil, err
		}
		set = append(set, formats.Path{Path: ix})
	}
	return [][]formats.Path{set}, nil
}
