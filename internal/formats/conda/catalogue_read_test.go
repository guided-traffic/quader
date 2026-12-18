package conda

import (
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_ACondaLookupReadsAMatchSpecTheInstallCommandAndThePackagesPage: what anaconda.org, prefix.dev and a README show to copy
// reads as the package, in lower case, and the version it pins; a text of no package's name is the shape error.
func TestR_CUR_029_ACondaLookupReadsAMatchSpecTheInstallCommandAndThePackagesPage(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"NumPy", "numpy", ""},
		{"numpy=2.2", "numpy", "2.2"},
		{"numpy==2.2.1", "numpy", "2.2.1"},
		{"numpy 2.2.1", "numpy", "2.2.1"},
		{"numpy>=2,<3", "numpy", ""},
		{"conda-forge::numpy", "numpy", ""},
		{"conda install -c conda-forge numpy", "numpy", ""},
		{`mamba install -y "numpy=2.2"`, "numpy", "2.2"},
		{"conda install bioconda::samtools", "samtools", ""},
		{"pixi add numpy", "numpy", ""},
		{"https://anaconda.org/conda-forge/numpy", "numpy", ""},
		{"https://anaconda.org/bioconda/samtools/files", "samtools", ""},
		{"https://prefix.dev/channels/conda-forge/packages/numpy", "numpy", ""},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"conda install", "-numpy", "https://example.com/numpy", "acme kit"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a package; want the shape error", in)
		}
	}
}
