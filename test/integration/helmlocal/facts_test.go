//go:build integration

package helmlocal

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
)

// TestR_HELM_022_AVersionsFactsReachThePlatform: an upload writes the rows the platform reads of a chart version, its Kubernetes
// range (package_runtimes) and its dependencies (who uses a chart in "Used by"), the version's page reads its Chart.yaml and images
// from the row and its README and values from the text the upload kept with the row (Q-HELM-42), a version left unread is read by the
// task describe, and the platform's deprecation is the flag in the facts the index writes, which raises the
// index's revision, reaches index.yaml and is refused a message (R-HELM-007, R-HELM-012, R-HELM-021, R-HELM-022). The unit tests
// run the same through the twin; this case runs the store's SQL (the version's facts, its archive, the deprecation's update). One
// installation, two archives of about 900 and 300 bytes, about a dozen requests.
func TestR_HELM_022_AVersionsFactsReachThePlatform(t *testing.T) {
	e := newEnv(t)
	wantSaved(t, e.push(e.tokA, "", "gateway-1.4.0.tgz", archive(t, "gateway", map[string]string{
		"Chart.yaml": "apiVersion: v2\nname: gateway\nversion: 1.4.0\nkubeVersion: \">=1.29.0-0\"\ndescription: The ingress gateway\n" +
			"keywords: [ingress]\ndependencies:\n  - {name: redis, version: \"^18.0.0\", repository: \"https://charts.example.com\"}\n" +
			"  - {name: common, version: \"2.x\", repository: \"oci://registry.example.com/charts\"}\n" +
			"annotations:\n  artifacthub.io/images: |\n    - name: gateway\n      image: registry.example.com/gateway:2.4.1\n",
		"README.md":   "# Gateway\n",
		"values.yaml": "replicaCount: 2\n",
	})))
	wantSaved(t, e.push(e.tokA, "", "redis-18.1.0.tgz", chart(t, "redis", "18.1.0", "r")))

	if got := e.st.Text(`SELECT string_agg(rt.product || ' ' || rt.declared, '; ') FROM package_runtimes rt
		JOIN package_versions pv ON pv.id = rt.version_id JOIN packages p ON p.id = pv.package_id WHERE p.name = 'gateway'`); got != "kubernetes >=1.29.0-0" {
		t.Errorf("the runtimes of gateway 1.4.0: %q", got)
	}
	used := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("helm", "redis"))+"/versions/18.1.0/dependents", e.tokC, nil)
	if body := string(used.Body); used.Status != http.StatusOK || !strings.Contains(body, `"name":"gateway"`) ||
		!strings.Contains(body, `"range":"^18.0.0"`) || !strings.Contains(body, `"holds":"yes"`) {
		t.Errorf("the users of redis 18.1.0: %d %s", used.Status, body)
	}

	page := "/api/v1/packages/" + url.PathEscape(view.ID("helm", "gateway")) + "/versions/1.4.0"
	v := e.st.Do(e.r, http.MethodGet, page, e.tokC, nil)
	for _, want := range []string{
		`"kind":"helm-chart"`, `"kubeVersion":"\u003e=1.29.0-0"`, `"image":"registry.example.com/gateway:2.4.1"`,
		`"hasValues":true`, `"hasReadme":true`,
	} {
		if !strings.Contains(string(v.Body), want) {
			t.Errorf("the version's page lacks %s: %d %s", want, v.Status, v.Body)
		}
	}
	// Q-HELM-42: the upload's one walk of the archive kept the README and the values with the version's row; the page reads the row and
	// opens no archive, so a value written into the row is what the page shows.
	if got := e.st.Text(`SELECT chart_files->>'values' FROM helm_versions WHERE name = 'gateway'`); got != "replicaCount: 2\n" {
		t.Fatalf("the values kept with the row: %q", got)
	}
	e.st.Exec(`UPDATE helm_versions SET chart_files = jsonb_set(chart_files, '{values}', '"replicaCount: 7\n"') WHERE name = 'gateway'`)
	values := func() any {
		t.Helper()
		a := e.st.Do(e.r, http.MethodGet, page, e.tokC, nil)
		files, _ := a.JSON(t)["metadata"].(map[string]any)["chartFiles"].(map[string]any)
		return files["values"]
	}
	if got := values(); got != "replicaCount: 7\n" {
		t.Errorf("the page read the archive, not the row: %v", got)
	}
	// A version whose README and values were not read (a row from before they were kept, a job that ended after its attempts) shows
	// neither; the task describe queues the job helm-describe, which reads them from the stored archive.
	e.st.Exec(`UPDATE helm_versions SET chart_files = NULL WHERE name = 'gateway'`)
	if got := values(); got != nil {
		t.Fatalf("a version not read shows values: %v", got)
	}
	run := e.st.Do(e.r, http.MethodPost, "/api/v1/system/tasks/describe/run", e.tokAdmin, nil)
	ref, _ := run.JSON(t)["job"].(map[string]any)
	jobID, _ := ref["id"].(string)
	if run.Status != http.StatusAccepted || jobID == "" {
		t.Fatalf("the run of describe: %d %s", run.Status, run.Body)
	}
	var res struct{ Queued int }
	if end := e.st.WaitJob(t, jobID); json.Unmarshal([]byte(end.Result), &res) != nil || res.Queued != 1 {
		t.Fatalf("the run of describe: %s, want one job helm-describe", end.Result)
	}
	e.st.WaitJobsOfKind(t, "helm-describe")
	if got := values(); got != "replicaCount: 2\n" {
		t.Errorf("the values read from the stored archive: %v", got)
	}

	if l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=helm&q=ingress+gateway", e.tokC, nil); !strings.Contains(string(l.Body), `"name":"gateway"`) {
		t.Errorf("the search by description: %d %s", l.Status, l.Body)
	}

	op := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/gateway/deprecation"
	if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, map[string]any{"version": "1.4.0", "message": "Use gateway 2."}); a.Status != http.StatusUnprocessableEntity {
		t.Errorf("a message: %d %s", a.Status, a.Body)
	}
	before := e.revision()
	for range 2 {
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, map[string]any{"version": "1.4.0"}); a.Status != http.StatusOK {
			t.Fatalf("deprecate: %d %s", a.Status, a.Body)
		}
	}
	flag := func() string {
		return e.st.Text(`SELECT coalesce(chart ->> 'deprecated', '') FROM helm_versions WHERE name = 'gateway' AND version = '1.4.0'`)
	}
	if flag() != "true" || e.revision() != before+1 {
		t.Errorf("after the deprecation: flag %q, revision %d after %d", flag(), e.revision(), before)
	}
	if a, _ := e.getIndex(e.r, e.tokC); strings.Count(string(a.Body), "deprecated: true") != 1 {
		t.Errorf("the index after the deprecation: %d %s", a.Status, a.Body)
	}
	if l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=helm&deprecated=true", e.tokC, nil); !strings.Contains(string(l.Body), `"name":"gateway"`) {
		t.Errorf("the filter: %d %s", l.Status, l.Body)
	}
	if a := e.st.Do(e.r, http.MethodDelete, op+"?version=1.4.0", e.tokA, nil); a.Status != http.StatusNoContent || flag() != "" {
		t.Errorf("clear: %d %s, flag %q", a.Status, a.Body, flag())
	}
	if a, _ := e.getIndex(e.r, e.tokC); a.Status != http.StatusOK || strings.Contains(string(a.Body), "deprecated:") {
		t.Errorf("the index after the clear: %d %s", a.Status, a.Body)
	}
}

// archive is a chart archive of the files given, each under the chart's directory as helm package writes them.
func archive(t *testing.T, name string, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range []string{"Chart.yaml", "README.md", "values.yaml"} {
		body, ok := files[f]
		if !ok {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: name + "/" + f, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(body))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
