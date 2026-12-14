//go:build integration

package huggingfaceremote

import (
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HF_004_ACleanupRuleKeepsTheCommitMainNames: a remote stores a file of commit A through main; the stub moves main twice, and the
// remote stores a file of each new commit by its hash, so that its documents still name A by main and the new commits by no name. A rule
// keepNewest: 1 removes the commit neither the order (the highest hash, the core's latest) nor a name keeps, and keeps A, which the order
// alone would remove (formats/huggingface.md R-HF-004, Q-HF-82; storage.md R-STOR-038). Integration; three files of a few hundred
// bytes, about 1 s beside the stack's start.
func TestR_HF_004_ACleanupRuleKeepsTheCommitMainNames(t *testing.T) {
	e := newEnv(t, nil)
	r := e.start("QUADER_JOBS_POLL_INTERVAL=200ms")
	repo := e.fresh()
	main := e.commit(hfstub.ModelTiny, "main").SHA
	if a := e.get(r, repo, hfstub.ModelTiny+"/resolve/main/config.json"); a.Status != http.StatusOK || a.Header.Get("X-Repo-Commit") != main {
		t.Fatalf("main's file: %d %s, commit %s", a.Status, a.Body, a.Header.Get("X-Repo-Commit"))
	}
	// The second commit sorts above main's, so that main's is not the core's latest; the third is any.
	var byHash []string
	for moves := 0; len(byHash) < 2; moves++ {
		c, err := e.stub.MoveBranch(hfstub.ModelTiny, "main")
		if err != nil || moves == 20 {
			t.Fatalf("move %d of main: %v", moves, err)
		}
		if len(byHash) == 1 || c > main {
			byHash = append(byHash, c)
		}
	}
	for _, c := range byHash {
		if a := e.get(r, repo, hfstub.ModelTiny+"/resolve/"+c+"/config.json"); a.Status != http.StatusOK {
			t.Fatalf("the file of %s: %d %s", c, a.Status, a.Body)
		}
	}
	highest, removed := max(byHash[0], byHash[1]), min(byHash[0], byHash[1])

	rules := "/api/v1/projects/" + project + "/repositories/" + repo + "/cleanup-rules"
	if a := e.st.Do(r, http.MethodPost, rules, e.admin, map[string]any{
		"key": "keep-one", "lifetime": "once", "action": "delete", "enabled": true, "runAt": time.Now().Add(time.Hour).Format(time.RFC3339),
		"spec": map[string]any{"conditions": map[string]any{"keepNewest": 1}},
	}); a.Status != http.StatusCreated {
		t.Fatalf("the rule: %d %s", a.Status, a.Body)
	}
	a := e.st.Do(r, http.MethodPost, rules+"/keep-one/runs", e.admin, map[string]any{"dryRun": false})
	if a.Status != http.StatusAccepted {
		t.Fatalf("the run: %d %s", a.Status, a.Body)
	}
	id, _ := a.JSON(t)["id"].(string)
	run := e.waitRun(r, id)
	if run["status"] != "completed" || run["removed"] != float64(1) {
		t.Fatalf("the run: %v", run)
	}
	for c, want := range map[string]bool{main: true, highest: true, removed: false} {
		if got := e.stored(repo, hfstub.ModelTiny, c) > 0; got != want {
			t.Errorf("the files of %s stored %v, want %v (main %s, highest %s)", c, got, want, main, highest)
		}
	}
}

// waitRun waits for a cleanup run to end and returns it.
func (e *tenv) waitRun(r *testenv.Replica, id string) map[string]any {
	e.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		a := e.st.Do(r, http.MethodGet, "/api/v1/cleanup-runs/"+id, e.admin, nil)
		if a.Status != http.StatusOK {
			e.t.Fatalf("the run %s: %d %s", id, a.Status, a.Body)
		}
		run := a.JSON(e.t)
		switch run["status"] {
		case "queued", "running", "stopping":
		default:
			return run
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("the run %s did not end: %v", id, run)
		}
	}
}
