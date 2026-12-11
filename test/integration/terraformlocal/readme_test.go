//go:build integration

package terraformlocal

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_TF_022_AModulesReadmeIsReadOnItsVersion: a module published with a README at its root (module-nested.tar.gz of bsdtar, 410
// bytes beside a submodule's and an example's) has one in its details and answers it on the README read, rendered, on the replica of the
// role web and on one of the role api; a module without one (module-v2.tar.gz) has none and answers 404. A version whose row lost its
// README, as one stored before the README was read, gets it back from the job terraform-reindex (R-TF-022, R-TF-011).
//
// Integration, area terraformlocal: archives of 125 and 689 bytes; a few seconds with the start of two replicas and one job.
func TestR_TF_022_AModulesReadmeIsReadOnItsVersion(t *testing.T) {
	e := newEnv(t)
	api := e.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	e.mustPublish("1.0.0", fixture(t, "module-nested.tar.gz"))
	e.mustPublish("1.1.0", fixture(t, "module-v2.tar.gz"))
	id := url.PathEscape(view.ID("terraform", module))
	readme := func(r *testenv.Replica, ver string) testenv.Answer {
		t.Helper()
		return e.st.Do(r, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+ver+"/readme", e.tokC, nil)
	}
	hasReadme := func(ver string) any {
		t.Helper()
		return e.st.Do(api, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+ver, e.tokC, nil).JSON(t)["hasReadme"]
	}
	for _, r := range []*testenv.Replica{e.r, api} {
		a := readme(r, "1.0.0")
		html, _ := a.JSON(t)["html"].(string)
		if a.Status != http.StatusOK || !strings.Contains(html, "The network of an AWS account") || !strings.Contains(html, "<table>") ||
			strings.Contains(html, "The submodule of the VPC") {
			t.Errorf("the README of 1.0.0: %d %s", a.Status, a.Body)
		}
	}
	if got := hasReadme("1.0.0"); got != true {
		t.Errorf("hasReadme of 1.0.0: %v", got)
	}
	if got := hasReadme("1.1.0"); got != false {
		t.Errorf("hasReadme of 1.1.0: %v", got)
	}
	if a := readme(api, "1.1.0"); a.Status != http.StatusNotFound {
		t.Errorf("the README of a module without one: %d %s, want 404", a.Status, a.Body)
	}

	e.st.Exec(`UPDATE tf_versions SET readme = NULL, readme_file = NULL WHERE repo_id = $1`, e.repoID())
	if a := readme(api, "1.0.0"); a.Status != http.StatusNotFound {
		t.Fatalf("the README after its row lost it: %d, want 404", a.Status)
	}
	a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/"+repo+"/reindex", e.tokAdmin, nil)
	if a.Status != http.StatusAccepted {
		t.Fatalf("reindex: %d %s", a.Status, a.Body)
	}
	job, _ := a.JSON(t)["job"].(map[string]any)
	jobID, _ := job["id"].(string)
	waitFor(t, "the reindex job", 30*time.Second, func() bool {
		return e.st.Text(`SELECT state FROM job WHERE id = $1::uuid`, jobID) == "succeeded"
	})
	if got := e.st.Text(`SELECT string_agg(version || ' ' || COALESCE(readme_file, '-') || ' ' || COALESCE(octet_length(readme), 0), ',' ORDER BY version)
		FROM tf_versions WHERE repo_id = $1`, e.repoID()); got != "1.0.0 README.md 410,1.1.0 - 0" {
		t.Errorf("the rows after the reindex: %s", got)
	}
	if a := readme(api, "1.0.0"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "The network of an AWS account") {
		t.Errorf("the README after the reindex: %d %s", a.Status, a.Body)
	}
}
