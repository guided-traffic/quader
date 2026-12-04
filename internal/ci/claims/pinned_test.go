package claims

import (
	"encoding/json"
	"slices"
	"testing"
)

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
