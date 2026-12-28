package claims

import (
	"encoding/json"
	"slices"
	"testing"
)

// R-CI-010, R-AUTHZ-024: a condition admits a project's jobs unless it excludes the project's ID, whatever the other claims are.
func TestR_CI_010_MayAdmitJudgesTheOneClaimItKnows(t *testing.T) {
	for _, tc := range []struct {
		cond string
		want bool
	}{
		{`{"claim": "project_id", "equals": 47}`, true},
		{`{"claim": "project_id", "equals": "48"}`, false},
		{`{"claim": "project_id", "in": ["46", "47"]}`, true},
		{`{"claim": "project_id", "glob": "5*"}`, false},
		{`{"claim": "project_id", "present": true}`, true},
		{`{"claim": "project_id", "present": false}`, false},
		{`{"claim": "project_path", "equals": "acme/other"}`, true},
		{`{"all": [{"claim": "ref", "equals": "main"}, {"claim": "project_id", "equals": "48"}]}`, false},
		{`{"any": [{"claim": "project_id", "equals": "48"}, {"claim": "project_id", "equals": "47"}]}`, true},
		{`{"any": [{"claim": "project_id", "equals": "48"}, {"claim": "project_id", "equals": "49"}]}`, false},
		{`{"any": [{"claim": "project_id", "equals": "48"}, {"claim": "ref", "equals": "main"}]}`, true},
		{`{"not": {"claim": "project_id", "equals": "47"}}`, false},
		{`{"not": {"claim": "ref", "equals": "main"}}`, true},
		{`{"not": {"any": [{"claim": "project_id", "equals": "47"}, {"claim": "ref", "equals": "main"}]}}`, false},
		{`{"everyJob": true}`, true},
	} {
		n, err := ParseCondition([]byte(tc.cond))
		if err != nil {
			t.Fatalf("%s: %v", tc.cond, err)
		}
		if got := n.MayAdmit(ClaimRef{"project_id"}, "47"); got != tc.want {
			t.Errorf("%s admits project 47: %v, want %v", tc.cond, got, tc.want)
		}
	}
	if (Node{}).MayAdmit(ClaimRef{"project_id"}, "47") {
		t.Error("a condition without a leaf matches nothing")
	}
}

// R-CI-036: the CI view reads a pipeline's pins as the pin rules do (Pins): a leaf with equals or in at the top level, the
// root leaf or a child of a root `all`; a leaf under any, not or a nested all pins nothing.
func TestR_CI_036_PinnedValuesReadTheTopLevelAsThePinRulesDo(t *testing.T) {
	parse := func(s string) Node {
		var n Node
		if err := json.Unmarshal([]byte(s), &n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, tc := range []struct {
		cond string
		ref  ClaimRef
		want []string
	}{
		{`{"claim": "project_id", "equals": 4711}`, ClaimRef{"project_id"}, []string{"4711"}},
		{`{"all": [{"claim": "ref", "equals": "main"}, {"claim": "project_id", "in": ["9", "10", "9"]}]}`, ClaimRef{"project_id"}, []string{"10", "9"}},
		{`{"all": [{"claim": "project_id", "glob": "4*"}, {"claim": "project_id", "equals": "47"}]}`, ClaimRef{"project_id"}, []string{"47"}},
		{`{"all": [{"path": ["kubernetes.io", "namespace"], "equals": "ci"}]}`, ClaimRef{"kubernetes.io", "namespace"}, []string{"ci"}},
		{`{"any": [{"claim": "project_id", "equals": "1"}, {"claim": "project_id", "equals": "2"}]}`, ClaimRef{"project_id"}, nil},
		{`{"all": [{"all": [{"claim": "project_id", "equals": "1"}]}, {"claim": "ref", "equals": "main"}]}`, ClaimRef{"project_id"}, nil},
		{`{"all": [{"not": {"claim": "project_id", "equals": "1"}}, {"claim": "ref", "equals": "main"}]}`, ClaimRef{"project_id"}, nil},
		{`{"claim": "project_id", "equals": "1"}`, nil, nil},
	} {
		if got := parse(tc.cond).PinnedValues(tc.ref); !slices.Equal(got, tc.want) {
			t.Errorf("%s on %v = %q, want %q", tc.cond, tc.ref, got, tc.want)
		}
	}
}
