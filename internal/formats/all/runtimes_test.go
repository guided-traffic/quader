package all

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed lists every registered format with the runtimes its versions declare, whose
// end of life caps a graded version at C (R-VULN-038, Q-VULN-304). A format added to Quader is in this list or the test fails: its row
// names the products of the end-of-life data its extractor writes (internal/packages/runtimes, an extractor in internal/formatdata/<id> with
// one unit case, and its Source in startRemoteDescribe), or nothing with the reason. Every product named must be one the verdict knows
// (internal/vuln/runtimeeol, one row of its table and one case of its verdict test for a new one). A format whose versions declare in facts
// of its own, read at every answer (runtimes.FactProductsOf: OCI's charts, Q-VULN-340), is named by those. Microseconds.
func TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed(t *testing.T) {
	want := map[formats.ID][]string{
		"npm":     {runtimeeol.ProductNodeJS},                             // engines.node of the manifest
		"nuget":   {runtimeeol.ProductDotNet, runtimeeol.ProductDotNetFx}, // the target frameworks of the package's folders
		"ansible": {runtimeeol.ProductAnsibleCore},                        // requires_ansible of meta/runtime.yml
		"deb":     nil,                                                    // a package names no release; its repository's suite does (runtimeeol.SuiteVerdict)
		"oci":     {runtimeeol.ProductKubernetes},                         // a chart's kubeVersion of its manifest's facts; an image's OS comes from its scan
		"generic": nil,                                                    // a file declares nothing
		"clamav":  nil,                                                    // definitions declare nothing
		// a module's required_version, read from its root's .tf files, which both clients check (formats/terraform.md Q-TF-16)
		"terraform": {runtimeeol.ProductTerraform, runtimeeol.ProductOpenTofu},
		// a model's files declare no runtime a vulnerability record names: config.json names a library, not a version of it
		"huggingface": nil,
		// a model's config names a family and a format, never a runtime's version
		"ollama": nil,
		"pypi":   {runtimeeol.ProductPython},     // Requires-Python of the version's first file
		"helm":   {runtimeeol.ProductKubernetes}, // kubeVersion of the version's Chart.yaml (formats/helm.md R-HELM-022)
		// the go line of go.mod is the oldest Go that builds the module, and every newer Go builds it (formats/go.md Q-GO-19)
		"go":    nil,
		"maven": {runtimeeol.ProductJava}, // the Java line the class files of the version's main JAR need (formats/maven.md R-MVN-023)
		// a package names no release of its distribution; the branch is a directory of its path (formats/alpine.md R-APK-023)
		"apk": nil,
		// the python its files' depends name, each alternative a PEP 440 need (formats/conda.md R-CONDA-023, Q-CONDA-59)
		"conda": {runtimeeol.ProductPython},
		// a package's requirements name packages and capabilities of its distribution, never a runtime's release (formats/rpm.md R-RPM-001)
		"rpm": nil,
		// rust_version is the oldest Rust that builds the crate, and every newer Rust builds it (formats/cargo.md R-CARGO-024, Q-CARGO-23)
		"cargo": nil,
		// the PHP of require.php in the version's entry (formats/composer.md R-COMPOSER-026, Q-COMPOSER-28)
		"composer": {runtimeeol.ProductPHP},
		// required_ruby_version of the specifications of the version's files (formats/rubygems.md R-GEMS-025, Q-GEMS-28)
		"rubygems": {runtimeeol.ProductRuby},
		// environment.sdk and environment.flutter constrain the SDK a consumer builds with; the package ships no runtime (formats/pub.md
		// R-PUB-021, Q-PUB-28)
		"pub": nil,
		// required_conan_version names the client, not a runtime with an end of life (formats/conan.md R-CONAN-027, Q-CONAN-33)
		"conan": nil,
		// Depends names R, of which no end-of-life source has data (formats/cran.md R-CRAN-025, Q-CRAN-32)
		"cran": nil,
		// engines.vscode names the editor a version runs in, not a runtime with an end of life (formats/vsx.md R-VSX-019)
		"vsx": nil,
		// elixir in metadata.config constrains the consumer's Elixir, as pub's SDK constraint does (formats/hex.md R-HEX-024, Q-HEX-35)
		"hex": nil,
	}
	declared := func(id formats.ID) []string {
		return append(slices.Clone(runtimes.ProductsOf(string(id))), runtimes.FactProductsOf(string(id))...)
	}
	seen := map[formats.ID]bool{}
	for _, f := range formats.List() {
		id := f.Descriptor().ID
		seen[id] = true
		rule, ok := want[id]
		switch {
		case !ok:
			t.Errorf("%s is not in this list: name the runtimes its versions declare, or none with the reason (R-VULN-038)", id)
		case !slices.Equal(declared(id), rule):
			t.Errorf("%s declares %v, want %v", id, declared(id), rule)
		}
		for _, p := range rule {
			if !slices.Contains(runtimeeol.Products(), p) {
				t.Errorf("%s declares %s, which the verdict does not know", id, p)
			}
		}
	}
	for _, f := range runtimes.Formats() {
		if !seen[formats.ID(f)] {
			t.Errorf("%s declares runtimes and is no registered format", f)
		}
	}
}
