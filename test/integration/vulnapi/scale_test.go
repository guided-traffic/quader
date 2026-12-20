//go:build integration

package vulnapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_020_TheFirstPageAtScale: 100,000 findings; the first page of every sort for an administrator and for a caller whose grant
// is narrowed by a package pattern, who pays the read of the repository's finding triples and one decision per triple besides (H-488,
// Q-VULN-77). Per change the list statement of each request, planned again with the values the replica sent (listPlan), reads the
// administrator's page by the sort's index (Q-VULN-68), and no subplan of either runs once per row it passes. The time is a target of the reference environment, enforced with the switch of
// testenv.PerfGate (Q-ARCH-1394), as the median of five requests: 300 ms for the administrator (V-7 of R-VULN-028), one second for
// the pattern grant. On a loaded runner a median says nothing about the page (327 ms at a load average of 37, 1.04 s against
// one second in Test and Release 49161822172); a statement that reads the table reads it under any load.
func TestR_VULN_020_TheFirstPageAtScale(t *testing.T) {
	e := newEnv(t)
	build := e.st.DropIndexes("vuln_finding_text_trgm") // written row by row, it would take most of the seed's time
	e.st.Exec(`INSERT INTO vuln_finding (id, repo_id, ecosystem, package_name, version, advisory_id, kind, severity, severity_rank, cvss_score,
			fix_available, status, advisory_modified, detected_at)
		SELECT gen_random_uuid(), r.id, 'npm', CASE WHEN g % 10 = 0 THEN '@team-a/p' ELSE 'pkg-' END || g, '1.0.' || g, 'GHSA-scale-' || (g % 5000), 'vulnerability',
		       (ARRAY['critical','high','medium','low'])[1 + g % 4], 5 - (g % 4), (g % 100) / 10.0, true,
		       (ARRAY['needs_triage','confirmed','blocked','dismissed'])[1 + g % 4], now(), now() - (g || ' seconds')::interval
		  FROM generate_series(1, 100000) g, repositories r WHERE r.key = 'npm-local'`)
	build()
	e.st.Exec(`ANALYZE vuln_finding`)
	rt := testenv.NewRequestTransactions()
	web := e.st.Start(t, testenv.ReplicaOptions{Name: "web2", Env: []string{"QUADER_API_RATE_LIMITS_ENABLED=false"}, Database: []postgres.Option{rt.Option()}})
	rt.Count(true)
	defer rt.Count(false)
	n := 1
	if testenv.PerfGate() {
		n = 5
	}
	for _, who := range []struct {
		name, token string
		limit       time.Duration
		reads       float64 // the rows of vuln_finding the list may read; 0 for no bound
	}{
		// A page read by the sort's index reads its 50 rows and the one that tells whether a page follows (51 here); one that is
		// not reads the 100,000. A hundredth of them leaves the planner its choices.
		{"admin", e.tokRita, 300 * time.Millisecond, findingsReadByAnIndex},
		// The pattern grant's walk passes the findings it may not read, and how many lie before its first 50 depends on the sort
		// (51 to 90,051 here): that is the cost H-488 names.
		{"pattern grant", e.tokCarol, time.Second, 0},
	} {
		for _, sort := range []string{"severity", "-severity", "detectedAt", "-detectedAt", "package", "-package", "advisory", "-advisory", "status", "-status"} {
			var samples []time.Duration
			var id string
			for range n {
				start := time.Now()
				a := e.get(web, "/api/v1/vulnerabilities/findings"+q("sort", sort, "limit", "50"), who.token)
				samples = append(samples, time.Since(start))
				var p page
				if a.Status != 200 || json.Unmarshal(a.Body, &p) != nil || len(p.Items) != 50 {
					t.Fatalf("%s %s: %d, %d items\n%s", who.name, sort, a.Status, len(p.Items), a.Body)
				}
				id = a.Header.Get("X-Request-Id")
			}
			median := testenv.Percentile(samples, 0.5)
			plan, loops := e.listPlan(rt, id)
			read := plan["vuln_finding"]
			t.Logf("%s sort=%s: first page %s (median of %d); the list read %.0f rows of vuln_finding, a subplan ran at most %.0f times", who.name, sort, median, n, read, loops)
			if who.reads > 0 && read > who.reads {
				t.Errorf("%s sort=%s: the list read %.0f rows of vuln_finding for a page of 50, want at most %.0f: it does not read by the sort's index", who.name, sort, read, who.reads)
			}
			if loops > 51 {
				t.Errorf("%s sort=%s: a subplan of the list ran %.0f times for a page of 50: once per row it passes", who.name, sort, loops)
			}
			testenv.CheckTail(t, fmt.Sprintf("%s sort=%s: the first page (median of %d)", who.name, sort, n), median, who.limit)
		}
	}
}

