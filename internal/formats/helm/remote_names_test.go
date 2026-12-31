package helm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// passUpstream is the upstream a catalogue call or a mirror pass hands the format, over a remote of the kit: Document reads the stored
// index (true while the remote holds one) and counts the reads; the format reaches the rows through its bound port.
type passUpstream struct {
	stored bool
	// doc is the upstream's index, read when the remote stores none.
	doc   []byte
	reads int
}

var (
	_ discover.Upstream       = (*passUpstream)(nil)
	_ discover.RepositoryIDer = (*passUpstream)(nil)
)

func (u *passUpstream) Base() *url.URL            { b, _ := url.Parse(kitUpstream); return b }
func (u *passUpstream) Settings() json.RawMessage { return nil }
func (u *passUpstream) RepositoryID() int64       { return 1 }
func (u *passUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return &discover.Response{Status: http.StatusNotFound}, nil
}

func (u *passUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	u.reads++
	return u.doc, (u.stored || u.doc != nil) && path == fileIndex, nil
}

func (u *passUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

// namesIndex is an upstream index of three charts, about 900 bytes: kube-state-metrics in three versions (one a pre-release) with its
// keywords, prometheus, whose newest version is deprecated, and redis.
const namesIndex = `apiVersion: v1
entries:
  kube-state-metrics:
  - {name: kube-state-metrics, version: 6.4.0, description: Install kube-state-metrics to generate cluster metrics, created: "2026-11-01T10:00:00Z", keywords: [metric, monitoring], urls: [kube-state-metrics-6.4.0.tgz]}
  - {name: kube-state-metrics, version: 7.0.0-rc.1, description: Install kube-state-metrics to generate cluster metrics, created: "2026-12-01T10:00:00Z", keywords: [metric, monitoring], urls: [kube-state-metrics-7.0.0-rc.1.tgz]}
  - {name: kube-state-metrics, version: 6.4.1, description: Install kube-state-metrics to generate cluster metrics, created: "2026-11-15T10:00:00Z", keywords: [metric, monitoring], urls: [kube-state-metrics-6.4.1.tgz]}
  prometheus:
  - {name: prometheus, version: 27.0.0, description: Prometheus is a monitoring system and time series database, deprecated: true, created: "2026-12-02T10:00:00Z", urls: [prometheus-27.0.0.tgz]}
  - {name: prometheus, version: 26.1.0, description: Prometheus is a monitoring system and time series database, created: "2026-11-02T10:00:00Z", urls: [prometheus-26.1.0.tgz]}
  redis:
  - {name: redis, version: 0.1.0, description: A key-value store, created: "2026-10-01T10:00:00Z", urls: [redis-0.1.0.tgz]}
generated: "2026-12-02T10:00:00Z"
`

// namesHost is a remote of the kit whose rows are namesIndex's, bound for the catalogue and the mirror.
func namesHost(t *testing.T) *formattest.Host {
	t.Helper()
	h := remoteHost(&formattest.MemRemote{})
	fill(t, h, []byte(namesIndex), time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC), time.Time{})
	h.Format().(*Format).Bind(h, nil, nil)
	return h
}

