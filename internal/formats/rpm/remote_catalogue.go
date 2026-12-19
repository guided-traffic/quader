package rpm

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, R-RPM-016, Q-RPM-60): the rows rpm-remote-parse read of the primary
// of every root the remote holds a snapshot of. A package is looked up by its exact name and searched by the words of its name; nothing
// else is read from the upstream, and a root nobody asked for is not known. A version is an <EVR> (R-RPM-004), newest first by rpm's
// order; its files are its packages in every root and architecture.
//
//	Package(name)         ─▶ the name's rows of every parsed root ─▶ one version per <EVR>, newest first
//	VersionProbe(name, v) ─▶ the same ─▶ every file of the version (a probe, R-CUR-011)
//	Search(words)         ─▶ the names that hold every word, by name ─▶ each name's newest version

// nameRowsLimit bounds the rows the catalogue reads of one name: a name has one row per root, architecture and version.
const nameRowsLimit = 10000

var (
	_ formats.Catalogue     = remoteAdapter{}
	_ discover.Catalogue    = remoteAdapter{}
	_ formats.NameServer    = remoteAdapter{}
	_ formats.VersionProber = remoteAdapter{}
)

// Bind binds the format to the Host a replica built (the composition root calls it once per Host): the catalogue reads the rows of a
// remote through the data port, and its calls are handed an upstream and no Host.
func (f *Format) Bind(h formats.Host, _ *config.Config, _ *observability.Metrics) {
	a, ok := f.remote.(remoteAdapter)
	if !ok {
		return
	}
	if st, ok := h.FormatData(ID).(RemoteStore); ok && st != nil {
		a.port.Store(&portBox{st: st})
	}
}

// passPort is the data port and the repository of an upstream a catalogue call is handed.
func (a remoteAdapter) passPort(u discover.Upstream) (RemoteStore, int64, error) {
	b := a.port.Load()
	ider, ok := u.(discover.RepositoryIDer)
	if b == nil || !ok {
		return nil, 0, errs.E(errs.Internal, errs.CodeInternal, "The catalogue of the rpm format has no data port or no repository to read.")
	}
	return b.st, ider.RepositoryID(), nil
}

// nameRows reads the rows of a name, newest version first.
func (a remoteAdapter) nameRows(ctx context.Context, u discover.Upstream, name string) ([]rows.RemotePackage, error) {
	if !rpmver.ValidName(name) {
		return nil, nil
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return nil, err
	}
	rs, err := st.RemoteNameRows(ctx, repoID, name, nil, nameRowsLimit)
	if err != nil {
		return nil, err
	}
	newestFirst(rs)
	return rs, nil
}

// newestFirst orders rows by <EVR>, newest first by rpm's order, then by path.
func newestFirst(rs []rows.RemotePackage) {
	slices.SortStableFunc(rs, func(x, y rows.RemotePackage) int {
		if c := rpmver.CompareEVR(rpmver.ParseEVR(y.EVR), rpmver.ParseEVR(x.EVR)); c != 0 {
			return c
		}
		return strings.Compare(x.Path, y.Path)
	})
}

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchIndex, SearchHint: discover.SearchHintRpmIndex,
		LevelsReason: "a remote's tree has roots of every release and architecture; the catalogue lists packages by name", Sizes: "perVersion",
	}, nil
}

// searchCursor is the position of a search: the last name of the page before.
type searchCursor struct {
	After string `json:"after"`
}

// Search implements [discover.Catalogue]: the names of the parsed rows that hold every word of the query, by name, each with its newest
// version.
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
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	found, err := st.RemoteSearch(ctx, repoID, words, cur.After, limit+1)
	if err != nil {
		return discover.SearchPage{}, err
	}
	page := discover.SearchPage{Total: -1, Done: len(found) <= limit}
	found = found[:min(len(found), limit)]
	for _, name := range found {
		rs, err := st.RemoteNameRows(ctx, repoID, name, nil, nameRowsLimit)
		if err != nil {
			return discover.SearchPage{}, err
		}
		if len(rs) > 0 {
			newestFirst(rs)
			page.Hits = append(page.Hits, discover.Hit{Name: name, Latest: rs[0].EVR})
		}
	}
	if !page.Done && len(found) > 0 {
		page.Cursor, _ = json.Marshal(searchCursor{After: found[len(found)-1]}) //nolint:errchkjson // a struct of a string always encodes
	}
	return page, nil
}

