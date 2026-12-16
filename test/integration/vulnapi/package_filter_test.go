//go:build integration

package vulnapi

import (
	"slices"
	"testing"
)

// TestR_VULN_020_ThePackageFilterFollowsTheNameRuleOfTheFormat: a NuGet ID is ASCII case-insensitive (R-NUGET-003) and the
// stored name is lowercase, so the filter finds it in any case; an npm name is lowercase by rule and the filter stays exact. The
// prefix and the text filter fold case in Go (ha-and-helm.md Q-HA-511): a letter outside ASCII is found in either case, in the
// package name and in the advisory's summary.
func TestR_VULN_020_ThePackageFilterFollowsTheNameRuleOfTheFormat(t *testing.T) {
	e := newEnv(t)
	e.addFinding(finding{Repo: "nuget-local", Package: "newtonsoft.json", Severity: "high", Detected: "now()"})
	e.addFinding(finding{Repo: "npm-local", Package: "lodash", Severity: "high", Detected: "now()"})
	for _, name := range []string{"Newtonsoft.Json", "newtonsoft.json", "NEWTONSOFT.JSON"} {
		if got := e.list(e.r, e.tokRita, q("package", name)).packages(); !slices.Equal(got, []string{"newtonsoft.json"}) {
			t.Errorf("package=%s: %v", name, got)
		}
	}
	if got := e.list(e.r, e.tokRita, q("package", "Lodash")).packages(); len(got) != 0 {
		t.Errorf("an npm name is compared exactly: %v", got)
	}
	if got := e.list(e.r, e.tokRita, q("package", "lodash")).packages(); len(got) != 1 {
		t.Errorf("package=lodash: %v", got)
	}

	t.Run("R-VULN-020 the prefix and the text filter find a letter outside ASCII in either case", func(t *testing.T) {
		e := e.at(t)
		e.addAdvisory("NuGet", "GHSA-olmn-0000-0001", "Überlauf im Parser", "high", "CVE-2099-ÄRGER")
		// The stored name of a NuGet ID has its ASCII letters lowered and keeps the Ö (id.Lower).
		e.addFinding(finding{Repo: "nuget-local", Package: "Ölmann.json", Advisory: "GHSA-olmn-0000-0001", Severity: "high", Detected: "now()"})
		olmann := []string{"Ölmann.json"}
		for _, c := range []struct {
			query string
			want  []string
		}{
			{q("packagePrefix", "ölm"), olmann},
			{q("packagePrefix", "ÖLM"), olmann},
			{q("q", "ÖLMANN.J"), olmann},
			{q("q", "überlauf"), olmann},
			{q("q", "ÜBERLAUF IM"), olmann},
			{q("q", "olmn-0000"), olmann},
			{q("q", "cve-2099-ärger"), olmann},
			// The package filter keeps NuGet's rule: an Ö and an ö are two IDs.
			{q("package", "ÖLMANN.JSON"), olmann},
			{q("package", "ölmann.json"), nil},
		} {
			if got := e.list(e.r, e.tokRita, c.query).packages(); !slices.Equal(got, c.want) {
				t.Errorf("%s: %v, want %v", c.query, got, c.want)
			}
		}
	})
}
