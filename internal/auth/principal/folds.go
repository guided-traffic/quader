package principal

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// FillDisplayFolds writes the folded display name of at most limit users stored without it (rows of before migration 00349, a fixture
// inserted by SQL) and returns how many it wrote: `quader migrate` calls it until it returns 0 (ha-and-helm.md Q-HA-511). Until then
// such a user stands in the lists where its display name as stored puts it (Q-UI-2610).
func FillDisplayFolds(ctx context.Context, tx meta.Tx, limit int) (int, error) {
	qs := Queries(tx)
	rows, err := qs.IdentityDisplayFoldsPending(ctx, int32(min(limit, 1<<30))) //nolint:gosec // bounded above
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	p := q.IdentitySetDisplayFoldsParams{Ids: make([]string, len(rows)), DisplayFolds: make([]string, len(rows))}
	for i, r := range rows {
		p.Ids[i], p.DisplayFolds[i] = r.ID, textfold.Fold(r.DisplayName)
	}
	return len(rows), qs.IdentitySetDisplayFolds(ctx, p)
}
