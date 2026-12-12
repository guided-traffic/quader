package index

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/helm/chart"
)

var update = flag.Bool("update", false, "write the golden index of testdata/")

// helmIndex and the types below are a copy of Helm's `repo.IndexFile`, `repo.ChartVersion` (with `chart.Metadata` inline),
// `chart.Maintainer` and `chart.Dependency` of Helm 4.3: every field Helm's strict loader knows, by its name, and no other. `created`
// and `generated` are read as text and parsed as RFC 3339, as Helm's JSON decode of a time does.
type helmIndex struct {
	ServerInfo  map[string]any                 `yaml:"serverInfo"`
	APIVersion  string                         `yaml:"apiVersion"`
	Generated   string                         `yaml:"generated"`
	Entries     map[string][]*helmChartVersion `yaml:"entries"`
	PublicKeys  []string                       `yaml:"publicKeys"`
	Annotations map[string]string              `yaml:"annotations"`
}

type helmChartVersion struct {
	helmMetadata            `yaml:",inline"`
	URLs                    []string `yaml:"urls"`
	Created                 string   `yaml:"created"`
	Removed                 bool     `yaml:"removed"`
	Digest                  string   `yaml:"digest"`
	ChecksumDeprecated      string   `yaml:"checksum"`
	EngineDeprecated        string   `yaml:"engine"`
	TillerVersionDeprecated string   `yaml:"tillerVersion"`
	URLDeprecated           string   `yaml:"url"`
}

type helmMetadata struct {
	Name         string            `yaml:"name"`
	Home         string            `yaml:"home"`
	Sources      []string          `yaml:"sources"`
	Version      string            `yaml:"version"`
	Description  string            `yaml:"description"`
	Keywords     []string          `yaml:"keywords"`
	Maintainers  []*helmMaintainer `yaml:"maintainers"`
	Icon         string            `yaml:"icon"`
	APIVersion   string            `yaml:"apiVersion"`
	Condition    string            `yaml:"condition"`
	Tags         string            `yaml:"tags"`
	AppVersion   string            `yaml:"appVersion"`
	Deprecated   bool              `yaml:"deprecated"`
	Annotations  map[string]string `yaml:"annotations"`
	KubeVersion  string            `yaml:"kubeVersion"`
	Dependencies []*helmDependency `yaml:"dependencies"`
	Type         string            `yaml:"type"`
}

type helmMaintainer struct {
	Name  string `yaml:"name"`
	Email string `yaml:"email"`
	URL   string `yaml:"url"`
}

type helmDependency struct {
	Name         string   `yaml:"name"`
	Version      string   `yaml:"version"`
	Repository   string   `yaml:"repository"`
	Condition    string   `yaml:"condition"`
	Tags         []string `yaml:"tags"`
	Enabled      bool     `yaml:"enabled"`
	ImportValues []any    `yaml:"import-values"`
	Alias        string   `yaml:"alias"`
}

func strictDecode(t *testing.T, body []byte) *helmIndex {
	t.Helper()
	dec := yaml.NewDecoder(bytes.NewReader(body))
	dec.KnownFields(true)
	var ix helmIndex
	if err := dec.Decode(&ix); err != nil {
		t.Fatalf("Helm's field set does not read the index: %v\n%s", err, body)
	}
	return &ix
}

var t0 = time.Date(2026, 12, 12, 14, 48, 6, 64718000, time.UTC)

func entry(name, ver string, at time.Time) Entry {
	return Entry{
		Metadata: chart.Metadata{APIVersion: "v2", Name: name, Version: ver},
		URL:      ArchiveURL(name, ver), Digest: strings.Repeat("ab", 32), Created: at,
	}
}

