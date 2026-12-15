package oci

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// chartPackage is a chart's package as `helm package` writes it, of a few hundred bytes.
func chartPackage(t *testing.T, files map[string]string) []byte {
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

// TestR_OCI_042_APushKeepsAChartsReadmeAndValuesAndThePageReadsTheRow: a chart's push reads the README and values from its content layer
// before the commit and keeps them with the manifest's row; the version's page reads the row and never the layer (the data port offers
// the view no way to open one, and a row whose text differs from the layer's is what the page shows). A row whose files are not read, as
// a remote's fill leaves it, shows neither, and the commit of its content layer queues its read; the commit of another blob does not
// (Q-OCI-348). Unit, milliseconds; a chart of a few hundred bytes.
func TestR_OCI_042_APushKeepsAChartsReadmeAndValuesAndThePageReadsTheRow(t *testing.T) {
	ctx := context.Background()
	fx := newFixture(t, formattest.HostOptions{})
	cfgBytes := []byte(`{"apiVersion":"v2","name":"web","version":"0.3.0"}`)
	content := chartPackage(t, map[string]string{
		"Chart.yaml": "apiVersion: v2\nname: web\nversion: 0.3.0\n", "README.md": "# web\n", "values.yaml": "replicaCount: 2\n",
	})
	cfg, layer := fx.blob("charts/web", cfgBytes), fx.blob("charts/web", content)
	other := fx.blob("charts/web", []byte("other"))
	m := []byte(fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":{"mediaType":%q,"digest":%q,"size":%d},`+
		`"layers":[{"mediaType":%q,"digest":%q,"size":%d}]}`,
		ctImage, manifest.MediaTypeHelmConfig, cfg, len(cfgBytes), manifest.MediaTypeHelmContent, layer, len(content)))
	fx.wantStatus(fx.put("charts/web/manifests/0.3.0", m, ctImage), http.StatusCreated, "")

	sum, _ := manifest.ParseDigest(sha(m))
	k := mkey{fx.h.Ref().ID, "charts/web", sum}
	row := fx.twin.manifests[k]
	docs, ok := chartarchive.ParseDocs(row.ChartFiles)
	if lsum, _ := manifest.ParseDigest(layer); row.ChartLayer == nil || *row.ChartLayer != lsum || !ok ||
		docs.Values != "replicaCount: 2\n" || docs.Readme != "# web\n" || docs.ReadmeName != "README.md" {
		t.Fatalf("the push kept layer %v, files %v %+v", row.ChartLayer, ok, docs)
	}

	page := func() formats.ViewData {
		t.Helper()
		vs, _, err := fx.h.Packages().Versions(ctx, fx.h.Ref(), "charts/web")
		if err != nil || len(vs) != 1 {
			t.Fatalf("the chart's versions: %v %v", vs, err)
		}
		out, err := New().View().Describe(ctx, fx.h, []formats.ViewVersion{{ID: vs[0].ID, Repo: fx.h.Ref(), Package: "charts/web", Version: "0.3.0"}},
			formats.ViewSummary|formats.ViewDetails|formats.ViewFacts|formats.ViewReadme, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out[vs[0].ID]
	}
	row.ChartFiles = chartarchive.Docs{Readme: "# kept\n", ReadmeName: "README.md", Values: "kept: true\n", HasValues: true}.JSON()
	fx.twin.manifests[k] = row
	d := page()
	files, _ := d.Metadata[memberChartFiles].(map[string]any)
	if files["values"] != "kept: true\n" || d.Readme != "# kept\n" || len(d.ContentPaths) == 0 || d.ContentPaths[len(d.ContentPaths)-1] != BlobPath("charts/web", layer) {
		t.Fatalf("the page shows %v, README %q, content %v; want the row's, as content of the layer", files, d.Readme, d.ContentPaths)
	}

	// A row whose files are not read: no README, no values; the commit of the layer queues its read.
	row.ChartFiles = nil
	fx.twin.manifests[k] = row
	if d := page(); d.HasReadme || d.Metadata[memberChartFiles] != nil {
		t.Fatalf("an unread chart shows %+v", d)
	}
	commit := func(digest string, data []byte) {
		t.Helper()
		s := sha256.Sum256(data)
		ev := formats.CommitEvent{Path: formats.Path{Path: BlobPath("charts/web", digest)}, Digests: formats.Digests{SHA256: s[:]}, Repo: fx.h.Ref(), Data: fx.twin}
		if err := fx.f.OnCommit(ctx, nil, ev); err != nil {
			t.Fatalf("the commit of %s: %v", digest, err)
		}
	}
	commit(other, []byte("other"))
	if len(fx.twin.configReads) != 0 {
		t.Fatalf("the commit of another blob queued %v", fx.twin.configReads)
	}
	commit(layer, content)
	if len(fx.twin.configReads) != 1 || fx.twin.configReads[0] != k {
		t.Fatalf("the commit of the content layer queued %v, want the chart's read", fx.twin.configReads)
	}
}
