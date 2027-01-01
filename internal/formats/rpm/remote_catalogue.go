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
// remote through the data port, and its calls are handed an upstream and no Host. The port counts in the replica's metrics, since a job
// takes a snapshot too.
func (f *Format) Bind(h formats.Host, _ *config.Config, m *observability.Metrics) {
	a, ok := f.remote.(remoteAdapter)
	if !ok {
		return
	}
	if st, ok := h.FormatData(ID).(RemoteStore); ok && st != nil {
		a.port.Store(&portBox{st: st})
		if m != nil {
			st.BindRollbackCounter(rollbackCounter(m))
		}
	}
}

// metricRollbacks counts the roots of a remote whose upstream went back to older metadata (R-RPM-017).
const metricRollbacks = "quader_rpm_index_rollbacks_total"

// rollbackCounter registers the family on a replica's registry; its series leave with the repository (R-OPS-007).
func rollbackCounter(m *observability.Metrics) func(repo string) {
	repos := m.Repos()
	vec := m.NewCounterVec(metricRollbacks,
		"Stored metadata of an RPM remote's root older than the newest stored from the same address (R-RPM-017).", "repo")
	repos.DeleteOnForget(vec)
	return func(repo string) { vec.WithLabelValues(repos.Value(metricRollbacks, repo)).Inc() }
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

// CatalogueCaps implements [discover.Catalogue]: the roots are the one level (Q-UI-2394), each listing the names of its rows.
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchIndex, SearchHint: discover.SearchHintRpmIndex, Levels: []string{levelRoot}, Sizes: "perVersion",
	}, nil
}

// levelRoot is the kind of the catalogue's one level: a root of the tree, the folder that holds a repodata/ (Q-RPM-41).
const levelRoot = "root"

// searchCursor is the position of a search: the last name of the page before.
type searchCursor struct {
	After string `json:"after"`
}

// Search implements [discover.Catalogue]: the names of the parsed rows that hold every word of the query, of the root the query's level
// names or of every root, by name, each with its newest version.
func (a remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	words := strings.Fields(q.Text)
	if len(words) == 0 {
		return discover.SearchPage{Total: -1, Done: true}, nil
	}
	roots, err := levelRoots(q.Level)
	if err != nil {
		return discover.SearchPage{}, err
	}
	hits, next, done, err := a.names(ctx, u, roots, words, q.Cursor, pageLimit(q.Limit, discover.MaxSearchHits))
	if err != nil {
		return discover.SearchPage{}, err
	}
	return discover.SearchPage{Hits: hits, Total: -1, Cursor: next, Done: done}, nil
}

// levelRoots is the root a level names, none for the top of the catalogue; a level that is no root is the validation error.
func levelRoots(l discover.LevelRef) ([]string, error) {
	if len(l.Path) == 0 {
		return nil, nil
	}
	s, ok := (remoteAdapter{}).IndexLevel(l.Path)
	if !ok {
		return nil, errs.RefusedField(errs.InvalidValue("level", errs.ReasonUnknown, "A level of an RPM remote is a root of its tree, the folder that holds a repodata/."))
	}
	root, _ := rootOfSubject(s)
	return []string{root}, nil
}

// pageLimit is a call's limit within the bound.
func pageLimit(limit, bound int) int {
	if limit <= 0 || limit > bound {
		return bound
	}
	return limit
}

