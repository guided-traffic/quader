//go:build integration

package oci

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/packages/view"
)

// chartArchive is a chart package of a few hundred bytes, laid out as `helm package` writes one.
func chartArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"Chart.yaml", "README.md", "values.yaml"} {
		body, ok := files[name]
		if !ok {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: "web/" + name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestR_OCI_042_AChartsPageShowsItsFactsReadmeAndValues: a Helm chart pushed as Helm's registry client pushes one (the config Chart.yaml
// as JSON, the content layer the package; the requests in process, no helm binary) is the kind helm-chart; its version carries the
// chart's facts read at the push (its description fills the one the annotations leave), its README (wiki content, rendered by the
// README renderer) and its values read from the content layer once, at the push, and kept with the manifest's row (Q-OCI-348), all
// read on a replica of the role api; a chart left unread is read by the task describe (Q-OCI-349). On the same stack, the charts of OCI
// repositories that build on a chart are its "Used by" (R-API-086, usedByOfCharts). Two replicas and a worker, blobs of bytes; about 4 s.
func TestR_OCI_042_AChartsPageShowsItsFactsReadmeAndValues(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1})
	cfg, _ := json.Marshal(map[string]any{
		"apiVersion": "v2", "name": "web", "version": "0.3.0", "appVersion": "2.4.1", "description": "The portal's web API.",
		"type": "application", "deprecated": true, "keywords": []string{"web", "api"}, "home": "https://example.com/web",
		"kubeVersion":  ">=1.16.0-0, <1.20.0-0",
		"dependencies": []map[string]string{{"name": "redis", "version": "^19.0.0", "repository": "oci://registry.example.com/charts"}},
	})
	content := chartArchive(t, map[string]string{
		"Chart.yaml":  "apiVersion: v2\nname: web\nversion: 0.3.0\n",
		"README.md":   "# web\n\n| Key | Default |\n|---|---|\n| replicaCount | 2 |\n",
		"values.yaml": "replicaCount: 2\n",
	})
	m, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config":      map[string]any{"mediaType": "application/vnd.cncf.helm.config.v1+json", "digest": digestOf(cfg), "size": len(cfg)},
		"layers":      []any{map[string]any{"mediaType": "application/vnd.cncf.helm.chart.content.v1.tar+gzip", "digest": digestOf(content), "size": len(content)}},
		"annotations": map[string]string{"org.opencontainers.image.title": "web", "org.opencontainers.image.version": "0.3.0"},
	})
	want(t, p.pushImage(p.as("admin"), repoLocal, "charts/web", "0.3.0", image{config: cfg, layers: [][]byte{content}, manifest: m}), http.StatusCreated, "")

	id := view.ID("oci", "charts/web")
	// The management operation and the screens' reads go to a replica of the role api, which serves no package protocol (R-ARCH-001).
	apiRep := p.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	a := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+id+"/versions/0.3.0", p.admin, nil)
	if a.Status != http.StatusOK {
		t.Fatalf("the chart's version: %d %s", a.Status, a.Body)
	}
	d := a.JSON(t)
	md := d["metadata"].(map[string]any)
	if md["kind"] != "helm-chart" || d["hasReadme"] != true {
		t.Fatalf("kind %v, hasReadme %v", md["kind"], d["hasReadme"])
	}
	configs, _ := md["configs"].(map[string]any)
	c, _ := configs[digestOf(m)].(map[string]any)
	chart, _ := c["chart"].(map[string]any)
	if chart["appVersion"] != "2.4.1" || chart["deprecated"] != true || len(chart["dependencies"].([]any)) != 1 {
		t.Errorf("the chart's facts: %v", c)
	}
	if labeled, _ := md["labeled"].(map[string]any); labeled["description"] != "The portal's web API." {
		t.Errorf("the chart's description fills the annotations': %v", md["labeled"])
	}
	if files, _ := md["chartFiles"].(map[string]any); files["values"] != "replicaCount: 2\n" {
		t.Errorf("the values: %v", md["chartFiles"])
	}
	// Q-OCI-348: the README and the values were read once, at the push, and are kept with the manifest's row; the page reads the row and
	// opens no archive, so a value written into the row is what the page shows.
	if v := p.st.Text(`SELECT chart_files->>'values' FROM oci_manifests WHERE name = 'charts/web'`); v != "replicaCount: 2\n" {
		t.Fatalf("the values kept with the row: %q", v)
	}
	p.st.Exec(`UPDATE oci_manifests SET chart_files = jsonb_set(chart_files, '{values}', '"replicaCount: 7\n"') WHERE name = 'charts/web'`)
	chartFiles := func() map[string]any {
		t.Helper()
		v := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+id+"/versions/0.3.0", p.admin, nil)
		files, _ := v.JSON(t)["metadata"].(map[string]any)["chartFiles"].(map[string]any)
		return files
	}
	if files := chartFiles(); files["values"] != "replicaCount: 7\n" {
		t.Errorf("the page read the archive, not the row: %v", files)
	}
	// R-API-085: the Chart.yaml's deprecated is the version's deprecation, without a message.
	if dep, _ := d["deprecation"].(map[string]any); dep == nil || dep["scope"] != "version" || dep["message"] != nil {
		t.Errorf("the chart's deprecation: %v", d["deprecation"])
	}
	r := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+id+"/versions/0.3.0/readme", p.admin, nil)
	if r.Status != http.StatusOK || !strings.Contains(r.JSON(t)["html"].(string), "<table>") {
		t.Errorf("the README: %d %s", r.Status, r.Body)
	}

	// The lists name the kind, so that a chart's row offers Helm's commands (R-OCI-041, R-OCI-042): the package list by its latest
	// version, the list by content with include=kind by each entry's leading version.
	list := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages?repository="+url.QueryEscape(project+"/"+repoLocal), p.admin, nil)
	for _, it := range list.JSON(t)["items"].([]any) {
		if pkg := it.(map[string]any); pkg["name"] == "charts/web" && (pkg["kind"] != "helm-chart" || pkg["deprecation"] == nil) {
			t.Errorf("the package list's kind and deprecation of the chart: %v %v", pkg["kind"], pkg["deprecation"])
		}
	}
	// The filter deprecated finds the chart by the statement OCIViewDeprecated (R-API-085).
	deprecated := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages?deprecated=true&repository="+url.QueryEscape(project+"/"+repoLocal), p.admin, nil)
	if found, _ := deprecated.JSON(t)["items"].([]any); len(found) != 1 || found[0].(map[string]any)["name"] != "charts/web" {
		t.Errorf("the filter deprecated: %d %s", deprecated.Status, deprecated.Body)
	}
	vs := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+id+"/versions?group=content&include=kind", p.admin, nil)
	items, _ := vs.JSON(t)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["kind"] != "helm-chart" || items[0].(map[string]any)["deprecation"] == nil {
		t.Errorf("the list by content's kind: %d %s", vs.Status, vs.Body)
	}

	// Q-VULN-340: the chart's kubeVersion is a runtime of its grade, read through the tag's manifest from the chart's facts; only Kubernetes
	// lines that have ended admit it, so it is at its end of life, a fact beside N/A, which it never changes (a chart is not an image).
	// The lines are written as the source eol stores them (its import is test/integration/vulnsync's).
	p.st.Exec(`INSERT INTO runtime_eol_line (product, line, release_date, eol_from, latest) VALUES
		('kubernetes', '1.35', '2025-12-17', '2099-02-28', '1.35.11'), ('kubernetes', '1.19', '2020-08-26', '2021-10-28', '1.19.16')`)
	g := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+id+"/versions/0.3.0/vulnerabilities", p.admin, nil)
	var gv struct {
		Repositories []struct {
			Grade struct {
				Grade     string
				EndOfLife *struct{ Kind, Name, Since string }
				Runtimes  []struct{ Product, Name, Declared, State, Since string }
			}
		}
	}
	if err := json.Unmarshal(g.Body, &gv); err != nil || g.Status != http.StatusOK || len(gv.Repositories) != 1 {
		t.Fatalf("the chart's grade: %d %s", g.Status, g.Body)
	}
	cg := gv.Repositories[0].Grade
	if cg.Grade != "N/A" || cg.EndOfLife == nil || cg.EndOfLife.Kind != "runtime" || cg.EndOfLife.Name != "Kubernetes" || len(cg.Runtimes) != 1 ||
		cg.Runtimes[0].Product != "kubernetes" || cg.Runtimes[0].Declared != ">=1.16.0-0, <1.20.0-0" || cg.Runtimes[0].State != "end_of_life" ||
		cg.Runtimes[0].Since != "2021-10-28" {
		t.Errorf("the chart's grade: %s", g.Body)
	}

	// Q-OCI-349: a chart whose README and values were not read (a row from before they were kept, a job that ended after its attempts)
	// shows neither; the task describe, which a worker queues when it starts, queues the job oci-describe, which reads them from the
	// stored content layer.
	p.st.Exec(`UPDATE oci_manifests SET chart_files = NULL WHERE name = 'charts/web'`)
	if files := chartFiles(); files["values"] != nil {
		t.Fatalf("a chart not read shows values: %v", files)
	}
	portalAgain := usedByOfCharts(t, p, apiRep)
	p.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
	if queued := describeRun(t, p.st, p.st.Text(`SELECT id::text FROM job WHERE kind = 'describe' ORDER BY created_at LIMIT 1`)); queued != 2 {
		t.Fatalf("the run at the worker's start queued %d jobs oci-describe, want 2 for the charts left unread", queued)
	}
	p.st.WaitJobsOfKind(t, "oci-describe")
	portalAgain()
	if files := chartFiles(); files["values"] != "replicaCount: 2\n" {
		t.Errorf("the values read from the stored content layer: %v", files)
	}
}

