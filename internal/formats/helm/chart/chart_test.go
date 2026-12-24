package chart

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/storedtext"
)

const v2Chart = `apiVersion: v2
name: ingress-gateway
version: 1.4.0
appVersion: "2.4.1"
description: The ingress gateway of the payments team
type: application
kubeVersion: ">=1.29.0-0"
keywords: [ingress, gateway]
maintainers:
  - name: Payments
    email: payments@example.com
dependencies:
  - name: redis
    version: ~18.1.0
    repository: https://charts.example.com/
    alias: cache
    tags: [store]
annotations:
  artifacthub.io/images: |
    - name: gateway
      image: registry.example.com/gateway:2.4.1
somethingHelmDoesNotKnow: [1, 2]
`

// TestR_HELM_005_ChartYAMLIsReadWithHelmsFieldsAndValidation: a v2 chart's fields; a v1 chart without apiVersion whose dependencies
// come from requirements.yaml; the refusals Helm's validation makes, each naming its field (a `type: operator`, two dependencies with one
// alias, an alias Helm does not take, a version Helm does not read, a missing name, apiVersion v3, a null maintainer); the bounds (a
// Chart.yaml of 128 KiB and of 128 KiB plus one byte, 128 and 129 dependencies, 65 keywords). Unit, texts of a few lines.
func TestR_HELM_005_ChartYAMLIsReadWithHelmsFieldsAndValidation(t *testing.T) {
	m, err := Parse([]byte(v2Chart))
	if err != nil {
		t.Fatal(err)
	}
	want := &Metadata{
		APIVersion: "v2", Name: "ingress-gateway", Version: "1.4.0", AppVersion: "2.4.1",
		Description: "The ingress gateway of the payments team", Type: "application", KubeVersion: ">=1.29.0-0",
		Keywords:     []string{"ingress", "gateway"},
		Maintainers:  []Maintainer{{Name: "Payments", Email: "payments@example.com"}},
		Dependencies: []Dependency{{Name: "redis", Version: "~18.1.0", Repository: "https://charts.example.com/", Alias: "cache", Tags: []string{"store"}}},
		Annotations:  map[string]string{"artifacthub.io/images": "- name: gateway\n  image: registry.example.com/gateway:2.4.1\n"},
	}
	if !reflect.DeepEqual(m, want) {
		t.Errorf("Parse(v2 chart) = %+v\nwant %+v", m, want)
	}

	m, err = Load([]byte("name: legacy\nversion: 0.3.0\n"), []byte("dependencies:\n  - name: mysql\n    version: 1.x\n    repository: '@stable'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if m.APIVersion != APIVersionV1 || len(m.Dependencies) != 1 || m.Dependencies[0].Name != "mysql" || m.Dependencies[0].Repository != "@stable" {
		t.Errorf("Load(v1 chart, requirements.yaml) = %+v", m)
	}

	base := "apiVersion: v2\nname: a\nversion: 1.0.0\n"
	for _, c := range []struct{ text, field string }{
		{base + "type: operator\n", "type"},
		{base + "dependencies:\n  - {name: x, repository: r, alias: db}\n  - {name: y, repository: r, alias: db}\n", "dependencies[1]"},
		{base + "dependencies:\n  - {name: x, repository: r}\n  - {name: x, repository: r}\n", "dependencies[1]"},
		{base + "dependencies:\n  - {name: x, repository: r, alias: my.db}\n", "dependencies[0].alias"},
		{base + "dependencies:\n  - null\n", "dependencies[0]"},
		{base + "maintainers:\n  - ~\n", "maintainers[0]"},
		{"apiVersion: v2\nname: a\nversion: 1.0.0.0\n", "version"},
		{"apiVersion: v2\nname: a\n", "version"},
		{"apiVersion: v2\nversion: 1.0.0\n", "name"},
		{"apiVersion: v2\nname: a/b\nversion: 1.0.0\n", "name"},
		{"apiVersion: v3\nname: a\nversion: 1.0.0\n", "apiVersion"},
		{base + "keywords: oops\n", "keywords"},
		{base + "description: [a, b]\n", "description"},
		{base + "deprecated: \"true\"\n", "deprecated"},
		{base + "keywords: [" + strings.Repeat("k,", MaxKeywords) + "k]\n", "keywords"},
		{base + "dependencies:\n" + dependencies(MaxDependencies+1), "dependencies"},
	} {
		_, err := Parse([]byte(c.text))
		var e *Error
		if !errors.As(err, &e) || e.Field != c.field || !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) = %v, want an error naming %q", c.text, err, c.field)
		}
	}
	if _, err := Parse([]byte(base + "dependencies:\n" + dependencies(MaxDependencies))); err != nil {
		t.Errorf("128 dependencies refused: %v", err)
	}

	at := []byte(base + "# " + strings.Repeat("x", MaxChartYAML-len(base)-3) + "\n")
	if _, err := Parse(at); len(at) != MaxChartYAML || err != nil {
		t.Errorf("a Chart.yaml of %d bytes: %v", len(at), err)
	}
	if _, err := Parse(append(at, '\n')); !errors.Is(err, ErrInvalid) {
		t.Errorf("a Chart.yaml of 128 KiB plus one byte: %v, want refused", err)
	}
	if _, err := Load([]byte(base), []byte(strings.Repeat("#", MaxRequirementsYAML+1))); !errors.Is(err, ErrInvalid) {
		t.Errorf("a requirements.yaml of 64 KiB plus one byte: %v, want refused", err)
	}
}

