package helm

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_007_AFirstLookupOfAHelmRemoteReadsTheChartFromTheUpstreamsIndex: a remote no client has read through holds no rows of its
// upstream's index; the lookup reads the chart's versions from the index the catalogue reads, in any case of the name, and its probe
// names the archive.
func TestR_CUR_007_AFirstLookupOfAHelmRemoteReadsTheChartFromTheUpstreamsIndex(t *testing.T) {
	es := kitEntries()
	h := remoteHost(kitRemote(es))
	f := h.Format().(*Format)
	f.Bind(h, nil, nil)
	u, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: map[string][]byte{fileIndex: upstreamIndex(es...)}})
	if err != nil {
		t.Fatal(err)
	}
	a := remoteAdapter{f: f}
	for _, name := range []string{kitChart, "PodInfo"} {
		p, err := a.Package(context.Background(), u, name, discover.VersionsRequest{})
		if err != nil || !p.Found || p.Name != kitChart || p.Total != 2 || p.Versions[0].Version != kitRefused {
			t.Errorf("Package(%s) = %q found %v %+v, %v; want %s with 2 versions", name, p.Name, p.Found, p.Versions, err, kitChart)
		}
	}
	if p, err := a.Package(context.Background(), u, "absent-chart", discover.VersionsRequest{}); err != nil || p.Found {
		t.Errorf("Package(absent-chart) = found %v, %v; want not found", p.Found, err)
	}
	probe, ok, err := a.VersionProbe(context.Background(), u, kitChart, kitKept)
	if err != nil || !ok || len(probe.Files) != 1 || probe.Files[0].Path != ArchivePath(kitChart, kitKept) {
		t.Errorf("VersionProbe = %+v %v %v", probe, ok, err)
	}
}

// TestR_CUR_029_AHelmLookupReadsHelmInstallAndTheChartsPage: what Artifact Hub and a README show to copy reads as the chart and the
// version --version names; a text of no chart's name is the shape error.
func TestR_CUR_029_AHelmLookupReadsHelmInstallAndTheChartsPage(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"kube-prometheus-stack", "kube-prometheus-stack", ""},
		{"prometheus-community/kube-prometheus-stack", "kube-prometheus-stack", ""},
		{"helm install my-release prometheus-community/kube-prometheus-stack --version 66.3.1 -n monitoring", "kube-prometheus-stack", "66.3.1"},
		{"helm upgrade --install prom prometheus-community/prometheus -f values.yaml", "prometheus", ""},
		{"helm install prometheus-community/prometheus --generate-name", "prometheus", ""},
		{"helm pull oci://ghcr.io/stefanprodan/charts/podinfo --version 6.7.1", "podinfo", "6.7.1"},
		{"helm show values prometheus-community/prometheus", "prometheus", ""},
		{"https://artifacthub.io/packages/helm/prometheus-community/kube-prometheus-stack", "kube-prometheus-stack", ""},
		{"https://artifacthub.io/packages/helm/prometheus-community/kube-prometheus-stack/66.3.1", "kube-prometheus-stack", "66.3.1"},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"helm install", "kube prometheus"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a chart; want the shape error", in)
		}
	}
}
