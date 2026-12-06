//go:build integration

package querybudget

import (
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/textfold"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestMeasureTheFileSearch is a measurement, not a test (CLAUDE.md, "Tests stay runnable"; api-and-ui.md R-API-028, R-API-064): the
// file search and the package searches on trigrams with 1,000,000 files in 100 generic repositories and 100,000 npm packages. It runs
// only with QUADER_TEST_MEASURE_FILES set and writes the requests' medians, the statements' plans and the cost of writing a file row
// to the log, which docs/developer/search.md keeps:
//
//	QUADER_TEST_MEASURE_FILES=1 test/integration/run.sh -timeout 90m -run TestMeasureTheFileSearch -v ./test/integration/querybudget/
//
// The rows are tiny and written directly, one blob for every ten files. (Stack.Query hands the scan one row at a time.) The names have the shapes of the development data (a shared
// library, an npm tarball, an image's blob, a NuGet package, a Debian package, a README, a plugin's jar, an archive, a wheel) built of
// 61 words; "plugin" is a word of about a fifth of the names, "setup" of a few percent, and QuaderSetup-<n>.msi is the name of 10
// files.
func TestMeasureTheFileSearch(t *testing.T) {
	if os.Getenv("QUADER_TEST_MEASURE_FILES") == "" {
		t.Skip("a measurement: set QUADER_TEST_MEASURE_FILES=1")
	}
	st := testenv.NewStack(t, testenv.StackOptions{Name: "querybudget"})
	for i := range 100 {
		st.Repository("gen-"+strconv.Itoa(i), "local", "generic", `{}`)
	}
	st.Repository("npm-local", "local", "npm", `{}`)
	ada := st.User("ada", "budget-leads")
	st.Bind("admin", ada)
	tok := st.Token(ada, scope.Scope{Inherit: true, Admin: true})
	st.Exec(`SET jit = off`)
	st.Exec(`SELECT set_config('pg_trgm.strict_word_similarity_threshold', $1, false)`, textfold.SimilarityThreshold)

	words := `ARRAY['react','vue','angular','logging','extensions','core','common','utils','plugin','setup','config','client','server',
	  'http','json','yaml','parser','test','build','tools','data','cache','store','auth','crypto','image','video','audio','widget','manage',
	  'docker','kube','cloud','aws','azure','google','network','proxy','router','engine','runtime','compiler','debug','format','lint',
	  'style','theme','icons','fonts','charts','graph','query','sql','orm','mail','queue','stream','event','metric','trace','monitor']`
	name := `CASE n % 10
	  WHEN 0 THEN 'lib' || w[1 + n % 61] || (n % 1000) || '.so'
	  WHEN 1 THEN w[1 + n % 61] || '-' || w[1 + (n / 61) % 61] || '-' || (n % 97) || '.' || (n % 13) || '.tgz'
	  WHEN 2 THEN 'sha256:' || md5(n::text) || md5((n + 1)::text)
	  WHEN 3 THEN w[1 + n % 61] || '.' || w[1 + (n / 61) % 61] || '.' || (n % 50) || '.nupkg'
	  WHEN 4 THEN w[1 + n % 61] || '_' || (n % 300) || '_amd64.deb'
	  WHEN 5 THEN 'README.md'
	  WHEN 6 THEN w[1 + n % 61] || w[1 + (n / 61) % 61] || '-plugin-' || n || '.jar'
	  WHEN 7 THEN w[1 + n % 61] || '-' || w[1 + (n / 61) % 61] || '.zip'
	  WHEN 8 THEN CASE WHEN n % 100000 = 8 THEN 'QuaderSetup-' || n || '.msi' ELSE w[1 + (n / 61) % 61] || '-' || w[1 + n % 61] || '.tar.gz' END
	  ELSE w[1 + n % 61] || '-plugin-' || (n % 1000) || '.whl' END`
	seedFiles := func(from, to int) time.Duration {
		t0 := time.Now()
		st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size)
		         SELECT sha256(b::text::bytea), substring(sha256(b::text::bytea) from 1 for 20), decode(md5(b::text), 'hex'), sha512(b::text::bytea), 100
		           FROM generate_series($1::int / 10, $2::int / 10) b ON CONFLICT DO NOTHING`, from, to)
		st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, name_fold, created_at, modified_at)
		         SELECT r.id, 'dir' || (n % 50) || '/' || n || '/' || x.nm, 'dir' || (n % 50) || '/' || n, 'file', sha256((n / 10)::text::bytea), 100,
		                lower(x.nm), now() - (n % 1000) * interval '1 hour', now() - (n % 997) * interval '1 hour'
		           FROM generate_series($1::int, $2::int) n
		           CROSS JOIN LATERAL (SELECT `+words+` AS w) ws
		           CROSS JOIN LATERAL (SELECT `+name+` AS nm FROM (SELECT ws.w) AS v(w)) x
		           JOIN repositories r ON r.key = 'gen-' || (n % 100)`, from, to)
		return time.Since(t0)
	}
	took := seedFiles(1, 1_000_000)
	st.Exec(`ANALYZE items, blobs`)
	t.Logf("MEASURE seeded 1,000,000 files in %s", took.Round(time.Second))

	// The cost of writing a file row: 10,000 rows with the indexes of 00207 and without them.
	with := seedFiles(1_000_001, 1_010_000)
	st.Exec(`DROP INDEX items_name_fold, items_name_trgm, items_modified, items_name_fold_pending`)
	without := seedFiles(1_010_001, 1_020_000)
	st.Exec(`CREATE INDEX items_name_fold ON items (name_fold, id) WHERE kind = 'file' AND trashed_at IS NULL`)
	st.Exec(`CREATE INDEX items_name_trgm ON items USING gin (name_fold gin_trgm_ops) WHERE kind = 'file' AND trashed_at IS NULL`)
	st.Exec(`CREATE INDEX items_modified ON items (modified_at, id) WHERE kind = 'file' AND trashed_at IS NULL`)
	st.Exec(`CREATE INDEX items_name_fold_pending ON items (id) WHERE kind = 'file' AND name_fold IS NULL`)
	st.Exec(`ANALYZE items`)
	t.Logf("MEASURE 10,000 file rows by one INSERT: %s with the indexes of 00207, %s without (%.1f and %.1f µs a row)", with.Round(time.Millisecond),
		without.Round(time.Millisecond), float64(with.Microseconds())/10_000, float64(without.Microseconds())/10_000)
	var sizes []string
	st.Query(`SELECT c.relname || ' ' || pg_size_pretty(pg_relation_size(c.oid)) FROM pg_class c
	           WHERE c.relname IN ('items', 'items_name_fold', 'items_name_trgm', 'items_modified', 'items_live_path', 'blobs_sha512')
	           ORDER BY c.relname`, func(rows pgx.Rows) error {
		var s string
		if err := rows.Scan(&s); err != nil {
			return err
		}
		sizes = append(sizes, s)
		return nil
	})
	t.Logf("MEASURE sizes: %s", strings.Join(sizes, ", "))

	// The packages: 100,000 npm packages of one version each, the same names' shapes.
	key, pre := st.VersionKey("npm", "1.0.0")
	st.Exec(`INSERT INTO packages (repo_id, name, display_name, name_fold, display_fold, search_words)
	         SELECT r.id, x.nm, x.nm, x.nm, x.nm, regexp_replace(x.nm, '[^a-z0-9]+', ' ', 'g')
	           FROM generate_series(1, 100000) n
	           CROSS JOIN LATERAL (SELECT ` + words + ` AS w) ws
	           CROSS JOIN LATERAL (SELECT CASE WHEN n % 10000 = 3 THEN 'quadersetup-' || n
	                                          ELSE w[1 + n % 61] || '-' || w[1 + (n / 61) % 61] || '-' || n END AS nm FROM (SELECT ws.w) AS v(w)) x
	           JOIN repositories r ON r.key = 'npm-local'`)
	st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
	         SELECT p.id, '1.0.0', '1.0.0', $1, $2 FROM packages p`, key, pre)
	st.Exec(`ANALYZE packages, package_versions`)

	r := st.Start(t, testenv.ReplicaOptions{Name: "web-measure"})
	median := func(path string) (time.Duration, int, int) {
		t.Helper()
		var d []time.Duration
		status, size := 0, 0
		st.Do(r, "GET", path, tok, nil)
		for range 5 {
			t0 := time.Now()
			a := st.Do(r, "GET", path, tok, nil)
			d = append(d, time.Since(t0))
			status, size = a.Status, strings.Count(string(a.Body), `"path"`)+strings.Count(string(a.Body), `"id":"pkg_`)
		}
		slices.Sort(d)
		return d[len(d)/2], status, size
	}
	var sha string
	st.Query(`SELECT encode(blob_sha256, 'hex') FROM items WHERE path LIKE '%QuaderSetup%' LIMIT 1`, func(rows pgx.Rows) error {
		return rows.Scan(&sha)
	})
	first := func(path string) string {
		a := st.Do(r, "GET", path, tok, nil)
		return a.JSON(t)["nextCursor"].(string)
	}
	requests := []struct{ what, path string }{
		{"name, rare (10 files)", "/api/v1/search/items?name=quadersetup"},
		{"name, a typo of a rare one (similar rung)", "/api/v1/search/items?name=quadrsetup"},
		{"name, a word of a fifth of the files", "/api/v1/search/items?name=plugin"},
		{"name, two letters of that word swapped", "/api/v1/search/items?name=pluign"},
		{"name, a letter of that word missing", "/api/v1/search/items?name=plugn"},
		{"name, a letter of that word added", "/api/v1/search/items?name=pluginn"},
		{"name, a word of a few percent (word start and part)", "/api/v1/search/items?name=setup"},
		{"name, two letters", "/api/v1/search/items?name=re"},
		{"name, two letters nothing holds", "/api/v1/search/items?name=qz"},
		{"name, no file", "/api/v1/search/items?name=zzzzzz"},
		{"checksum (10 copies)", "/api/v1/search/items?checksum=" + sha},
		{"glob **/*.msi", "/api/v1/search/items?pathGlob=" + url.QueryEscape("**/*.msi")},
		{"name plugin, sort=name", "/api/v1/search/items?name=plugin&sort=name"},
		{"name plugin, sort=-modifiedAt", "/api/v1/search/items?name=plugin&sort=-modifiedAt"},
		{"name plugin, second page", "/api/v1/search/items?name=plugin&cursor=" + url.QueryEscape(first("/api/v1/search/items?name=plugin"))},
		{"suggestions, kind file, quadrsetup", "/api/v1/search/suggestions?q=quadrsetup&kind=file"},
		{"suggestions, kind file, plugin", "/api/v1/search/suggestions?q=plugin&kind=file"},
		{"suggestions, the top bar with files, plugin", "/api/v1/search/suggestions?q=plugin&kind=repository,package,project,file"},
		{"packages, list q=plugin by relevance", "/api/v1/packages?q=plugin&sort=relevance&limit=50"},
		{"packages, list q=pluign by relevance", "/api/v1/packages?q=pluign&sort=relevance&limit=50"},
		{"packages, list q=quadrsetup", "/api/v1/packages?q=quadrsetup&sort=relevance&limit=50"},
		{"packages, suggestions buton-like typo pluign", "/api/v1/search/suggestions?q=pluign&kind=package"},
		{"packages, suggestions a part, uadersetu", "/api/v1/search/suggestions?q=uadersetu&kind=package"},
	}
	for _, rq := range requests {
		d, status, n := median(rq.path)
		t.Logf("MEASURE %-50s %8s  status %d, %d rows", rq.what, d.Round(100*time.Microsecond), status, n)
	}

	// The plans of the statements, with the values the service sends.
	var ids []string
	st.Query(`SELECT id::text FROM repositories WHERE format = 'generic' ORDER BY id`, func(rows pgx.Rows) error {
		var s string
		if err := rows.Scan(&s); err != nil {
			return err
		}
		ids = append(ids, s)
		return nil
	})
	repos := "'{" + strings.Join(ids, ",") + "}'"
	lit := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	byName := func(tier int, text string) map[string]string {
		low, high, ok := textfold.PrefixBounds(text)
		contains := ""
		if len([]rune(text)) >= textfold.MinPart {
			contains = textfold.Contains(text)
		}
		return map[string]string{
			"repos": repos, "cs_kind": "''", "cs_hex": "''", "path_low": "''", "path_high": "''", "path_re": "''", "glob_like": "''",
			"created_from": "''", "created_to": "''", "modified_from": "''", "modified_to": "''", "has_dl": "false", "dl_from": "''",
			"dl_to": "''", "not_dl": "''", "tier": strconv.Itoa(tier), "low": lit(low), "has_high": strconv.FormatBool(ok), "high": lit(high),
			"contains": lit(contains), "word": lit(textfold.WordStart(text)), "fuzzy": strconv.FormatBool(len([]rune(text)) >= textfold.MinSimilar),
			"name_text": lit(text), "has_after": "false", "after_name": "''", "after_id": "0", "after_score": "0", "max_rows": "51",
			"descending": "true", "after_time": "''",
		}
	}
	plan := func(label, sql string) {
		var lines []string
		st.Query("EXPLAIN (ANALYZE, BUFFERS) "+sql, func(rows pgx.Rows) error {
			var l string
			if err := rows.Scan(&l); err != nil {
				return err
			}
			lines = append(lines, l)
			return nil
		})
		t.Logf("MEASURE plan %s\n%s", label, strings.Join(lines, "\n"))
	}
	for _, p := range []struct {
		label, stmt string
		tier        int
		text        string
	}{
		{"tier 1 (prefix) plugin", "SearchFilesByName", 1, "plugin"},
		{"tier 2 (word start) plugin", "SearchFilesByName", 2, "plugin"},
		{"tier 3 (part) setup", "SearchFilesByName", 3, "setup"},
		{"tier 3 (part) quadersetup", "SearchFilesByName", 3, "quadersetup"},
		{"similar quadrsetup", "SearchFilesSimilar", 0, "quadrsetup"},
		{"similar pluign", "SearchFilesSimilar", 0, "pluign"},
		{"tier 9 (sort=name) plugin", "SearchFilesByName", 9, "plugin"},
		{"tier 2 (word start) re", "SearchFilesByName", 2, "re"},
		{"modified, tier 9 plugin", "SearchFilesByModified", 9, "plugin"},
	} {
		plan(p.label, testenv.QueryText(t, "file_search.sql", p.stmt, byName(p.tier, p.text)))
	}
	cs := byName(0, "")
	cs["cs_kind"], cs["cs_hex"] = "'sha256'", lit(sha)
	plan("checksum", testenv.QueryText(t, "file_search.sql", "SearchFilesByName", cs))

	// The package list's statement for a text, with the trigram prefilter, and with a prefilter that keeps every package: what the
	// statement read before 00207 (every visible version of the scope, then the text's test per package).
	npm := st.Text(`SELECT id::text FROM repositories WHERE key = 'npm-local'`)
	list := func(text, like string) map[string]string {
		return map[string]string{
			"walk": "false", "descending": "false", "walk_repos": "'{}'", "after_name": "''", "after_format": "''", "has_after": "false",
			"withheld": "'{}'", "whole": "'{" + npm + "}'", "rows": "'{}'", "readable": "'{}'", "formats": "'{npm}'", "has_repos": "false",
			"repos": "'{}'", "name_prefix": "''", "q": lit(text), "q_like": lit(like), "q_word": lit(textfold.WordStart(text)),
			"q_fuzzy": strconv.FormatBool(len([]rune(text)) >= textfold.MinSimilar), "q_ids": "'{}'", "q_ranks": "'{}'", "exact_name": "''",
			"exact_format": "''", "names": "'{}'", "keyword": "''", "keyword_ids": "'{}'", "depends": "false", "depends_ids": "'{}'",
			"has_from": "false", "created_from": "''", "has_to": "false", "created_to": "''", "signed": "false", "deprecated": "false",
			"deprecated_ids": "'{}'", "sort": "'relevance'", "after_time": "''", "after_relevance": "0", "after_grade": "0", "max_rows": "51",
			"any_file": "'{}'", "document": "'{}'",
		}
	}
	plan("package list q=plugin", testenv.QueryText(t, "package_view.sql", "PackageViewList", list("plugin", textfold.Contains("plugin"))))
	plan("package list q=plugin, every package through the prefilter", testenv.QueryText(t, "package_view.sql", "PackageViewList", list("plugin", "%")))
}