func dependencies(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "  - {name: d%d, repository: r}\n", i)
	}
	return b.String()
}

// TestR_HELM_005_ScalarsReadAsHelmReadsThem: Helm reads Chart.yaml as YAML 1.1 into text fields: an unquoted number is its number's text
// (`1.10` is "1.1", so the archive is ingress-1.1.tgz), `yes` is "true", a quoted scalar stays as written; a key matches without regard to
// case; `null` leaves a field empty; an anchor and a merge key are followed; white space becomes a space and what does not print goes.
// Unit, texts of a few lines.
func TestR_HELM_005_ScalarsReadAsHelmReadsThem(t *testing.T) {
	m, err := Parse([]byte(`apiVersion: v2
Name: ingress
version: 1.10
appVersion: 0755
kubeVersion: ~
keywords: [1.0, on, "1.0", 1_000, 1e3]
deprecated: yes
description: "tab\there\u0007bell"
home: &home https://example.com/
icon: *home
annotations:
  <<: {a: 1, b: x}
  b: own
  1.20: float key
`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "ingress" || m.Version != "1.1" || m.AppVersion != "493" || m.KubeVersion != "" || !m.Deprecated {
		t.Errorf("name %q, version %q, appVersion %q, kubeVersion %q, deprecated %v", m.Name, m.Version, m.AppVersion, m.KubeVersion, m.Deprecated)
	}
	if got := strings.Join(m.Keywords, "|"); got != "1|true|1.0|1000|1000" {
		t.Errorf("keywords %q", got)
	}
	if m.Description != "tab herebell" || m.Icon != "https://example.com/" {
		t.Errorf("description %q, icon %q", m.Description, m.Icon)
	}
	if want := map[string]string{"a": "1", "b": "own", "1.2": "float key"}; !reflect.DeepEqual(m.Annotations, want) {
		t.Errorf("annotations %v, want %v", m.Annotations, want)
	}
	if err := m.CheckFileName("ingress-1.1.tgz"); err != nil {
		t.Errorf("the archive name of version 1.10: %v", err)
	}
	if err := m.CheckFileName("ingress-1.10.tgz"); err == nil || !strings.Contains(err.Error(), `"ingress-1.1.tgz"`) {
		t.Errorf("a wrong file name: %v, want the name it should have", err)
	}
}

// TestR_HELM_005_AnAliasBombIsRefused: anchors that multiply a merge by ten on six levels stop at the decode's budget of nodes, at once.
// Unit, a text of 300 bytes.
func TestR_HELM_005_AnAliasBombIsRefused(t *testing.T) {
	var b strings.Builder
	b.WriteString("apiVersion: v2\nname: a\nversion: 1.0.0\nl0: &l0 {k: v}\n")
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&b, "l%d: &l%d {<<: [%s]}\n", i, i, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*l%d,", i-1), 10), ","))
	}
	b.WriteString("annotations: {<<: *l6}\n")
	_, err := Parse([]byte(b.String()))
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "nodes") {
		t.Errorf("Parse(alias bomb) = %v, want the budget of nodes", err)
	}
}

// TestR_HELM_005_AnAnnotationIsStoredAsWrittenButForWhatTheDatabaseRefuses: U+0000 in an annotation's name or value becomes U+FFFD, of two
// names that are one afterwards the first in their order stays, and the image list beside them keeps its line breaks and reads; the same
// of an entry of an upstream's index. Unit, a chart of a few lines read twenty times, a few milliseconds.
func TestR_HELM_005_AnAnnotationIsStoredAsWrittenButForWhatTheDatabaseRefuses(t *testing.T) {
	const images = "- name: gateway\n  image: registry.example.com/gateway:2.4.1\n"
	text := v2Chart[:strings.Index(v2Chart, "somethingHelmDoesNotKnow")] +
		"  \"note\\0\": \"a\\0b\\n\\tc\"\n  key\uFFFD: second\n  \"key\\0\": first\n"
	want := map[string]string{"artifacthub.io/images": images, "note\uFFFD": "a\uFFFDb\n\tc", "key\uFFFD": "first"}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	for range 20 { // a map's order differs between two walks
		m, err := Parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		e, _, err := NewReader("index.yaml", 1000).Entry(doc.Content[0], "entry")
		if err != nil {
			t.Fatal(err)
		}
		for what, m := range map[string]*Metadata{"a Chart.yaml": m, "an index entry": e} {
			if !maps.Equal(m.Annotations, want) {
				t.Fatalf("%s: annotations %q\nwant %q", what, m.Annotations, want)
			}
			if got := chartarchive.ImagesOf(m.Annotations); got.Invalid || len(got.List) != 1 {
				t.Fatalf("%s: the image list reads %+v", what, got)
			}
			if b, err := json.Marshal(m); err != nil || !storedtext.Storable(b) {
				t.Fatalf("%s: jsonb does not take %s (%v)", what, b, err)
			}
		}
	}
}
