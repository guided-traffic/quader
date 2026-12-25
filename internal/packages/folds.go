package packages

import (
	"context"
	"strings"
	"unicode"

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

// Insert inserts the package row of (repository, name) when it is missing, with the folds of its names, and reports whether it
// created it; a row that exists is left as it is, and the caller locks it next. A display name that is empty is the name. It is the
// one call of the statement that writes a package row, so no writer can leave a row the search does not find (Q-HA-571; the archtest
// rule R-HA-013 holds every other caller out), and none a row whose name holds a control character (Q-HA-1101).
func Insert(ctx context.Context, qs *q.Queries, repoID int64, name, displayName string) (bool, error) {
	if err := checkName(name); err != nil {
		return false, err
	}
	if displayName == "" {
		displayName = name
	}
	nameFold, displayFold, words := Folds(name, displayName)
	n, err := qs.InsertPackage(ctx, q.InsertPackageParams{
		RepoID: repoID, Name: name, DisplayName: displayName, NameFold: nameFold, DisplayFold: displayFold, SearchWords: words,
	})
	return n == 1, err
}

// checkName refuses a package name that holds a control character. No format's names do; the view of the packages and the findings rest
// on it, whose statements compare a row's repository, name and version as one text joined by U+001F.
func checkName(name string) error {
	if strings.ContainsFunc(name, unicode.IsControl) {
		return errs.RefusedField(errs.InvalidValue("name", errs.ReasonPlainText, "A package name holds no control character."))
	}
	return nil
}

// FillFolds writes the folds of at most limit packages that hold none (rows a step added the columns to or cleared, a fixture
// inserted by SQL, or a row a writer before Q-HA-571 stored with an empty fold) and returns how many it wrote: the migration Job calls it until it returns 0 (Q-HA-511).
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
