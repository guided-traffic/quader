package apk

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, R-APK-017, Q-APK-43): a package is looked up by its exact name and
// searched by the words of its name, over the rows of the indexes the remote has stored; nothing else is read from the upstream. Of a
// directory of apk.directories the stored index is taken, else the upstream is asked whether it has one.
//
//	Package(name)         ─▶ an index of each directory of apk.directories ─▶ the name's rows of every stored index, newest first
//	VersionProbe(name, v) ─▶ their every index ─▶ the version's file in every directory that lists it (a probe, R-CUR-011)
//	Search(words)         ─▶ as Package ─▶ the names that hold every word, by name ─▶ each name's newest version
//	Children(top)         ─▶ the directories the remote names and those it stored an index of, unread marked (Q-UI-2394)
//	Children(directory)   ─▶ the names of the directory's stored index

var (
	_ formats.Catalogue  = remoteAdapter{}
	_ discover.Catalogue = remoteAdapter{}
)

// Bind binds the format to the Host a replica built (the composition root calls it once per Host): the catalogue and the mirror read
// the rows of a remote's indexes through the data port, and their calls are handed an upstream and no Host.
func (f *Format) Bind(h formats.Host, _ *config.Config, _ *observability.Metrics) {
	if st, ok := h.FormatData(ID).(Store); ok && st != nil {
		f.port.Store(&portBox{st: st})
	}
}

// portBox holds the bound data port for an atomic pointer.
type portBox struct{ st Store }

// passPort is the data port and the repository of an upstream a catalogue call or a mirror pass is handed.
func (a remoteAdapter) passPort(u discover.Upstream) (Store, int64, error) {
	b := a.f.port.Load()
	ider, ok := u.(discover.RepositoryIDer)
	if b == nil || !ok {
		return nil, 0, errs.E(errs.Internal, errs.CodeInternal, "The catalogue of the apk format has no data port or no repository to read.")
	}
	return b.st, ider.RepositoryID(), nil
}

// directoryRead is how readDirectories reads a directory.
type directoryRead bool

const (
	// firstIndex takes the index the repository stores, without a request, else the first the upstream has: a search's and a lookup's, which
	// spend a person's budget and answer from the rows.
	firstIndex directoryRead = false
	// everyIndex reads all three, so that their fills write the rows of each: a mirror pass's and a download's run's.
	everyIndex directoryRead = true
)

// readDirectories reads the indexes of dirs through u as how says; an index the upstream does not have or refuses is skipped, and so is a
// directory whose every index it refuses, where another directory was read (discover.Folders); else the refusal is the answer. refusal is
// that of a skipped one: the answer of a mirror pass, and of a question about one name the others do not list.
func readDirectories(ctx context.Context, u discover.Upstream, dirs []string, how directoryRead) (refusal, err error) {
	var read discover.Folders
	for _, d := range dirs {
		found, err := readDirectory(ctx, u, &read, d, how)
		if isNotFound(err) {
			continue // Quader did not ask: the upstream said nothing of the directory, so it is not settled
		}
		if err := read.Done(u, d, found, err); err != nil {
			return nil, err
		}
	}
	if err := read.Settle(ctx, u); err != nil {
		return nil, err
	}
	return read.Refusal(), nil
}

// chosenDirs are the directories a person named, whose indexes a lookup reads at once; of those in effect without a choice it names the
// unread ones (unreadIndexes, Q-CUR-301).
func chosenDirs(u discover.Upstream) []string { return SettingsOf(u.Settings()).Directories }

// readDirectory reads the indexes of one directory; the error is the first refusal of one, also where another was found. An index the
// upstream answered 404 is no error: one of the kind not found is Quader's own (a disabled repository, a path the format does not ask
// for), and is returned where no index was refused.
func readDirectory(ctx context.Context, u discover.Upstream, read *discover.Folders, dir string, how directoryRead) (found bool, err error) {
	indexes := directoryIndexes(dir)
	if how == firstIndex {
		if found, err = read.Stored(ctx, u, indexes); found || err != nil {
			return found, err
		}
	}
	var refusal, own error
	for _, ix := range indexes {
		_, has, err := read.Document(ctx, u, ix)
		switch {
		case errs.IsUpstreamForbidden(err):
			refusal = cmp.Or(refusal, err)
		case isNotFound(err):
			own = err
		case err != nil:
			return found, err
		}
		if found = found || has; found && how == firstIndex {
			break
		}
	}
	return found, cmp.Or(refusal, own)
}

