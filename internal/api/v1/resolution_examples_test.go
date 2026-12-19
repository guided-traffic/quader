package v1

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose examples are explained
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// explainExample is a row of explain_examples.json: a path as the format's client sends it, the hint of the screen's "Explain a path"
// (api-and-ui.md R-UI-022, which imports the file), and what the explanation reads it as.
type explainExample struct {
	Path    string `json:"path"`
	Stored  string `json:"stored"`
	Kind    string `json:"kind"`
	Package string `json:"package"`
	Version string `json:"version"`
}

// TestR_REPO_019_EachFormatsExampleIsExplainedAsItsRequestIsDecided: the explanation of a virtual repository reads the example path of
// every format with the class virtual, the one the screen's hint shows, as the stored path, kind, package and version the format's own
// request of it is decided on (repositories-and-proxy.md R-REPO-019, Q-REPO-689): NuGet's flat container, an OCI or Ollama tag, a
// Terraform module's version list, a Galaxy archive and a Hugging Face file named by a branch (Q-HF-182) through the format's
// StoredPath, the others as they are sent. A format with the
// class virtual and no row fails, so a new format's example is checked by the server too. A client's path that names nothing stored is
// refused with 400 not_applicable. Microseconds, no I/O.
func TestR_REPO_019_EachFormatsExampleIsExplainedAsItsRequestIsDecided(t *testing.T) {
	raw, err := os.ReadFile("explain_examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var examples map[string]explainExample
	if err := json.Unmarshal(raw, &examples); err != nil {
		t.Fatal(err)
	}
	virtualOf := func(format string) repository.Repository {
		return repository.Repository{Name: qname.Repo{Project: "it", Key: format + "-all"}, Class: repository.Virtual, Format: format}
	}
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		_, has := examples[id]
		if virtual := slices.Contains(f.Descriptor().Classes, formats.Virtual); virtual != has {
			t.Errorf("format %s: the class virtual is %v and explain_examples.json has a row %v", id, virtual, has)
		}
	}
	for format, ex := range examples {
		t.Run("R-REPO-019 "+format+" "+ex.Path, func(t *testing.T) {
			d, err := resolutionDescriptor(virtualOf(format), ex.Path)
			if err != nil {
				t.Fatal(err)
			}
			got := explainExample{Path: ex.Path, Stored: d.Path, Kind: string(d.Kind), Package: d.Package, Version: d.Version}
			if got != ex {
				t.Fatalf("explained as %+v, want %+v", got, ex)
			}
		})
	}
	for _, c := range []struct{ format, path string }{
		{"nuget", "v3/index.json"},
		{"nuget", "v3/search"},
		{"oci", "library/nginx/referrers/sha256:0000000000000000000000000000000000000000000000000000000000000000"},
		{"terraform", "v1/nowhere"},
		{"ansible", ""},
		{"ansible", "v1/search/roles"},
		{"ansible", "v1/roles"},
		{"npm", "-/v1/search"},
		{"npm", "-/ping"},
		{"huggingface", "api/whoami-v2"},
		{"huggingface", "acme/tiny"},
	} {
		t.Run("R-REPO-019 "+c.format+" "+c.path+" names nothing stored", func(t *testing.T) {
			_, err := resolutionDescriptor(virtualOf(c.format), c.path)
			if kind, code := codeOf(t, err); kind != errs.Invalid || code != errs.CodeNotApplicable {
				t.Fatalf("err = %v, want 400 not_applicable", err)
			}
		})
	}
}
