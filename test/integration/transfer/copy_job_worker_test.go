//go:build integration

package transfer

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_STOR_019_ALargeCopyAndMoveRunOnAWorkerOfItsOwn: a copy and then a move of a folder above storage.delete.max_sync_items answer 202
// on a replica that claims no job, and a replica of the role worker alone runs them to their end: the target holds every file, and the
// moved source none (Q-ARCH-26810). One web and one worker replica, six files of one byte, about 3 s.
func TestR_STOR_019_ALargeCopyAndMoveRunOnAWorkerOfItsOwn(t *testing.T) {
	const files = 6
	e := newWebEnv(t)
	e.breakGlass()
	web := e.newReplica("web", webOpts{env: smallDeletes})
	web.createRepository("bulk", nil)
	web.createRepository("kept", nil)
	for i := range files {
		if res := web.put("admin", fmt.Sprintf("/files/it/bulk/tree/f%d.bin", i), fmt.Sprint(i)); res.status != http.StatusCreated {
			t.Fatalf("%d %s", res.status, res.body)
		}
	}
	e.stack.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker", Env: append([]string{
		"QUADER_CLUSTER_EPOCH_POLL_INTERVAL=200ms", "QUADER_JOBS_POLL_INTERVAL=200ms",
	}, smallDeletes...)})

	held := func(repo, folder string) int64 {
		return e.number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.path LIKE $2 || '/%' AND i.kind = 'file' AND i.trashed_at IS NULL`, repo, folder)
	}
	for _, op := range []struct {
		name, target string
		left         int64
	}{{"copy", "copied", files}, {"move", "moved", 0}} {
		res := web.postJSON("admin", "/api/v1/content/"+op.name, map[string]any{
			"source": map[string]string{"repository": "it/bulk", "path": "tree"},
			"target": map[string]string{"repository": "it/kept", "path": op.target},
		})
		var queued struct{ Job struct{ ID string } }
		if err := json.Unmarshal(res.body, &queued); res.status != http.StatusAccepted || err != nil || queued.Job.ID == "" {
			t.Fatalf("the %s is not a job: %d %s", op.name, res.status, res.body)
		}
		var out struct{ Files int }
		if end := e.stack.WaitJob(t, queued.Job.ID); json.Unmarshal([]byte(end.Result), &out) != nil || out.Files != files {
			t.Errorf("the %s ended with %s, want %d files", op.name, end.Result, files)
		}
		if n, left := held("kept", op.target), held("bulk", "tree"); n != files || left != op.left {
			t.Errorf("after the %s the target holds %d files and the source %d, want %d and %d", op.name, n, left, files, op.left)
		}
	}
}
