package app

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/cluster"
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	nugetformat "github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/qname"
)

// startNuGetSymbols builds the handlers of the jobs nuget-symbol-index (formats/nuget.md R-NUGET-021), nuget-nuspec-extract (Q-NUGET-193)
// and nuget-reindex (R-NUGET-025) on a replica that claims jobs: the indexer over the NuGet data port, the item store (built later by the
// files area, so it is found when a run starts), the spool budget that decides which file can never be spooled, the push's package reader limits, and the counter of the
// packages that end with index_error (R-NUGET-028); the extraction of a copied version's .nuspec with the push's package reader limits;
// the reindex clears index_error and queues the indexing again.
func (a *App) startNuGetSymbols(in infra, ports map[formats.ID]any) {
	st, ok := ports[nugetformat.ID].(*nugetdata.Store)
	if !ok {
		return
	}
	m := a.tele.metrics
	repos := m.Repos()
	failures := m.NewCounterVec("quader_nuget_symbol_index_failures_total",
		"NuGet symbol packages whose indexing ended with index_error, by reason (unparseable, no_assembly, too_large; R-NUGET-021, R-NUGET-028).",
		"repo", "reason")
	repos.DeleteOnForget(failures) // the series leave with the repository (R-OPS-007)
	x := &nugetdata.Indexer{
		Store: st,
		Items: func() nugetdata.ItemStore {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
		Failed: func(repo qname.Repo, reason string) {
			failures.WithLabelValues(repos.Value("quader_nuget_symbol_index_failures_total", repo.String()), reason).Inc()
		},
		Limits: nugetformat.ArchiveLimits(a.cfg.NuGet),
		Log:    a.log.With("component", "nuget-symbol-index"),
	}
	if in.blobs != nil {
		x.SpoolBudget = in.blobs.Spool().Budget()
	}
	a.nugetSymbols.set(x.Run)
	a.nugetNuspec.set(a.nuspecExtractor(st).Run)
	a.nugetReindex.set(nugetdata.ReindexHandler(st, nugetformat.StoredPackages(a.cfg.NuGet), nugetRaised(in.signals)))
}

// nuspecExtractor builds the extraction of a copied version's .nuspec over the NuGet data port, with the item store (built later by the
// files area, so it is found when an extraction starts) and the push's package reader limits.
func (a *App) nuspecExtractor(st *nugetdata.Store) *nugetdata.NuspecExtractor {
	return &nugetdata.NuspecExtractor{
		Store: st,
		Items: func() nugetdata.NuspecItemStore {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
		Limits: nugetformat.ArchiveLimits(a.cfg.NuGet),
		Log:    a.log.With("component", "nuget-nuspec-extract"),
	}
}

// bindNuGetNuspec gives the NuGet data port, on every replica that reads blobs, the extraction a copy from a remote runs in its request
// for its first versions once it committed (formats/nuget.md Q-NUGET-193); the job nuget-nuspec-extract does the rest.
func (a *App) bindNuGetNuspec(in infra, ports map[formats.ID]any) {
	if st, ok := ports[nugetformat.ID].(*nugetdata.Store); ok && in.blobs != nil {
		st.BindNuspecExtractor(a.nuspecExtractor(st))
	}
}

// nugetRaised attaches the early-eviction signal of a package whose revision the reindex raised, as the package writer does for a
// raised package (Q-ARCH-259); without signals it attaches none, and the merged documents are still validated by revision.
func nugetRaised(sig *cluster.Signals) nugetdata.Raised {
	if sig == nil {
		return nil
	}
	return func(tx meta.Tx, repoID int64, name string) {
		sig.Notify(tx, catalog.MetadataChangedArea, catalog.PackageChanged(repoID, name))
	}
}

// packageRaised attaches the same signal to a package the package writer's function of a data port or a job raised ([packages.Describe]).
func packageRaised(sig *cluster.Signals) packages.Raised {
	if sig == nil {
		return nil
	}
	return func(_ context.Context, tx meta.Tx, pkg packages.Ref) error {
		sig.Notify(tx, catalog.MetadataChangedArea, catalog.PackageChanged(pkg.RepoID, pkg.Name))
		return nil
	}
}

// nugetSymbolLagMetric is the gauge of R-NUGET-028.
const nugetSymbolLagMetric = "quader_nuget_symbol_index_lag_seconds"

// registerNuGetSymbolLag adds quader_nuget_symbol_index_lag_seconds{repo} to the gauges read from PostgreSQL once per
// metrics.db_gauge_interval (Q-OPS-18), on every replica with the main pool: per local NuGet repository the age of the oldest symbol
// package that waits for its indexing, 0 where none waits (Q-NUGET-181). The label is the capped repository label (R-OPS-007); the
// repositories beyond the cap share "_other" with the largest of their values.
func (a *App) registerNuGetSymbolLag(ports map[formats.ID]any) {
	if a.sub.Shell || !a.sub.MainPool {
		return
	}
	st, ok := ports[nugetformat.ID].(*nugetdata.Store)
	if !ok {
		return
	}
	repos := a.tele.metrics.Repos()
	a.tele.metrics.DBGauges().Add(nugetSymbolLagSource(st.SymbolIndexLags, func(r qname.Repo) string {
		return repos.Value(nugetSymbolLagMetric, r.String())
	}))
}

// nugetSymbolLagSource is the gauge source over the read of the rows and the label of a repository.
func nugetSymbolLagSource(read func(context.Context) ([]nugetdata.SymbolIndexLag, error), label func(qname.Repo) string) observability.GaugeSource {
	desc := prometheus.NewDesc(nugetSymbolLagMetric,
		"Age in seconds of the oldest NuGet symbol package of a local repository that waits for its indexing (no indexed_at), from "+
			"PostgreSQL; 0 when none waits (R-NUGET-028). Aggregate with max across replicas.", []string{"repo"}, nil)
	return observability.GaugeSource{
		Name: "nuget-symbol-index-lag", Descs: []*prometheus.Desc{desc},
		Collect: func(ctx context.Context) ([]prometheus.Metric, error) {
			rows, err := read(ctx)
			if err != nil {
				return nil, err
			}
			byLabel := nugetdata.LagByLabel(rows, label)
			out := make([]prometheus.Metric, 0, len(byLabel))
			for l, v := range byLabel {
				out = append(out, prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, v, l))
			}
			return out, nil
		},
	}
}
