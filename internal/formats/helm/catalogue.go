package helm

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/index"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/helm.md R-HELM-014, Q-HELM-19): a chart is looked up by its
// exact name, and charts are searched by the words of their names, descriptions and keywords, over the rows of the stored index; nothing
// else is read from the upstream. The screen says the search's hint `helmIndex` under its field (Q-HELM-33).
//
//	Package(name, filter) ─▶ u.Document(index.yaml): the stored index, its fill having written the rows ─▶ the chart's rows
//	                         (none written: the chart's part of the index read, which is not stored, Q-CUR-289)
//	VersionProbe(name, v) ─▶ the same ─▶ the version's archive (a probe, R-CUR-011)
//	Search(words)         ─▶ the same ─▶ the names whose rows hold every word, by name ─▶ each chart's newest version

// noLevels is the declaration's reason for no levels (formats.CatalogueDeclaration).
const noLevels = "a chart name has no levels"

var (
	_ formats.Catalogue  = remoteAdapter{}
	_ discover.Catalogue = remoteAdapter{}
)

// Bind binds the format to the Host a replica built (the composition root calls it once per Host): the catalogue reads the rows of a
// remote's index through the data port, and its calls are handed an upstream and no Host.
func (f *Format) Bind(h formats.Host, _ *config.Config, _ *observability.Metrics) {
	if st, ok := h.FormatData(ID).(Store); ok && st != nil {
		f.port.Store(&portBox{st: st})
	}
}

// portBox holds the bound data port for an atomic pointer.
type portBox struct{ st Store }

// catalogueRows reads the stored index through u, filling it when stale, and the rows of the chart; found is false for a name that is
// none and for a chart the upstream's index does not list.
func (a remoteAdapter) catalogueRows(ctx context.Context, u discover.Upstream, name string) (string, []rows.RemoteEntry, bool, error) {
	name = strings.TrimSpace(name)
	// A name outside R-HELM-003 is no chart of any upstream: not found, not an error.
	if valid := names.Check(name) == nil; !valid {
		return "", nil, false, nil
	}
	b := a.f.port.Load()
	ider, ok := u.(discover.RepositoryIDer)
	if b == nil || !ok {
		return "", nil, false, errs.E(errs.Internal, errs.CodeInternal, "The catalogue of the Helm format has no data port or no repository to read.")
	}
	doc, found, err := u.Document(ctx, fileIndex, "")
	if err != nil || !found {
		return "", nil, false, err
	}
	// A name typed in another case finds the chart of the lower-case name, the case chart names are given in (Q-CUR-295).
	for _, n := range []string{name, strings.ToLower(name)} {
		es, err := b.st.RemoteChartEntries(ctx, ider.RepositoryID(), n)
		if err == nil && len(es) == 0 {
			// No fill has written the rows of the chart (a remote no client has read through yet): the index the catalogue read,
			// which it does not store (R-CUR-008), is read for the chart's part (Q-CUR-289).
			es, err = indexRows(doc, u.Base(), n)
		}
		if err != nil || len(es) > 0 {
			return n, es, err == nil && len(es) > 0, err
		}
		if n == strings.ToLower(n) {
			break
		}
	}
	return "", nil, false, nil
}

// indexRows are the rows of a chart of the upstream's index doc the remote has not stored.
func indexRows(doc []byte, remoteURL *url.URL, name string) ([]rows.RemoteEntry, error) {
	base, err := upstreamurl.Join(remoteURL)
	if err != nil {
		return nil, err
	}
	up, err := index.ReadChart(doc, base, name)
	if err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's index.yaml is no chart repository index Helm reads.",
			errs.WithCause(err))
	}
	es := make([]rows.RemoteEntry, 0, len(up.Entries))
	for i := range up.Entries {
		r, err := entryRow(&up.Entries[i])
		if err != nil {
			return nil, err
		}
		es = append(es, r)
	}
	return es, nil
}

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchIndex, SearchHint: discover.SearchHintHelmIndex, LevelsReason: noLevels, Sizes: "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: the search over the rows of the remote's stored index (searchIndex).
func (a remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	return a.searchIndex(ctx, u, q)
}

// searchCursor is the position of a search: the last name of the page before. A cursor that does not read starts from the first name.
type searchCursor struct {
	After string `json:"after"`
}

