package report

import (
	"context"

	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// judgements judges the runtimes the holders declare against the release lines of the source eol on the server's day (R-VULN-038,
// Q-VULN-304), by holder: at most two statements per answer, the needs of the holders and, when they declare any, the lines of their
// products (R-VULN-039's cost rule). The needs are package_runtimes' for a format that keeps them there, and for OCI the kubeVersion of
// the charts the tags stand for (Q-VULN-340). Nil for a format whose versions declare no runtime.
func (s *Service) judgements(ctx context.Context, format string, holders []store.Candidate) (map[holderKey]runtimeeol.Judgement, error) {
	if len(holders) == 0 {
		return nil, nil
	}
	products, read := runtimes.ProductsOf(format), s.st.RuntimeNeeds
	if facts := runtimes.FactProductsOf(format); len(facts) > 0 {
		products, read = facts, s.st.ChartRuntimeNeeds
	}
	if len(products) == 0 {
		return nil, nil
	}
	needs, err := read(ctx, holders)
	if err != nil || len(needs) == 0 {
		return nil, err
	}
	lines, err := s.st.RuntimeLines(ctx, products)
	if err != nil {
		return nil, err
	}
	byHolder := map[holderKey][]runtimeeol.Need{}
	for _, n := range needs {
		k := holderKey{n.RepoID, gradeKey{Name: n.Name, Version: n.Version}}
		byHolder[k] = append(byHolder[k], n.Need)
	}
	today := s.now()
	out := make(map[holderKey]runtimeeol.Judgement, len(byHolder))
	for k, ns := range byHolder {
		out[k] = runtimeeol.Judge(ns, lines, today)
	}
	return out, nil
}