// nameRows reads the rows of a name, newest first: of dirs, whose indexes it reads as how says, or of every stored index where dirs is
// empty; a directory whose two indexes list a version has one row of it. refusal is that of a directory skipped (readDirectories).
func (a remoteAdapter) nameRows(ctx context.Context, u discover.Upstream, name string, dirs []string, how directoryRead) (es []rows.RemoteEntry, refusal, err error) {
	if !apkfile.ValidName(name) {
		return nil, nil, nil
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return nil, nil, err
	}
	if refusal, err = readDirectories(ctx, u, dirs, how); err != nil {
		return nil, nil, err
	}
	if es, err = st.RemoteNameEntries(ctx, repoID, name, dirs); err != nil {
		return nil, nil, err
	}
	sortedByVersion(es)
	seen := map[[2]string]bool{}
	es = slices.DeleteFunc(es, func(e rows.RemoteEntry) bool {
		at := [2]string{e.Dir, e.Version}
		had := seen[at]
		seen[at] = true
		return had
	})
	return es, refusal, nil
}

// CatalogueCaps implements [discover.Catalogue]: the directories are the one level (Q-UI-2394), each listing the names of its index.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchIndex, SearchHint: discover.SearchHintApkIndex, Levels: []string{levelDirectory}, Sizes: "perVersion",
	}, nil
}

// levelDirectory is the kind of the catalogue's one level: an architecture directory of the tree, the folder that holds an index.
const levelDirectory = "directory"

// searchCursor is the position of a search: the last name of the page before.
type searchCursor struct {
	After string `json:"after"`
}

// Search implements [discover.Catalogue]: the names of the stored indexes that hold every word of the query, of the directory the
// query's level names or of the remote's, by name, each with its newest version (Q-APK-43).
func (a remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	words := strings.Fields(q.Text)
	if len(words) == 0 {
		return discover.SearchPage{Total: -1, Done: true}, nil
	}
	dirs, err := levelDirs(q.Level)
	if err != nil {
		return discover.SearchPage{}, err
	}
	if dirs == nil {
		dirs = chosenDirs(u)
		if _, err = readDirectories(ctx, u, dirs, firstIndex); err != nil {
			return discover.SearchPage{}, err
		}
	}
	hits, next, done, err := a.names(ctx, u, dirs, words, q.Cursor, pageLimit(q.Limit, discover.MaxSearchHits))
	if err != nil {
		return discover.SearchPage{}, err
	}
	return discover.SearchPage{Hits: hits, Total: -1, Cursor: next, Done: done}, nil
}

// levelDirs is the directory a level names, none for the top of the catalogue; a level that is no directory is the validation error.
func levelDirs(l discover.LevelRef) ([]string, error) {
	if len(l.Path) == 0 {
		return nil, nil
	}
	dir, ok := (remoteAdapter{}).IndexLevel(l.Path)
	if !ok {
		return nil, errs.RefusedField(errs.InvalidValue("level", errs.ReasonUnknown, "A level of an apk remote is an architecture directory of its tree, "+
			"the folder that holds an index."))
	}
	return []string{dir}, nil
}

// pageLimit is a call's limit within the bound.
func pageLimit(limit, bound int) int {
	if limit <= 0 || limit > bound {
		return bound
	}
	return limit
}

