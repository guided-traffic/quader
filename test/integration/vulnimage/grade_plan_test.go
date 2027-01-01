//go:build integration

package vulnimage

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// gradedTags are the tags of the image the plan test asks for, and the images beside it, of one tag each.
const (
	gradedTags  = 300
	gradedSmall = 300
)

// seedGraded writes images of a remote as its pulls leave them, by SQL: each tag an index of its own with two scanned platform images and
// an attestation, downloaded once, and two findings per platform image, one of them resolved.
func seedGraded(st *testenv.Stack, repo int64, prefix string, images, tags int) {
	const index = `sha256(('index/' || n.name || '/' || t)::bytea)`
	from := fmt.Sprintf(` FROM (SELECT '%s' || g AS name FROM generate_series(1, %d) g) n, generate_series(1, %d) t`, prefix, images, tags)
	child := from + `, (VALUES ('linux/amd64'), ('linux/arm64'), ('unknown/unknown')) a(platform)`
	const digest = `sha256(('child/' || n.name || '/' || t || '/' || a.platform)::bytea)`
	st.Exec(fmt.Sprintf(`INSERT INTO packages (repo_id, name, display_name) SELECT $1::bigint, '%s' || g, '%s' || g FROM generate_series(1, %d) g`, prefix, prefix, images), repo)
	st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) SELECT d, substring(sha512(d) FROM 1 FOR 20), substring(sha512(d) FROM 1 FOR 16), sha512(d), 10
		FROM (SELECT ` + index + ` AS d` + from + `) x`)
	st.Exec(`INSERT INTO oci_manifests (repo_id, name, digest, media_type, size, config_facts)
		SELECT $1::bigint, n.name, `+index+`, 'application/vnd.oci.image.index.v1+json', 10, '{"kind": "chart", "chart": {"kubeVersion": ">=1.30"}}'`+from, repo)
	st.Exec(`INSERT INTO oci_manifests (repo_id, name, digest, media_type, size, image, attachment)
		SELECT $1::bigint, n.name, `+digest+`, 'application/vnd.oci.image.manifest.v1+json', 10, a.platform <> 'unknown/unknown', a.platform = 'unknown/unknown'`+child, repo)
	st.Exec(`INSERT INTO oci_references (repo_id, name, manifest, target, kind, platform) SELECT $1::bigint, n.name, `+index+`, `+digest+`, 'manifest', a.platform`+child, repo)
	st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, variant, kind, blob_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at)
		SELECT $1::bigint, n.name || '/_tags/1.' || t, '', 'metadata', `+index+`, 'https://registry.test', now(), now(), now(), now()`+from, repo)
	st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size)
		SELECT $1::bigint, n.name || '/_manifests/sha256:' || encode(`+index+`, 'hex'), n.name || '/_manifests', 'file', `+index+`, 10`+from, repo)
	st.Exec(`INSERT INTO item_download_stats (item_id, downloads) SELECT id, 1 FROM items WHERE repo_id = $1 AND starts_with(path, $2)`, repo, prefix)
	st.Exec(`INSERT INTO vuln_image_scan (repo_id, name, digest, tool, state, detected, db_digest, scanned_at, packages)
		SELECT $1::bigint, n.name, `+digest+`, 'trivy', 'scanned', true, $2, now(), 3`+child+` WHERE a.platform <> 'unknown/unknown'`, repo, dbDigest(1))
	st.Exec(`INSERT INTO vuln_finding (id, repo_id, ecosystem, package_name, version, advisory_id, kind, severity, severity_rank, fix_available, status, advisory_modified)
		SELECT gen_random_uuid(), $1::bigint, 'OCI', n.name, 'sha256:' || encode(`+digest+`, 'hex'), 'CVE-2026-' || f, 'vulnerability', 'high', 4, true,
		       CASE f WHEN 1 THEN 'needs_triage' ELSE 'resolved' END, now()`+child+`, generate_series(1, 2) f WHERE a.platform <> 'unknown/unknown'`, repo)
}

// gradeStatement is a statement of an image's grades: its file, its parameters in the order the test passes them, and what it reads beside
// the entries of the remote's tags.
type gradeStatement struct {
	file, name    string
	params, reads []string
}

var gradeStatements = []gradeStatement{
	{"vuln_api.sql", "VulnChartRuntimeNeeds", []string{"repo_ids", "names", "versions"}, []string{"oci_manifests"}},
	{"vuln_image.sql", "VulnImageGradeScans", []string{"names", "tags", "repos"}, []string{
		"oci_manifests", "oci_references", "vuln_image_scan", "CTE wanted", "CTE tagged",
	}},
	{"vuln_image.sql", "VulnImageGradeCounts", []string{
		"names", "tags", "has_repos", "repos", "whole", "rows", "package_rows", "withheld_rows", "withheld_packages",
	}, []string{"oci_manifests", "oci_references", "vuln_finding", "CTE wanted", "CTE tagged"}},
}

// gradeArgs are the literals of the statements' parameters for tags of one image in one repository.
func gradeArgs(st *testenv.Stack, repo int64, name string, tags []string) map[string]string {
	quoted := func(v any, kind string) string {
		return st.Text(`SELECT quote_literal($1::`+kind+`::text) || '::`+kind+`'`, v)
	}
	names, ids := make([]string, len(tags)), make([]int64, len(tags))
	for i := range tags {
		names[i], ids[i] = name, repo
	}
	repos := quoted([]int64{repo}, "bigint[]")
	return map[string]string{
		"names": quoted(names, "text[]"), "tags": quoted(tags, "text[]"), "versions": quoted(tags, "text[]"), "repo_ids": quoted(ids, "bigint[]"),
		"repos": repos, "whole": repos, "has_repos": "true", "rows": "'{}'", "package_rows": "'{}'", "withheld_rows": "'{}'", "withheld_packages": "'{}'",
	}
}

// R-VULN-039, Q-VULN-94670: the statements of an image's grades read one entry per tag asked for, and the rows behind it, whatever the
// planner knows of the image: with the statistics of before its tags came and with those of after, with the plan for the values and with
// the one for any values. The three count the same tags of a remote as the view oci_remote_tags, whose rules they write out. Integration,
// 3 s, 301 images of bytes, 600 tags.
func TestR_VULN_039_TheGradesOfAnImageReadItsTagsOnce(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "vulnplan"})
	st.Repository("hub", "remote", "oci", `{"remote":{"url":"https://registry.test"}}`)
	repo := st.Number(`SELECT id FROM repositories WHERE key = 'hub'`)
	tables := []string{"packages", "items", "item_download_stats", "remote_cache_entries", "oci_manifests", "oci_references", "vuln_image_scan", "vuln_finding"}
	for _, table := range tables {
		st.Exec(`ALTER TABLE ` + table + ` SET (autovacuum_enabled = false)`)
	}
	seedGraded(st, repo, "library/small-", gradedSmall, 1)
	st.Exec(`ANALYZE ` + strings.Join(tables, ", "))
	seedGraded(st, repo, "library/big-", 1, gradedTags)
	const image = "library/big-1"
	var tags []string
	for i := range gradedTags {
		tags = append(tags, fmt.Sprintf("1.%d", i+1))
	}
	lits := gradeArgs(st, repo, image, tags)

	reads := func(t *testing.T, when string) {
		st := st.For(t)
		for _, s := range gradeStatements {
			args, values := map[string]string{}, make([]string, len(s.params))
			for i, p := range s.params {
				args[p], values[i] = fmt.Sprintf("$%d", i+1), lits[p]
			}
			st.Exec(`PREPARE graded AS ` + testenv.QueryText(t, s.file, s.name, args))
			for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
				st.Exec(`SET plan_cache_mode = ` + mode)
				got := st.RowsRead(`EXECUTE graded(` + strings.Join(values, ", ") + `)`)
				if n := got["remote_cache_entries"]; n != gradedTags {
					t.Errorf("%s, %s, %s: read %v tag entries for %d tags, want one each", s.name, when, mode, n, gradedTags)
				}
				// An image has four manifests and as many findings, and a table of both halves read whole once is as good as a lookup.
				for _, table := range s.reads {
					if n := got[table]; n == 0 || n > 12*gradedTags {
						t.Errorf("%s, %s, %s: read %v rows of %s for %d tags, want at most 12 per tag", s.name, when, mode, n, table, gradedTags)
					}
				}
			}
			st.Exec(`RESET plan_cache_mode`)
			st.Exec(`DEALLOCATE graded`)
		}
	}
	t.Run("R-VULN-039 statistics of before the tags", func(t *testing.T) { reads(t, "statistics of before") })
	st.Exec(`ANALYZE ` + strings.Join(tables, ", "))
	t.Run("R-VULN-039 statistics of after the tags", func(t *testing.T) { reads(t, "statistics of after") })

	t.Run("R-OCI-036 the tags are those of the view", func(t *testing.T) {
		st := st.For(t)
		// Entries the repository does not list: never downloaded, an attachment's tag, a manifest that is gone, another variant.
		attachment := "sha256-" + strings.Repeat("ab", 32) + ".sig"
		st.Exec(`UPDATE item_download_stats s SET downloads = 0 FROM items i, remote_cache_entries e
			WHERE s.item_id = i.id AND e.path = $1 AND i.blob_sha256 = e.blob_sha256`, image+"/_tags/1.1")
		st.Exec(`UPDATE remote_cache_entries SET path = $2 WHERE path = $1`, image+"/_tags/1.2", image+"/_tags/"+attachment)
		st.Exec(`DELETE FROM oci_manifests m USING remote_cache_entries e WHERE e.path = $1 AND m.digest = e.blob_sha256`, image+"/_tags/1.3")
		st.Exec(`UPDATE remote_cache_entries SET variant = 'head' WHERE path = $1`, image+"/_tags/1.4")
		// Never downloaded as well, but fetched by Quader itself.
		st.Exec(`UPDATE item_download_stats s SET downloads = 0 FROM items i, remote_cache_entries e
			WHERE s.item_id = i.id AND e.path = $1 AND i.blob_sha256 = e.blob_sha256`, image+"/_tags/1.5")
		st.Exec(`UPDATE remote_cache_entries SET background_sha256 = blob_sha256 WHERE path = $1`, image+"/_tags/1.5")
		lits := gradeArgs(st, repo, image, append(slices.Clone(tags), attachment))
		list := func(sql string) []string {
			var out []string
			st.Query(sql, func(r pgx.Rows) error {
				var v string
				err := r.Scan(&v)
				out = append(out, v)
				return err
			})
			return out
		}
		for _, mirrored := range []bool{false, true} {
			if mirrored {
				st.Exec(`INSERT INTO mirror_state (repo_id) VALUES ($1)`, repo)
			}
			want := list(`SELECT DISTINCT version COLLATE "C" FROM oci_remote_tags WHERE name = '` + image + `' ORDER BY 1`)
			if n := map[bool]int{false: gradedTags - 4, true: gradedTags - 3}[mirrored]; len(want) != n {
				t.Fatalf("mirrored %t: the view lists %d tags, want %d", mirrored, len(want), n)
			}
			for _, s := range gradeStatements {
				got := list(`SELECT DISTINCT x.version COLLATE "C" FROM (` + testenv.QueryText(t, s.file, s.name, lits) + `) x ORDER BY 1`)
				if !slices.Equal(got, want) {
					t.Errorf("mirrored %t: %s answers the tags %q, the view %q", mirrored, s.name, got, want)
				}
			}
		}
	})
}