// chartOn is a Helm chart at 0.1.0 as `helm push` pushes it, with the dependencies its Chart.yaml names, each "<name> <version> <repository>".
func chartOn(t *testing.T, name string, deps ...string) image {
	t.Helper()
	list := []map[string]string{}
	for _, d := range deps {
		f := strings.Fields(d)
		list = append(list, map[string]string{"name": f[0], "version": f[1], "repository": f[2]})
	}
	cfg, _ := json.Marshal(map[string]any{"apiVersion": "v2", "name": name, "version": "0.1.0", "dependencies": list})
	content := chartArchive(t, map[string]string{"Chart.yaml": "apiVersion: v2\nname: " + name + "\nversion: 0.1.0\n"})
	m, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config": map[string]any{"mediaType": "application/vnd.cncf.helm.config.v1+json", "digest": digestOf(cfg), "size": len(cfg)},
		"layers": []any{map[string]any{"mediaType": "application/vnd.cncf.helm.chart.content.v1.tar+gzip", "digest": digestOf(content), "size": len(content)}},
	})
	return image{config: cfg, layers: [][]byte{content}, manifest: m}
}

// usedByOfCharts holds R-API-086 for the charts of OCI repositories (Q-OCI-13060): a chart whose Chart.yaml names a dependency at an address of
// this installation is in "Used by" of that chart and in the list filtered by dependsOn, with the range and whether it holds the tag; a
// chart that names the same chart in another registry is not, nor is one whose tag was moved to a chart without the dependency. It leaves
// the chart portal as a job that ended left it, its configuration not read, and returns the check that the task describe gave it its row.
func usedByOfCharts(t *testing.T, p *proto, apiRep *testenv.Replica) (again func()) {
	t.Helper()
	here := "oci://quader.test/" + project + "/" + repoLocal + "/charts"
	push := func(name, tag string, img image) {
		t.Helper()
		if a := p.pushImage(p.as("admin"), repoLocal, "charts/"+name, tag, img); a.Status != http.StatusCreated {
			t.Fatalf("push %s:%s: %d %s", name, tag, a.Status, a.Body)
		}
	}
	push("common", "1.2.0", chartOn(t, "common"))
	push("common", "2.0.0", chartOn(t, "common"))
	push("portal", "0.1.0", chartOn(t, "portal", "common ^1.0.0 "+here, "redis ^19.0.0 oci://registry.example.com/charts"))
	push("stranger", "0.1.0", chartOn(t, "stranger", "common ^1.0.0 oci://registry.example.com/"+project+"/"+repoLocal+"/charts"))
	push("moved", "0.1.0", chartOn(t, "moved", "common ^1.0.0 "+here))
	usedBy := func(version string) string {
		t.Helper()
		a := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+view.ID("oci", "charts/common")+"/versions/"+version+"/dependents", p.admin, nil)
		var d struct {
			Items []struct {
				Name, Version string
				Relations     []struct{ Range, Holds string }
			}
		}
		if err := json.Unmarshal(a.Body, &d); err != nil || a.Status != http.StatusOK {
			t.Fatalf("used by of common %s: %d %s", version, a.Status, a.Body)
		}
		var out []string
		for _, it := range d.Items {
			for _, r := range it.Relations {
				out = append(out, it.Name+"@"+it.Version+" "+r.Range+" "+r.Holds)
			}
		}
		return strings.Join(out, "; ")
	}
	if got, want := usedBy("1.2.0"), "charts/moved@0.1.0 ^1.0.0 yes; charts/portal@0.1.0 ^1.0.0 yes"; got != want {
		t.Errorf("used by of common 1.2.0: %q, want %q", got, want)
	}
	push("moved", "0.1.0", chartOn(t, "moved"))
	if got, want := usedBy("2.0.0"), "charts/portal@0.1.0 ^1.0.0 no"; got != want {
		t.Errorf("used by of common 2.0.0 after the tag of moved moved: %q, want %q", got, want)
	}
	list := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages?format=oci&dependsOn=charts/common", p.admin, nil)
	if found, _ := list.JSON(t)["items"].([]any); len(found) != 1 || found[0].(map[string]any)["name"] != "charts/portal" {
		t.Errorf("the packages that depend on common: %d %s", list.Status, list.Body)
	}
	p.st.Exec(`UPDATE oci_manifests SET config_facts = NULL WHERE name = 'charts/portal'`)
	p.st.Exec(`DELETE FROM package_dependencies`)
	return func() {
		t.Helper()
		if got, want := usedBy("1.2.0"), "charts/portal@0.1.0 ^1.0.0 yes"; got != want {
			t.Errorf("used by of common 1.2.0 after the task describe: %q, want %q", got, want)
		}
	}
}

