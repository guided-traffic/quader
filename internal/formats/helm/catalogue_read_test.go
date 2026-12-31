package helm

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/index"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// keepingUpstream is the catalogue's upstream of a remote that stores no index: Kept reads the upstream's index once and keeps the
// form the format parsed, as the engine's keeper does within its period; the stored copy is never read.
type keepingUpstream struct {
	doc   []byte
	reads int
	kept  any
}

var (
	_ discover.Keeping        = (*keepingUpstream)(nil)
	_ discover.RepositoryIDer = (*keepingUpstream)(nil)
)

func (u *keepingUpstream) Base() *url.URL {
	b, _ := url.Parse("https://prometheus-community.github.io/helm-charts/")
	return b
}
func (u *keepingUpstream) Settings() json.RawMessage { return nil }
func (u *keepingUpstream) RepositoryID() int64       { return 1 }
func (u *keepingUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("the catalogue sent a request of its own")
}

func (u *keepingUpstream) Document(context.Context, string, string) ([]byte, bool, error) {
	return nil, false, errors.New("the catalogue read the stored copy of an index the remote does not store")
}

func (u *keepingUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, errors.New("the catalogue stores nothing")
}

func (u *keepingUpstream) Kept(ctx context.Context, path, _ string, parse discover.KeepParse) (any, bool, error) {
	if path != fileIndex {
		return nil, false, nil
	}
	if u.kept == nil {
		u.reads++
		v, _, err := parse(ctx, u.doc)
		if err != nil {
			return nil, false, err
		}
		u.kept = v
	}
	return u.kept, true, nil
}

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

// TestR_CUR_008_AHelmRemoteThatStoresNoIndexKeepsTheUpstreamsIndex: on a remote no client has read through, the lookups, the probe and the
// searches read the upstream's index once through the catalogue's kept documents (Q-CUR-296) and store nothing: a chart in any case of its
// name with its versions and description, a version's archive, a search by a word of the descriptions or keywords with the newest
// version's deprecation. Once the remote stores its index, the catalogue reads the rows of its fill and not the upstream. Milliseconds; an
// excerpt of prometheus-community's index (four charts, six versions, about 10 KB).
func TestR_CUR_008_AHelmRemoteThatStoresNoIndexKeepsTheUpstreamsIndex(t *testing.T) {
	ctx := context.Background()
	doc, err := os.ReadFile("testdata/prometheus-community-index.yaml")
	if err != nil {
		t.Fatal(err)
	}
	h := remoteHost(&formattest.MemRemote{})
	f := h.Format().(*Format)
	f.Bind(h, nil, nil)
	a := remoteAdapter{f: f}
	u := &keepingUpstream{doc: doc}
	for _, name := range []string{"kube-state-metrics", "Prometheus"} {
		p, err := a.Package(ctx, u, name, discover.VersionsRequest{})
		if err != nil || !p.Found || p.Total != 2 || p.Description == "" {
			t.Errorf("Package(%s) = %+v, %v; want the chart with its two versions and its description", name, p, err)
		}
	}
	if p, err := a.Package(ctx, u, "kube-prometheus-stack", discover.VersionsRequest{}); err != nil || p.Found {
		t.Errorf("a chart the excerpt does not list: %+v %v, want not found", p, err)
	}
	probe, ok, err := a.VersionProbe(ctx, u, "prometheus", "31.3.0")
	if err != nil || !ok || probe.Files[0].Path != ArchivePath("prometheus", "31.3.0") {
		t.Errorf("VersionProbe = %+v %v %v", probe, ok, err)
	}
	names := func(q discover.SearchQuery) []string {
		t.Helper()
		p, err := a.Search(ctx, u, q)
		if err != nil {
			t.Fatalf("%q: %v", q.Text, err)
		}
		var out []string
		for _, hit := range p.Hits {
			out = append(out, hit.Name)
			if hit.Name == "prometheus-operator" && !slices.Equal(hit.Flags, []string{"deprecated"}) {
				t.Errorf("prometheus-operator: %+v, want its newest version deprecated", hit)
			}
		}
		return out
	}
	if got := names(discover.SearchQuery{Text: "Monitoring"}); !slices.Equal(got, []string{"alertmanager", "kube-state-metrics", "prometheus"}) {
		t.Errorf("monitoring finds %v", got)
	}
	if got := names(discover.SearchQuery{Text: "operator prometheus"}); !slices.Equal(got, []string{"prometheus-operator"}) {
		t.Errorf("operator prometheus finds %v", got)
	}
	if got := names(discover.SearchQuery{Text: "alert", NamesOnly: true}); !slices.Equal(got, []string{"alertmanager"}) {
		t.Errorf("alert by name finds %v", got)
	}
	tw := twinOf(h)
	if u.reads != 1 || len(tw.entries) != 0 || len(tw.versions) != 0 {
		t.Fatalf("the upstream's index was read %d times, %d entry rows and %d versions written; want one read and nothing stored",
			u.reads, len(tw.entries), len(tw.versions))
	}
	// The remote stores its index now: its fill's rows answer, and the upstream is not read.
	fill(t, h, doc, time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC), time.Time{})
	tw.indexStored = true
	u.kept = nil
	if p, err := a.Package(ctx, u, "alertmanager", discover.VersionsRequest{}); err != nil || !p.Found || p.Total != 1 || u.reads != 1 {
		t.Errorf("a remote that stores its index: %+v %v, %d reads; want the chart from the rows and no read", p, err, u.reads)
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

// TestR_CUR_008_TheIndexTheCatalogueKeepsIsChargedWhileItIsRead (R-ARCH-005): the read of the upstream's index charges the replica's memory
// as a fill of it does, gives all of it back, and ends with the guard's own refusal where there is no room, never as the upstream's
// failure. Unit tier, milliseconds, the kit's index.
func TestR_CUR_008_TheIndexTheCatalogueKeepsIsChargedWhileItIsRead(t *testing.T) {
	doc := upstreamIndex(kitEntries()...)
	base, err := url.Parse(kitUpstream)
	if err != nil {
		t.Fatal(err)
	}
	parse := keepIndex(base)
	var room formattest.WorkLedger
	if _, _, err := parse(room.In(t.Context()), doc); err != nil || room.Charged <= index.HoldCost(int64(len(doc))) || room.Held != 0 {
		t.Errorf("with room: %v, charged %d and held %d", err, room.Charged, room.Held)
	}
	for grants := range room.Asked {
		full := formattest.WorkLedger{Refuse: true, Grants: grants}
		if _, _, err := parse(full.In(t.Context()), doc); !untrusted.NoRoom(err) || full.Held != 0 {
			t.Errorf("without room after %d charges: %v, %d held, want server_busy", grants, err, full.Held)
		}
	}
}
