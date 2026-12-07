package app

import (
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	"github.com/guided-traffic/quader/internal/formats"
	nugetformat "github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/qname"
)

// startNuGetSymbols builds the handler of the job nuget-symbol-index (formats/nuget.md R-NUGET-021) on a replica that claims jobs:
// the indexer over the NuGet data port, the item store (built later by the files area, so it is found when a run starts), the spool
// budget that decides which .pdb can never be spooled, and the counter of the packages that end with index_error (R-NUGET-028).
func (a *App) startNuGetSymbols(in infra, ports map[formats.ID]any) {
	st, ok := ports[nugetformat.ID].(*nugetdata.Store)
	if !ok {
		return
	}
	m := a.tele.metrics
	repos := m.Repos()
	failures := m.NewCounterVec("quader_nuget_symbol_index_failures_total",
		"NuGet symbol packages whose indexing ended with index_error, by reason (unparseable, too_large; R-NUGET-021, R-NUGET-028).",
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
		Log: a.log.With("component", "nuget-symbol-index"),
	}
	if in.blobs != nil {
		x.SpoolBudget = in.blobs.Spool().Budget()
	}
	a.nugetSymbols.set(x.Run)
}