// TestR_HELM_014_TheHintNamesTheIndex: the connection test's answer of a chart repository's site, a GitHub Pages 404 and a page with 200,
// gives the hint that the URL is the folder of its index.yaml; an answer that is neither YAML nor JSON, a PNG, gives the hint that it is no
// index; an index in YAML or JSON gives none, and neither does a refusal or a server's failure (R-HELM-014, Q-HELM-18). Microseconds;
// bodies of a few hundred bytes.
func TestR_HELM_014_TheHintNamesTheIndex(t *testing.T) {
	const addr = "https://prometheus-community.github.io/index.yaml"
	page := `<!DOCTYPE html><html><head><title>Helm Charts</title></head><body><a href="https://github.com/">GitHub</a></body></html>`
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		code string
	}{
		{"a GitHub Pages 404", formats.ProbeAnswer{Address: addr, Status: 404, ContentType: "text/html; charset=utf-8", Body: []byte(page)}, HintIndexExpected},
		{"a site's page", formats.ProbeAnswer{Address: addr, Status: 200, ContentType: "text/html", Body: []byte(page)}, HintIndexExpected},
		{"a PNG", formats.ProbeAnswer{Address: addr, Status: 200, ContentType: "image/png", Body: []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")}, HintIndexUnreadable},
		{"an index as GitHub Pages serves it", formats.ProbeAnswer{Address: addr, Status: 200, ContentType: "application/octet-stream", Body: []byte(namesIndex)}, ""},
		{"an index that begins with a comment", formats.ProbeAnswer{Address: addr, Status: 200, ContentType: "text/yaml", Body: []byte("# generated\n---\nentries: {}\napiVersion: v1\n")}, ""},
		{"an index in JSON", formats.ProbeAnswer{Address: addr, Status: 200, ContentType: "application/json", Body: []byte(`{"apiVersion":"v1","entries":{}}`)}, ""},
		{"an index cut at 64 KiB", formats.ProbeAnswer{Address: addr, Status: 200, Body: []byte("entries:\n  a:\n  - name: a\n"), Cut: true}, ""},
		{"a refusal", formats.ProbeAnswer{Address: addr, Status: http.StatusUnauthorized, ContentType: "text/html", Body: []byte(page)}, ""},
		{"a server's failure", formats.ProbeAnswer{Address: addr, Status: http.StatusBadGateway, ContentType: "text/html", Body: []byte(page)}, ""},
	}
	for _, c := range cases {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		switch {
		case c.code == "" && ok:
			t.Errorf("%s: hint %+v, want none", c.name, h)
		case c.code != "" && (!ok || h.Code != c.code || !strings.HasPrefix(h.Message, addr+" ")):
			t.Errorf("%s: hint %+v %v, want %s naming the address", c.name, h, ok, c.code)
		}
	}
}

// TestR_HELM_014_ThePresetsAreTheWellKnownChartRepositories: the descriptor offers the one preset of Q-HELM-17, Prometheus Community,
// the default, github.com an extra host of it because its archives are release assets, receiving no credential; the upstream test
// reads index.yaml. The hosts are data: nothing is dialed (R-HELM-014, R-REPO-062). Microseconds.
func TestR_HELM_014_ThePresetsAreTheWellKnownChartRepositories(t *testing.T) {
	d := New().Descriptor()
	var got []string
	for _, p := range d.UpstreamPresets {
		row := p.ID + " " + p.DisplayName + " " + p.URL
		for _, x := range p.ExtraHosts {
			row += " +" + x.Pattern
			if x.SendCredentials {
				row += "(credential)"
			}
		}
		if p.Default {
			row += " default"
		}
		got = append(got, row)
	}
	want := []string{
		"prometheus-community Prometheus Community https://prometheus-community.github.io/helm-charts/ +github.com default",
	}
	if !slices.Equal(got, want) || d.ProbePath != fileIndex {
		t.Fatalf("presets %q with the probe path %q, want %q and %q", got, d.ProbePath, want, fileIndex)
	}
	if def, ok := d.DefaultPreset(); !ok || def.ID != "prometheus-community" {
		t.Fatalf("the default preset is %+v", def)
	}
}

// TestR_HELM_014_TheSearchFindsChartsByTheWordsOfTheIndex: the search over a remote's index finds a chart by a word of its name, its
// description or its keywords, every word of one version, case-insensitive; with NamesOnly by its name alone; a page holds Limit hits by
// name and its cursor leads to the next; each hit is the chart's newest version by Helm's order with its description, keywords and
// deprecation. It finds the same over the rows of the index the remote stores and over the upstream's index of a remote that stores none
// (Q-CUR-296). Milliseconds; the index of about 900 bytes.
func TestR_HELM_014_TheSearchFindsChartsByTheWordsOfTheIndex(t *testing.T) {
	for _, stored := range []bool{true, false} {
		t.Run(map[bool]string{true: "the rows of the stored index", false: "the upstream's index of a remote that stores none"}[stored], func(t *testing.T) {
			searchTheIndex(t, stored)
		})
	}
}

func searchTheIndex(t *testing.T, stored bool) {
	h := namesHost(t)
	twinOf(h).indexStored = stored
	ra := h.Format().Remote().(remoteAdapter)
	ctx := context.Background()
	u := &passUpstream{stored: stored}
	if !stored {
		u.doc = []byte(namesIndex)
	}
	search := func(q discover.SearchQuery) []string {
		t.Helper()
		var names []string
		for range 5 {
			p, err := ra.searchIndex(ctx, u, q)
			if err != nil {
				t.Fatalf("%q: %v", q.Text, err)
			}
			for _, hit := range p.Hits {
				names = append(names, hit.Name)
			}
			if p.Done {
				return names
			}
			q.Cursor = p.Cursor
		}
		t.Fatalf("%q did not end within 5 pages", q.Text)
		return nil
	}
	for _, c := range []struct {
		q    discover.SearchQuery
		want []string
	}{
		{discover.SearchQuery{Text: "Monitoring"}, []string{"kube-state-metrics", "prometheus"}},
		{discover.SearchQuery{Text: "monitoring", Limit: 1}, []string{"kube-state-metrics", "prometheus"}},
		{discover.SearchQuery{Text: "metric monitoring"}, []string{"kube-state-metrics"}},
		{discover.SearchQuery{Text: "monitoring", NamesOnly: true}, nil},
		{discover.SearchQuery{Text: "red"}, []string{"redis"}},
		{discover.SearchQuery{Text: "50%"}, nil},
	} {
		if got := search(c.q); !slices.Equal(got, c.want) {
			t.Errorf("%+v finds %v, want %v", c.q, got, c.want)
		}
	}
	p, err := ra.searchIndex(ctx, u, discover.SearchQuery{Text: "monitoring"})
	if err != nil || len(p.Hits) != 2 {
		t.Fatalf("the hits: %+v %v", p, err)
	}
	ksm, prom := p.Hits[0], p.Hits[1]
	if ksm.Latest != "7.0.0-rc.1" || !slices.Equal(ksm.Keywords, []string{"metric", "monitoring"}) || ksm.Updated.Day() != 1 || len(ksm.Flags) != 0 {
		t.Errorf("kube-state-metrics: %+v, want its newest version 7.0.0-rc.1 with its keywords", ksm)
	}
	if prom.Latest != "27.0.0" || !slices.Equal(prom.Flags, []string{"deprecated"}) || !strings.HasPrefix(prom.Description, "Prometheus is") {
		t.Errorf("prometheus: %+v, want 27.0.0 deprecated", prom)
	}
	if got, err := ra.Search(ctx, u, discover.SearchQuery{Text: "monitoring"}); err != nil || len(got.Hits) != 2 {
		t.Errorf("Search: %+v %v, want the two hits of searchIndex (Q-HELM-33)", got, err)
	}
	if caps, err := ra.CatalogueCaps(ctx, u); err != nil || caps.Search != discover.SearchIndex || caps.SearchHint != discover.SearchHintHelmIndex {
		t.Errorf("the capabilities: %+v %v, want the search over the index with the hint helmIndex", caps, err)
	}
}

// TestR_HELM_015_TheShadowingCheckReadsTheIndexRows: a remote that holds no index answers unknown and queues the fill of its index once
// per call, and an offline one answers not served and queues nothing (Q-ARCH-1470); once it holds one, a chart its index lists is served, a name that differs by case or that the index does not list is not, and
// a version the remote holds that the upstream dropped is served (R-HELM-015, Q-HELM-20, R-REPO-029). Microseconds.
func TestR_HELM_015_TheShadowingCheckReadsTheIndexRows(t *testing.T) {
	h := namesHost(t)
	tw := twinOf(h)
	ctx := context.Background()
	ask := func(name string) (bool, bool) {
		t.Helper()
		served, known, err := formattest.NameFacts(remoteAdapter{}.ServesName(ctx, h, formats.NameQuery{Remote: h.Ref(), Name: name}))
		if err != nil {
			t.Fatal(err)
		}
		return served, known
	}
	if served, known, err := formattest.NameFacts((remoteAdapter{}).ServesName(ctx, h, formats.NameQuery{Remote: h.Ref(), Name: "dropped", Offline: true})); err != nil ||
		served || !known || tw.fills != 0 {
		t.Fatalf("an offline remote without an index: served %v known %v %v, %d fills queued, want not served and none", served, known, err, tw.fills)
	}
	if served, known := ask("dropped"); served || known || tw.fills != 1 {
		t.Fatalf("a remote without an index: served %v known %v, %d fills queued, want unknown and one fill", served, known, tw.fills)
	}
	tw.indexStored = true
	for name, want := range map[string]bool{"redis": true, "Redis": false, "absent": false} {
		if served, known := ask(name); served != want || !known {
			t.Errorf("%s: served %v known %v, want served %v and known", name, served, known, want)
		}
	}
	if a, err := (remoteAdapter{}).ServesName(ctx, h, formats.NameQuery{Remote: h.Ref(), Name: "absent"}); err != nil || !slices.Equal(a.Rests, []formats.Path{{Path: fileIndex}}) {
		t.Errorf("the answer rests on %v, %v; want the stored index", a.Rests, err)
	}
	if err := hold(h, "dropped", "1.0.0", chartOf("dropped", "1.0.0", "x")); err != nil {
		t.Fatal(err)
	}
	if served, _ := ask("dropped"); !served || tw.fills != 1 {
		t.Errorf("a held version the upstream dropped: served %v, %d fills, want served and no further fill", served, tw.fills)
	}
}

// TestR_HELM_016_AMirrorListsTheIndexAndPlansEachVersion: a pass by listing reads the index once per page and returns the charts the scope
// admits, by name, Limit a page; by names the include patterns without a wildcard; a chart's plan is the archive of each version, newest
// first by Helm's order, a pre-release marked, read from the rows without the index (R-HELM-016). Milliseconds; the index of about 900
// bytes.
func TestR_HELM_016_AMirrorListsTheIndexAndPlansEachVersion(t *testing.T) {
	h := namesHost(t)
	ra := h.Format().Remote().(remoteAdapter)
	ctx := context.Background()
	u := &passUpstream{stored: true}
	notRedis := discover.Scope{Admits: func(n string) bool { return n != "redis" }}
	var names []string
	rq := discover.PageRequest{Method: discover.MethodListing, Scope: notRedis, Limit: 2}
	for range 4 {
		p, err := ra.MirrorNames(ctx, u, rq)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, p.Names...)
		if p.Done {
			break
		}
		rq.Cursor = p.Cursor
	}
	if want := []string{"kube-state-metrics", "prometheus"}; !slices.Equal(names, want) || u.reads != 2 {
		t.Errorf("the listing: %v after %d reads of the index, want %v after two pages' reads", names, u.reads, want)
	}
	p, err := ra.MirrorNames(ctx, u, discover.PageRequest{Method: discover.MethodNames, Scope: discover.Scope{
		Include: []string{"redis", "kube-*", "Not A Chart"}, Admits: func(string) bool { return true },
	}})
	if err != nil || !slices.Equal(p.Names, []string{"redis"}) || !p.Done {
		t.Errorf("by names: %+v %v, want redis alone", p, err)
	}
	if _, err := ra.MirrorNames(ctx, &passUpstream{}, discover.PageRequest{Method: discover.MethodListing}); !errors.Is(err, discover.ErrMethodUnavailable) {
		t.Errorf("a listing of an upstream without an index: %v, want ErrMethodUnavailable", err)
	}
	reads := u.reads
	plan, err := ra.MirrorPlan(ctx, u, "kube-state-metrics")
	if err != nil {
		t.Fatal(err)
	}
	var items []string
	for _, it := range plan.Items {
		s := it.Version + " " + it.Path
		if it.Prerelease {
			s += " pre" // the engine marks a pre-release, never the plan (Q-ARCH-1509)
		}
		items = append(items, s)
	}
	want := []string{
		"7.0.0-rc.1 charts/kube-state-metrics/kube-state-metrics-7.0.0-rc.1.tgz",
		"6.4.1 charts/kube-state-metrics/kube-state-metrics-6.4.1.tgz",
		"6.4.0 charts/kube-state-metrics/kube-state-metrics-6.4.0.tgz",
	}
	if !slices.Equal(items, want) || u.reads != reads {
		t.Errorf("the plan: %q after %d more reads of the index, want %q after none", items, u.reads-reads, want)
	}
	if plan, err := ra.MirrorPlan(ctx, u, "absent"); err != nil || len(plan.Items) != 0 {
		t.Errorf("the plan of a chart the index does not list: %+v %v", plan, err)
	}
}

