//go:build integration

package vulnapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_028_TheSearchesOfTheDashboardAtScale: 100,000 findings in two projects, 5,000 advisories each with an alias; the
// dashboard's searches (Q-UI-130): by alias, by canonical identifier, by package, by package prefix, by project, and the aggregate view
// over a project. Per change the list statement of each, planned again with the values the replica sent (listPlan), runs a subplan
// at most once per row of the page, and a search by advisory, package or package prefix reads its findings by an index (Q-VULN-393,
// Q-HA-511), a search by advisory the advisory records as well (vuln_advisory_id); so does the export's count of a search by advisory.
// The V-7 target (300 ms, the median of five requests) is a target of the reference environment, enforced with the switch of
// testenv.PerfGate (Q-ARCH-1394): the alias search's median was 327 ms against it once at a load average of 37.
func TestR_VULN_028_TheSearchesOfTheDashboardAtScale(t *testing.T) {
	e := newEnvWith(t, func(st *testenv.Stack) {
		st.Repository("shop/shop-npm", "local", "npm", `{}`)
	})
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
	e.st.Exec(`ANALYZE vuln_finding`)
	e.st.Exec(`ANALYZE vuln_advisory`)
	rt := testenv.NewRequestTransactions()
	web := e.st.Start(t, testenv.ReplicaOptions{Name: "web2", Env: []string{"QUADER_API_RATE_LIMITS_ENABLED=false"}, Database: []postgres.Option{rt.Option()}})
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
	}{
		{"alias", list + q("advisory", "CVE-2099-17", "limit", "50"), 20, true},
		{"canonical", list + q("advisory", "GHSA-scale-17", "limit", "50"), 20, true},
		{"alias and project", list + q("advisory", "CVE-2099-17", "project", "shop", "limit", "50"), 20, true},
		{"alias and another project", list + q("advisory", "CVE-2099-17", "project", "it", "limit", "50"), 0, true},
		{"alias sorted by detected", list + q("advisory", "CVE-2099-17", "sort", "-detectedAt", "limit", "50"), 20, true},
		{"unknown identifier", list + q("advisory", "CVE-1999-0000", "limit", "50"), 0, true},
		{"package", list + q("package", "pkg-4711", "limit", "50"), 1, true},
		{"package prefix", list + q("packagePrefix", "pkg-4711", "limit", "50"), 11, true},
		// Sorted by -severity the project's first page passes the other project's 25,000 critical findings (25,051 rows read): the
		// seed gives shop only high and low ones. Its rows are logged, not bounded.
		{"project", list + q("project", "shop", "limit", "50"), 50, false},
		{"project sorted by detected", list + q("project", "shop", "sort", "-detectedAt", "limit", "50"), 50, false},
		{"summary of a project", "/api/v1/vulnerabilities/summary" + q("project", "shop"), -1, false},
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
			if c.indexed && read > findingsReadByAnIndex {
				t.Errorf("%s: the list read %.0f rows of vuln_finding for %d findings, want at most %d: it does not read by the filter's index", c.name, read, c.items, findingsReadByAnIndex)
			}
			if c.indexed && records > advisoriesReadByAnIndex {
				t.Errorf("%s: the list read %.0f rows of vuln_advisory, want at most %d: it does not look the identifier up by an index", c.name, records, advisoriesReadByAnIndex)
			}
			if loops > 51 {
				t.Errorf("%s: a subplan of the list ran %.0f times for a page of 50: once per row it passes", c.name, loops)
			}
		} else {
			t.Logf("%s: %s (median of %d)", c.name, median, n)
		}
		testenv.CheckTail(t, fmt.Sprintf("%s: the median of %d (V-7)", c.name, n), median, 300*time.Millisecond)
	}
	// The export counts what it would stream before it streams (VulnFindingsCount), with the list's filter.
	a := e.get(web, "/api/v1/vulnerabilities/findings/export"+q("advisory", "CVE-2099-17"), e.tokOlga)
	if rows := strings.Count(string(a.Body), "\n") - 1; a.Status != 200 || rows != 20 {
		t.Fatalf("export of the alias: %d, %d rows\n%s", a.Status, rows, a.Body)
	}
	plan, loops := e.plan(rt, a.Header.Get("X-Request-Id"), "VulnFindingsCount")
	read, records := plan["vuln_finding"], plan["vuln_advisory"]
	t.Logf("export of the alias: the count read %.0f rows of vuln_finding and %.0f of vuln_advisory, a subplan ran at most %.0f times", read, records, loops)
	if read > findingsReadByAnIndex || records > advisoriesReadByAnIndex || loops > 1 {
		t.Errorf("the export's count of the alias read %.0f rows of vuln_finding and %.0f of vuln_advisory, a subplan ran %.0f times: want at most %d, %d and once",
			read, records, loops, findingsReadByAnIndex, advisoriesReadByAnIndex)
	}
}