// chartWithProvenance is the chart name at 0.1.0 as `helm push` pushes it with its `.prov`: the config (Chart.yaml as JSON, with the
// image annotation), the content layer and, when prov is not nil, the provenance layer prov makes of the content layer.
func chartWithProvenance(t *testing.T, name string, prov func(content []byte) []byte) image {
	t.Helper()
	cfg, _ := json.Marshal(map[string]any{
		"apiVersion": "v2", "name": name, "version": "0.1.0", "description": "A signed chart", "type": "application",
		"annotations": map[string]string{"artifacthub.io/images": "- name: web\n  image: ghcr.io/acme/web:1.4.0\n- image: docker.io/library/redis:7.4\n"},
	})
	content := chartArchive(t, map[string]string{"Chart.yaml": "apiVersion: v2\nname: " + name + "\nversion: 0.1.0\n", "values.yaml": "replicaCount: 1\n"})
	layers := [][]byte{content}
	descs := []any{map[string]any{"mediaType": "application/vnd.cncf.helm.chart.content.v1.tar+gzip", "digest": digestOf(content), "size": len(content)}}
	if prov != nil {
		pv := prov(content)
		layers = append(layers, pv)
		descs = append(descs, map[string]any{"mediaType": "application/vnd.cncf.helm.chart.provenance.v1.prov", "digest": digestOf(pv), "size": len(pv)})
	}
	m, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config":      map[string]any{"mediaType": "application/vnd.cncf.helm.config.v1+json", "digest": digestOf(cfg), "size": len(cfg)},
		"layers":      descs,
		"annotations": map[string]string{"org.opencontainers.image.title": name, "org.opencontainers.image.version": "0.1.0"},
	})
	return image{config: cfg, layers: layers, manifest: m}
}

