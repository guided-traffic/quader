package helm

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// gatewayYAML is a Chart.yaml with every fact the version's page shows: two dependencies (one at oci://), a licence and two images
// named by their annotations.
const gatewayYAML = `apiVersion: v2
name: gateway
version: 1.4.0
appVersion: "2.4.1"
description: The ingress gateway of the payments team
type: application
kubeVersion: ">=1.29.0-0"
home: https://example.com/gateway
sources: [https://git.example.com/gateway]
keywords: [ingress, gateway]
maintainers: [{name: Payments, email: payments@example.com}]
dependencies:
  - {name: redis, version: "^18.0.0", repository: "https://charts.example.com"}
  - {name: common, version: "2.x", repository: "oci://registry.example.com/charts", alias: lib}
annotations:
  artifacthub.io/license: Apache-2.0
  artifacthub.io/images: |
    - name: gateway
      image: registry.example.com/gateway:2.4.1
    - name: sidecar
      image: registry.example.com/sidecar:1.0
`

// pushArchive uploads an archive built of files and lets the twin read its bytes, as the blob store would.
func pushArchive(t *testing.T, h *formattest.Host, name, version string, files map[string]string) {
	t.Helper()
	data := tarOf(name, files)
	twinOf(h).holdArchive(data)
	r, err := pushForm(h, name+"-"+version+".tgz", data)
	wantAnswer(t, r, err, http.StatusCreated, "")
}

// viewOf describes the stored version of a chart with the fields asked for.
func viewOf(t *testing.T, h *formattest.Host, name, version string, want formats.ViewFields) formats.ViewData {
	t.Helper()
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), name)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(vs, func(v formats.VersionRow) bool { return v.Version == version })
	if i < 0 {
		t.Fatalf("%s %s is not stored", name, version)
	}
	out, err := New().View().Describe(context.Background(), h, []formats.ViewVersion{{ID: vs[i].ID, Repo: h.Ref(), Package: name, Version: version}}, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := out[vs[i].ID]
	if !ok {
		t.Fatalf("%s %s is not described", name, version)
	}
	return d
}

