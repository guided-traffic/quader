//go:build integration

package vulnblock

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/app"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-VULN-031 (owner 2026-12-06): a finding blocked in triage and dismissed until a time downloads while dismissed; when the time
// has passed, the task vuln-dismissal-expiry returns it to blocked, the download is refused again, the history says the dismissal
// ended, and the audit event carries block set, so the Bastions learn the block (its journal entry is the unit test's: the worker
// may ship and delete the outbox row before a read here). The end is
// moved into the past by SQL after the triage accepted it as a future time, so the test waits for nothing but the task's job.
func TestR_VULN_031_ADismissalEndsAndTheBlockSetInTriageReturns(t *testing.T) {
	e := newEnv(t, options{})
	web := e.replica("web-1")
	// The task runs on a replica that runs jobs; the web replica takes the triage and the downloads.
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker", Vuln: &app.VulnOverride{States: e.states, Evaluator: e.eval}})
	e.publish(web, rNPM, "quader-test-dismissal", "1.0.0")
	path := tgzPath(rNPM, "quader-test-dismissal", "1.0.0")
	id := e.finding(rNPM, "npm", "quader-test-dismissal", "1.0.0", "GHSA-aaaa-aaaa-0031", "vulnerability", "blocked")
	if a := e.do(web, "GET", path, e.tokReader); a.Status != http.StatusForbidden {
		t.Fatalf("a blocked finding: %d", a.Status)
	}
	patch := func(body string) testenv.Answer {
		return e.st.Do(web, "PATCH", "/api/v1/vulnerabilities/findings/"+id, e.tokAdmin, []byte(body), "Content-Type", "application/merge-patch+json", "If-Match", "*")
	}
	if a := patch(`{"status":"dismissed","dismissalReason":"risk_accepted","dismissedUntil":"2020-01-01T00:00:00Z"}`); a.Status != http.StatusUnprocessableEntity ||
		!strings.Contains(string(a.Body), `"reason":"future"`) {
		t.Fatalf("an end in the past: %d %s", a.Status, a.Body)
	}
	until := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	a := patch(`{"status":"dismissed","dismissalReason":"risk_accepted","dismissedUntil":"` + until + `"}`)
	if a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"dismissedUntil":"`+until+`"`) {
		t.Fatalf("the dismissal: %d %s", a.Status, a.Body)
	}
	if a := e.do(web, "GET", path, e.tokReader); a.Status != http.StatusOK {
		t.Fatalf("while dismissed: %d %s", a.Status, a.Body)
	}
	if got := e.st.Text(`SELECT status_before_dismissal FROM vuln_finding WHERE id = $1::uuid`, id); got != "blocked" {
		t.Fatalf("status_before_dismissal = %q", got)
	}

	// The worker's scheduler may have queued a run at its start: it ends before the end is moved, so the run below is the one that
	// finds it.
	idle := time.Now().Add(60 * time.Second)
	for e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-dismissal-expiry' AND state IN ('queued', 'running')`) > 0 {
		if time.Now().After(idle) {
			t.Fatal("a run of vuln-dismissal-expiry did not end")
		}
		time.Sleep(100 * time.Millisecond)
	}
	e.st.Exec(`UPDATE vuln_finding SET dismissed_until = now() - interval '1 second' WHERE id = $1::uuid`, id)
	jobs := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-dismissal-expiry' AND state = 'succeeded'`)
	if a := e.do(web, "POST", "/api/v1/system/tasks/vuln-dismissal-expiry/run", e.tokAdmin); a.Status != http.StatusAccepted {
		t.Fatalf("running the task: %d %s", a.Status, a.Body)
	}
	deadline := time.Now().Add(60 * time.Second)
	for e.st.Number(`SELECT count(*) FROM job WHERE kind = 'vuln-dismissal-expiry' AND state = 'succeeded'`) <= jobs {
		if time.Now().After(deadline) {
			t.Fatalf("the task did not succeed: %s", e.st.Text(`SELECT COALESCE(string_agg(state::text || ' ' || COALESCE(error::text, ''), '; '), '') FROM job WHERE kind = 'vuln-dismissal-expiry'`))
		}
		time.Sleep(100 * time.Millisecond)
	}

	if got := e.st.Text(`SELECT status || ' ' || (dismissed_until IS NULL)::text || ' ' || (dismissal_reason IS NULL)::text FROM vuln_finding WHERE id = $1::uuid`, id); got != "blocked true true" {
		t.Errorf("after the end: %q, want blocked without an end or a reason", got)
	}
	if a := e.do(web, "GET", path, e.tokReader); a.Status != http.StatusForbidden {
		t.Errorf("after the end the download is not refused: %d", a.Status)
	}
	if n := e.st.Number(`SELECT count(*) FROM vuln_finding_event WHERE finding_id = $1::uuid AND change = 'reopened'
		AND from_status = 'dismissed' AND to_status = 'blocked' AND details->>'change' = 'dismissal_expired'`, id); n != 1 {
		t.Errorf("history rows of the end = %d, want 1", n)
	}
	details := e.st.Text(`SELECT COALESCE((SELECT details::text FROM audit_event WHERE action = 'vulnerability.finding.reopened'
		AND details->>'finding' = $1 ORDER BY occurred_at DESC LIMIT 1), '')`, id)
	for _, want := range []string{`"change": "dismissal_expired"`, `"block": "set"`, `"to": "blocked"`} {
		if !strings.Contains(details, want) && !strings.Contains(details, strings.ReplaceAll(want, ": ", ":")) {
			t.Errorf("the audit event %s lacks %s", details, want)
		}
	}
	result := e.st.Text(`SELECT result::text FROM job WHERE kind = 'vuln-dismissal-expiry' AND state = 'succeeded' ORDER BY created_at DESC LIMIT 1`)
	if !strings.Contains(strings.ReplaceAll(result, " ", ""), `"returned":1`) {
		t.Errorf("the run's result %s does not count the returned finding", result)
	}
}
