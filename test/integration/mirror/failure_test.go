//go:build integration

package mirror

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/test/npmstub"
)

// The back-off of a pass that fails (R-REPO-053 errors) against the stub that is down, through the real discovery and the real
// status: the failure count grows to three, next_pass_at lies 60 s, 120 s and 240 s (+-20 %) after each failure, the pass is kept,
// each failure is recorded and audited without a URL, and after the upstream recovers the next pass completes and the count is 0.
// It is the one test of the sequence: the engine's suite with a fake lister repeated it step for step.
func TestR_REPO_053_AnUpstreamThatFailsEveryDiscoveryRequestBacksOffAndTheNextPassAfterItsRecoveryCompletes(t *testing.T) {
	r := newRig(t, rigOptions{public: true, include: []string{"@acme/*"}})
	r.publishMany("@acme", 3)
	r.setStub(npmstub.Mode{Down: npmstub.DownUnavailable})
	run, web := r.runner("runner"), r.web("web")

	for i, base := range []time.Duration{60 * time.Second, 120 * time.Second, 240 * time.Second} {
		r.pass(run)
		failures := int64(i + 1)
		deadline := time.Now().Add(passWithin)
		for r.number(`SELECT consecutive_failures FROM mirror_state WHERE repo_id = $1`, r.repoN) != failures || r.activePasses() != 0 {
			if time.Now().After(deadline) {
				t.Fatalf("failure %d did not happen\n%s", failures, r.diag())
			}
			time.Sleep(100 * time.Millisecond)
		}
		// The write of the count and of next_pass_at is one statement; read it once it is there.
		ahead := time.Duration(r.number(`SELECT ROUND(EXTRACT(EPOCH FROM (next_pass_at - now())))::bigint FROM mirror_state WHERE repo_id = $1`, r.repoN)) * time.Second
		var gap float64
		r.st.Query(`SELECT extract(epoch FROM next_pass_at - last_error_at)::float8 FROM mirror_state WHERE repo_id = $1`,
			func(rows pgx.Rows) error { return rows.Scan(&gap) }, r.repoN)
		recorded := r.text(`SELECT COALESCE(last_error_code, '') || '|' || COALESCE(last_error, '') FROM mirror_state WHERE repo_id = $1`)
		kept := r.number(`SELECT count(*) FROM mirror_state WHERE repo_id = $1 AND pass_started_at IS NOT NULL`, r.repoN)
		t.Run(fmt.Sprintf("R-REPO-053 failure %d sets next_pass_at about %s after it, plus or minus 20 percent, and keeps the pass", failures, base), func(t *testing.T) {
			if s := base.Seconds(); gap < s*0.8-0.01 || gap > s*1.2+0.01 {
				t.Errorf("the next pass %.1f s after the failure, want %.0f s +-20%%", gap, s)
			}
			within(t, "next_pass_at from now", ahead, base*8/10-3*time.Second, base*12/10+time.Second)
			if !strings.HasPrefix(recorded, "discovery_failed|") || strings.Contains(recorded, "://") {
				t.Errorf("the recorded error %q names no code or shows a URL", recorded)
			}
			if kept != 1 {
				t.Error("a failure cleared the pass in progress")
			}
		})
	}

	t.Run("R-REPO-057 each failure writes one mirror.pass_failed", func(t *testing.T) {
		r := r.at(t)
		if n := r.waitAudit("mirror.pass_failed", 3); n != 3 {
			t.Errorf("%d mirror.pass_failed events, want 3", n)
		}
	})

	t.Run("R-REPO-056 after three failures the status is failing with a message that names hosts and no URL", func(t *testing.T) {
		r := r.at(t)
		a := r.api(web, http.MethodGet, "/api/v1/projects/it/repositories/"+repoKey+"/mirror", nil)
		doc := a.JSON(t)
		errs, _ := doc["errors"].(map[string]any)
		msg, _ := errs["lastMessage"].(string)
		if doc["state"] != "failing" || errs["consecutiveFailures"] != float64(3) || errs["lastCode"] != "discovery_failed" {
			t.Errorf("status %s", a.Body)
		}
		if msg == "" || strings.Contains(msg, "://") || !strings.Contains(msg, "replicate.npmjs.com") {
			t.Errorf("errors.lastMessage %q: want a message that names the host and carries no URL", msg)
		}
	})

	t.Run("R-REPO-053 after the stub recovers the next pass completes and the count is 0", func(t *testing.T) {
		r := r.at(t)
		r.setStub(npmstub.Mode{})
		at := r.pass(run)
		r.waitPass(at, "full", "complete", passWithin)
		if n := r.number(`SELECT consecutive_failures FROM mirror_state WHERE repo_id = $1`, r.repoN); n != 0 {
			t.Errorf("consecutive_failures = %d", n)
		}
		if n := r.storedItems(); n != 3 {
			t.Errorf("%d tarballs stored", n)
		}
	})
}