// TestR_HELM_013_ARowAnotherFillChangedIsMappedAtTheNextFill: a fill whose PrepareFill found an entry unchanged, and so recorded no address
// for it, while another fill changed that entry's row before this one's transaction, writes the row with a sum no entry has; the next fill
// of the same index therefore records the entry's address again, so that the URL map no longer holds the other fill's (R-HELM-013,
// R-REPO-043). Milliseconds; indexes of about 1 KB.
func TestR_HELM_013_ARowAnotherFillChangedIsMappedAtTheNextFill(t *testing.T) {
	h := remoteHost(&formattest.MemRemote{})
	ctx := context.Background()
	ra := h.Format().Remote()
	base, _ := url.Parse(kitUpstream)
	a := chartOf(kitChart, kitKept, "a")
	onIndexHost := upstreamIndex(upstreamEntry{kitChart, kitKept, a})
	onCDN := []byte(strings.Replace(string(onIndexHost), "- "+kitChart+"-"+kitKept+".tgz", "- https://cdn.kit.test/"+kitChart+"-"+kitKept+".tgz", 1))
	t0 := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	fill(t, h, onIndexHost, t0, time.Time{})

	// B fetched the same index and found its entry unchanged: it records no address.
	b, err := ra.PrepareFill(ctx, formats.RemoteContext{Repo: h.Repo(), Upstream: base, Data: h.FormatData(ID)}, remoteIndexPath(), "",
		strings.NewReader(string(onIndexHost)), int64(len(onIndexHost)))
	if err != nil || len(b.Mappings) != 0 {
		t.Fatalf("B's PrepareFill: %v %v, want no address", mapped(b), err)
	}
	// A, an index that moved the archive to the CDN, commits first and records the CDN's address.
	if p := fill(t, h, onCDN, t0.Add(time.Minute), t0); len(p.Mappings) != 2 {
		t.Fatalf("A's addresses: %v", mapped(p))
	}
	// B commits last, as the newer fetch: its row is written, marked as one whose address it did not record.
	err = h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		_, err := ra.OnFill(ctx, tx, formats.FillEvent{
			Repo: h.Ref(), Path: remoteIndexPath(), Prepared: b, StoredAt: t0.Add(time.Minute), FetchedAt: t0.Add(2 * time.Minute),
			Packages: w, Data: h.FormatData(ID),
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The next fill of B's index records the index host's address again.
	next := fill(t, h, onIndexHost, t0.Add(3*time.Minute), t0.Add(2*time.Minute))
	want := []string{
		"charts/podinfo/podinfo-1.2.0.tgz https://charts.kit.test/podinfo-1.2.0.tgz",
		"charts/podinfo/podinfo-1.2.0.tgz.prov https://charts.kit.test/podinfo-1.2.0.tgz.prov",
	}
	if got := mapped(next); !slices.Equal(got, want) {
		t.Errorf("the next fill records %v, want %v", got, want)
	}
	if again := fill(t, h, onIndexHost, t0.Add(4*time.Minute), t0.Add(3*time.Minute)); len(again.Mappings) != 0 {
		t.Errorf("a fill after it records %v, want nothing", mapped(again))
	}
}
