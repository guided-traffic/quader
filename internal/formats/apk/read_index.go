package apk

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// A read of the index of an apk remote (remote-curation.md Q-CUR-297, R-APK-017): an Alpine or OpenWrt tree looks no name up, so the
// catalogue answers from the rows of the indexes the remote stored (Q-APK-43); a lookup on a remote no client has read through names one
// architecture directory (firstIndex), whose read the screen starts at once. The read is a row of the download queue whose subject is
// the directory's path and whose version is empty; its run reads the directory's index through the row's upstream, as a client's
// apk update reads it, and the fill writes its rows.
//
//	IndexLevel(["latest-stable","main","x86_64"]) ─▶ "latest-stable/main/x86_64"
//	ReadIndex(subject) ─▶ APKINDEX.tar.gz, else Packages.adb, else packages.adb: the first the upstream has, verified and parsed by the fill

var _ formats.IndexReader = remoteAdapter{}

// IndexLevel implements [formats.IndexReader]: an architecture directory of the tree, its directories as the level's parts (at least
// two: the path and the architecture, R-APK-002); the subject is the directory's path.
func (remoteAdapter) IndexLevel(parts []string) (string, bool) {
	if len(parts) < 2 || slices.ContainsFunc(parts, func(p string) bool { return !validDir(p) }) {
		return "", false
	}
	dir := strings.Join(parts, "/")
	ap, ok := parsePath(dir + "/" + IndexV2)
	if !ok || ap.kind != kindIndex || ap.dir != dir {
		return "", false
	}
	return dir, true
}

// ReadIndex implements [formats.IndexReader]: the directory's indexes in the order of directoryIndexes, read through u, the run's
// upstream, until one is there: its fill verifies it against apk.upstreamKeys and writes its rows (R-APK-015, R-APK-016), so the row
// ends when the lookup finds the directory's packages. files is the one index read; parsed is 1 when its stored bytes changed.
func (a remoteAdapter) ReadIndex(ctx context.Context, u discover.Upstream, subject string) (files, parsed int, bytes int64, err error) {
	dir, ok := a.IndexLevel(strings.Split(subject, "/"))
	if !ok || dir != subject {
		return 0, 0, 0, errs.E(errs.Invalid, errs.CodeValidation, "The index of "+subject+" is no directory an apk remote reads.")
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return 0, 0, 0, err
	}
	for _, ix := range directoryIndexes(dir) {
		before, had, err := st.RemoteIndex(ctx, nil, repoID, ix)
		if err != nil {
			return 0, 0, 0, err
		}
		doc, found, err := u.Document(ctx, ix, "")
		if err != nil {
			return 0, 0, 0, err
		}
		if !found {
			continue
		}
		after, has, err := st.RemoteIndex(ctx, nil, repoID, ix)
		if err != nil {
			return 1, 0, 0, err
		}
		if has && (!had || after.DocSHA256 != before.DocSHA256) {
			return 1, 1, int64(len(doc)), nil
		}
		return 1, 0, 0, nil
	}
	return 0, 0, 0, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream has no index in "+dir+": neither "+IndexV2+", "+IndexV3+" nor "+
		IndexOpenWrt+".")
}

// firstIndex is the directory a first lookup reads (remote-curation.md Q-CUR-297, Q-CUR-298): the first of apk.mirror.directories, else
// the directory whose index the remote's connection test probes, the preset's (OpenWrt's release) or the format's (Alpine's newest stable
// main for x86_64).
func firstIndex(u discover.Upstream) []string {
	if dirs := SettingsOf(u.Settings()).MirrorDirectories; len(dirs) > 0 {
		if _, ok := (remoteAdapter{}).IndexLevel(strings.Split(dirs[0], "/")); ok {
			return strings.Split(dirs[0], "/")
		}
	}
	probe := ProbePath
	for _, p := range upstreamPresets() {
		if p.ProbePath != "" && discover.SameUpstream(u.Base(), p.URL) {
			probe = p.ProbePath
		}
	}
	return strings.Split(path.Dir(probe), "/")
}
