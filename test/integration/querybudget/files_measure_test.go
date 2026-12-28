//go:build integration

package querybudget

import (
	"net/url"
	"os"
	"regexp"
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
// file search and the package searches on trigrams with 1,000,000 files in 100 generic repositories, 100,000 npm packages and 50,000
// users, and the similar words in a vocabulary of a million words more. It runs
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
	st.Exec(`SELECT set_config('pg_trgm.similarity_threshold', $1, false)`, textfold.SimilarityThreshold)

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

	// The cost of writing a file row: 10,000 rows with the indexes and the words' trigger of 00214 and without them.
	with := seedFiles(1_000_001, 1_010_000)
	st.Exec(`DROP INDEX items_name_fold, items_name_trgm, items_modified, items_name_fold_pending`)
	st.Exec(`ALTER TABLE items DISABLE TRIGGER items_search_words`)
	without := seedFiles(1_010_001, 1_020_000)
	st.Exec(`ALTER TABLE items ENABLE TRIGGER items_search_words`)
	st.Exec(`CREATE INDEX items_name_fold ON items (name_fold, id) WHERE kind = 'file' AND trashed_at IS NULL`)
	st.Exec(`CREATE INDEX items_name_trgm ON items USING gin (name_fold gin_trgm_ops) WHERE kind = 'file' AND trashed_at IS NULL`)
	st.Exec(`CREATE INDEX items_modified ON items (modified_at, id) WHERE kind = 'file' AND trashed_at IS NULL`)
	st.Exec(`CREATE INDEX items_name_fold_pending ON items (id) WHERE kind = 'file' AND name_fold IS NULL`)
	st.Exec(`ANALYZE items`)
	t.Logf("MEASURE 10,000 file rows by one INSERT: %s with the indexes and the trigger of 00214, %s without (%.1f and %.1f µs a row)", with.Round(time.Millisecond),
		without.Round(time.Millisecond), float64(with.Microseconds())/10_000, float64(without.Microseconds())/10_000)
	var sizes []string
	st.Query(`SELECT c.relname || ' ' || pg_size_pretty(pg_relation_size(c.oid)) FROM pg_class c
	           WHERE c.relname IN ('items', 'items_name_fold', 'items_name_trgm', 'items_modified', 'items_live_path', 'blobs_sha512',
	                               'search_words', 'search_words_trgm', 'search_words_reverse')
	           ORDER BY c.relname`, func(rows pgx.Rows) error {
		var s string
		if err := rows.Scan(&s); err != nil {
			return err
		}
		sizes = append(sizes, s)
		return nil
	})
	t.Logf("MEASURE sizes: %s; %s words", strings.Join(sizes, ", "), st.Text(`SELECT count(*)::text FROM search_words`))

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
	st.Exec(`INSERT INTO principal (id, kind, name)
	         SELECT gen_random_uuid(), 'user', (ARRAY['parker','miller','fischer','weber','novak','garcia','rossi','dubois'])[1 + n % 8] || '.' || n
	           FROM generate_series(1, 50000) n`)
	st.Exec(`ANALYZE principal`) // before the users, whose foreign key else reads every principal for each
	st.Exec(`INSERT INTO app_user (principal_id, origin, display_name, display_fold)
	         SELECT id, 'jit', initcap(replace(name, '.', ' ')), replace(name, '.', ' ') FROM principal WHERE kind = 'user' AND name ~ '\.[0-9]+$'`)
	st.Exec(`ANALYZE principal, app_user`)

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
			body := string(a.Body)
			status, size = a.Status, strings.Count(body, `"path"`)+strings.Count(body, `"id":"pkg_`)+strings.Count(body, `"username"`)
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
		{"name, two letters of a shorter word swapped", "/api/v1/search/items?name=setpu"},
		{"name, two letters of a word of four swapped", "/api/v1/search/items?name=kbue"},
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
		{"packages, list q=plugn (a letter missing)", "/api/v1/packages?q=plugn&sort=relevance&limit=50"},
		{"packages, suggestions plugn", "/api/v1/search/suggestions?q=plugn&kind=package"},
		{"packages, suggestions buton-like typo pluign", "/api/v1/search/suggestions?q=pluign&kind=package"},
		{"packages, suggestions setpu", "/api/v1/search/suggestions?q=setpu&kind=package"},
		{"packages, suggestions a part, uadersetu", "/api/v1/search/suggestions?q=uadersetu&kind=package"},
		{"users of 50,000, a text they hold, parker", "/api/v1/search/suggestions?q=parker&kind=user"},
		{"users of 50,000, two letters swapped, praker", "/api/v1/search/suggestions?q=praker&kind=user"},
		{"users of 50,000, no name, zzzzzz", "/api/v1/search/suggestions?q=zzzzzz&kind=user"},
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
	similarArgs := func(text string) map[string]string {
		n := textfold.NearOf(text)
		return map[string]string{
			"name_text": lit(text), "head_low": lit(n.HeadLow), "head_high": lit(n.HeadHigh), "tail_low": lit(n.TailLow), "tail_high": lit(n.TailHigh),
			"swaps": "'{" + strings.Join(n.Swaps, ",") + "}'", "max_rows": strconv.Itoa(textfold.SimilarWords),
		}
	}
	similarWords := func(text string) []string {
		var words []string
		if len([]rune(text)) < textfold.MinSimilar {
			return nil
		}
		st.Query(testenv.QueryText(t, "search.sql", "SearchSimilarWords", similarArgs(text)), func(rows pgx.Rows) error {
			var w string
			var score float32
			if err := rows.Scan(&w, &score); err != nil {
				return err
			}
			words = append(words, w)
			return nil
		})
		return words
	}
	byName := func(tier int, text string) map[string]string {
		low, high, ok := textfold.PrefixBounds(text)
		contains := ""
		if len([]rune(text)) >= textfold.MinPart {
			contains = textfold.Contains(text)
		}
		words := similarWords(text)
		slots := map[string]string{}
		for k := 1; k <= textfold.SimilarWords; k++ {
			slots["re"+strconv.Itoa(k)] = "''"
			if k <= len(words) {
				slots["re"+strconv.Itoa(k)] = lit(textfold.WholeWords(words[k-1 : k]))
			}
		}
		return map[string]string{
			"re1": slots["re1"], "re2": slots["re2"], "re3": slots["re3"], "re4": slots["re4"], "re5": slots["re5"], "re6": slots["re6"],
			"re7": slots["re7"], "re8": slots["re8"], "similar_re": lit(textfold.WholeWords(words)),
			"repos": repos, "cs_kind": "''", "cs_hex": "''", "path_low": "''", "path_high": "''", "path_re": "''", "glob_like": "''",
			"created_from": "''", "created_to": "''", "modified_from": "''", "modified_to": "''", "has_dl": "false", "dl_from": "''",
			"dl_to": "''", "not_dl": "''", "tier": strconv.Itoa(tier), "low": lit(low), "has_high": strconv.FormatBool(ok), "high": lit(high),
			"contains": lit(contains), "word": lit(textfold.WordStart(text)), "has_after": "false", "after_name": "''", "after_id": "0", "after_score": "0", "max_rows": "51",
			"descending": "true", "after_time": "''", "prop_keys": "'{}'", "prop_values": "'{}'",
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
		{"similar setpu", "SearchFilesSimilar", 0, "setpu"},
		{"similar pluginn", "SearchFilesSimilar", 0, "pluginn"},
		{"similar plugn", "SearchFilesSimilar", 0, "plugn"},
		{"tier 9 (sort=name) plugin", "SearchFilesByName", 9, "plugin"},
		{"tier 2 (word start) re", "SearchFilesByName", 2, "re"},
		{"modified, tier 9 plugin", "SearchFilesByModified", 9, "plugin"},
	} {
		plan(p.label, testenv.QueryText(t, "file_search.sql", p.stmt, byName(p.tier, p.text)))
	}
	// The words like a text (Q-API-13410), in the vocabulary of these names and in one of a million words more.
	vocabulary := func(size string) {
		for _, text := range []string{"pluign", "setpu", "plugn", "quadrsetup", "zzzzzz"} {
			t.Logf("MEASURE words like %s: %s", text, strings.Join(similarWords(text), " "))
			plan("words like "+text+", "+size, testenv.QueryText(t, "search.sql", "SearchSimilarWords", similarArgs(text)))
		}
	}
	vocabulary("the names' vocabulary")
	st.Exec(`INSERT INTO search_words
	         SELECT DISTINCT string_agg(substr('eeeeaaaoooiiinnnrrrtttssslllcccdddmmpppuugghhbbffyywkvxzjq', 1 + floor(random() * 58)::int, 1), '')
	           FROM generate_series(1, 1000000) n CROSS JOIN LATERAL generate_series(1, 4 + n % 8) i GROUP BY n ON CONFLICT DO NOTHING`)
	st.Exec(`VACUUM ANALYZE search_words`)
	t.Logf("MEASURE the large vocabulary: %s words; search_words_pkey %s, search_words_trgm %s, search_words_reverse %s",
		st.Text(`SELECT count(*)::text FROM search_words`), st.Text(`SELECT pg_size_pretty(pg_relation_size('search_words_pkey'))`),
		st.Text(`SELECT pg_size_pretty(pg_relation_size('search_words_trgm'))`), st.Text(`SELECT pg_size_pretty(pg_relation_size('search_words_reverse'))`))
	vocabulary("a million words more")

	// The 50,000 users against a text, with the edit distance and without it.
	users := testenv.QueryText(t, "search.sql", "SearchUsers", map[string]string{
		"text": "'praker'", "terms": "'{praker}'", "patterns": "ARRAY[" + lit(textfold.Pattern("praker")) + "]", "text_pattern": lit(textfold.Pattern("praker")),
		"least": textfold.SimilarityThreshold, "swaps": "'{" + strings.Join(textfold.NearOf("praker").Swaps, ",") + "}'", "max_rows": "6",
	})
	plan("users like praker", users)
	plan("users like praker by trigrams alone", regexp.MustCompile(`(?s)\+ CASE WHEN EXISTS \(SELECT 1 FROM search_words_near.*?ELSE 0 END`).ReplaceAllString(users, ""))

	cs := byName(0, "")
	cs["cs_kind"], cs["cs_hex"] = "'sha256'", lit(sha)
	plan("checksum", testenv.QueryText(t, "file_search.sql", "SearchFilesByName", cs))

	// The package list's statement for a text, with the trigram prefilter, and with a prefilter that keeps every package: what the
	// statement read before 00214 (every visible version of the scope, then the text's test per package).
	npm := st.Text(`SELECT id::text FROM repositories WHERE key = 'npm-local'`)
	list := func(text, like string) map[string]string {
		return map[string]string{
			"walk": "false", "descending": "false", "walk_repos": "'{}'", "after_name": "''", "after_format": "''", "has_after": "false",
			"withheld": "'{}'", "whole": "'{" + npm + "}'", "rows": "'{}'", "readable": "'{}'", "formats": "'{npm}'", "has_repos": "false",
			"repos": "'{}'", "name_prefix": "''", "q": lit(text), "q_like": lit(like), "q_word": lit(textfold.WordStart(text)),
			"q_similar": lit(textfold.WholeWords(similarWords(text))), "q_ids": "'{}'", "q_ranks": "'{}'", "exact_name": "''",
			"exact_format": "''", "names": "'{}'", "keyword": "''", "keyword_ids": "'{}'", "depends": "false", "depends_ids": "'{}'",
			"has_from": "false", "created_from": "''", "has_to": "false", "created_to": "''", "signed": "false", "deprecated": "false",
			"deprecated_ids": "'{}'", "sort": "'relevance'", "after_time": "''", "after_relevance": "0", "after_grade": "0", "max_rows": "51",
			"any_file": "'{}'", "lead_name": "'{}'", "document": "'{}'",
		}
	}
	plan("package list q=plugin", testenv.QueryText(t, "package_view.sql", "PackageViewList", list("plugin", textfold.Contains("plugin"))))
	plan("package list q=plugin, every package through the prefilter", testenv.QueryText(t, "package_view.sql", "PackageViewList", list("plugin", "%")))
	plan("package list q=plugn", testenv.QueryText(t, "package_view.sql", "PackageViewList", list("plugn", textfold.Contains("plugn"))))

	if os.Getenv("QUADER_TEST_MEASURE_ALTERNATIVES") != "" {
		measureTypoAlternatives(t, st, repos)
	}
}

// measureTypoAlternatives compares two ways of the similar rung (Q-API-500) on the seeded rows, as SQL beside the product: (A) a vocabulary of the names'
// words with a trigram index, the similar words first, then the names that hold each as a word in the order of the name; (B) a GiST
// trigram index read nearest first (<<<->), the nearest 51 names, then the threshold. Each statement's execution time is the median of
// three EXPLAIN ANALYZE runs at the thresholds 0.4 and 0.5.
func measureTypoAlternatives(t *testing.T, st *testenv.Stack, repos string) {
	t.Helper()
	execMs := func(sql string) float64 {
		var ms []float64
		for range 3 {
			v := 0.0
			st.Query("EXPLAIN (ANALYZE) "+sql, func(rows pgx.Rows) error {
				var l string
				if err := rows.Scan(&l); err != nil {
					return err
				}
				if strings.HasPrefix(strings.TrimSpace(l), "Execution Time:") {
					f := strings.Fields(l)
					v, _ = strconv.ParseFloat(f[2], 64)
				}
				return nil
			})
			ms = append(ms, v)
		}
		slices.Sort(ms)
		return ms[1]
	}
	sep := `[\u0001-\u002f\u003a-\u0040\u005b-\u0060\u007b-\u007f]`
	t0 := time.Now()
	st.Exec(`CREATE TABLE measure_words (word text COLLATE "C" PRIMARY KEY)`)
	st.Exec(`INSERT INTO measure_words SELECT DISTINCT w FROM items, regexp_split_to_table(name_fold, '` + sep + `+') w
	          WHERE kind = 'file' AND length(w) BETWEEN 3 AND 40 AND w ~ '[a-z\u0080-\U0010ffff]' AND NOT (length(w) >= 16 AND w ~ '^[0-9a-f]+$')`)
	st.Exec(`CREATE INDEX measure_words_trgm ON measure_words USING gin (word gin_trgm_ops)`)
	st.Exec(`ANALYZE measure_words`)
	t.Logf("MEASURE alt A: the vocabulary of 1,020,000 names built in %s, %s words, %s", time.Since(t0).Round(time.Millisecond),
		st.Text(`SELECT count(*)::text FROM measure_words`),
		st.Text(`SELECT pg_size_pretty(pg_total_relation_size('measure_words'))`))
	t0 = time.Now()
	st.Exec(`CREATE INDEX measure_items_gist ON items USING gist (name_fold gist_trgm_ops) WHERE kind = 'file' AND trashed_at IS NULL`)
	st.Exec(`ANALYZE items`)
	t.Logf("MEASURE alt B: the GiST index built in %s, %s", time.Since(t0).Round(time.Second),
		st.Text(`SELECT pg_size_pretty(pg_relation_size('measure_items_gist'))`))
	vocab := func(text string) string {
		return `WITH w AS MATERIALIZED (
		          SELECT m.word, similarity('` + text + `', m.word)::real AS score FROM measure_words m
		           WHERE m.word % '` + text + `' ORDER BY score DESC, m.word LIMIT 20)
		        SELECT x.id, x.name_fold, w.score FROM w CROSS JOIN LATERAL (
		          SELECT i.id, i.name_fold FROM items i
		           WHERE i.kind = 'file' AND i.trashed_at IS NULL AND i.repo_id = ANY(` + repos + `::bigint[])
		             AND i.name_fold ~ ('(^|` + sep + `)' || w.word || '(` + sep + `|$)')
		             AND i.name_fold NOT LIKE '%` + text + `%'
		           ORDER BY i.name_fold, i.id LIMIT 51) x
		        ORDER BY w.score DESC, w.word, x.name_fold, x.id LIMIT 51`
	}
	gist := func(text string) string {
		return `SELECT * FROM (SELECT i.id, i.name_fold, '` + text + `' <<<-> i.name_fold AS d FROM items i
		          WHERE i.kind = 'file' AND i.trashed_at IS NULL AND i.repo_id = ANY(` + repos + `::bigint[])
		          ORDER BY d LIMIT 51) x WHERE d <= 1 - current_setting('pg_trgm.strict_word_similarity_threshold')::real`
	}
	old := func(text string) string {
		return `SELECT i.id, i.name_fold, strict_word_similarity('` + text + `', i.name_fold) AS s FROM items i
		         WHERE i.kind = 'file' AND i.trashed_at IS NULL AND i.repo_id = ANY(` + repos + `::bigint[])
		           AND '` + text + `' <<% i.name_fold AND i.name_fold NOT LIKE '%` + text + `%' ORDER BY s DESC, i.name_fold, i.id LIMIT 51`
	}
	for _, th := range []string{"0.4", "0.5"} {
		st.Exec(`SELECT set_config('pg_trgm.similarity_threshold', $1, false), set_config('pg_trgm.strict_word_similarity_threshold', $1, false)`, th)
		for _, text := range []string{"pluginn", "plugn", "pluign", "plugen", "quadrsetup", "setpu", "zzzzzz", "dockr"} {
			var hits string
			st.Query(`SELECT count(*)::text FROM (`+vocab(text)+`) v`, func(rows pgx.Rows) error { return rows.Scan(&hits) })
			var gh string
			st.Query(`SELECT count(*)::text FROM (`+gist(text)+`) v`, func(rows pgx.Rows) error { return rows.Scan(&gh) })
			t.Logf("MEASURE alt threshold %s %-11s now (<<%% on items_name_trgm) %8.1f ms | A vocabulary %7.1f ms, %s rows | B GiST nearest %7.1f ms, %s rows",
				th, text, execMs(old(text)), execMs(vocab(text)), hits, execMs(gist(text)), gh)
		}
	}
	// The cost of writing a file row with each: A's trigger that adds the row's words, B's index.
	st.Exec(`CREATE FUNCTION measure_words_add() RETURNS trigger LANGUAGE plpgsql AS $f$
	         BEGIN
	           INSERT INTO measure_words (word)
	           SELECT w FROM regexp_split_to_table(NEW.name_fold, '` + sep + `+') w
	            WHERE length(w) BETWEEN 3 AND 40 AND w ~ '[a-z\u0080-\U0010ffff]' AND NOT (length(w) >= 16 AND w ~ '^[0-9a-f]+$')
	           ON CONFLICT DO NOTHING;
	           RETURN NULL;
	         END $f$`)
	insert := func(from, to int) time.Duration {
		t0 := time.Now()
		st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, name_fold)
		         SELECT r.id, 'alt/' || n || '/plugin-' || n || '.jar', 'alt/' || n, 'file', (SELECT blob_sha256 FROM items LIMIT 1), 1,
		                'plugin-' || n || '.jar'
		           FROM generate_series($1::int, $2::int) n JOIN repositories r ON r.key = 'gen-' || (n % 100)`, from, to)
		return time.Since(t0)
	}
	withGist := insert(2_000_001, 2_010_000)
	st.Exec(`DROP INDEX measure_items_gist`)
	without := insert(2_010_001, 2_020_000)
	st.Exec(`CREATE TRIGGER measure_items_words AFTER INSERT ON items FOR EACH ROW WHEN (NEW.kind = 'file')
	         EXECUTE FUNCTION measure_words_add()`)
	withTrigger := insert(2_020_001, 2_030_000)
	t.Logf("MEASURE alt 10,000 file rows by one INSERT: %s with neither, %s with B's GiST index, %s with A's trigger",
		without.Round(time.Millisecond), withGist.Round(time.Millisecond), withTrigger.Round(time.Millisecond))
}
