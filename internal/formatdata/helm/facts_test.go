package helm

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// TestR_HELM_022_TheExtractorReadsKubeVersion: a chart version declares Kubernetes by its kubeVersion as written, in Helm's constraint
// forms; none declares none, and neither does a text Helm's library does not read (R-HELM-022, R-VULN-038). Strings; microseconds.
func TestR_HELM_022_TheExtractorReadsKubeVersion(t *testing.T) {
	for in, want := range map[string]string{">=1.29.0-0": ">=1.29.0-0", "^1.30": "^1.30", " >= 1.25, < 1.32 ": ">= 1.25, < 1.32", "": "", "kubernetes 1.30": ""} {
		var need []runtimes.Need
		if want != "" {
			need = []runtimes.Need{{Product: runtimeeol.ProductKubernetes, Declared: want}}
		}
		if got := Runtimes(in); !slices.Equal(got, need) {
			t.Errorf("Runtimes(%q) = %v, want %v", in, got, need)
		}
	}
}

// TestR_HELM_022_TheExtractorReadsTheDependenciesOfBothAPIVersions: the dependencies of a v2 chart's Chart.yaml and of a v1 chart's
// requirements.yaml, read from the facts the upload keeps, by the chart's name (not its alias) with the version as written; one at oci://
// or file:// names no chart of a chart repository and is no row (R-HELM-022, R-API-086). Texts of a few lines; microseconds.
func TestR_HELM_022_TheExtractorReadsTheDependenciesOfBothAPIVersions(t *testing.T) {
	factsOf := func(chartYAML, requirements string) []byte {
		t.Helper()
		var req []byte
		if requirements != "" {
			req = []byte(requirements)
		}
		m, err := chart.Load([]byte(chartYAML), req)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	v2 := factsOf(`apiVersion: v2
name: gateway
version: 1.4.0
kubeVersion: ">=1.29.0-0"
dependencies:
  - {name: redis, version: "^18.0.0", repository: "https://charts.example.com", alias: cache}
  - {name: common, version: "2.x", repository: "OCI://registry.example.com/charts"}
  - {name: local, version: "0.1.0", repository: "file://../local"}
  - {name: postgresql, repository: "@bitnami"}
`, "")
	v1 := factsOf("apiVersion: v1\nname: legacy\nversion: 0.3.0\n",
		"dependencies:\n  - {name: mariadb, version: \"~7.3\", repository: \"https://charts.example.com\"}\n")
	for name, c := range map[string]struct {
		facts []byte
		want  []dependents.Dependency
	}{
		"v2": {v2, []dependents.Dependency{{Name: "redis", Range: "^18.0.0"}, {Name: "postgresql"}}},
		"v1": {v1, []dependents.Dependency{{Name: "mariadb", Range: "~7.3"}}},
	} {
		d := declaredOf(c.facts)
		if got := Dependencies(d.Dependencies); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if d := declaredOf(v2); !slices.Equal(Runtimes(d.KubeVersion), []runtimes.Need{{Product: runtimeeol.ProductKubernetes, Declared: ">=1.29.0-0"}}) {
		t.Errorf("the facts' kubeVersion: %q", d.KubeVersion)
	}
	if d := declaredOf([]byte("{not json")); d.KubeVersion != "" || d.Dependencies != nil {
		t.Errorf("facts that do not parse declare %+v", d)
	}
}
