//go:build integration

package vulnapi

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_028_TheSearchesOfTheDashboardAtScale: 100,000 findings in two projects, 5,000 advisories each with an alias; the
// dashboard's searches (Q-UI-130): by alias, by canonical identifier, by package, by package prefix, by project, by text, and the
// aggregate view over a project. Per change the list statement of each, planned again with the values the replica sent (listPlan), runs
// a subplan at most once per row of the page, and a search by advisory, package or package prefix reads its findings by an index
// (Q-VULN-393, Q-HA-511), a search by advisory the advisory records as well (vuln_advisory_id); a search text reads the records it
// matches first and then its matches or the walk to a page of them (Q-VULN-395); so does the export's count of a search by advisory and
// of a rare text.
// The V-7 target (300 ms, the median of five requests) is a target of the reference environment, enforced with the switch of
// testenv.PerfGate (Q-ARCH-1394): the alias search's median was 327 ms against it once at a load average of 37.
func TestR_VULN_028_TheSearchesOfTheDashboardAtScale(t *testing.T) {
	e := newEnvWith(t, func(st *testenv.Stack) {
		st.Repository("shop/shop-npm", "local", "npm", `{}`)
	})
	// The two indexes of the search, written row by row, would take most of the seed's time; they are built after it.
	build := e.st.DropIndexes("vuln_advisory_text_trgm", "vuln_finding_text_trgm")
	e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, kind, aliases, summary, severity, severity_source, record_sha256)
		SELECT 'npm', 'GHSA-scale-' || g, 'GHSA-scale-' || g, now(), 'vulnerability', ARRAY['CVE-2099-' || g], 'scale advisory ' || g, 'high', 'cvss', '\x00'
		  FROM generate_series(0, 4999) g`)
	// package_fold is what every writer of a finding stores (store.PackageFold, Q-HA-511): a lower-case name of ASCII is its own fold.
	// Written here, not by the fill of `quader migrate`, which took 16 s for these rows (ThePackagePrefixReadsItsIndex runs the fill).
	e.st.Exec(`INSERT INTO vuln_finding (id, repo_id, ecosystem, package_name, version, advisory_id, kind, severity, severity_rank, cvss_score,
			fix_available, status, advisory_modified, detected_at, package_fold)
		SELECT gen_random_uuid(), r.id, 'npm', 'pkg-' || g, '1.0.' || g, 'GHSA-scale-' || (g % 5000), 'vulnerability',
		       (ARRAY['critical','high','medium','low'])[1 + g % 4], 5 - (g % 4), (g % 100) / 10.0, true,
		       (ARRAY['needs_triage','confirmed','blocked','dismissed'])[1 + g % 4], now(), now() - (g || ' seconds')::interval, 'pkg-' || g
		  FROM generate_series(1, 100000) g, repositories r WHERE r.key = CASE WHEN g % 2 = 0 THEN 'npm-local' ELSE 'shop-npm' END`)
	if got, want := e.st.Text(`SELECT package_fold FROM vuln_finding WHERE package_name = 'pkg-4711'`), store.PackageFold("pkg-4711"); got != want {
		t.Fatalf("the seed folded pkg-4711 to %q, a writer of a finding to %q", got, want)
	}
	build()
	e.st.Exec(`ANALYZE vuln_finding`)
	e.st.Exec(`ANALYZE vuln_advisory`)
	rt := testenv.NewRequestTransactions()
	// The test bounds what a search reads, not how long it takes: the replica answers within the product's 25 s, not the harness's 5 s, and
	// neither its drain nor the bound of a statement is shorter.
	web := e.st.Start(t, testenv.ReplicaOptions{Name: "web2", Env: []string{
		"QUADER_API_RATE_LIMITS_ENABLED=false", "QUADER_API_HANDLER_TIMEOUT=25s", "QUADER_SERVER_SHUTDOWN_TIMEOUT=25s", "QUADER_DATABASE_REQUEST_STATEMENT_TIMEOUT=25s",
	}, Database: []postgres.Option{rt.Option()}})
	rt.Count(true)
	defer rt.Count(false)
	n := 1
	if testenv.PerfGate() {
		n = 5
	}
	list := "/api/v1/vulnerabilities/findings"
	for _, c := range []struct {
		name, path string
		items      int  // the items of the page; -1 for the summary, which is no list
		indexed    bool // the list reads its findings by the filter's index
		// reads is the most rows of vuln_finding and of vuln_advisory the list may read where it is not findingsReadByAnIndex and
		// advisoriesReadByAnIndex: a search text whose matches are too many for an index and too few for a page at the start of the
		// walk reads them, or the walk to a page of them and the record of each finding it passes.
		reads float64
		// records is the most rows of vuln_advisory a search text's VulnSearchRecords reads; 0 for a text without a trigram, whose
		// records are not read first: its walk looks up the record of each finding it passes (q_each), a subplan run per finding.
		records float64
	}{
		{"alias", list + q("advisory", "CVE-2099-17", "limit", "50"), 20, true, 0, 0},
		{"canonical", list + q("advisory", "GHSA-scale-17", "limit", "50"), 20, true, 0, 0},
		{"alias and project", list + q("advisory", "CVE-2099-17", "project", "shop", "limit", "50"), 20, true, 0, 0},
		{"alias and another project", list + q("advisory", "CVE-2099-17", "project", "it", "limit", "50"), 0, true, 0, 0},
		{"alias sorted by detected", list + q("advisory", "CVE-2099-17", "sort", "-detectedAt", "limit", "50"), 20, true, 0, 0},
		{"unknown identifier", list + q("advisory", "CVE-1999-0000", "limit", "50"), 0, true, 0, 0},
		{"package", list + q("package", "pkg-4711", "limit", "50"), 1, true, 0, 0},
		{"package prefix", list + q("packagePrefix", "pkg-4711", "limit", "50"), 11, true, 0, 0},
		// Sorted by -severity the project's first page passes the other project's 25,000 critical findings (25,051 rows read): the
		// seed gives shop only high and low ones. Its rows are logged, not bounded.
		{"project", list + q("project", "shop", "limit", "50"), 50, false, 0, 0},
		{"project sorted by detected", list + q("project", "shop", "sort", "-detectedAt", "limit", "50"), 50, false, 0, 0},
		{"summary of a project", "/api/v1/vulnerabilities/summary" + q("project", "shop"), -1, false, 0, 0},
		// The free-text search (Q-VULN-395): a rare text reads its matches by the trigram indexes and the records it matches, a
		// frequent one walks to a page of them. "47" has no trigram, and "advisory" and "scale" match more than
		// store.SearchRecords records: their walk looks up the record of each finding it passes.
		{"text of a package", list + q("q", "pkg-4711", "limit", "50"), 11, true, 0, advisoriesReadByAnIndex},
		{"text of a package sorted by detected", list + q("q", "pkg-4711", "sort", "-detectedAt", "limit", "50"), 11, true, 0, advisoriesReadByAnIndex},
		{"text of a finding's identifier", list + q("q", "GHSA-scale-4711", "limit", "50"), 20, true, 0, advisoriesReadByAnIndex},
		{"text of an alias", list + q("q", "CVE-2099-4711", "limit", "50"), 20, true, 0, advisoriesReadByAnIndex},
		{"text of a summary", list + q("q", "scale advisory 4711", "limit", "50"), 20, true, 0, advisoriesReadByAnIndex},
		{"text nothing holds", list + q("q", "zzzz", "limit", "50"), 0, true, 0, advisoriesReadByAnIndex},
		{"text of 111 summaries", list + q("q", "scale advisory 17", "limit", "50"), 50, true, textReads, everySeedRecord},
		{"text of every package", list + q("q", "pkg", "limit", "50"), 50, true, 0, advisoriesReadByAnIndex},
		{"text of every package sorted by detected", list + q("q", "pkg", "sort", "-detectedAt", "limit", "50"), 50, true, 0, advisoriesReadByAnIndex},
		{"text of every summary", list + q("q", "advisory", "limit", "50"), 50, true, 0, searchRecordsRead},
		{"text of every finding's identifier", list + q("q", "scale", "limit", "50"), 50, true, 0, searchRecordsRead},
		{"text of two digits", list + q("q", "47", "limit", "50"), 50, true, textReads, 0},
	} {
		var samples []time.Duration
		var id string
		for range n {
			start := time.Now()
			a := e.get(web, c.path, e.tokOlga)
			samples = append(samples, time.Since(start))
			if a.Status != 200 {
				t.Fatalf("%s: %d %s", c.name, a.Status, a.Body)
			}
			if c.items >= 0 {
				var p page
				if err := json.Unmarshal(a.Body, &p); err != nil || len(p.Items) != c.items {
					t.Fatalf("%s: %d items (%v), want %d", c.name, len(p.Items), err, c.items)
				}
			}
			id = a.Header.Get("X-Request-Id")
		}
		median := testenv.Percentile(samples, 0.5)
		if c.items >= 0 {
			plan, loops := e.listPlan(rt, id)
			read, records := plan["vuln_finding"], plan["vuln_advisory"]
			t.Logf("%s: %s (median of %d); the list read %.0f rows of vuln_finding and %.0f of vuln_advisory, a subplan ran at most %.0f times", c.name, median, n, read, records, loops)
			mostFindings, mostRecords := float64(findingsReadByAnIndex), float64(advisoriesReadByAnIndex)
			if c.reads > 0 {
				mostFindings, mostRecords = c.reads, c.reads
			}
			if c.indexed && read > mostFindings {
				t.Errorf("%s: the list read %.0f rows of vuln_finding for %d findings, want at most %.0f: it does not read by the filter's index", c.name, read, c.items, mostFindings)
			}
			if c.indexed && records > mostRecords {
				t.Errorf("%s: the list read %.0f rows of vuln_advisory, want at most %.0f: it does not look the identifier up by an index", c.name, records, mostRecords)
			}
			text := textOf(c.path)
			noTrigram := text != "" && c.records == 0
			if loops > 51 && !noTrigram {
				t.Errorf("%s: a subplan of the list ran %.0f times for a page of 50: once per row it passes", c.name, loops)
			}
			if _, ran := rt.Ran(id, "VulnSearchRecords"); noTrigram && ran {
				t.Errorf("%s: the text %q has no trigram, yet the request read its advisory records first", c.name, text)
			}
			if text != "" && !noTrigram {
				// The records the text matches are read first, by the trigram index or until the statement's limit.
				if st, ok := rt.Ran(id, "VulnSearchRecords"); !ok {
					t.Errorf("%s: the request read no advisory records for the text %q: %s", c.name, text, describeCost(rt.Of(id)))
				} else if records := e.st.RowsRead(st.SQL, st.Args...)["vuln_advisory"]; records > c.records {
					t.Errorf("%s: the records of the text read %.0f rows of vuln_advisory, want at most %.0f: it does not read by the trigram index or stop at its limit", c.name, records, c.records)
				} else {
					t.Logf("%s: the records of the text: %.0f rows of vuln_advisory", c.name, records)
				}
			}
		} else {
			t.Logf("%s: %s (median of %d)", c.name, median, n)
		}
		testenv.CheckTail(t, fmt.Sprintf("%s: the median of %d (V-7)", c.name, n), median, 300*time.Millisecond)
	}
	// PostgreSQL takes a statement's generic plan once it is the cheaper one, and that plan is made for no search in particular. The search by
	// alias has the dearest plan for its values.
	a := e.get(web, list+q("advisory", "CVE-2099-17", "limit", "50"), e.tokOlga)
	if generic, custom := e.listCosts(rt, a.Header.Get("X-Request-Id")); generic <= custom {
		t.Errorf("the list's generic plan costs %.0f, the plan for the values of a search by alias %.0f: PostgreSQL would take the generic one", generic, custom)
	}
	// The export counts what it would stream before it streams (VulnFindingsCount), with the list's filter: a search by advisory and a
	// rare search text.
	for _, c := range []struct{ name, query string }{
		{"the alias", q("advisory", "CVE-2099-17")},
		{"the text of a summary", q("q", "scale advisory 4711")},
	} {
		a := e.get(web, "/api/v1/vulnerabilities/findings/export"+c.query, e.tokOlga)
		if rows := strings.Count(string(a.Body), "\n") - 1; a.Status != 200 || rows != 20 {
			t.Fatalf("export of %s: %d, %d rows\n%s", c.name, a.Status, rows, a.Body)
		}
		plan, loops := e.plan(rt, a.Header.Get("X-Request-Id"), "VulnFindingsCount")
		read, records := plan["vuln_finding"], plan["vuln_advisory"]
		t.Logf("export of %s: the count read %.0f rows of vuln_finding and %.0f of vuln_advisory, a subplan ran at most %.0f times", c.name, read, records, loops)
		if read > findingsReadByAnIndex || records > advisoriesReadByAnIndex || loops > 1 {
			t.Errorf("the export's count of %s read %.0f rows of vuln_finding and %.0f of vuln_advisory, a subplan ran %.0f times: want at most %d, %d and once",
				c.name, read, records, loops, findingsReadByAnIndex, advisoriesReadByAnIndex)
		}
	}
}

// listCosts are the costs PostgreSQL estimates for the findings list of the request with the ID, planned without its values and with them;
// neither plan runs.
func (e *env) listCosts(rt *testenv.RequestTransactions, id string) (generic, custom float64) {
	e.t.Helper()
	st, ok := rt.Ran(id, "VulnFindingsList")
	if !ok {
		e.t.Fatalf("request %s ran no findings list: %s", id, describeCost(rt.Of(id)))
	}
	cost := func(sql string, args ...any) float64 {
		var doc []struct {
			Plan struct {
				Cost float64 `json:"Total Cost"`
			} `json:"Plan"`
		}
		if err := json.Unmarshal([]byte(e.st.Text(sql, args...)), &doc); err != nil || len(doc) != 1 || doc[0].Plan.Cost <= 0 {
			e.t.Fatalf("no cost in the plan of %s: %v", sql, err)
		}
		return doc[0].Plan.Cost
	}
	custom = cost("EXPLAIN (FORMAT JSON) "+st.SQL, st.Args...)
	// A generic plan knows no value, so EXECUTE names NULL for each.
	e.st.Exec(`SET plan_cache_mode = force_generic_plan`)
	e.st.Exec(`PREPARE findings_list AS ` + st.SQL)
	defer func() {
		e.st.Exec(`DEALLOCATE findings_list`)
		e.st.Exec(`RESET plan_cache_mode`)
	}()
	return cost("EXPLAIN (FORMAT JSON) EXECUTE findings_list(" + strings.TrimSuffix(strings.Repeat("NULL, ", len(st.Args)), ", ") + ")"), custom
}

// textReads is the most rows of vuln_finding of the search test a search text whose matches are neither few nor most of the scope
// reads: its matches (2,220 for the text of 111 summaries) or the walk to a page of them (1,620 to 1,781 for a text of two digits), a
// tenth of the 100,000 the scope holds; and as many rows of vuln_advisory, one per finding the walk passes.
const textReads = 10000

// searchRecordsRead is the most rows of vuln_advisory VulnSearchRecords reads for a text more than store.SearchRecords records match:
// the statement stops at one more, and its checks pass over some rows on the way.
const searchRecordsRead = 2 * (store.SearchRecords + 1)

// everySeedRecord is what VulnSearchRecords reads for "scale advisory 17": every one of the seed's 5,000 records holds the trigrams of
// "scale advisory", and "17" has none, so the index narrows nothing, and the checks keep 111.
const everySeedRecord = 5000

// textOf is the search text of a list's path, "" for none.
func textOf(path string) string {
	u, err := url.Parse(path)
	if err != nil {
		return ""
	}
	return u.Query().Get("q")
}
