//go:build integration

package vulnfindings

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// commitEvaluation are the statements the evaluation of a commit sends together (commitReads.steps of internal/vuln/evaluate): the
// repository row, the item's version, the findings of its package, the state of the data, the affected entries, the claims that can
// cover the name and the insert of the claimed-name matches.
var commitEvaluation = []string{
	"VulnRepositoryInputs", "VulnItemVersion", "VulnFindingsOfRepoItem", "VulnDataGate", "VulnAffectedForItem", "VulnClaimHoldersForItem",
	"VulnClaimedMatchesForItem",
}

// evaluationTrips are the round trips of a request that hold a statement of the evaluation, each with its statements: a batch is one,
// a statement sent outside a batch is one. Every statement of the vulnerability scanning counts, so that one the evaluation gains (the
// prune and the taking back of the matches among them) is seen without a change here.
func evaluationTrips(c testenv.RequestCost) [][]string {
	ofEvaluation := func(name string) bool { return strings.HasPrefix(name, "Vuln") }
	alone := map[string]int{}
	for name, n := range c.Statements() {
		if ofEvaluation(name) {
			alone[name] = n
		}
	}
	var trips [][]string
	for _, b := range c.Batches {
		if !slices.ContainsFunc(b, ofEvaluation) {
			continue
		}
		trips = append(trips, b)
		for _, name := range b {
			alone[name]--
		}
	}
	for name, n := range alone {
		for range n {
			trips = append(trips, []string{name})
		}
	}
	return trips
}

// TestR_VULN_028_TheEvaluationCostsAPublishOneRoundTrip: what the evaluation adds to a publish is one round trip to the database, in
// the two shapes the performance run measures as V-4 (Q-VULN-382): the first publish of a name the advisory data holds, which the
// publish's own claim makes internal and whose advisory is recorded as a claimed-name match, and the next version of a stored
// package. It is counted in the replica for the publish request itself. A second round trip is what a loaded host multiplies; the time
// is the nightly's (perf/vuln), read from the duration histogram, which observes each evaluation once. The claim of a first publish into a
// member of a virtual repository costs one read more, whether another local repository stores the name, and no job where none does
// (Q-VULN-401). Data: three advisories, four versions; about 3 s with its two replicas.
func TestR_VULN_028_TheEvaluationCostsAPublishOneRoundTrip(t *testing.T) {
	const first, stored, member = "quader-test-cost-first", "quader-test-cost-stored", "quader-test-cost-member"
	e := newEnvSeeded(t, func(st *testenv.Stack) {
		st.Repository("npm-member", "local", "npm", `{}`)
		st.Repository("npm-all", "virtual", "npm", `{}`)
		st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = 'npm-all' AND m.key = 'npm-member'`)
	}, "all")
	e.setComplete("npm", true)
	for id, name := range map[string]string{"GHSA-cost-first": first, "GHSA-cost-stored": stored, "GHSA-cost-member": member} {
		e.addAdvisory("npm", id, "", "vulnerability", "high")
		e.addAffected("npm", id, 0, name, "[]", []string{"1.0.0"}, false, nil)
	}
	e.addVersion("npm-local", stored, "1.0.0")
	rt := testenv.NewRequestTransactions()
	web := e.st.Start(t, testenv.ReplicaOptions{Name: "rep-b", Role: "web", Database: []postgres.Option{rt.Option()}})
	rt.Count(true)
	defer rt.Count(false)

	for _, tc := range []struct {
		why, repo, name string
		matches         int64
		reach           int
	}{
		{"the first publish of a name the data holds", "npm-local", first, 1, 0},
		{"the next version of a stored package", "npm-local", stored, 0, 0},
		{"the first publish into a member of a virtual repository", "npm-member", member, 1, 1},
	} {
		a := e.st.Do(web, "PUT", pubPath(tc.repo, tc.name), e.adm, body(t, pkg{Name: tc.name, Version: "1.20.0"}))
		if a.Status != 201 {
			t.Fatalf("%s: %d %s", tc.why, a.Status, a.Body)
		}
		if got := e.st.Number(`SELECT count(*) FROM vuln_claimed_match WHERE name = $1`, tc.name); got != tc.matches {
			t.Errorf("%s: %d claimed-name matches, want %d", tc.why, got, tc.matches)
		}
		cost := rt.Of(a.Header.Get("X-Request-Id"))
		if got := cost.Statements()["OtherLocalStoresName"]; got != tc.reach {
			t.Errorf("%s: %d reads of who else stores the name, want %d", tc.why, got, tc.reach)
		}
		trips := evaluationTrips(cost)
		if len(trips) != 1 {
			t.Errorf("%s: the evaluation took %d round trips, want 1: %q", tc.why, len(trips), trips)
			continue
		}
		for _, name := range commitEvaluation {
			if !slices.Contains(trips[0], name) {
				t.Errorf("%s: the evaluation's round trip does not hold %s: %q", tc.why, name, trips[0])
			}
		}
	}
	const observed = `quader_vuln_evaluation_duration_seconds_count{trigger="publish"}`
	if got := testenv.MetricValue(web.Metrics(t), observed); got != 3 {
		t.Errorf("%s is %.0f after three publishes, want 3", observed, got)
	}
	if got := e.st.Number(`SELECT count(*) FROM job WHERE kind = $1`, vuln.KindClaimedNames); got != 0 {
		t.Errorf("%d jobs queue the name of a claim that covers no stored package elsewhere, want none", got)
	}
}