// names is a page of the names of the parsed rows of the roots (every root when none is named) that hold every word, after the cursor's
// last name, each with its newest version.
func (a remoteAdapter) names(ctx context.Context, u discover.Upstream, roots, words []string, c discover.Cursor, limit int) ([]discover.Hit, discover.Cursor, bool, error) {
	var cur searchCursor
	if len(c) > 0 {
		_ = json.Unmarshal(c, &cur) //nolint:errcheck // a cursor that does not read starts from the first name
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return nil, nil, false, err
	}
	found, err := st.RemoteSearch(ctx, repoID, roots, words, cur.After, limit+1)
	if err != nil {
		return nil, nil, false, err
	}
	done := len(found) <= limit
	found = found[:min(len(found), limit)]
	var hits []discover.Hit
	for _, name := range found {
		rs, err := st.RemoteNameRows(ctx, repoID, name, roots, nameRowsLimit)
		if err != nil {
			return nil, nil, false, err
		}
		if len(rs) > 0 {
			newestFirst(rs)
			hits = append(hits, discover.Hit{Name: name, Latest: rs[0].EVR})
		}
	}
	var next discover.Cursor
	if !done && len(found) > 0 {
		next, _ = json.Marshal(searchCursor{After: found[len(found)-1]}) //nolint:errchkjson // a struct of a string always encodes
	}
	return hits, next, done, nil
}

// Children implements [discover.Catalogue] (Q-UI-2394): the top lists the roots the remote names and those it holds a snapshot of, those
// whose primary is not parsed as Unread, so that the tab offers Read the index beside each; a root lists the names of its rows.
func (a remoteAdapter) Children(ctx context.Context, u discover.Upstream, rq discover.LevelRequest) (discover.LevelPage, error) {
	if len(rq.Level.Path) > 0 {
		roots, err := levelRoots(rq.Level)
		if err != nil {
			return discover.LevelPage{}, err
		}
		hits, next, done, err := a.names(ctx, u, roots, nil, rq.Cursor, pageLimit(rq.Limit, discover.MaxLevelEntries))
		if err != nil {
			return discover.LevelPage{}, err
		}
		return discover.LevelPage{Packages: hits, Total: -1, Cursor: next, Done: done}, nil
	}
	roots, unread, err := a.indexRoots(ctx, u)
	if err != nil {
		return discover.LevelPage{}, err
	}
	return discover.PageLevels(roots, unread, rq.Cursor, pageLimit(rq.Limit, discover.MaxLevelEntries)), nil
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
		// A repository looks no name up: the answer is what the parsed primaries list, says whether they list anything (Q-CUR-287), and
		// names the roots whose primary is not parsed (Q-CUR-297, Q-CUR-301).
		read, unread, err := a.unreadIndexes(ctx, u)
		return discover.PackageInfo{Indexed: true, IndexesRead: read, UnreadIndexes: unread}, err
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
// The answer is served when a row of a root in the scope lists the name. It is not known while a root of the scope has no snapshot or no
// rows of its snapshot yet; the check then asks rpm-remote-parse to fetch and parse what is missing through the background path, so that a
// retry decides, unless each such root was parsed before (NameAnswer.Former): those names answer until the parse of the renewed repomd.xml
// ended. An offline remote serves only what it stores (R-REPO-048 step 3, Q-RPM-200, Q-RPM-201): a package file of the name it
// holds serves it, and a root it stores no index of serves nothing; a stored index waits for its parse, which needs no upstream. A question
// of stored rows alone asks for no fetch and no parse (formats.NameQuery.StoredOnly).
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	var none formats.NameAnswer
	st, err := remotePortOf(h.FormatData(ID))
	if err != nil {
		return none, err
	}
	roots := scopeRoots(q)
	if len(roots) == 0 {
		return formats.NameAnswer{Known: true}, nil
	}
	// The state of the parses first, the rows after: a parse that ends in between is then found by its rows, and never read as parsed
	// without them.
	parsed, err := st.RemoteRootsParsed(ctx, q.Remote.ID, roots)
	if err != nil {
		return none, err
	}
	served := formats.NameAnswer{Served: true, Known: true}
	if rs, err := st.RemoteNameRows(ctx, q.Remote.ID, q.Name, roots, 1); err != nil {
		return none, err
	} else if len(rs) > 0 {
		return served, nil
	}
	state := map[string]rows.RootParsed{}
	for _, p := range parsed {
		state[p.Root] = p
	}
	missing := slices.DeleteFunc(slices.Clone(roots), func(r string) bool { return state[r].Parsed && !state[r].Renewed })
	if len(missing) > 0 && q.Offline {
		if missing, err = storedUnparsed(ctx, st, q.Remote.ID, missing); err != nil {
			return none, err
		}
		if held, err := st.RemoteHoldsName(ctx, q.Remote.ID, q.Name, roots); err != nil {
			return none, err
		} else if held {
			return served, nil
		}
	}
	out := formats.NameAnswer{Known: len(missing) == 0}
	if !q.Offline {
		for _, r := range roots {
			if state[r].Snapshot {
				out.Rests = append(out.Rests, formats.Path{Path: repoMDPath(r)})
			}
		}
	}
	if out.Known {
		return out, nil
	}
	if !slices.ContainsFunc(missing, func(r string) bool { return state[r].ParsedAt.IsZero() }) {
		for _, r := range missing {
			out.Former = append(out.Former, formats.FormerList{Path: formats.Path{Path: repoMDPath(r)}, ParsedAt: state[r].ParsedAt})
		}
	}
	if q.StoredOnly {
		return out, nil
	}
	// The parse of a repomd.xml no snapshot was taken of takes the snapshot first.
	renewed := slices.DeleteFunc(slices.Clone(missing), func(r string) bool { return !state[r].Renewed })
	if len(renewed) > 0 {
		if err := st.RenewRemoteRoots(ctx, q.Remote.ID, renewed); err != nil {
			return none, err
		}
	}
	return out, st.EnqueueRemoteParse(ctx, nil, q.Remote.ID, missing)
}