// names is a page of the names of the stored indexes of the directories (of every stored index when none is named) that hold every word
// (every name for none), after the cursor's last name, each with its newest version.
func (a remoteAdapter) names(ctx context.Context, u discover.Upstream, dirs, words []string, c discover.Cursor, limit int) ([]discover.Hit, discover.Cursor, bool, error) {
	var cur searchCursor
	if len(c) > 0 {
		_ = json.Unmarshal(c, &cur) //nolint:errcheck // a cursor that does not read starts from the first name
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return nil, nil, false, err
	}
	found, err := st.RemoteSearch(ctx, repoID, dirs, words, cur.After, limit+1)
	if err != nil {
		return nil, nil, false, err
	}
	done := len(found) <= limit
	found = found[:min(len(found), limit)]
	var hits []discover.Hit
	for _, name := range found {
		es, err := st.RemoteNameEntries(ctx, repoID, name, dirs)
		if err != nil {
			return nil, nil, false, err
		}
		if len(es) > 0 {
			sortedByVersion(es)
			hits = append(hits, discover.Hit{Name: name, Latest: es[0].Version})
		}
	}
	var next discover.Cursor
	if !done && len(found) > 0 {
		next, _ = json.Marshal(searchCursor{After: found[len(found)-1]}) //nolint:errchkjson // a struct of a string always encodes
	}
	return hits, next, done, nil
}

// Children implements [discover.Catalogue] (Q-UI-2394): the top lists the directories the remote names and those it stored an index of,
// those whose index is not stored as Unread, so that the tab offers Read the index beside each; a directory lists the names of its index.
func (a remoteAdapter) Children(ctx context.Context, u discover.Upstream, rq discover.LevelRequest) (discover.LevelPage, error) {
	if len(rq.Level.Path) > 0 {
		dirs, err := levelDirs(rq.Level)
		if err != nil {
			return discover.LevelPage{}, err
		}
		hits, next, done, err := a.names(ctx, u, dirs, nil, rq.Cursor, pageLimit(rq.Limit, discover.MaxLevelEntries))
		if err != nil {
			return discover.LevelPage{}, err
		}
		return discover.LevelPage{Packages: hits, Total: -1, Cursor: next, Done: done}, nil
	}
	dirs, unread, err := a.indexDirs(ctx, u)
	if err != nil {
		return discover.LevelPage{}, err
	}
	return discover.PageLevels(dirs, unread, rq.Cursor, pageLimit(rq.Limit, discover.MaxLevelEntries)), nil
}

// Package implements [discover.Catalogue]: the versions the stored indexes list of the name, newest first by apk's order (R-APK-005),
// each once with the size of its file in the first directory that lists it.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	es, refusal, err := a.nameRows(ctx, u, strings.TrimSpace(name), chosenDirs(u), firstIndex)
	if err != nil || len(es) == 0 && refusal != nil {
		return discover.PackageInfo{}, cmp.Or(err, refusal)
	}
	if len(es) == 0 {
		// A repository looks no name up: the answer is what the stored indexes list, says whether there are any (Q-CUR-287), and names
		// the directories whose index is not stored (Q-CUR-297, Q-CUR-301).
		read, unread, err := a.unreadIndexes(ctx, u)
		return discover.PackageInfo{Indexed: true, IndexesRead: read, UnreadIndexes: unread}, err
	}
	var versions []discover.VersionFacts
	for i, e := range es {
		if i > 0 && es[i-1].Version == e.Version {
			continue
		}
		versions = append(versions, discover.VersionFacts{Version: e.Version, Size: e.Size})
	}
	info := discover.PackageInfo{Found: true, Name: es[0].Name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(versions, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the version's file in every directory whose index
// lists it, one per architecture. A version no stored index lists is not there, so the run reads every index of a directory.
func (a remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	es, refusal, err := a.nameRows(ctx, u, name, chosenDirs(u), everyIndex)
	if err != nil {
		return formats.Probe{}, false, err
	}
	p := formats.Probe{Name: name, Version: v}
	for _, e := range es {
		if e.Version == v {
			p.Files = append(p.Files, formats.Path{Path: e.Dir + "/" + FileName(name, v)})
		}
	}
	if len(p.Files) == 0 {
		return p, false, refusal
	}
	return p, true, nil
}