// TestR_VULN_028_TheFirstPageOfAPatternGrantAtTheShapeOfTheRun: 100,000 findings in the shape of the performance run (90,000 npm
// in two repositories, 10,000 NuGet, ten versions of every package, one finding per version) and a caller whose grants are the
// package patterns of V-7b. Ten requests, the first included, log the first, the median and the slowest, and the statements of the
// page are asserted on the first, a middle and the last (F-121). The p99 of V-7b is the vulnerability performance run's (perf/vuln).
func TestR_VULN_028_TheFirstPageOfAPatternGrantAtTheShapeOfTheRun(t *testing.T) {
	e := newEnv(t)
	grace := e.st.User("grace")
	tok := e.st.Token(grace, scope.Default())
	e.st.Policy("perf-readers", []string{"read"}, []string{"npm-local", "npm-mirror", "nuget-local"}, grace)
	pol := e.st.Text(`SELECT id::text FROM authz_policy WHERE name = 'perf-readers'`)
	e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern) VALUES ($1::uuid, 'package', 'include', 'quader-test-filler-0*'), ($1::uuid, 'package', 'include', 'Quader.Test.Filler00*')`, pol)
	seed := func(repo, ecosystem string, from, to int, name string) {
		e.st.Exec(`INSERT INTO vuln_finding (id, repo_id, ecosystem, package_name, version, advisory_id, kind, severity, severity_rank, cvss_score,
				fix_available, fixed_versions, status, advisory_modified)
			SELECT gen_random_uuid(), r.id, $2::text, $5::text || lpad((g / 10)::text, 4, '0'), '1.' || (g % 10) || '.0', 'GHSA-perf-' || $1::text || g,
			       'vulnerability', (ARRAY['critical','high','medium','low'])[1 + g % 4], 5 - (g % 4), 5.0, true, '{9.9.9}', 'needs_triage', now()
			  FROM generate_series($3::int, $4::int) g, repositories r WHERE r.key = $1::text`, repo, ecosystem, from, to-1, name)
	}
	build := e.st.DropIndexes("vuln_finding_text_trgm") // written row by row, it would take most of the seeds' time
	seed("npm-local", "npm", 0, 45000, "quader-test-filler-")
	seed("npm-mirror", "npm", 45000, 90000, "quader-test-filler-")
	seed("nuget-local", "NuGet", 0, 10000, "quader.test.filler")
	build()
	e.st.Exec(`ANALYZE vuln_finding`)
	// The policy is read when a replica starts: the one of newEnv started before it.
	rt := testenv.NewRequestTransactions()
	web := e.st.Start(t, testenv.ReplicaOptions{Name: "web2", Env: []string{"QUADER_API_RATE_LIMITS_ENABLED=false"}, Database: []postgres.Option{rt.Option()}})
	// The pages of the list hold exactly the findings of the packages the patterns name, every version of them: the pair a
	// version-independent scope decides once stands for the ten versions of a package (Q-VULN-81).
	want := map[string]bool{}
	e.st.Query(`SELECT id::text FROM vuln_finding
		WHERE (ecosystem = 'npm' AND package_name LIKE 'quader-test-filler-0%') OR (ecosystem = 'NuGet' AND package_name LIKE 'quader.test.filler00%')`,
		func(r pgx.Rows) error {
			var id string
			if err := r.Scan(&id); err != nil {
				return err
			}
			want[id] = true
			return nil
		})
	if len(want) != 11000 {
		t.Fatalf("the seed has %d readable findings, want 11000", len(want))
	}
	got, versionsOf := map[string]bool{}, map[string]map[string]bool{}
	cursor := ""
	for {
		query := q("limit", "500")
		if cursor != "" {
			query = q("limit", "500", "cursor", cursor)
		}
		p := e.list(web, tok, query)
		for _, it := range p.Items {
			if got[it.ID] {
				t.Fatalf("finding %s listed twice", it.ID)
			}
			got[it.ID] = true
			if versionsOf[it.Package] == nil {
				versionsOf[it.Package] = map[string]bool{}
			}
			versionsOf[it.Package][it.Version] = true
		}
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	for id := range want {
		if !got[id] {
			t.Errorf("finding %s of a readable package is not listed", id)
			break
		}
	}
	for id := range got {
		if !want[id] {
			t.Errorf("finding %s of a package the patterns do not name is listed", id)
			break
		}
	}
	for pkg, vs := range versionsOf {
		if len(vs) != 10 {
			t.Errorf("%s lists %d of its 10 versions", pkg, len(vs))
			break
		}
	}
	// The first request meets the caller's cold caches. Ten show the page's statements on the first, a middle and the last one as the
	// run's hundred do (which took 9.5 s on the development machine).
	const n = 10
	rt.Count(true)
	defer rt.Count(false)
	var samples []time.Duration
	var ids []string
	for range n {
		start := time.Now()
		a := e.get(web, "/api/v1/vulnerabilities/findings?limit=50", tok)
		samples = append(samples, time.Since(start))
		if a.Status != 200 {
			t.Fatalf("list: %d %s", a.Status, a.Body)
		}
		ids = append(ids, a.Header.Get("X-Request-Id"))
	}
	t.Logf("pattern grant at the shape of the run, %d requests: first %s, median %s, slowest %s", n, samples[0],
		testenv.Percentile(samples, 0.5), testenv.Percentile(samples, 1))
	// The page costs two statements in two transactions, the pair read and the page (Q-VULN-77, Q-VULN-81), besides the withheld read
	// below; another one, or the triples instead of the pairs, is the regression that would move V-7b before any runner's load does.
	// The authentication stage reloads the caller's token, principal and groups when its caches pass their safety TTL
	// (auth.tokens.cache_ttl, 15 s); a run slower than that meets the reload in one of its requests (Test and Release
	// 43007020170: request 50 at a median of 196 ms). Those loads are the stage's, not the page's, so they are left out.
	// A caller who reads a remote and does not decide on it reads, in a transaction of its own, what a request's examination withholds
	// from it (the open entries and the examination rows of its remotes, Q-VULN-374); an empty answer reads nothing more.
	const wantCost = "[VulnScopePackages] [DeliveryRequestsPendingNames, DeliveryRequestsExamined] [VulnFindingsList]"
	for _, i := range []int{0, n / 2, n - 1} {
		if got := describeCost(withoutIdentityLoads(rt.Of(ids[i]))); got != wantCost {
			t.Errorf("request %d ran %s, want %s", i, got, wantCost)
		}
	}
}

// withoutIdentityLoads drops the transactions that hold only the authentication stage's cache loads (statements named
// Identity…); a transaction that mixes them with anything else is kept whole, so the page's own cost is never hidden.
func withoutIdentityLoads(c testenv.RequestCost) testenv.RequestCost {
	var out testenv.RequestCost
	for _, tx := range c.Transactions {
		identityOnly := len(tx) > 0
		for _, s := range tx {
			if !strings.HasPrefix(s, "Identity") {
				identityOnly = false
				break
			}
		}
		if !identityOnly {
			out.Transactions = append(out.Transactions, tx)
		}
	}
	return out
}

// findingsReadByAnIndex is the most rows of the 100,000 findings of the scale tests a list reads by an index: a hundredth of them.
// The page or the matches it returns, and what the plan of the moment passes around them, stay below it (51 for a page of 50; 1 to
// 33 for a package prefix's 11, by the statistics of the run; 40 for an advisory's 20, their IDs and then their rows); a list that
// walks another index or the table reads tens of thousands.
const findingsReadByAnIndex = 1000

// advisoriesReadByAnIndex is the most rows of the 5,000 advisory records of the search test a search by advisory reads: the records
// the identifier names and those of the page (2 and 60 for an alias of 20 findings); a scan of the table reads all of them.
const advisoriesReadByAnIndex = 1000

// listPlan is what the findings list of the request with the ID read of each table and the most loops one of its subplans ran.
func (e *env) listPlan(rt *testenv.RequestTransactions, id string) (read map[string]float64, loops float64) {
	e.t.Helper()
	return e.plan(rt, id, "VulnFindingsList")
}

// plan is what the first statement with the name that the request with the ID ran read of each table and the most loops one of
// its subplans ran: the statement planned again with the values the replica sent it with (testenv.Stack.RowsRead).
func (e *env) plan(rt *testenv.RequestTransactions, id, name string) (read map[string]float64, loops float64) {
	e.t.Helper()
	st, ok := rt.Ran(id, name)
	if !ok {
		e.t.Fatalf("request %s ran no %s: %s", id, name, describeCost(rt.Of(id)))
	}
	return e.st.RowsRead(st.SQL, st.Args...), e.st.SubPlanLoops(st.SQL, st.Args...)
}

func describeCost(c testenv.RequestCost) string {
	var parts []string
	for _, tx := range c.Transactions {
		parts = append(parts, "["+strings.Join(tx, ", ")+"]")
	}
	return strings.Join(parts, " ")
}
