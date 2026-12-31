//go:build integration

package postgres

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/textfold"
)

// TestR_DEB_030_TheSearchInTheControlDataReadsItsIndex holds the search in the control data of Debian packages (DebFindVersions) to the
// trigram index deb_binaries_control_trgm, as a custom and as a generic plan with sequential and plain index scans switched off, over ten rows,
// and the version found through it is the one whose control data holds the text in another case. The statement is read from the query file.
func TestR_DEB_030_TheSearchInTheControlDataReadsItsIndex(t *testing.T) {
	st := getStack(t)
	_, _, admin := migrated(t, st)
	ctx := context.Background()
	mustExec(t, admin, "SET search_path = quader, public")
	f := newM2Fixture(t, admin)
	repo := f.repo("deb-find", "deb", "local")
	var want int64
	for i := range 10 {
		name := fmt.Sprintf("tool-%d", i)
		pkg := scalar[int64](t, admin, `INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) RETURNING id`, repo, name)
		version := scalar[int64](t, admin, `INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease) VALUES ($1, '1.0', '1.0', '1.0', false) RETURNING id`, pkg)
		item := f.item(repo, "pool/"+name+"_1.0_all.deb", f.blob())
		mustExec(t, admin, `UPDATE items SET version_id = $2 WHERE id = $1`, item, version)
		text := "Package: " + name + "\nMaintainer: Zoe <zoe@example.org>\n"
		if i == 7 {
			text, want = "Package: "+name+"\nHomepage: https://Greeter.example.org\n", version
		}
		mustExec(t, admin, `INSERT INTO deb_binaries (item_id, repo_id, package, version, architecture, source, control) VALUES ($1, $2, $3, '1.0', 'all', $3, $4)`,
			item, repo, name, text)
	}
	mustExec(t, admin, "ANALYZE deb_binaries, items, repositories, project")
	// Ten rows are read as fast through the repository's key: without the plain index scans the plan shows what the pattern can read.
	mustExec(t, admin, "SET enable_seqscan = off")
	mustExec(t, admin, "SET enable_indexscan = off")

	find, order := statement(t, "deb_local.sql", "DebFindVersions")
	if args := []string{"repos", "needle", "max_rows"}; !slices.Equal(order, args) {
		t.Fatalf("DebFindVersions takes %v, want %v", order, args)
	}
	repos, needle := []string{scalar[string](t, admin, `SELECT p.key || '/' || r.key FROM repositories r JOIN project p ON p.id = r.project_id WHERE r.id = $1`, repo)}, textfold.Pattern("greeter")
	usesIndex := func(query string, args ...any) {
		t.Helper()
		rows, err := admin.Query(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if p := strings.Join(plan, "\n"); !strings.Contains(p, "Index Scan on deb_binaries_control_trgm") {
			t.Errorf("the search does not read deb_binaries_control_trgm:\n%s", p)
		}
	}
	usesIndex("EXPLAIN "+find, repos, needle, 10)
	if got := scalar[int64](t, admin, find, repos, needle, 10); got != want {
		t.Errorf("found the version %d, want %d", got, want)
	}
	mustExec(t, admin, "SET plan_cache_mode = force_generic_plan")
	mustExec(t, admin, "PREPARE deb_find(text[], text, bigint) AS "+find)
	usesIndex("EXPLAIN EXECUTE deb_find('{}', '', 10)")
}
