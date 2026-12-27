package oci

import (
	"bytes"
	"io"
	"os"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/qname"
)

// testRegistry is an installation at quader.test whose host charts.quader.test is bound to it/main and whose host files.quader.test is
// bound to a repository of another format.
func testRegistry(host string) (bool, qname.Repo) {
	switch host {
	case "quader.test":
		return true, qname.Repo{}
	case "charts.quader.test":
		return true, qname.Repo{Project: "it", Key: "main"}
	case "files.quader.test":
		return true, qname.Repo{Project: "it", Key: "files"}
	}
	return false, qname.Repo{}
}

func testHolds(r qname.Repo) (bool, error) { return r.Key == "main", nil }

// TestR_API_086_AChartsDependenciesAreThoseInThisInstallation: of the dependencies of a chart as `helm package` and `helm push` write
// them, those at an oci:// address of this installation are rows, each by the image name its address leads to, the chart's name and not
// its alias, with the version as written; one of another registry, of a chart repository and of a folder is none. Unit, a config of 600
// bytes.
func TestR_API_086_AChartsDependenciesAreThoseInThisInstallation(t *testing.T) {
	config, err := os.ReadFile("testdata/helm-dependencies/config.json")
	if err != nil {
		t.Fatal(err)
	}
	facts, err := manifest.ReadStoredConfig(manifest.MediaTypeHelmConfig, int64(len(config)), func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(config)), nil
	})
	if err != nil || facts.Chart == nil || len(facts.Chart.Dependencies) != 5 {
		t.Fatalf("the chart's facts: %+v, %v", facts, err)
	}
	got, err := Registry(testRegistry).chartNames(facts.Chart.Dependencies, testHolds)
	want := []dependents.Dependency{{Name: "charts/common", Range: "^1.0.0"}, {Name: "web", Range: "1.4.0"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("the chart depends on %+v (%v), want %+v", got, err, want)
	}
}

// TestR_API_086_TheImageNameAChartsAddressLeadsTo: the path of an address names project, repository and image name; on a host bound to a
// repository of the format it is the image name below it, on one bound to another format it keeps its meaning (R-OCI-029); an address that
// names no repository or that Helm refuses is none. Unit, strings.
func TestR_API_086_TheImageNameAChartsAddressLeadsTo(t *testing.T) {
	for repository, want := range map[string]string{
		"oci://quader.test/it/main":                    "common",
		"oci://quader.test/it/main/charts":             "charts/common",
		"oci://quader.test/it/main/a/b":                "a/b/common",
		"oci://charts.quader.test":                     "common",
		"oci://charts.quader.test/it/main":             "it/main/common",
		"oci://files.quader.test/it/main/charts":       "charts/common",
		"oci://files.quader.test":                      "",
		"oci://quader.test":                            "",
		"oci://quader.test/it":                         "",
		"oci://quader.test/it/main/":                   "",
		"oci://quader.test/it/main//charts":            "",
		"oci://quader.test/It/main":                    "",
		"OCI://quader.test/it/main":                    "",
		"oci://registry.example.com/it/main/charts":    "",
		"oci://quader.test.example.com/it/main/charts": "",
		"https://quader.test/it/main/charts":           "",
		"@quader":                                      "",
		"":                                             "",
	} {
		got, err := Registry(testRegistry).chartNames([]rows.ChartDependency{{Name: "common", Version: "^1", Repository: repository}}, testHolds)
		if err != nil {
			t.Fatal(err)
		}
		name := ""
		if len(got) == 1 {
			name = got[0].Name
		}
		if name != want {
			t.Errorf("%q leads to %q, want %q", repository, name, want)
		}
	}
}