// asJSON renders a value of the view data as the API writes it, so that the test reads the shape a screen reads.
func asJSON(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR_HELM_021_AVersionIsDescribedInTheShapeOfAnOCIChart: a version's summary carries the description and the keywords of its
// Chart.yaml; its details the kind helm-chart, the chart in the field names an OCI chart's configuration has, the archive's digest and size, the
// licence and the images of the annotations, the links; its facts the values and the README read from the stored archive, as content of
// the archive's path (R-HELM-021, R-HELM-022, Q-HELM-31). Find reads the description and the keywords. An archive of about 700 bytes;
// milliseconds.
func TestR_HELM_021_AVersionIsDescribedInTheShapeOfAnOCIChart(t *testing.T) {
	h := newHost()
	pushArchive(t, h, "gateway", "1.4.0", map[string]string{
		"Chart.yaml": gatewayYAML, "values.yaml": "replicaCount: 2\n", "README.md": "# Gateway\n",
	})
	sum := viewOf(t, h, "gateway", "1.4.0", formats.ViewSummary)
	if sum.Description != "The ingress gateway of the payments team" || !slices.Equal(sum.Keywords, []string{"ingress", "gateway"}) ||
		sum.Deprecation != nil || sum.Metadata != nil {
		t.Fatalf("summary %+v", sum)
	}
	d := viewOf(t, h, "gateway", "1.4.0", formats.ViewSummary|formats.ViewDetails|formats.ViewFacts|formats.ViewReadme)
	md := asJSON(t, d.Metadata)
	size, _ := md["size"].(float64)
	if md["kind"] != kindChart || !strings.HasPrefix(md["digest"].(string), "sha256:") || size < 100 ||
		md["homepage"] != "https://example.com/gateway" || md["repositoryUrl"] != "https://git.example.com/gateway" ||
		!slices.Equal(d.Licenses, []string{"Apache-2.0"}) {
		t.Fatalf("details %v, licences %v", md, d.Licenses)
	}
	c := md["chart"].(map[string]any)
	if c["name"] != "gateway" || c["version"] != "1.4.0" || c["appVersion"] != "2.4.1" || c["kubeVersion"] != ">=1.29.0-0" ||
		c["type"] != "application" {
		t.Fatalf("chart %v", c)
	}
	deps := c["dependencies"].([]any)
	if len(deps) != 2 || deps[1].(map[string]any)["alias"] != "lib" || deps[1].(map[string]any)["repository"] != "oci://registry.example.com/charts" {
		t.Fatalf("dependencies %v", deps)
	}
	if a := c["annotations"].([]any); len(a) != 2 || a[0].(map[string]any)["name"] != "artifacthub.io/images" {
		t.Fatalf("annotations are a list sorted by key: %v", a)
	}
	imgs := md["images"].(map[string]any)
	if l := imgs["list"].([]any); len(l) != 2 || l[1].(map[string]any)["image"] != "registry.example.com/sidecar:1.0" || imgs["omitted"] != 0.0 {
		t.Fatalf("images %v", imgs)
	}
	files := md["chartFiles"].(map[string]any)
	if files["hasValues"] != true || files["values"] != "replicaCount: 2\n" || !d.HasReadme || d.Readme != "# Gateway\n" || d.ReadmeFile != "README.md" {
		t.Fatalf("files %v, README %q %q", files, d.Readme, d.ReadmeFile)
	}
	if !slices.Equal(d.ContentMetadata, []string{memberChartFiles}) || !slices.Equal(d.ContentPaths, []string{ArchivePath("gateway", "1.4.0")}) {
		t.Fatalf("content %v of %v", d.ContentMetadata, d.ContentPaths)
	}
	// A list's details read no archive.
	if l := viewOf(t, h, "gateway", "1.4.0", formats.ViewSummary|formats.ViewDetails); l.HasReadme || l.Metadata[memberChartFiles] != nil {
		t.Fatalf("a list's details read the archive: %+v", l)
	}
	for _, f := range []formats.ViewFind{{Repos: []string{"it/main"}, Text: "PAYMENTS"}, {Repos: []string{"it/main"}, Keyword: "ingress"}} {
		if ids, err := New().View().Find(context.Background(), h, f, 10); err != nil || len(ids) != 1 {
			t.Errorf("find %+v: %v %v", f, ids, err)
		}
	}
}

// deprecate runs the platform's deprecation of a version through the format, as the management operation does.
func deprecate(h *formattest.Host, name, version string, d *formats.Deprecation) (*formats.Deprecation, bool, error) {
	rq, err := h.NewRequest(context.Background(), http.MethodGet, ArchivePath(name, version), nil)
	if err != nil {
		return nil, false, err
	}
	return New().Deprecate(context.Background(), rq, formats.DeprecationChange{Package: name, Version: version, Deprecation: d})
}

// TestR_HELM_012_AVersionIsDeprecatedByItsChartOrThroughThePlatform: a version whose Chart.yaml says deprecated is deprecated, and its
// deprecation cannot be cleared; the platform sets and clears the flag, which every list marks and the filter finds, and each change
// raises the repository's revision, by which the index is rendered; neither carries a message (R-HELM-012, R-API-085, Q-HELM-32). A
// message, reasons, an alternate package, no version and a version the repository does not hold are refused. Archives of a few hundred
// bytes; milliseconds.
func TestR_HELM_012_AVersionIsDeprecatedByItsChartOrThroughThePlatform(t *testing.T) {
	h := newHost()
	pushArchive(t, h, "nginx", "1.0.0", map[string]string{"Chart.yaml": chartYAML("nginx", "1.0.0")})
	pushArchive(t, h, "old", "0.1.0", map[string]string{"Chart.yaml": chartYAML("old", "0.1.0") + "deprecated: true\n"})
	if d := viewOf(t, h, "old", "0.1.0", formats.ViewSummary); d.Deprecation == nil || d.Deprecation.Message != "" {
		t.Fatalf("a chart its Chart.yaml deprecates: %+v", d.Deprecation)
	}
	if _, _, err := deprecate(h, "old", "0.1.0", nil); errs.KindOf(err) != errs.Unprocessable || !strings.Contains(err.Error(), "Chart.yaml") {
		t.Fatalf("the clear of a Chart.yaml's deprecation: %v", err)
	}
	if _, changed, err := deprecate(h, "old", "0.1.0", &formats.Deprecation{}); err != nil || changed {
		t.Fatalf("the platform's deprecation of a chart its Chart.yaml deprecates changes nothing: %v %v", changed, err)
	}
	rev := twinOf(h).revision
	held, changed, err := deprecate(h, "nginx", "1.0.0", &formats.Deprecation{Message: "  "})
	if err != nil || !changed || held == nil || twinOf(h).revision != rev+1 {
		t.Fatalf("set: %+v %v %v, revision %d after %d", held, changed, err, twinOf(h).revision, rev)
	}
	if _, changed, err := deprecate(h, "nginx", "v1", &formats.Deprecation{}); err != nil || changed {
		t.Fatalf("a repeat in another spelling changes nothing: %v %v", changed, err)
	}
	if d := viewOf(t, h, "nginx", "1.0.0", formats.ViewSummary); d.Deprecation == nil || d.Deprecation.Message != "" {
		t.Fatalf("the platform's deprecation: %+v", d.Deprecation)
	}
	ids, err := New().DeprecatedVersions(context.Background(), h, []string{"it/main"}, 10)
	if err != nil || len(ids) != 2 {
		t.Fatalf("deprecated versions %v %v", ids, err)
	}
	if _, changed, err := deprecate(h, "nginx", "1.0.0", nil); err != nil || !changed {
		t.Fatalf("clear: %v %v", changed, err)
	}
	if d := viewOf(t, h, "nginx", "1.0.0", formats.ViewSummary); d.Deprecation != nil {
		t.Fatalf("a cleared deprecation: %+v", d.Deprecation)
	}
	for name, c := range map[string]struct {
		version string
		d       *formats.Deprecation
		kind    errs.Kind
	}{
		"reasons":       {"1.0.0", &formats.Deprecation{Reasons: []string{"Legacy"}}, errs.Unprocessable},
		"alternate":     {"1.0.0", &formats.Deprecation{Alternate: &formats.DeprecationAlternate{Package: "x"}}, errs.Unprocessable},
		"a message":     {"1.0.0", &formats.Deprecation{Message: "use 2.x"}, errs.Unprocessable},
		"no version":    {"", &formats.Deprecation{}, errs.Unprocessable},
		"a version not": {"9.0.0", &formats.Deprecation{}, errs.NotFound},
	} {
		if _, _, err := deprecateVersion(h, "nginx", c.version, c.d); errs.KindOf(err) != c.kind {
			t.Errorf("%s: %v, want %v", name, err, c.kind)
		}
	}
}

// deprecateVersion runs the deprecation with a request of the chart's first archive, for a version that may not exist.
func deprecateVersion(h *formattest.Host, name, version string, d *formats.Deprecation) (*formats.Deprecation, bool, error) {
	rq, err := h.NewRequest(context.Background(), http.MethodGet, ArchivePath(name, "1.0.0"), nil)
	if err != nil {
		return nil, false, err
	}
	return New().Deprecate(context.Background(), rq, formats.DeprecationChange{Package: name, Version: version, Deprecation: d})
}
