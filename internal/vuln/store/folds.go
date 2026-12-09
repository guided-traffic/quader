package store

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// PackageFold is vuln_finding.package_fold of a finding's package name: the name folded by Quader (textfold.Fold, ha-and-helm.md
// Q-HA-511), which the prefix and text filters of the lists compare (R-VULN-020). Every writer of a finding stores it.
func PackageFold(name string) string { return textfold.Fold(name) }

// FillFolds writes package_fold of at most limit findings that hold none (rows a step added the column to or cleared, or a fixture
// inserted by SQL) and returns how many it wrote: the migration Job calls it until it returns fewer than limit (app.TextFolds, Q-HA-511).
func FillFolds(ctx context.Context, tx meta.Tx, limit int) (int, error) {
	qs, err := queries(tx)
	if err != nil {
		return 0, err
	}
	rows, err := qs.VulnFindingFoldsPending(ctx, int32(min(limit, 1<<30))) //nolint:gosec // bounded above
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	p := q.VulnFindingFoldsSetParams{Ids: make([]string, len(rows)), PackageFolds: make([]string, len(rows))}
	for i, r := range rows {
		p.Ids[i], p.PackageFolds[i] = r.ID, PackageFold(r.PackageName)
	}
	return len(rows), qs.VulnFindingFoldsSet(ctx, p)
}
