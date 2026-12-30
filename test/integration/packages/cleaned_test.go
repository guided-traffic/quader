//go:build integration

package packages

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages"
	deprows "github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_ARCH_028_WhatAPackageSaysOfItselfIsStoredCleaned: a version whose attributes, properties, dependencies and runtime hold U+0000 and
// bytes that are no UTF-8 is written by the shared writers in one transaction and reads back with U+FFFD in their place, and a property of
// 3,000 characters with its first 2,400 (R-STOR-020). In process, without a replica: one version, one file row, 3 KB; about 0.05 s beside
// the stack.
func TestR_ARCH_028_WhatAPackageSaysOfItselfIsStoredCleaned(t *testing.T) {
	st, ctx := testenv.NewStack(t, testenv.StackOptions{Name: "cleaned"}), context.Background()
	st.Repository("npm-local", "local", "npm", `{}`)
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'npm-local'`)
	st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, 1)`,
		bytes.Repeat([]byte{1}, 32), make([]byte, 20), make([]byte, 16), make([]byte, 64))
	item := st.Number(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) VALUES ($1, 'a.tgz', '', 'file', $2, 1) RETURNING id`,
		repo, bytes.Repeat([]byte{1}, 32))
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "cleaned", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		w, err := packages.NewWriter(tx, "npm.")
		if err != nil {
			return err
		}
		pkg, _, err := w.EnsureLocked(ctx, repo, "a", "a")
		if err != nil {
			return err
		}
		id, err := w.InsertVersion(ctx, pkg, packages.NewVersion{
			Version: "1.0.0", LeadItem: item, SortKey: []byte{1}, Attributes: json.RawMessage("{\"description\":\"a\\u0000b\\ud83d\",\"author\":\"Caf\xe9\"}"),
		})
		if err != nil {
			return err
		}
		if err := w.SetProperties(ctx, item, map[string]string{"npm.license": "MIT\x00", "npm.long": strings.Repeat("ü", 3000)}); err != nil {
			return err
		}
		qs, err := deprows.Queries(tx)
		if err != nil {
			return err
		}
		if err := deprows.Put(ctx, qs, id, []deprows.Dependency{{Name: "b\x00", Kind: "k\xff", Range: "@ https://e.test/\x00\xe9"}}); err != nil {
			return err
		}
		return runtimes.Put(ctx, qs, id, []runtimes.Need{{Product: "nodejs", Declared: ">=20\x00\xff"}})
	}); err != nil {
		t.Fatalf("a version with text the database refuses is not stored: %v", err)
	}
	for _, c := range []struct{ query, want string }{
		{`SELECT (attributes ->> 'description') || '|' || (attributes ->> 'author') FROM package_versions`, "a\uFFFDb\uFFFD|Caf\uFFFD"},
		{`SELECT key || '|' || value FROM item_properties WHERE key = 'npm.license'`, "npm.license|MIT\uFFFD"},
		{`SELECT value FROM item_properties WHERE key = 'npm.long'`, strings.Repeat("ü", 2400)},
		{`SELECT name || '|' || kind || '|' || range FROM package_dependencies`, "b\uFFFD|k\uFFFD|@ https://e.test/\uFFFD\uFFFD"},
		{`SELECT product || '|' || declared FROM package_runtimes`, "nodejs|>=20\uFFFD\uFFFD"},
	} {
		if got := st.Text(c.query); got != c.want {
			t.Errorf("%s = %q, want %q", c.query, got, c.want)
		}
	}
}
