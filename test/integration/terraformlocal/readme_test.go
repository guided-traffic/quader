//go:build integration

package terraformlocal

import (
	"encoding/json"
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
// README, as one stored before the README was read, gets it back from the job terraform-reindex (R-TF-022, R-TF-011). Its submodule
// and its example are named in metadata.moduleDocs and each answers its own README on getTerraformModuleView (Q-TF-88); a view the
// version lacks answers 404, and the reindex writes the views back with the README.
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
	moduleView := func(ver, kind, name string) testenv.Answer {
		t.Helper()
		return e.st.Do(api, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+ver+"/module-views/"+kind+"/"+name, e.tokC, nil)
	}
	details := e.st.Do(api, http.MethodGet, "/api/v1/packages/"+id+"/versions/1.0.0", e.tokC, nil).JSON(t)
	meta, _ := details["metadata"].(map[string]any)
	if docs, _ := json.Marshal(meta["moduleDocs"]); string(docs) != `{"views":[`+
		`{"kind":"example","name":"basic","path":"examples/basic","readme":true},`+
		`{"kind":"module","name":"vpc","path":"modules/vpc","readme":true}]}` {
		t.Errorf("metadata.moduleDocs of 1.0.0: %s", docs)
	}
	for _, c := range []struct{ kind, name, text string }{{"modules", "vpc", "The submodule of the VPC"}, {"examples", "basic", "The smallest use of the module"}} {
		a := moduleView("1.0.0", c.kind, c.name)
		body := a.JSON(t)
		html, _ := body["html"].(string)
		if a.Status != http.StatusOK || !strings.Contains(html, c.text) || body["path"] != c.kind+"/"+c.name || body["readmeFile"] != "README.md" {
			t.Errorf("the view %s/%s: %d %s", c.kind, c.name, a.Status, a.Body)
		}
	}
	for _, c := range [][3]string{{"1.0.0", "modules", "nope"}, {"1.1.0", "modules", "vpc"}} {
		if a := moduleView(c[0], c[1], c[2]); a.Status != http.StatusNotFound {
			t.Errorf("the view %v: %d %s, want 404", c, a.Status, a.Body)
		}
	}

	e.st.Exec(`UPDATE tf_versions SET readme = NULL, readme_file = NULL WHERE repo_id = $1`, e.repoID())
	e.st.Exec(`DELETE FROM tf_module_views WHERE repo_id = $1`, e.repoID())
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
	if got := e.st.Text(`SELECT string_agg(path || ' ' || readme_file, ',' ORDER BY path) FROM tf_module_views WHERE repo_id = $1`,
		e.repoID()); got != "examples/basic README.md,modules/vpc README.md" {
		t.Errorf("the views after the reindex: %s", got)
	}
}
