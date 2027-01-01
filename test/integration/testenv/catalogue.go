package testenv

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// CatalogueContent is the fingerprint of what the Bastions' catalogue shows of a package (bastion.md R-BAS-105), "" for a package it holds
// nothing of: the catalogue renders the package again when it changes, and only then.
func (s *Stack) CatalogueContent(tb testing.TB, format, name string) string {
	tb.Helper()
	db, err := postgres.Open(context.Background(), s.DatabaseConfig(), "testenv", "worker", Quiet())
	if err != nil {
		tb.Fatal(err)
	}
	defer db.Close()
	facts, err := catalogue.NewDB(db).PackageFacts(context.Background())
	if err != nil {
		tb.Fatal(err)
	}
	return facts[catalogue.PackageKey{Format: format, Name: name}].Content
}
