//go:build integration

package bastion

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_015_AVersionAnAdvisoryMarksMaliciousIsRefusedWithinTheFeedsBound: a version both replicas of a Bastion serve from their
// cache is refused there within the bound once the evaluation of a synced advisory finds it malicious, without a person's act: the
// evaluation's vulnerability.finding.status_changed with block "set" (Q-VULN-130) is a content entry for the finding's repository and
// the virtual one above it, through which the caller reads. The version the advisory does not name stays served. The advisory's rows
// and its queue row are written here as the sync writes them; the evaluation is the product's job. Tarballs of bytes.
func TestR_BAS_015_AVersionAnAdvisoryMarksMaliciousIsRefusedWithinTheFeedsBound(t *testing.T) {
	w := newWorld(t, worldOptions{
		Role: "all", // runs vuln-evaluate
		Seed: func(w *world) {
			// The first publish claims the name, and a claimed name is matched against public advisories only where the repository says so.
			w.st.Exec(`UPDATE repositories SET config = config || '{"vulnerabilities":{"matchPublicAdvisories":"always"}}'::jsonb WHERE key = 'npm-local'`)
			w.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'npm', 'complete', now())
				ON CONFLICT (source, ecosystem) DO UPDATE SET state = EXCLUDED.state, synced_at = EXCLUDED.synced_at`)
		},
	})
	w.content()
	b := w.newBastion(t, bastionOptions{Replicas: 2, Configure: relaxed}).wait()
	bad, good := tarballPath(npmAll, "@acme/sdk", "1.0.0"), tarballPath(npmAll, "@acme/sdk", "2.0.0")
	c := callOpts{token: w.full.token, addr: "198.51.100.183"}
	warm(t, b, c, bad, good)
	m := w.front.Mark()
	for _, r := range b.reps {
		if got := r.do(t, "GET", bad, c); got.Status != http.StatusOK {
			t.Fatalf("%s: the cached version: %d %s", r.name, got.Status, got.Body)
		}
	}
	if n := w.front.Cost(m); n != 0 {
		t.Fatalf("the version was not served from the cache: %d requests to the main installation", n)
	}

	const id = "MAL-2026-0385"
	w.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, kind, aliases, summary, severity, severity_source, record_sha256)
		VALUES ('npm', $1, $1, now(), 'malicious', '{}', 'a test advisory', 'critical', 'cvss', '\x00')`, id)
	w.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version, fixed)
		VALUES ('npm', $1, 0, '@acme/sdk', '[]'::jsonb, '{1.0.0}', false, '{}')`, id)
	w.st.Exec(`INSERT INTO vuln_pending_evaluation (ecosystem, advisory_id) VALUES ('npm', $1)`, id)
	if _, err := w.main.App.Queue().EnqueueNow(context.Background(), jobs.EnqueueSpec{Kind: vuln.KindEvaluate, DedupKey: vuln.DedupEvaluate}); err != nil {
		t.Fatal(err)
	}
	blocks := func() int64 {
		return w.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'vulnerability.finding.status_changed' AND repository = $1
			AND details->>'block' = 'set' AND details->>'cause' = 'detected' AND details->>'version' = '1.0.0'`, npmLocal)
	}
	testenv.WaitFor(t, "the evaluation's block", 60*time.Second, func() bool { return blocks() == 1 })
	t.Logf("refused after %v", refused(t, b, bad, c, http.StatusForbidden))

	for _, r := range b.reps {
		if got := r.do(t, "GET", bad, c); got.Status != http.StatusForbidden || !strings.Contains(string(got.Body), "vulnerability_blocked") {
			t.Errorf("%s: the refusal: %d %s", r.name, got.Status, got.Body)
		}
		if got := r.do(t, "GET", good, c); got.Status != http.StatusOK {
			t.Errorf("%s: the version the advisory does not name: %d %s", r.name, got.Status, got.Body)
		}
	}
}
