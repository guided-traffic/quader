//go:build integration

package postgres

import (
	"context"
	"io/fs"
	"testing"

	_ "github.com/guided-traffic/quader/internal/formats/all" // registers every format
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta/postgres"
)

// TestR_AUTHZ_018_TheStepThatAddsTheKeyOfSpellings: the step that adds name_fold gives every stored claim the key its format's Fold
// writes with a new one, so the owners of a name hold for its other spellings whenever it was claimed; a claim of a format without a Fold
// and a name whose key is empty have none.
// Nine rows of a name each, under a second.
func TestR_AUTHZ_018_TheStepThatAddsTheKeyOfSpellings(t *testing.T) {
	_, _, admin := migrated(t, getStack(t))
	mustExec(t, admin, `SET search_path TO quader`)
	mustExec(t, admin, `DROP INDEX package_ownership_fold`)
	mustExec(t, admin, `ALTER TABLE package_ownership DROP COLUMN name_fold`)
	claims := []struct{ format, name string }{
		{"cran", "Data.Table"},
		{"go", "example.com/Acme/Kit-Core_v"},
		{"helm", "Acme-Kit_1.x"},
		{"pub", "Acme_Kit"},
		{"rubygems", "Acme-Kit_core.rb"},
		{"npm", "@Ac-me/Kit_core.js"},
		{"npm", "--"},
		{"npm", "Ünder-Kit"},
		{"nuget", "acme.kit"},
	}
	for _, c := range claims {
		mustExec(t, admin, `INSERT INTO package_ownership (domain, format, package_name, state) VALUES ('repo:1', $1, $2, 'claimed')`, c.format, c.name)
	}
	steps, err := fs.Glob(postgres.EmbeddedFS(), "*_package_ownership_fold.sql")
	if err != nil || len(steps) != 1 {
		t.Fatalf("the step: %v, %v", steps, err)
	}
	body, err := fs.ReadFile(postgres.EmbeddedFS(), steps[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.PgConn().Exec(context.Background(), string(body)).ReadAll(); err != nil {
		t.Fatalf("%s: %v", steps[0], err)
	}
	for _, c := range claims {
		want := ""
		if fold := catalog.Default().FoldOf(c.format); fold != nil {
			want = fold.Key(c.name)
		}
		if got := scalar[string](t, admin, `SELECT COALESCE(name_fold, '') FROM package_ownership WHERE format = $1 AND package_name = $2`, c.format, c.name); got != want {
			t.Errorf("%s %s has the key %q, want %q", c.format, c.name, got, want)
		}
	}
}