// fixture is three charts: a full one with two builds of one precedence, a pre-release and a version the platform deprecated; a v1
// chart named `1.0` with dependencies; and a minimal chart named `true`. Given out of order, so that Write sorts them.
func fixture() []Chart {
	full := entry("ingress-gateway", "1.4.0+build.7", t0.Add(time.Hour))
	full.AppVersion, full.Description, full.Type = "2.4.1", "The ingress gateway of the payments team", "application"
	full.KubeVersion, full.Home, full.Icon = ">=1.29.0-0", "https://example.com/gateway", "https://example.com/icon.png"
	full.Keywords, full.Sources = []string{"ingress", "gateway"}, []string{"https://git.example.com/gateway"}
	full.Maintainers = []chart.Maintainer{{Name: "Payments", Email: "payments@example.com"}, {}}
	full.Dependencies = []chart.Dependency{
		{Name: "redis", Version: "~18.1.0", Repository: "https://charts.example.com/", Alias: "cache", Condition: "cache.enabled", Tags: []string{"store"}},
		{Name: "common", Repository: ""},
	}
	full.Annotations = map[string]string{
		"artifacthub.io/images":   "- name: gateway\n  image: registry.example.com/gateway:2.4.1\n",
		"quote":                   `say "hi" \ bye`,
		"unicode":                 "naïve – \u2028 \ufeff \x7f \u0085 ✓ 😀",
		strings.Repeat("k", 1200): "a key longer than YAML's implicit key",
	}
	older := entry("ingress-gateway", "1.4.0+build.6", t0)
	pre := entry("ingress-gateway", "1.5.0-rc.1", t0)
	pre.Deprecated = true
	v1 := entry("1.0", "v0.3", t0)
	v1.APIVersion = "v1"
	v1.Dependencies = []chart.Dependency{{Name: "mysql", Version: "1.x", Repository: "@stable"}}
	return []Chart{
		{Name: "true", Versions: []Entry{entry("true", "1.0.0", t0)}},
		{Name: "ingress-gateway", Versions: []Entry{older, full, pre}},
		{Name: "1.0", Versions: []Entry{v1}},
	}
}

func write(t *testing.T, h Header, charts []Chart) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := Write(&b, h, charts); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestR_HELM_006_TheWriterMatchesItsGoldenIndex: the index of the fixture equals testdata/index.yaml, and so do the bytes of the same rows
// given in another order. Unit, an index of 3 KiB.
func TestR_HELM_006_TheWriterMatchesItsGoldenIndex(t *testing.T) {
	h := Header{Generated: t0.Add(2 * time.Hour), ContextPath: "/api/helm/payments/helm-local"}
	got := write(t, h, fixture())
	path := filepath.Join("testdata", "index.yaml")
	if *update {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the index differs from its golden file:\n%s", got)
	}
	shuffled := fixture()
	shuffled[0], shuffled[2] = shuffled[2], shuffled[0]
	vs := shuffled[1].Versions
	vs[0], vs[2] = vs[2], vs[0]
	if again := write(t, h, shuffled); !bytes.Equal(again, got) {
		t.Error("identical rows in another order give other bytes")
	}
}

