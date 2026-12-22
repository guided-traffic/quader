package app

import (
	"context"
	"log/slog"

	"github.com/guided-traffic/quader/internal/auth/principal"
	ansibledata "github.com/guided-traffic/quader/internal/formatdata/ansible"
	npmdata "github.com/guided-traffic/quader/internal/formatdata/npm"
	nugetdata "github.com/guided-traffic/quader/internal/formatdata/nuget"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages"
	vulnstore "github.com/guided-traffic/quader/internal/vuln/store"
)

// textFoldBatch is how many rows one transaction of a fill folds.
const textFoldBatch = 500

// textFold is one fill of TextFolds: a batch writes the folded text of at most limit rows stored without it and returns how many.
type textFold struct {
	what  string
	batch func(ctx context.Context, tx meta.Tx, limit int) (int, error)
}

// textFolds are the columns whose text Quader folds in Go (ha-and-helm.md Q-HA-511), each with the fill of the rows stored without
// it. The composition root alone imports a format's data package, so the list is here.
func textFolds() []textFold {
	return []textFold{
		{"package names", packages.FillFolds},
		{"display names of users", principal.FillDisplayFolds},
		{"Ansible collection search vectors", ansibledata.FillCollectionSearch},
		{"Ansible role search vectors", ansibledata.FillRoleSearch},
		{"NuGet search fields", nugetdata.FillSearchFields},
		{"npm search vectors", npmdata.FillSearch},
		{"package names of vulnerability findings", vulnstore.FillFolds},
		{"file names", items.FillFolds},
	}
}

// TextFolds is MigrateOptions.Folds: every run of `quader migrate` writes the folded text of the rows a step added a folded column
// to or cleared one of (the database cannot fold, so a change of a fold's rule reaches the stored rows only here), in batches of
// textFoldBatch rows, one transaction each, under the migration lock (Q-HA-511). A run with nothing to fill reads one empty batch per column.
func TextFolds(log *slog.Logger) func(ctx context.Context, s *postgres.MigrationSession) error {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return func(ctx context.Context, s *postgres.MigrationSession) error {
		for _, f := range textFolds() {
			total := 0
			for {
				var n int
				if err := s.InTx(ctx, func(tx meta.Tx) (err error) {
					n, err = f.batch(ctx, tx, textFoldBatch)
					return err
				}); err != nil {
					return err
				}
				total += n
				if n < textFoldBatch {
					break
				}
			}
			if total > 0 {
				log.Info("folded the stored text", "what", f.what, "rows", total)
			}
		}
		return nil
	}
}
