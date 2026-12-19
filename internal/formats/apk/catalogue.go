package apk

import (
	"context"
	"encoding/json"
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
// searched by the words of its name, over the rows of the indexes the remote has stored; nothing else is read from the upstream. The
// indexes of apk.mirror.directories are read first (u.Document), so a remote with them finds their packages before a client asked.
//
//	Package(name)         ─▶ the indexes of apk.mirror.directories ─▶ the name's rows of every stored index, newest first
//	VersionProbe(name, v) ─▶ the same ─▶ the version's file in every directory that lists it (a probe, R-CUR-011)
//	Search(words)         ─▶ the same ─▶ the names that hold every word, by name ─▶ each name's newest version

// noLevels is the declaration's reason for no levels (formats.CatalogueDeclaration).
const noLevels = "a package name has no levels; the directories of a tree are no part of it"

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

// readDirectories reads the indexes of apk.mirror.directories through u, so that their fills write the rows; an index the upstream
// does not have is skipped. It returns the directories, none when the settings name none.
func readDirectories(ctx context.Context, u discover.Upstream) ([]string, error) {
	dirs := SettingsOf(u.Settings()).MirrorDirectories
	for _, d := range dirs {
		for _, ix := range directoryIndexes(d) {
			if _, _, err := u.Document(ctx, ix, ""); err != nil && !isNotFound(err) {
				return nil, err
			}
		}
	}
	return dirs, nil
}

// nameRows reads the rows of a name, newest first: of the configured directories when the settings name some, of every stored index
// otherwise.
func (a remoteAdapter) nameRows(ctx context.Context, u discover.Upstream, name string) ([]rows.RemoteEntry, error) {
	if !apkfile.ValidName(name) {
		return nil, nil
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return nil, err
	}
	dirs, err := readDirectories(ctx, u)
	if err != nil {
		return nil, err
	}
	es, err := st.RemoteNameEntries(ctx, repoID, name, dirs)
	if err != nil {
		return nil, err
	}
	sortedByVersion(es)
	return es, nil
}

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{Search: discover.SearchIndex, SearchHint: discover.SearchHintApkIndex, LevelsReason: noLevels, Sizes: "perVersion"}, nil
}

// searchCursor is the position of a search: the last name of the page before.
type searchCursor struct {
	After string `json:"after"`
}

// Search implements [discover.Catalogue]: the names of the stored indexes that hold every word of the query, by name, each with its
// newest version (Q-APK-43).
func (a remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	var cur searchCursor
	if len(q.Cursor) > 0 {
		_ = json.Unmarshal(q.Cursor, &cur) //nolint:errcheck // a cursor that does not read starts from the first name
	}
	words := strings.Fields(q.Text)
	if len(words) == 0 {
		return discover.SearchPage{Total: -1, Done: true}, nil
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return discover.SearchPage{}, err
	}
	dirs, err := readDirectories(ctx, u)
	if err != nil {
		return discover.SearchPage{}, err
	}
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	found, err := st.RemoteSearch(ctx, repoID, dirs, words, cur.After, limit+1)
	if err != nil {
		return discover.SearchPage{}, err
	}
	page := discover.SearchPage{Total: -1, Done: len(found) <= limit}
	found = found[:min(len(found), limit)]
	for _, name := range found {
		es, err := st.RemoteNameEntries(ctx, repoID, name, dirs)
		if err != nil {
			return discover.SearchPage{}, err
		}
		if len(es) > 0 {
			sortedByVersion(es)
			page.Hits = append(page.Hits, discover.Hit{Name: name, Latest: es[0].Version})
		}
	}
	if !page.Done {
		page.Cursor, _ = json.Marshal(searchCursor{After: found[len(found)-1]}) //nolint:errchkjson // a struct of a string always encodes
	}
	return page, nil
}

// Children implements [discover.Catalogue]: a package name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the stored indexes list of the name, newest first by apk's order (R-APK-005),
// each once with the size of its file in the first directory that lists it.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	es, err := a.nameRows(ctx, u, strings.TrimSpace(name))
	if err != nil {
		return discover.PackageInfo{}, err
	}
	if len(es) == 0 {
		// A repository looks no name up: the answer is what the stored indexes list, and says whether there are any (Q-CUR-287).
		st, repoID, err := a.passPort(u)
		if err != nil {
			return discover.PackageInfo{}, err
		}
		names, err := st.RemoteNames(ctx, repoID, SettingsOf(u.Settings()).MirrorDirectories, "", 1)
		info := discover.PackageInfo{Indexed: true, IndexesRead: len(names) > 0}
		if !info.IndexesRead {
			// None is read: the lookup names the directory a first read takes (Q-CUR-297).
			info.FirstIndex = firstIndex(u)
		}
		return info, err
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
// lists it, one per architecture. A version no stored index lists is not there.
func (a remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	es, err := a.nameRows(ctx, u, name)
	if err != nil {
		return formats.Probe{}, false, err
	}
	p := formats.Probe{Name: name, Version: v}
	for _, e := range es {
		if e.Version == v {
			p.Files = append(p.Files, formats.Path{Path: e.Dir + "/" + FileName(name, v)})
		}
	}
	return p, len(p.Files) > 0, nil
}