// searchIndex is the search over the rows of a remote's stored index (R-HELM-014, Q-HELM-19): the query's words, each a
// substring of a version's name, description or keywords without regard to case (textfold, R-HA-013) (of its name alone with
// NamesOnly), all of them of one version; the charts by
// name byte for byte, at most Limit a page; each hit with its newest version by Helm's order, that version's description and keywords,
// its `created` and its deprecation. Nothing is read from the upstream but through u.Document: an index the remote never stored finds
// nothing.
func (a remoteAdapter) searchIndex(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	var cur searchCursor
	if len(q.Cursor) > 0 {
		_ = json.Unmarshal(q.Cursor, &cur)
	}
	words := strings.Fields(q.Text)
	if len(words) == 0 {
		return discover.SearchPage{Total: -1, Done: true}, nil
	}
	b := a.f.port.Load()
	ider, ok := u.(discover.RepositoryIDer)
	if b == nil || !ok {
		return discover.SearchPage{}, errs.E(errs.Internal, errs.CodeInternal, "The catalogue of the Helm format has no data port or no repository to read.")
	}
	if _, _, err := u.Document(ctx, fileIndex, ""); err != nil {
		return discover.SearchPage{}, err
	}
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	found, err := b.st.RemoteSearch(ctx, ider.RepositoryID(), words, q.NamesOnly, cur.After, limit+1)
	if err != nil {
		return discover.SearchPage{}, err
	}
	page := discover.SearchPage{Total: -1, Done: len(found) <= limit}
	found = found[:min(len(found), limit)]
	for _, name := range found {
		es, err := b.st.RemoteChartEntries(ctx, ider.RepositoryID(), name)
		if err != nil {
			return discover.SearchPage{}, err
		}
		if h, ok := newestHit(name, es); ok {
			page.Hits = append(page.Hits, h)
		}
	}
	if !page.Done {
		page.Cursor, _ = json.Marshal(searchCursor{After: found[len(found)-1]}) //nolint:errchkjson // a struct of a string always encodes
	}
	return page, nil
}

// newestHit is a chart's hit: its newest version by Helm's order and what that version's entry says.
func newestHit(name string, es []rows.RemoteEntry) (discover.Hit, bool) {
	var best *rows.RemoteEntry
	var bestV version.Version
	for i := range es {
		v, err := version.Parse(es[i].Display)
		if err != nil {
			continue
		}
		if best == nil || version.Order(v, es[i].Created, bestV, best.Created) < 0 {
			best, bestV = &es[i], v
		}
	}
	if best == nil {
		return discover.Hit{}, false
	}
	var meta chart.Metadata
	_ = json.Unmarshal(best.Chart, &meta)
	h := discover.Hit{Name: name, Description: discover.CutText(meta.Description), Latest: best.Version, Updated: best.Created}
	h.Keywords = discover.CutKeywords(meta.Keywords)
	if meta.Deprecated {
		h.Flags = []string{"deprecated"}
	}
	return h, true
}

// Children implements [discover.Catalogue]: a chart name has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the upstream's index lists of the chart, in R-HELM-004's order, each with its
// `created` as its publication; the description is the newest version's. A version the chart deprecates is flagged deprecated.
func (a remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	chartName, es, found, err := a.catalogueRows(ctx, u, name)
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	type ranked struct {
		v    version.Version
		e    *rows.RemoteEntry
		meta chart.Metadata
	}
	all := make([]ranked, 0, len(es))
	for i := range es {
		v, err := version.Parse(es[i].Display)
		if err != nil {
			continue
		}
		r := ranked{v: v, e: &es[i]}
		_ = json.Unmarshal(es[i].Chart, &r.meta)
		all = append(all, r)
	}
	slices.SortStableFunc(all, func(x, y ranked) int { return version.Order(x.v, x.e.Created, y.v, y.e.Created) })
	versions := make([]discover.VersionFacts, len(all))
	for i, r := range all {
		versions[i] = discover.VersionFacts{Version: r.e.Version, Published: r.e.Created}
		if r.meta.Deprecated {
			versions[i].Flags = []string{"deprecated"}
		}
	}
	info := discover.PackageInfo{Found: true, Name: chartName}
	if len(all) > 0 {
		info.Description = all[0].meta.Description
	}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(versions, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): a version's archive, as the index lists it. The index
// does not say whether the version has a provenance file, so the probe names none. A version the index does not list is not there.
func (a remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	canon, ok := versionCanon{}.Canonical(v)
	if !ok {
		return formats.Probe{}, false, nil
	}
	chartName, es, found, err := a.catalogueRows(ctx, u, name)
	if err != nil || !found {
		return formats.Probe{}, false, err
	}
	for _, e := range es {
		if e.Version == canon {
			return formats.Probe{Name: chartName, Version: canon, Files: []formats.Path{{Path: ArchivePath(chartName, e.Display)}}}, true, nil
		}
	}
	return formats.Probe{}, false, nil
}