// Children implements [discover.Catalogue]: the catalogue lists packages by name and has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the parsed rows list of the name, newest first, each once with the size of its
// first file.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if !rpmver.ValidName(strings.TrimSpace(name)) {
		return discover.PackageInfo{}, formats.NameShapeError("A package's name as rpm writes it: letters, digits and ._+- after a letter or a " +
			"digit, for example bash or python3-libs.")
	}
	rs, err := a.nameRows(ctx, u, strings.TrimSpace(name))
	if err != nil {
		return discover.PackageInfo{}, err
	}
	if len(rs) == 0 {
		// A repository looks no name up: the answer is what the parsed primaries list, and says whether they list anything (Q-CUR-287).
		st, repoID, err := a.passPort(u)
		if err != nil {
			return discover.PackageInfo{}, err
		}
		some, err := st.RemoteSearch(ctx, repoID, nil, "", 1)
		info := discover.PackageInfo{Indexed: true, IndexesRead: len(some) > 0}
		if !info.IndexesRead {
			// None is read: the lookup names the root a first read takes (Q-CUR-297).
			info.FirstIndex = firstIndex(u)
		}
		return info, err
	}
	var versions []discover.VersionFacts
	for i, r := range rs {
		if i > 0 && rs[i-1].EVR == r.EVR {
			continue
		}
		versions = append(versions, discover.VersionFacts{Version: r.EVR, Size: r.Size})
	}
	info := discover.PackageInfo{Found: true, Name: strings.TrimSpace(name)}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(versions, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): every file of the version the parsed rows list, one
// per root and architecture. A version no row lists is not there.
func (a remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	rs, err := a.nameRows(ctx, u, name)
	if err != nil {
		return formats.Probe{}, false, err
	}
	p := formats.Probe{Name: name, Version: v}
	for _, r := range rs {
		if r.EVR == v {
			p.Files = append(p.Files, formats.Path{Path: r.Path})
		}
	}
	return p, len(p.Files) > 0, nil
}

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member (R-RPM-018, Q-RPM-58): RPM has no
// document per package, so the check reads the parsed rows of the roots the virtual repository serves of its remote members, its
// rpm.paths (R-RPM-019). A virtual that lists none serves no package of the remote.
//
// served is true when a row of a root in the scope lists the name. known is false while a root of the scope has no snapshot or no rows
// of its snapshot yet; the check then asks rpm-remote-parse to fetch and parse what is missing through the background path, so that a
// retry decides.
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (served, known bool, err error) {
	st, err := remotePortOf(h.FormatData(ID))
	if err != nil {
		return false, false, err
	}
	var via struct {
		Paths []string `json:"paths"`
	}
	_ = json.Unmarshal(q.ViaSettings, &via) //nolint:errcheck // the service validated the member; one written around it lists no root
	roots := via.Paths
	if len(roots) == 0 {
		return false, true, nil
	}
	rs, err := st.RemoteNameRows(ctx, q.Remote.ID, q.Name, roots, 1)
	if err != nil || len(rs) > 0 {
		return len(rs) > 0, err == nil, err
	}
	parsed, err := st.RemoteRootsParsed(ctx, q.Remote.ID, roots)
	if err != nil {
		return false, false, err
	}
	done := map[string]bool{}
	for _, p := range parsed {
		done[p.Root] = p.Parsed
	}
	var missing []string
	for _, r := range roots {
		if !done[r] {
			missing = append(missing, r)
		}
	}
	if len(missing) == 0 {
		return false, true, nil
	}
	return false, false, st.EnqueueRemoteParse(ctx, nil, q.Remote.ID, missing)
}
