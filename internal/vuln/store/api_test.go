package store

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/textfold"
)

// TestR_VULN_020_TheFiltersFoldCaseInGo: the statements compare what the store folded (ha-and-helm.md Q-HA-511). A package name with
// a letter outside ASCII is found by the prefix and the text filter in either case, through package_fold and the pattern; the package
// filter keeps NuGet's rule for an ID, which folds ASCII letters only (R-NUGET-003).
func TestR_VULN_020_TheFiltersFoldCaseInGo(t *testing.T) {
	stored := PackageFold("Ölmann.Json")
	if stored != "ölmann.json" {
		t.Fatalf("PackageFold = %q", stored)
	}
	for _, typed := range []string{"ölmann", "ÖLMANN", "Ölmann"} {
		p := Filter{PackagePrefix: typed[:len(typed)-1], Q: typed}.listParams(Scope{})
		if !strings.HasPrefix(stored, p.PackagePrefix) {
			t.Errorf("prefix %q: %q does not begin %q", typed, p.PackagePrefix, stored)
		}
		if !strings.Contains(stored, p.Q) {
			t.Errorf("q %q: %q is no part of %q", typed, p.Q, stored)
		}
		if want := textfold.Pattern("ölmann"); p.QPattern != want {
			t.Errorf("q %q: pattern %q, want %q, which finds the text in every case", typed, p.QPattern, want)
		}
	}
	p := Filter{Packages: []string{"Newtonsoft.Json", "Ölmann.Json", "ÖLMANN.JSON"}}.listParams(Scope{})
	if want := []string{"newtonsoft.json", "Ölmann.json", "Ölmann.json"}; !slices.Equal(p.NugetPackages, want) {
		t.Errorf("NuGet IDs %q, want %q: ASCII letters only", p.NugetPackages, want)
	}
	if !slices.Equal(p.Packages, []string{"Newtonsoft.Json", "Ölmann.Json", "ÖLMANN.JSON"}) {
		t.Errorf("exact names %q", p.Packages)
	}
	if p := (Filter{}).listParams(Scope{}); p.PackagePrefix != "" || p.Q != "" || p.QPattern != "" || len(p.NugetPackages) != 0 {
		t.Errorf("the zero filter filters: %+v", p)
	}
}
