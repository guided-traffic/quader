//go:build integration

package ansiblelocal

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

func code(t *testing.T, a testenv.Answer) string {
	t.Helper()
	var b struct {
		Errors []struct{ Code, Detail string }
	}
	if err := json.Unmarshal(a.Body, &b); err != nil || len(b.Errors) != 1 {
		t.Fatalf("status %d, body %s", a.Status, a.Body)
	}
	return b.Errors[0].Code
}

// TestR_ANS_009_TheImportTasksAreListedForTheRepository: the management list shows the tasks newest first and filters by state; the
// failed task is written with its event ansible.import_task.failed, which only the PostgreSQL store records (R-ANS-030).
func TestR_ANS_009_TheImportTasksAreListedForTheRepository(t *testing.T) {
	e := newEnv(t)
	e.mustPublish("1.0.0")
	e.mustPublish("1.1.0")
	e.publish(e.tokA, []byte("junk"), true)
	waitFor(t, "the failed-task event", 5*time.Second, func() bool { return e.eventCount("ansible.import_task.failed") == 1 })
	list := "/api/v1/projects/" + project + "/repositories/" + repo + "/ansible/imports"
	a := e.st.Do(e.r, "GET", list, e.tokC, nil)
	if a.Status != 200 {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	items, _ := a.JSON(t)["items"].([]any)
	if len(items) != 3 || items[0].(map[string]any)["state"] != "failed" {
		t.Errorf("tasks %s", a.Body)
	}
	failed := e.st.Do(e.r, "GET", list+"?state=failed", e.tokC, nil)
	if got, _ := failed.JSON(t)["items"].([]any); failed.Status != 200 || len(got) != 1 {
		t.Errorf("failed tasks: %d %s", failed.Status, failed.Body)
	}
	page := e.st.Do(e.r, "GET", list+"?limit=2", e.tokC, nil)
	if next, _ := page.JSON(t)["nextCursor"].(string); page.Status != 200 || next == "" {
		t.Errorf("first page: %d %s", page.Status, page.Body)
	} else if second := e.st.Do(e.r, "GET", list+"?limit=2&cursor="+next, e.tokC, nil); len(second.JSON(t)["items"].([]any)) != 1 {
		t.Errorf("second page: %s", second.Body)
	}
	if a := e.st.Do(e.r, "GET", list+"?state=weird", e.tokC, nil); a.Status != 400 {
		t.Errorf("a state that is none: %d", a.Status)
	}
}