// scopeRoots are the roots the virtual repository of a question serves of its remote members (rpm.paths).
func scopeRoots(q formats.NameQuery) []string {
	var via struct {
		Paths []string `json:"paths"`
	}
	_ = json.Unmarshal(q.ViaSettings, &via) //nolint:errcheck // the service validated the member; one written around it lists no root
	return via.Paths
}

// RenewNames implements [formats.NameRenewer]: rpm-remote-parse asks for the repomd.xml of each root among docs again and parses what it
// names anew (R-RPM-018).
func (remoteAdapter) RenewNames(ctx context.Context, h formats.Host, q formats.NameQuery, docs []formats.Path) error {
	st, err := remotePortOf(h.FormatData(ID))
	if err != nil {
		return err
	}
	roots := make([]string, len(docs))
	for i, d := range docs {
		roots[i] = strings.TrimSuffix(strings.TrimSuffix(d.Path, repoMDPath("")), "/")
	}
	return st.RenewRemoteRoots(ctx, q.Remote.ID, roots)
}

// storedUnparsed keeps, of roots without parsed rows, those the remote stores an index of (Q-RPM-200): a root with a snapshot whose
// primary, in any of the forms its repomd.xml names (primary, primary_db, primary_zck), is stored. An offline remote reads no other, so a
// root without one lists no name. A snapshot that does not read, or names no primary, counts as stored.
func storedUnparsed(ctx context.Context, st RemoteStore, repoID int64, roots []string) ([]string, error) {
	var out []string
	for _, root := range roots {
		snap, found, err := st.RemoteRoot(ctx, nil, repoID, root)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		stored := true
		if paths := primariesOf(root, snap.RepoMD); len(paths) > 0 {
			if stored, err = st.RemoteStoresAny(ctx, repoID, paths); err != nil {
				return nil, err
			}
		}
		if stored {
			out = append(out, root)
		}
	}
	return out, nil
}

// primariesOf are the paths of the primary's forms a root's repomd.xml names below its root.
func primariesOf(root string, repoMD []byte) []string {
	md, err := readRepoMD(repoMD)
	if err != nil {
		return nil
	}
	var out []string
	for _, d := range md.Data {
		if d.Type == "primary" || strings.HasPrefix(d.Type, "primary_") {
			out = append(out, underRoot(root, d.Location))
		}
	}
	return out
}
