package packages

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// Folds are what the search reads of a package's names (api-and-ui.md R-API-064, ha-and-helm.md Q-HA-511): the folded name and display
// name, and the words of both (textfold.Words), space separated, of which the stored vector packages.name_words is built. The words of
// a display name that folds to the name are the name's, so they are not repeated.
func Folds(name, displayName string) (nameFold, displayFold, words string) {
	nameFold, displayFold, words = textfold.Fold(name), textfold.Fold(displayName), textfold.WordText(name)
	if displayFold != nameFold {
		if w := textfold.WordText(displayName); w != "" {
			words += " " + w
		}
	}
	return nameFold, displayFold, words
}

// FillFolds writes the folds of at most limit packages that hold none (rows a step added the columns to or cleared, or a fixture
// inserted by SQL) and returns how many it wrote: the migration Job calls it until it returns 0 (Q-HA-511).
func FillFolds(ctx context.Context, tx meta.Tx, limit int) (int, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return 0, errs.E(errs.Internal, errs.CodeInternal, "packages: the transaction is not a PostgreSQL transaction")
	}
	qs := q.New(ptx)
	rows, err := qs.PackageFoldsPending(ctx, int32(min(limit, 1<<30))) //nolint:gosec // bounded above
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	p := q.SetPackageFoldsParams{
		Ids: make([]int64, len(rows)), NameFolds: make([]string, len(rows)), DisplayFolds: make([]string, len(rows)),
		Words: make([]string, len(rows)),
	}
	for i, r := range rows {
		p.Ids[i] = r.ID
		p.NameFolds[i], p.DisplayFolds[i], p.Words[i] = Folds(r.Name, r.DisplayName)
	}
	return len(rows), qs.SetPackageFolds(ctx, p)
}