// TestR_OCI_060_AChartsProvenanceLayerIsCheckedAndGated: two charts pushed as `helm push` pushes a chart with its `.prov` (the requests
// in process, no helm binary): app's provenance layer names app's content layer; forged carries app's provenance beside its own content
// layer. The worker checks both against an OpenPGP anchor of the signing key: app's provenance is a publisher's signature of its manifest,
// valid, and app's version is verified; forged's is invalid with digest_mismatch, since its signed text names another chart layer
// (signatures.md Q-SIG-470). App's version names the images of its annotation. With the gate on the repository, app pulls and forged is
// refused (R-OCI-060, Q-OCI-320). One web and one worker replica, charts of about 200 bytes, a .prov of about 600 bytes.
func TestR_OCI_060_AChartsProvenanceLayerIsCheckedAndGated(t *testing.T) {
	env := []string{"QUADER_JOBS_POLL_INTERVAL=200ms"}
	p := newProto(t, protoOptions{replicas: 1, env: env})
	p.st.Start(t, testenv.ReplicaOptions{Name: "ocip-worker", Role: "worker", Env: env})

	created := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	secret, public, _, err := openpgp.Generate("Chart publisher", created)
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	var appProv []byte
	signApp := func(content []byte) []byte {
		sum := sha256.Sum256(content)
		text := "apiVersion: v2\nname: app\nversion: 0.1.0\n...\nfiles:\n  app-0.1.0.tgz: sha256:" + hex.EncodeToString(sum[:]) + "\n"
		msg, err := openpgp.ClearSign([]byte(text), []*openpgp.Key{key}, created.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		appProv = msg
		return msg
	}
	app := chartWithProvenance(t, "app", signApp)
	forged := chartWithProvenance(t, "forged", func([]byte) []byte { return appProv })

	anchor, _ := json.Marshal(map[string]any{"key": "chart-publisher", "title": "Chart publisher", "kind": "openpgp", "openpgp": map[string]string{"keys": string(public)}})
	if a := p.st.Do(p.reps[0], http.MethodPost, "/api/v1/signatures/anchors", p.admin, anchor, "Content-Type", "application/json"); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}
	want(t, p.pushImage(p.as("admin"), repoLocal, "charts/app", "0.1.0", app), http.StatusCreated, "")
	want(t, p.pushImage(p.as("admin"), repoLocal, "charts/forged", "0.1.0", forged), http.StatusCreated, "")

	// The worker checks each provenance as a publisher's OpenPGP signature of its chart's manifest.
	state := func(img image) string {
		return p.st.Text(`SELECT coalesce(string_agg(s.state || ':' || coalesce(s.reason, ''), ','), '') FROM signatures s
			JOIN signature_objects o ON o.sha256 = s.object_sha256
			WHERE o.scheme = 'openpgp' AND s.role = 'publisher' AND s.subject_sha256 = decode($1, 'hex')`, strings.TrimPrefix(img.digest(), "sha256:"))
	}
	var gotApp, gotForged string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if gotApp, gotForged = state(app), state(forged); gotApp == "valid:" && gotForged == "invalid:digest_mismatch" {
			break
		}
	}
	if gotApp != "valid:" || gotForged != "invalid:digest_mismatch" {
		t.Fatalf("the provenance signatures: app %q, forged %q; want valid and invalid:digest_mismatch", gotApp, gotForged)
	}

	// The version's page: the images of the annotation in the shape a Helm repository's chart has them, and the signature's badge.
	version := func(name string) map[string]any {
		var d map[string]any
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			a := p.st.Do(p.reps[0], http.MethodGet, "/api/v1/packages/"+view.ID("oci", name)+"/versions/0.1.0", p.admin, nil)
			if a.Status != http.StatusOK {
				t.Fatalf("%s's version: %d %s", name, a.Status, a.Body)
			}
			if d = a.JSON(t); d["signatures"] != nil && d["signatures"].(map[string]any)["stale"] == false &&
				d["signatures"].(map[string]any)["state"] != "not_checked" {
				break
			}
		}
		return d
	}
	d := version("charts/app")
	imgs, _ := d["metadata"].(map[string]any)["images"].(map[string]any)
	list, _ := imgs["list"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["image"] != "ghcr.io/acme/web:1.4.0" || list[0].(map[string]any)["name"] != "web" ||
		list[1].(map[string]any)["image"] != "docker.io/library/redis:7.4" || imgs["omitted"] != float64(0) || imgs["invalid"] != false {
		t.Errorf("app's images: %v", d["metadata"].(map[string]any)["images"])
	}
	if s, _ := d["signatures"].(map[string]any); s["state"] != "verified_internal" {
		t.Errorf("app's signature badge: %v", d["signatures"])
	}
	if s, _ := version("charts/forged")["signatures"].(map[string]any); s["state"] != "invalid" {
		t.Errorf("forged's signature badge: %v", s)
	}

	// The gate judges a chart's manifest by its provenance, as every OCI artifact by its signatures; a reader pulls (a writer reads
	// through the gate to sign, Q-SIG-211).
	repoPath := "/api/v1/projects/" + project + "/repositories/" + repoLocal
	etag := p.st.Do(p.reps[0], http.MethodGet, repoPath, p.admin, nil).Header.Get("ETag")
	if a := p.st.Do(p.reps[0], http.MethodPatch, repoPath, p.admin, []byte(`{"signatures":{"onlyVerified":true}}`),
		"Content-Type", "application/merge-patch+json", "If-Match", etag); a.Status != http.StatusOK {
		t.Fatalf("the gate: %d %s", a.Status, a.Body)
	}
	pull := func(name string, status int) {
		t.Helper()
		var a testenv.Answer
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if a = p.do(call{method: http.MethodGet, path: repo(repoLocal, name) + "/manifests/0.1.0", cred: p.as("reader"), hdr: []string{"Accept", manifestType}}); a.Status == status {
				return
			}
		}
		t.Fatalf("the pull of %s: %d %s, want %d", name, a.Status, a.Body, status)
	}
	pull("charts/forged", http.StatusForbidden)
	pull("charts/app", http.StatusOK)
}
