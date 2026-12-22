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
// request of it is decided on, and its answer names them (repositories-and-proxy.md R-REPO-019, Q-REPO-689, Q-REPO-691): NuGet's flat
// container, an OCI or Ollama tag, a Terraform module's version list, a Galaxy archive and a Hugging Face file named by a branch
// (Q-HF-182) through the format's StoredPath, the others as they are sent. A format with the class virtual and no row fails, so a new
// format's example is checked by the server too. npm's version document and a Hugging Face revision with an escaped slash, the mappings
// no row shows, are read as the document they are decided on. A client's path that names nothing stored, an npm external dependency's
// file among them (formats/npm.md Q-NPM-130), is refused with 422 not_applicable. Microseconds, no I/O.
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
			a := d.Explained()
			got := explainExample{Path: ex.Path, Stored: a.Path, Kind: a.Kind, Package: a.Package, Version: a.Version}
			if got != ex {
				t.Fatalf("explained as %+v, want %+v", got, ex)
			}
		})
	}
	for _, c := range []struct {
		format string
		ex     explainExample
	}{
		{"npm", explainExample{Path: "lodash/1.2.0", Stored: "lodash", Kind: "metadata", Package: "lodash"}},
		{"npm", explainExample{Path: "-/package/@acme%2fui/dist-tags", Stored: "@acme/ui", Kind: "metadata", Package: "@acme/ui"}},
		{"huggingface", explainExample{Path: "gpt2/resolve/refs%2Fpr%2F1/config.json", Stored: "api/models/gpt2/revision/refs%2Fpr%2F1", Kind: "metadata", Package: "gpt2"}},
	} {
		t.Run("R-REPO-019 "+c.format+" "+c.ex.Path, func(t *testing.T) {
			d, err := resolutionDescriptor(virtualOf(c.format), c.ex.Path)
			if err != nil {
				t.Fatal(err)
			}
			a := d.Explained()
			if got := (explainExample{Path: c.ex.Path, Stored: a.Path, Kind: a.Kind, Package: a.Package, Version: a.Version}); got != c.ex {
				t.Fatalf("explained as %+v, want %+v", got, c.ex)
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
		{"npm", "-/external/ext-tarballs/widget-1.0.0.tgz"},
		{"huggingface", "api/whoami-v2"},
		{"huggingface", "acme/tiny"},
	} {
		t.Run("R-REPO-019 "+c.format+" "+c.path+" names nothing stored", func(t *testing.T) {
			_, err := resolutionDescriptor(virtualOf(c.format), c.path)
			if kind, code := codeOf(t, err); kind != errs.Unprocessable || code != errs.CodeNotApplicable {
				t.Fatalf("err = %v, want 422 not_applicable", err)
			}
		})
	}
}
