package store

import (
	"context"
	"errors"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

var errForeignTx = errors.New("vuln/store: the transaction is not one of internal/meta/postgres")

// Enforce reads what the refusal of a download needs beyond the item lookup (R-VULN-016).
type Enforce struct{ run meta.Runner }

// NewEnforce returns the reader on a transaction runner.
func NewEnforce(run meta.Runner) *Enforce { return &Enforce{run: run} }

// VersionNames are the package name and the version of a stored version, and whether a copy brought files of it
// out of a remote (package_versions.fetched, R-VULN-010).
type VersionNames struct {
	Package, Version string
	Fetched          bool
}

// VersionNames returns the names and the mark of a stored version (package_versions.id), for the text of a refusal and for the
// missing-data rule (R-VULN-010). found is false when the version is gone.
func (s *Enforce) VersionNames(ctx context.Context, versionID int64) (names VersionNames, found bool, err error) {
	err = s.run.InTx(ctx, func(tx meta.Tx) error {
		ptx, ok := postgres.Unwrap(tx)
		if !ok {
			return errForeignTx
		}
		rows, err := q.New(ptx).GetVersionNames(ctx, versionID)
		if err != nil || len(rows) == 0 {
			return err
		}
		names, found = VersionNames{Package: rows[0].PackageName, Version: rows[0].Version, Fetched: rows[0].Fetched}, true
		return nil
	})
	return names, found, err
}