// TestR_HELM_006_HelmsStrictLoaderReadsTheIndex: the golden index decodes with KnownFields into Helm's field set; every value comes back
// as written, the quoted, multi-line and Unicode ones included; chart names `true`, `1.0`, `null`, `yes` and `~` stay strings; a byte
// that is no UTF-8 is U+FFFD; the versions come in R-HELM-004's order; an empty repository's index is `entries: {}`, and a remote's has
// no serverInfo. Unit, indexes of 3 KiB.
func TestR_HELM_006_HelmsStrictLoaderReadsTheIndex(t *testing.T) {
	h := Header{Generated: t0, ContextPath: "/api/helm/payments/helm-local"}
	charts := fixture()
	ix := strictDecode(t, write(t, h, charts))
	if ix.APIVersion != "v1" || ix.ServerInfo["contextPath"] != h.ContextPath {
		t.Errorf("apiVersion %q, serverInfo %v", ix.APIVersion, ix.ServerInfo)
	}
	if g, err := time.Parse(time.RFC3339Nano, ix.Generated); err != nil || !g.Equal(t0) {
		t.Errorf("generated %q: %v", ix.Generated, err)
	}
	var order []string
	for _, cv := range ix.Entries["ingress-gateway"] {
		order = append(order, cv.Version)
	}
	if got := strings.Join(order, " "); got != "1.5.0-rc.1 1.4.0+build.7 1.4.0+build.6" {
		t.Errorf("versions in the order %s", got)
	}
	cv := ix.Entries["ingress-gateway"][1]
	full := charts[1].Versions[1] // Write sorted the rows in place
	if !reflect.DeepEqual(cv.Annotations, full.Annotations) || !reflect.DeepEqual(cv.Keywords, full.Keywords) {
		t.Errorf("annotations or keywords changed:\n%q\n%q", cv.Annotations, full.Annotations)
	}
	if created, err := time.Parse(time.RFC3339Nano, cv.Created); err != nil || !created.Equal(full.Created) {
		t.Errorf("created %q: %v", cv.Created, err)
	}
	if cv.URLs[0] != "charts/ingress-gateway/ingress-gateway-1.4.0+build.7.tgz" || cv.Digest != full.Digest || cv.Deprecated {
		t.Errorf("urls %v, digest %q, deprecated %v", cv.URLs, cv.Digest, cv.Deprecated)
	}
	if d := cv.Dependencies[0]; d.Alias != "cache" || d.Condition != "cache.enabled" || d.Tags[0] != "store" || d.Version != "~18.1.0" {
		t.Errorf("dependency %+v", d)
	}
	if len(cv.Maintainers) != 2 || cv.Maintainers[0].Email != "payments@example.com" || *cv.Maintainers[1] != (helmMaintainer{}) {
		t.Errorf("maintainers %+v", cv.Maintainers)
	}
	if !ix.Entries["ingress-gateway"][0].Deprecated || ix.Entries["1.0"][0].Version != "v0.3" {
		t.Error("the platform's deprecation or a version as written is lost")
	}

	var names []Chart
	for _, n := range []string{"true", "1.0", "null", "yes", "~"} {
		names = append(names, Chart{Name: n, Versions: []Entry{entry(n, "1.0.0", t0)}})
	}
	ix = strictDecode(t, write(t, Header{Generated: t0}, names))
	for _, n := range []string{"true", "1.0", "null", "yes", "~"} {
		if cvs := ix.Entries[n]; len(cvs) != 1 || cvs[0].Name != n {
			t.Errorf("the chart named %q is not read back as a string", n)
		}
	}
	if ix.ServerInfo != nil {
		t.Errorf("a remote's index has serverInfo %v", ix.ServerInfo)
	}

	bad := entry("bad", "1.0.0", t0)
	bad.Description = "no \xff UTF-8"
	ix = strictDecode(t, write(t, Header{Generated: t0}, []Chart{{Name: "bad", Versions: []Entry{bad}}}))
	if got := ix.Entries["bad"][0].Description; got != "no \ufffd UTF-8" {
		t.Errorf("a byte that is no UTF-8 reads back as %q", got)
	}

	empty := write(t, Header{Generated: t0}, nil)
	if !bytes.Contains(empty, []byte("entries: {}\n")) || len(strictDecode(t, empty).Entries) != 0 {
		t.Errorf("an empty repository's index:\n%s", empty)
	}
}

// TestR_HELM_006_AnEntryWrittenAllocatesNothing: the writer builds no tree, so an entry costs its bytes: writing the fixture's fullest
// entry again and again allocates nothing. Unit, one entry of 1.5 KiB a run.
func TestR_HELM_006_AnEntryWrittenAllocatesNothing(t *testing.T) {
	e := fixture()[1].Versions[1]
	w := NewWriter(io.Discard, Header{Generated: t0})
	if err := w.Chart("ingress-gateway"); err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(200, func() { _ = w.Entry(&e) }); allocs != 0 {
		t.Errorf("an entry written allocates %v times", allocs)
	}
}

// TestR_HELM_006_TheWriterKeepsItsOrder: a chart named out of order and an entry before any chart are refused, and the writer stays
// refused. Unit.
func TestR_HELM_006_TheWriterKeepsItsOrder(t *testing.T) {
	w := NewWriter(io.Discard, Header{})
	e := entry("a", "1.0.0", t0)
	if err := w.Entry(&e); !errors.Is(err, ErrOrder) {
		t.Errorf("an entry before a chart: %v", err)
	}
	w = NewWriter(io.Discard, Header{})
	if err := w.Chart("b"); err != nil {
		t.Fatal(err)
	}
	if err := w.Chart("a"); !errors.Is(err, ErrOrder) {
		t.Errorf("a chart out of order: %v", err)
	}
	if err := w.Close(); !errors.Is(err, ErrOrder) {
		t.Errorf("Close after a refusal: %v", err)
	}
}
