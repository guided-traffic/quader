//go:build integration

package postgres

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/dependents"
)

// TestR_API_086_TheWidestDependencyIsStored: the row with the longest name, kind and range, each of letters of four bytes that do not
// compress, fits the primary key and the index of package_dependencies (migration 00407), and the table refuses a name of 1,025 bytes.
// Integration in process against the stack's PostgreSQL, one database and one row of 2.3 KB; 0.2 s, most of it the migrations.
func TestR_API_086_TheWidestDependencyIsStored(t *testing.T) {
	st := getStack(t)
	cfg, _, admin := migrated(t, st)
	db, err := postgres.Open(ctxT(t, 30*time.Second), cfg, "it-dependency-names", meta.RoleWorker, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	repo := newM2Fixture(t, admin).repo("npm-widest", "npm", "local")
	pid := scalar[int64](t, admin, "INSERT INTO quader.packages (repo_id, name, display_name) VALUES ($1, 'p', 'p') RETURNING id", repo)
	vid := scalar[int64](t, admin, `INSERT INTO quader.package_versions (package_id, version, display_version, sort_key, prerelease)
		VALUES ($1, '1.0.0', '1.0.0', '1.0.0', false) RETURNING id`, pid)

	r := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // a test's letters, no secret
	wide := func(n int) string {
		out := make([]rune, n)
		for i := range out {
			out[i] = rune(0x20000 + r.IntN(0xA000)) // ideographs of four bytes
		}
		return string(out)
	}
	dep := dependents.Dependency{Name: wide(1024 / 4), Kind: wide(64), Range: wide(256)}
	if err := db.InTx(context.Background(), func(tx meta.Tx) error {
		qs, err := dependents.Queries(tx)
		if err != nil {
			return err
		}
		return dependents.Put(context.Background(), qs, vid, []dependents.Dependency{dep})
	}); err != nil {
		t.Fatalf("the widest row: %v", err)
	}
	if n := scalar[int64](t, admin, `SELECT octet_length(name) + octet_length(kind) + octet_length(range) FROM quader.package_dependencies
		WHERE version_id = $1`, vid); n != 1024+64*4+256*4 {
		t.Fatalf("the stored row holds %d bytes", n)
	}
	if _, err := admin.Exec(context.Background(), `UPDATE quader.package_dependencies SET name = repeat('n', 1025) WHERE version_id = $1`, vid); err == nil {
		t.Fatal("the table takes a name of 1,025 bytes")
	}
}
