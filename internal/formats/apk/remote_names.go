package apk

import (
	"context"
	"net/url"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
)

var (
	_ formats.NameServer  = remoteAdapter{}
	_ formats.NameIndexer = remoteAdapter{}
)

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member of a virtual repository
// (R-APK-019): an apk tree has no document per package, so the check reads what the remote holds of the name, the rows of the indexes it
// stored in any directory and the packages it stored. A name neither has is open while the remote stores no index of a directory a first
// publish has to have read, whichever directory the publish goes to (checkedDirs, Q-APK-8190): the check then has the remote fetch it
// (NameIndexes, Q-APK-53340). A further directory is not asked (H-4036), and a stored index is not renewed. An offline remote serves what
// it stores, and a question without a path names no directory; a path that is no package file's leaves the name open.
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
	if q.Offline || q.Path == "" {
		return false, true, nil
	}
	if _, ok := checkedDirs(q); !ok {
		return false, false, nil
	}
	unread, err := ra.NameIndexes(ctx, h, q)
	return false, err == nil && len(unread) == 0, err
}

// NameIndexes implements [formats.NameIndexer]: the indexes of each directory a first publish has to have read (checkedDirs) and of which
// the remote stores none, in the order a package file's fetch reads them (Q-APK-38); none for an offline remote, a question without a path
// and a path that is no package file's. A directory counts as read once the remote stores an index of it, as the catalogue counts it
// (indexDirs).
func (remoteAdapter) NameIndexes(ctx context.Context, h formats.Host, q formats.NameQuery) ([][]formats.Path, error) {
	dirs, ok := checkedDirs(q)
	if q.Offline || !ok {
		return nil, nil
	}
	st, err := hostPort(h)
	if err != nil {
		return nil, err
	}
	read, err := st.RemoteDirs(ctx, q.Remote.ID)
	if err != nil {
		return nil, err
	}
	var sets [][]formats.Path
	for _, d := range dirs {
		if slices.Contains(read, d) {
			continue
		}
		var set []formats.Path
		for _, ix := range directoryIndexes(d) {
			set = append(set, formats.Path{Path: ix})
		}
		sets = append(sets, set)
	}
	return sets, nil
}

// checkedDirs are the directories a name's first publish is compared with: its own, then those the remote names (namedDirsOf), each once.
// An apk host reads every line of its repositories together, so the directory of a publish does not say where the upstream lists the name
// (Q-APK-8190). ok is false for a path that is no package file's.
func checkedDirs(q formats.NameQuery) (dirs []string, ok bool) {
	ap, ok := parsePath(q.Path)
	if !ok || ap.kind != kindPackage {
		return nil, false
	}
	base, err := url.Parse(q.Upstream)
	if err != nil {
		base = nil // of no preset
	}
	dirs = []string{ap.dir}
	for _, d := range namedDirsOf(q.RemoteSettings, base) {
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs, true
}
