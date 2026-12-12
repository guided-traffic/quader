package helm

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/observability"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/helm.md R-HELM-014, Q-HELM-19): a chart is looked up by its
// exact name over the rows of the stored index, which the lookup fills when stale; nothing else is read from the upstream. The search over
// the rows is R-HELM-014's and not built yet.
//
//	Package(name, filter) ─▶ u.Document(index.yaml): fresh, revalidated or fetched, its fill writing the rows ─▶ the chart's rows
//	VersionProbe(name, v) ─▶ the same ─▶ the version's archive (a probe, R-CUR-011)

// The sentences of the declaration (formats.CatalogueDeclaration).
const (
	noSearch = "the search over a remote's index is not built yet (R-HELM-014)"
	noLevels = "a chart name has no levels"
)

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
	if _, found, err := u.Document(ctx, fileIndex, ""); err != nil || !found {
		return "", nil, false, err
	}
	es, err := b.st.RemoteChartEntries(ctx, ider.RepositoryID(), name)
	if err != nil || len(es) == 0 {
		return "", nil, false, err
	}
	return name, es, true, nil
}

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchNone, SearchHint: discover.SearchHintNoSearch, LevelsReason: noLevels, Sizes: "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: not built yet.
func (remoteAdapter) Search(context.Context, discover.Upstream, discover.SearchQuery) (discover.SearchPage, error) {
	return discover.SearchPage{}, discover.ErrNotOffered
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
