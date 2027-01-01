//go:build integration

package huggingfaceremote

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_HF_004_ACleanupRuleKeepsTheCommitMainNames: a remote stores a file of commit A through main; the stub moves main twice, and the
// remote stores a file of each new commit by its hash, so that its documents still name A by main and the new commits by no name. A rule
// keepNewest: 1 removes the commit neither the order (the highest hash, the core's latest) nor a name keeps, and keeps A, which the order
// alone would remove (formats/huggingface.md R-HF-004, Q-HF-82; storage.md R-STOR-038). The second case: a tag the upstream deleted is
// still answered with its commit and keeps that commit from the rule no longer, once the remote read the tag and then main again
// (Q-HF-15490); what another address of the repository answered for the tag says nothing (Q-REPO-206370). A commit whose files went is not
// listed until it is fetched again (R-HF-014). Integration; five files of a few hundred bytes, about 3 s beside the stack's start.
func TestR_HF_004_ACleanupRuleKeepsTheCommitMainNames(t *testing.T) {
	e := newEnv(t, cacheWith(1))
	r := e.start("QUADER_JOBS_POLL_INTERVAL=200ms")
	t.Run("a deleted tag", func(t *testing.T) {
		e := e.at(t)
		deletedTag(e, r)
	})
	e.stub.ResetAll()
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

	if run := e.keepOne(r, repo); run["status"] != "completed" || run["removed"] != float64(1) {
		t.Fatalf("the run: %v", run)
	}
	for c, want := range map[string]bool{main: true, highest: true, removed: false} {
		if got := e.stored(repo, hfstub.ModelTiny, c) > 0; got != want {
			t.Errorf("the files of %s stored %v, want %v (main %s, highest %s)", c, got, want, main, highest)
		}
	}
	// The commit left the package list with its last cached file, and the next request brings it back (R-HF-014).
	if listed := e.packagesOf(repo); strings.Contains(listed, removed) || !strings.Contains(listed, main) || !strings.Contains(listed, highest) {
		t.Errorf("after the run the remote lists %q, want %s and %s without %s", listed, main, highest, removed)
	}
	if a := e.get(r, repo, hfstub.ModelTiny+"/resolve/"+removed+"/config.json"); a.Status != http.StatusOK {
		t.Fatalf("the file of %s again: %d %s", removed, a.Status, a.Body)
	}
	if listed := e.packagesOf(repo); !strings.Contains(listed, removed) {
		t.Errorf("fetched again the remote lists %q, want %s", listed, removed)
	}
}

// deletedTag stores a file of the tag's commit and one of main's, whose hash is the higher, deletes the tag upstream and lets a rule
// keepNewest: 1 run before and after the remote learned it, and in between as if it had learned it at another address.
func deletedTag(e *tenv, r *testenv.Replica) {
	t, repo := e.t, e.fresh()
	tagged := e.commit(hfstub.ModelTiny, hfstub.TagTiny).SHA
	main := ""
	for moves := 0; main <= tagged; moves++ {
		c, err := e.stub.MoveBranch(hfstub.ModelTiny, "main")
		if err != nil || moves == 20 {
			t.Fatalf("move %d of main: %v", moves, err)
		}
		main = c
	}
	ask := func(rev, commit string) {
		t.Helper()
		if a := e.get(r, repo, hfstub.ModelTiny+"/resolve/"+rev+"/config.json"); a.Status != http.StatusOK || a.Header.Get("X-Repo-Commit") != commit {
			t.Fatalf("the file of %s: %d %s, commit %s, want %s", rev, a.Status, a.Body, a.Header.Get("X-Repo-Commit"), commit)
		}
	}
	ask(hfstub.TagTiny, tagged)
	ask("main", main)
	if run := e.keepOne(r, repo); run["status"] != "completed" || run["removed"] != float64(0) {
		t.Fatalf("the run while the tag exists: %v", run)
	}
	if err := e.stub.DeleteTag(hfstub.ModelTiny, hfstub.TagTiny); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // the metadata period
	ask(hfstub.TagTiny, tagged)
	ask("main", main)
	address := func(change string) {
		e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,url}', to_jsonb(`+change+`)) WHERE key = $1`, repo)
	}
	address(`(config #>> '{remote,url}') || 'other/'`)
	if run := e.keepOne(r, repo); run["status"] != "completed" || run["removed"] != float64(0) {
		t.Fatalf("the run under another address: %v", run)
	}
	address(`regexp_replace(config #>> '{remote,url}', 'other/$', '')`)
	if run := e.keepOne(r, repo); run["status"] != "completed" || run["removed"] != float64(1) {
		t.Fatalf("the run after the tag was deleted: %v", run)
	}
	if e.stored(repo, hfstub.ModelTiny, tagged) != 0 || e.stored(repo, hfstub.ModelTiny, main) == 0 {
		t.Errorf("the tag's commit stays or main's is gone")
	}
}

// keepOne runs a rule keepNewest: 1 on the repository, which it creates at the first call, and returns the run.
func (e *tenv) keepOne(r *testenv.Replica, repo string) map[string]any {
	e.t.Helper()
	rules := "/api/v1/projects/" + project + "/repositories/" + repo + "/cleanup-rules"
	if a := e.st.Do(r, http.MethodGet, rules+"/keep-one", e.admin, nil); a.Status == http.StatusNotFound {
		if a := e.st.Do(r, http.MethodPost, rules, e.admin, map[string]any{
			"key": "keep-one", "lifetime": "once", "action": "delete", "enabled": true, "runAt": time.Now().Add(time.Hour).Format(time.RFC3339),
			"spec": map[string]any{"conditions": map[string]any{"keepNewest": 1}},
		}); a.Status != http.StatusCreated {
			e.t.Fatalf("the rule: %d %s", a.Status, a.Body)
		}
	}
	a := e.st.Do(r, http.MethodPost, rules+"/keep-one/runs", e.admin, map[string]any{"dryRun": false})
	if a.Status != http.StatusAccepted {
		e.t.Fatalf("the run: %d %s", a.Status, a.Body)
	}
	id, _ := a.JSON(e.t)["id"].(string)
	return e.waitRun(r, id)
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
