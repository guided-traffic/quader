//go:build integration

package postgres

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestR_TF_024_TheDocumentationStatementsReadTheirIndexes holds two statements of the Terraform providers' documentation sets
// (formats/terraform.md R-TF-023, R-TF-024) to what they read, on 1,000 seeded pages of about 100 bytes: the search by a resource's name
// (TerraformDocFind, Q-TF-82) reads the pages through the partial index tf_doc_pages_names (00272), as a custom and as a generic plan,
// finds a remote's provider (<hostname>/<namespace>/<type>) as a published one and answers the versions stored last first (Q-API-569);
// the task describe's selection (TerraformDocSetsToResume, Q-TF-116) names the registry sets in part whose version is live, whose fetch
// is not queued or running and whose take-ups are not spent, and no other. The statements are read from the query files, so the test follows them.
func TestR_TF_024_TheDocumentationStatementsReadTheirIndexes(t *testing.T) {
	st := getStack(t)
	ensureRuntimeRole(t, st)
	_, _, admin := migrated(t, st)
	ctx := context.Background()
	mustExec(t, admin, "SET search_path = quader, public")
	f := &m2Fixture{t: t, admin: admin}
	remote := f.repo("tf-docs-remote", "terraform", "remote")
	local := f.repo("tf-docs-local", "terraform", "local")

	// version writes a provider version's rows: the generic package and version, tf_versions and its set with pages resources
	// r<i>_<j> of about 100 bytes; it returns the generic version id.
	version := func(repo int64, name, ver, source string, pages, listed int) int64 {
		t.Helper()
		mustExec(t, admin, `INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, repo, name)
		mustExec(t, admin, `INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
			SELECT id, $3, $3, $4, false FROM packages WHERE repo_id = $1 AND name = $2`, repo, name, ver, []byte(ver))
		id := scalar[int64](t, admin, `SELECT pv.id FROM package_versions pv JOIN packages p ON p.id = pv.package_id
			WHERE p.repo_id = $1 AND p.name = $2 AND pv.version = $3`, repo, name, ver)
		mustExec(t, admin, `INSERT INTO tf_versions (repo_id, name, version, kind, sort_key, published_by) VALUES ($1, $2, $3, 'provider', $4, '')`,
			repo, name, ver, []byte(ver))
		mustExec(t, admin, `INSERT INTO tf_doc_sets (repo_id, name, version, source, pages, listed) VALUES ($1, $2, $3, $4, $5, $6)`,
			repo, name, ver, source, pages, listed)
		mustExec(t, admin, `INSERT INTO tf_doc_pages (repo_id, name, version, kind, slug, title, body)
			SELECT $1, $2, $3, 'resources', 'r' || $4::bigint || '_' || g, 'r' || g, repeat('x', 90) FROM generate_series(1, $5::int) g`,
			repo, name, ver, id, pages)
		return id
	}
	// 50 complete sets of 20 pages and one local provider: about 1,000 pages.
	var ids []int64
	for i := range 50 {
		ids = append(ids, version(remote, fmt.Sprintf("registry.opentofu.org/acme/p%d", i), "1.0.0", "registry", 20, 20))
	}
	aws := version(local, "hashicorp/aws", "6.0.0", "publish", 20, 20)
	mustExec(t, admin, `INSERT INTO tf_doc_pages (repo_id, name, version, kind, slug, title, body) VALUES ($1, 'hashicorp/aws', '6.0.0',
		'resources', 's3_bucket', 'aws_s3_bucket', 'x')`, local)
	// The sets of the task's selection: in part (selected), in part with its take-ups spent, in part with its version in the trash, in
	// part with its fetch running, in part beyond the bound of a set (complete as far as a set goes).
	partial := version(remote, "registry.opentofu.org/acme/partial", "1.0.0", "registry", 2, 5)
	spent := version(remote, "registry.opentofu.org/acme/spent", "1.0.0", "registry", 2, 5)
	mustExec(t, admin, `UPDATE tf_doc_sets SET resumes = 5 WHERE name = 'registry.opentofu.org/acme/spent'`)
	trashed := version(remote, "registry.opentofu.org/acme/trashed", "1.0.0", "registry", 2, 5)
	mustExec(t, admin, `UPDATE package_versions SET trashed_at = now() WHERE id = $1`, trashed)
	version(remote, "registry.opentofu.org/acme/running", "1.0.0", "registry", 2, 5)
	mustExec(t, admin, `INSERT INTO job (id, kind, queue, state, dedup_key, dedup_mode) VALUES (gen_random_uuid(), 'terraform-provider-docs',
		'index', 'running', 'terraform-docs:' || $1::bigint || ':registry.opentofu.org/acme/running:1.0.0', 'coalesce')`, remote)
	mustExec(t, admin, `UPDATE tf_doc_sets SET pages = 5000, listed = 6000 WHERE name = 'registry.opentofu.org/acme/p0'`)
	mustExec(t, admin, "ANALYZE tf_doc_pages")
	mustExec(t, admin, "ANALYZE tf_doc_sets")
	if n := scalar[int64](t, admin, "SELECT count(*) FROM tf_doc_pages"); n < 1000 {
		t.Fatalf("%d pages seeded, want at least 1,000", n)
	}

	explain := func(t *testing.T, query string, args ...any) string {
		t.Helper()
		rows, err := admin.Query(ctx, "EXPLAIN (FORMAT TEXT) "+query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var lines []string
		for rows.Next() {
			var l string
			if err := rows.Scan(&l); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, l)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return strings.Join(lines, "\n")
	}
	ids64 := func(t *testing.T, query string, args ...any) []int64 {
		t.Helper()
		rows, err := admin.Query(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []int64
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, vals[0].(int64))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}

	find, order := statement(t, "terraform_docfind.sql", "TerraformDocFind")
	if want := []string{"slugs", "name", "repos", "max_rows"}; !slices.Equal(order, want) {
		t.Fatalf("TerraformDocFind takes %v, want %v", order, want)
	}
	repos := []string{"it/tf-docs-remote", "it/tf-docs-local"}
	usesIndex := func(t *testing.T, p string) {
		t.Helper()
		if !strings.Contains(p, "tf_doc_pages_names") || strings.Contains(p, "Seq Scan on tf_doc_pages") {
			t.Errorf("the search does not read the pages through tf_doc_pages_names:\n%s", p)
		}
	}
	t.Run("R-TF-023 the search by a resource's name reads the pages through their index", func(t *testing.T) {
		slug := "r" + fmt.Sprint(ids[7]) + "_3"
		usesIndex(t, explain(t, find, []string{"p7_" + slug, slug}, "p7_"+slug, repos, 11))
	})
	t.Run("R-TF-023 the generic plan of the prepared statement reads the index as well", func(t *testing.T) {
		mustExec(t, admin, "SET plan_cache_mode = force_generic_plan")
		defer mustExec(t, admin, "RESET plan_cache_mode")
		mustExec(t, admin, "PREPARE tf_doc_find(text[], text, text[], int) AS "+find)
		defer mustExec(t, admin, "DEALLOCATE tf_doc_find")
		usesIndex(t, explain(t, "EXECUTE tf_doc_find('{aws_s3_bucket,s3_bucket}', 'aws_s3_bucket', '{it/tf-docs-local}', 11)"))
	})
	t.Run("R-TF-023 the search finds a remote's provider by its type, the last segment of its address, and a published one", func(t *testing.T) {
		slug := "r" + fmt.Sprint(ids[7]) + "_3"
		if got := ids64(t, find, []string{"p7_" + slug, slug}, "p7_"+slug, repos, 11); !slices.Equal(got, []int64{ids[7]}) {
			t.Errorf("p7_%s found %v, want [%d]", slug, got, ids[7])
		}
		if got := ids64(t, find, []string{"aws_s3_bucket", "s3_bucket"}, "aws_s3_bucket", repos, 11); !slices.Equal(got, []int64{aws}) {
			t.Errorf("aws_s3_bucket found %v, want [%d]", got, aws)
		}
		if got := ids64(t, find, []string{"acme_" + slug, slug}, "acme_"+slug, repos, 11); len(got) != 0 {
			t.Errorf("the namespace as the type found %v, want nothing", got)
		}
	})
	t.Run("R-API-062 the search by a resource's name answers the versions stored last, so the suggestions offer the newest", func(t *testing.T) {
		// Q-API-569: rung D takes at most as many versions as it asks for; two more versions of hashicorp/aws hold the page, and a bound
		// of two answers those two, the newest first, not 6.0.0.
		var newer []int64
		for _, v := range []string{"6.1.0", "6.2.0"} {
			id := version(local, "hashicorp/aws", v, "publish", 1, 1)
			mustExec(t, admin, `INSERT INTO tf_doc_pages (repo_id, name, version, kind, slug, title, body) VALUES ($1, 'hashicorp/aws', $2,
				'resources', 's3_bucket', 'aws_s3_bucket', 'x')`, local, v)
			newer = append(newer, id)
		}
		if got := ids64(t, find, []string{"aws_s3_bucket", "s3_bucket"}, "aws_s3_bucket", repos, 2); !slices.Equal(got, []int64{newer[1], newer[0]}) {
			t.Errorf("aws_s3_bucket with the bound 2 found %v, want [%d %d] (6.0.0 is %d)", got, newer[1], newer[0], aws)
		}
	})

	resume, order := statement(t, "terraform.sql", "TerraformDocSetsToResume")
	if want := []string{"max_resumes", "after", "row_limit"}; !slices.Equal(order, want) {
		t.Fatalf("TerraformDocSetsToResume takes %v, want %v", order, want)
	}
	t.Run("R-TF-024 the task's selection names the live sets in part with take-ups left and no fetch running", func(t *testing.T) {
		if got := ids64(t, resume, 5, int64(0), 100); !slices.Equal(got, []int64{partial}) {
			t.Errorf("selected %v, want [%d] (spent %d, trashed %d)", got, partial, spent, trashed)
		}
		if got := ids64(t, resume, 5, partial, 100); len(got) != 0 {
			t.Errorf("selected after the cursor %d: %v, want nothing", partial, got)
		}
	})
}
