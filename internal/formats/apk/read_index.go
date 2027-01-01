package apk

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// A read of the index of an apk remote (remote-curation.md Q-CUR-297, R-APK-017): an Alpine or OpenWrt tree looks no name up, so the
// catalogue answers from the rows of the indexes the remote stored (Q-APK-43); a lookup that finds nothing names the directories the
// remote names whose index is not stored (unreadIndexes, Q-CUR-301), whose reads the screen starts one after the other. The read is
// a row of the download queue whose subject is the directory's path and whose version is empty; its run reads the directory's index
// through the row's upstream, as a client's apk update reads it, and the fill writes its rows.
//
//	IndexLevel(["latest-stable","main","x86_64"]) or (["latest-stable/main/x86_64"]) ─▶ "latest-stable/main/x86_64"
//	IndexLevel(["x86_64"]) ─▶ "x86_64", of a remote whose address ends at a repository
//	ReadIndex(subject) ─▶ APKINDEX.tar.gz, else Packages.adb, else packages.adb: the first the upstream serves, verified and parsed by the fill
//	unreadIndexes ─▶ Alpine: latest-stable/main/x86_64, latest-stable/community/x86_64, each until it is stored

var _ formats.IndexReader = remoteAdapter{}

// IndexLevel implements [formats.IndexReader]: an architecture directory of the tree, one to seven directory names, the last the
// architecture's, as the level's parts or as one part with slashes, as the tab lists a directory (Q-UI-2394); the subject is the
// directory's path.
func (remoteAdapter) IndexLevel(path []string) (string, bool) {
	dir := strings.Join(path, "/")
	if !indexDir(dir) {
		return "", false
	}
	return dir, true
}

// indexDir reports whether d is a directory of the tree that holds an index (R-APK-002): one to seven directory names, the last the
// architecture's. It is one rule for the catalogue's level, the directories a remote names and the settings schema (Q-APK-8260).
func indexDir(d string) bool {
	ap, ok := parsePath(d + "/" + IndexV2)
	return ok && ap.kind == kindIndex && ap.dir == d
}

// ReadIndex implements [formats.IndexReader]: the directory's indexes in the order of directoryIndexes, read through u, the run's
// upstream, until one is there: its fill verifies it against apk.upstreamKeys and writes its rows (R-APK-015, R-APK-016), so the row
// ends when the lookup finds the directory's packages. files is the one index read; parsed is 1 when its stored bytes changed.
func (a remoteAdapter) ReadIndex(ctx context.Context, u discover.Upstream, subject string) (files, parsed int, bytes int64, err error) {
	dir, ok := a.IndexLevel([]string{subject})
	if !ok || dir != subject {
		return 0, 0, 0, errs.RefusedField(errs.InvalidValue("/name", errs.ReasonUnknown, "The index of "+subject+" is no directory an apk remote reads."))
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return 0, 0, 0, err
	}
	var refusal error
	for _, ix := range directoryIndexes(dir) {
		before, had, err := st.RemoteIndex(ctx, nil, repoID, ix)
		if err != nil {
			return 0, 0, 0, err
		}
		doc, found, err := u.Document(ctx, ix, "")
		if errs.IsUpstreamForbidden(err) {
			refusal = cmp.Or(refusal, err)
			continue
		}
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
	if refusal != nil {
		return 0, 0, 0, refusal
	}
	return 0, 0, 0, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream has no index in "+dir+": neither "+IndexV2+", "+IndexV3+" nor "+
		IndexOpenWrt+".")
}

// namedDirs are the directories of the remote of u.
func namedDirs(u discover.Upstream) []string {
	dirs, _ := namedDirsOf(u.Settings(), u.Base())
	return dirs
}

// namedDirsOf are the directories of the tree in effect for a remote with the apk settings and the upstream base, in the order a lookup
// reads them (Q-CUR-298, Q-CUR-301, Q-APK-108070): apk.directories, the person's choice, else its preset's, else the schema's default,
// Alpine's. The lookup, the check of a name's first publish (checkedDirs), a mirror without a list of its own and the connection test
// read this one list. own says that it is the person's.
func namedDirsOf(settings json.RawMessage, base *url.URL) (dirs []string, own bool) {
	for _, d := range SettingsOf(settings).Directories {
		if indexDir(d) && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	if len(dirs) > 0 {
		return dirs, true
	}
	return presetFacts().DefaultList(settingDirectories, func(preset string) bool { return discover.SameUpstream(base, preset) }), false
}

// indexDirs are the directories of the remote as the tab lists them (Q-UI-2394): those it names, in their order, then every other
// directory it stored an index of, by name; unread are those of them whose index it has not stored.
func (a remoteAdapter) indexDirs(ctx context.Context, u discover.Upstream) (dirs []string, unread map[string]bool, err error) {
	st, repoID, err := a.passPort(u)
	if err != nil {
		return nil, nil, err
	}
	stored, err := st.RemoteDirs(ctx, repoID)
	if err != nil {
		return nil, nil, err
	}
	named := namedDirs(u)
	dirs = slices.Clone(named)
	for _, d := range stored {
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	unread = map[string]bool{}
	for _, d := range named {
		if !slices.Contains(stored, d) {
			unread[d] = true
		}
	}
	return dirs, unread, nil
}

// unreadIndexes is what a lookup that found nothing says of the indexes (remote-curation.md Q-CUR-297, Q-CUR-301): whether the remote
// stored any index, and the directories it names whose index it has not stored, in their order, nil once every one is.
func (a remoteAdapter) unreadIndexes(ctx context.Context, u discover.Upstream) (read bool, levels [][]string, err error) {
	dirs, unread, err := a.indexDirs(ctx, u)
	if err != nil {
		return false, nil, err
	}
	read = len(unread) < len(dirs)
	for _, d := range dirs {
		if unread[d] {
			levels = append(levels, strings.Split(d, "/"))
		}
	}
	return read, levels, nil
}
