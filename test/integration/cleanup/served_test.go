//go:build integration

package cleanup

import (
	"strings"
	"testing"
	"time"
)

// TestR_BAS_140_ARepositoryWhoseBastionReportsAreOverdueIsNotJudged: "not downloaded for N days" judges no repository a Bastion
// distributes while that registration's last report of its cache hits is older than fifteen minutes, or it lost a download it served
// within the rule's days: the preview notes the repository once as skipped, naming the Bastion, and selects nothing in it. A loss before
// the rule's days, a fresh report and a disabled registration let it judge again; a rule without the condition is never held back.
// Integration, about 3 s, two npm versions of a few hundred bytes and one registration written into the database.
func TestR_BAS_140_ARepositoryWhoseBastionReportsAreOverdueIsNotJudged(t *testing.T) {
	e := newEnv(t)
	e.publish("@acme/edge", "1.0.0", 200)
	e.publish("@acme/edge", "2.0.0", 100)
	id := e.st.Text(`INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'bastion', 'edge') RETURNING id::text`)
	e.st.Exec(`INSERT INTO bastion (principal_id) VALUES ($1::uuid)`, id)
	e.st.Exec(`INSERT INTO bastion_project (bastion_id, project_id, allowed_by) SELECT $1::uuid, p.id, 'it' FROM project p WHERE p.key = 'it'`, id)
	e.st.Exec(`INSERT INTO repository_bastion (repository_id, bastion_id) SELECT r.id, $1::uuid FROM repositories r WHERE r.key = 'npm-ci'`, id)
	e.st.Exec(`INSERT INTO bastion_served (bastion_id, reported_at) VALUES ($1::uuid, now() - interval '20 minutes')`, id)

	for key, cond := range map[string]map[string]any{"unused": {"notDownloadedForDays": 30}, "aged": {"olderThanDays": 30}} {
		e.must(e.do("POST", rules, e.tokMaint, map[string]any{
			"key": key, "lifetime": "once", "runAt": time.Now().Add(24 * time.Hour).Format(time.RFC3339), "spec": map[string]any{"conditions": cond},
		}), 201)
	}
	preview := func(key string) (selected int64, skipped string) {
		t.Helper()
		run := e.must(e.do("POST", rules+"/"+key+"/runs", e.tokMaint, map[string]any{"dryRun": true}), 202)
		run = e.waitRun(run["id"].(string))
		if run["status"] != "completed" {
			t.Fatalf("%v", run)
		}
		items := e.must(e.do("GET", "/api/v1/cleanup-runs/"+run["id"].(string)+"/items?status=skipped", e.tokMaint, nil), 200)["items"].([]any)
		if len(items) > 1 {
			t.Fatalf("%d skipped rows for one repository", len(items))
		}
		if len(items) == 1 {
			it := items[0].(map[string]any)
			if it["repository"] != "it/npm-ci" || it["package"] != "" || it["path"] != "" {
				t.Fatalf("the skipped row: %v", it)
			}
			skipped = it["message"].(string)
		}
		return num(run["selected"]), skipped
	}

	if n, why := preview("unused"); n != 0 || !strings.Contains(why, "Bastion edge") || !strings.Contains(why, "last reported") {
		t.Fatalf("an overdue registration: selected %d, skipped %q", n, why)
	}
	if n, why := preview("aged"); n != 1 || why != "" {
		t.Fatalf("a rule without the download condition was held back: selected %d, skipped %q", n, why)
	}
	e.st.Exec(`UPDATE bastion_served SET reported_at = now(), lost_at = now() - interval '2 days'`)
	if n, why := preview("unused"); n != 0 || !strings.Contains(why, "lost its count of downloads") {
		t.Fatalf("a loss within the rule's days: selected %d, skipped %q", n, why)
	}
	e.st.Exec(`UPDATE bastion_served SET lost_at = now() - interval '40 days'`)
	if n, why := preview("unused"); n != 1 || why != "" {
		t.Fatalf("a fresh report and an old loss: selected %d, skipped %q", n, why)
	}
	e.st.Exec(`UPDATE bastion_served SET reported_at = now() - interval '1 day'`)
	e.st.Exec(`UPDATE bastion SET disabled = 'hard', disabled_at = now()`)
	if n, why := preview("unused"); n != 1 || why != "" {
		t.Fatalf("a disabled registration held the rule back: selected %d, skipped %q", n, why)
	}
}
