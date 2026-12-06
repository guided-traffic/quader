package version

import "testing"

// requirementCases are read by ansible-galaxy as the third column says: "yes" it would install v for the requirement, "no" it would
// not, "unknown" it fails on the requirement. Each answer was taken from ansible-core 2.21.6 itself (meets_requirements and the
// resolver's pre-release rule, in the image quader-e2e-ansibleclients-core221).
var requirementCases = []struct{ req, v, want string }{
	{"*", "1.4.0", "yes"},
	{">=1.0.0", "1.4.0", "yes"},
	{">=2.0.0", "1.4.0", "no"},
	{">=1.0.0,<2.0.0", "1.4.0", "yes"},
	{">=1.0.0,<2.0.0", "2.0.0", "no"},
	{">1.4.0", "1.4.0", "no"},
	{"<=1.4.0", "1.4.0", "yes"},
	{"<1.4.0", "1.4.0", "no"},
	{"!=1.4.0", "1.4.0", "no"},
	{"!=1.4.0", "1.4.1", "yes"},
	{"1.4.0", "1.4.0", "yes"},
	{"==1.4.0", "1.4.1", "no"},
	{"=1.4.0", "1.4.0", "yes"},
	// Loose versions: a missing number is 0, a fourth is dropped, build metadata is no part of the order.
	{">=1.4", "1.4.0", "yes"},
	{"1", "1.0.0", "yes"},
	{">=1.4.0.9", "1.4.0", "yes"},
	{"1.4.0+build.5", "1.4.0", "yes"},
	{">=1.04", "1.4.0", "yes"},
	// Pre-releases: only a requirement that pins exactly the version holds one.
	{">=1.0.0", "2.0.0-rc.1", "no"},
	{"*", "2.0.0-rc.1", "no"},
	{"2.0.0-rc.1", "2.0.0-rc.1", "yes"},
	{"==2.0.0-rc.1", "2.0.0-rc.1", "yes"},
	{"=2.0.0-rc.1", "2.0.0-rc.1", "yes"},
	{">=2.0.0-rc.0", "2.0.0-rc.1", "no"},
	{"2.0-rc.1", "2.0.0-rc.1", "no"},
	// The first requirement v does not meet ends the reading: a later one is never read.
	{">=2.0.0,junk", "1.4.0", "no"},
	{"junk,>=2.0.0", "1.4.0", "unknown"},
	// What ansible-galaxy fails on: white space (nothing is trimmed), a word, an operator alone, an empty requirement.
	{">= 1.0.0", "1.4.0", "unknown"},
	{">=1.0.0, <2.0.0", "1.4.0", "unknown"},
	{"1.x", "1.4.0", "unknown"},
	{"v1.4.0", "1.4.0", "unknown"},
	{">", "1.4.0", "unknown"},
	{"", "1.4.0", "unknown"},
	{"~1.4", "1.4.0", "unknown"},
}

// TestR_API_086_AnsibleRequirementHoldsAsGalaxyResolves: RequirementHolds answers each case as ansible-galaxy (Q-API-490); a version
// that is no semantic version is held against nothing. Unit, microseconds, strings.
func TestR_API_086_AnsibleRequirementHoldsAsGalaxyResolves(t *testing.T) {
	for _, c := range requirementCases {
		holds, ok := RequirementHolds(c.req, c.v)
		got := "unknown"
		switch {
		case ok && holds:
			got = "yes"
		case ok:
			got = "no"
		}
		if got != c.want {
			t.Errorf("RequirementHolds(%q, %q) = %s, ansible-galaxy: %s", c.req, c.v, got, c.want)
		}
	}
	if _, ok := RequirementHolds(">=1.0.0", "1.4"); ok {
		t.Error("RequirementHolds of a version that is no semantic version is ok")
	}
}
