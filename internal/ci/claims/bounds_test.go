package claims_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The bounds of the exchange's evaluation (Q-CI-49) and the bundle of version 2 (Q-CI-47).

// R-CI-010, Q-CI-49: a literal, a claim name, a path and a whole condition have a size bound at save, so a stored
// condition costs the exchange a bounded number of bytes to compare.
func TestR_CI_010_TheSizeBoundsOfACondition(t *testing.T) {
	big := strings.Repeat("a", claims.MaxLiteralLength)
	ok := []struct{ name, cond string }{
		{"an equals literal of 1024 characters", `{"claim":"ref","equals":"` + big + `"}`},
		{"an in literal of 1024 characters", `{"claim":"ref","in":["x","` + big + `"]}`},
		{"a claim name of 256 characters", `{"claim":"` + strings.Repeat("c", claims.MaxClaimNameLength) + `","present":true}`},
		{"a path of 16 members", `{"path":[` + strings.TrimSuffix(strings.Repeat(`"p",`, claims.MaxPathMembers), ",") + `],"present":true}`},
	}
	for _, c := range ok {
		t.Run(c.name+" is valid", func(t *testing.T) {
			if err := parse(t, c.cond).Validate(claims.DefaultLimits()); err != nil {
				t.Fatal(err)
			}
		})
	}
	// 64 leaves of 256 values of 64 characters each are 1 MiB of literals: more than a condition may hold.
	var huge []string
	for i := 0; i < 64; i++ {
		huge = append(huge, `{"claim":"project_path","in":[`+strings.TrimSuffix(strings.Repeat(`"`+strings.Repeat("p", 64)+`",`, 256), ",")+`]}`)
	}
	bad := []struct{ name, cond, pointer string }{
		{"an equals literal of 1025 characters", `{"claim":"ref","equals":"` + big + `a"}`, "/equals"},
		{"an in literal of 1025 characters", `{"claim":"ref","in":["x","` + big + `a"]}`, "/in/1"},
		{"a claim name of 257 characters", `{"claim":"` + strings.Repeat("c", claims.MaxClaimNameLength+1) + `","present":true}`, "/claim"},
		{"a path member of 257 characters", `{"path":["a","` + strings.Repeat("c", claims.MaxClaimNameLength+1) + `"],"present":true}`, "/path/1"},
		{"a path of 17 members", `{"path":[` + strings.TrimSuffix(strings.Repeat(`"p",`, claims.MaxPathMembers+1), ",") + `],"present":true}`, "/path"},
		{"a condition of more than 64 KiB", `{"any":[` + strings.Join(huge, ",") + `]}`, ""},
	}
	for _, c := range bad {
		t.Run(c.name+" is condition_invalid", func(t *testing.T) {
			err := parse(t, c.cond).Validate(claims.DefaultLimits())
			if err == nil {
				t.Fatal("valid")
			}
			r, ptr := reasonOf(t, err)
			if r != reason.ConditionInvalid || ptr != c.pointer {
				t.Fatalf("%s at %q, want condition_invalid at %q (%v)", r, ptr, c.pointer, err)
			}
		})
	}
}

// R-CI-010, Q-CI-49: the exchange evaluates a compiled condition without a trace; it decides exactly as the traced
// evaluation of the dry run does, on every operator, on arrays, on missing and null claims and on the nodes Validate
// would refuse.
func TestR_CI_010_TheCompiledConditionDecidesAsTheTrace(t *testing.T) {
	c := tokenClaims()
	c["groups"] = []any{"dev", "ops"}
	c["nested"] = map[string]any{"a": map[string]any{"b": "x"}}
	c["nothing"] = nil
	conds := []string{
		publishMatch,
		`{"claim":"ref","regex":"v[0-9]+\\.[0-9]+\\.[0-9]+"}`,
		`{"claim":"ref","regex":"V1.*","ignoreCase":true}`,
		`{"claim":"ref","regex":"V1.*"}`,
		`{"claim":"project_path","glob":"acme/**"}`,
		`{"claim":"project_path","glob":"ACME/**","ignoreCase":true}`,
		`{"claim":"groups","in":["ops"]}`,
		`{"claim":"groups","equals":"OPS","ignoreCase":true}`,
		`{"claim":"runner_id","equals":17}`,
		`{"claim":"ref_protected","equals":true}`,
		`{"claim":"absent","present":false}`,
		`{"claim":"nothing","present":true}`,
		`{"not":{"claim":"absent","equals":"x"}}`,
		`{"path":["nested","a","b"],"equals":"x"}`,
		`{"path":["nested","a"],"present":true}`,
		`{"any":[{"claim":"ref","equals":"main"},{"claim":"ref_type","equals":"tag"}]}`,
		`{"all":[{"claim":"ref","equals":"main"},{"claim":"ref_type","equals":"tag"}]}`,
		`{"all":[{"any":[{"claim":"a","present":true},{"not":{"claim":"b","present":true}}]},{"claim":"pipeline_source","in":["push","web"]}]}`,
	}
	for _, s := range conds {
		n := parse(t, s)
		if got, want := claims.CompileCondition(n).Matches(c), n.Evaluate(c).Matched; got != want {
			t.Errorf("%s: compiled %v, traced %v", s, got, want)
		}
	}
	// Nodes built in Go that Validate refuses evaluate false both ways.
	for name, n := range map[string]claims.Node{
		"the empty node":          {},
		"an empty all":            {All: []claims.Node{}},
		"an empty any":            {Any: []claims.Node{}},
		"a leaf and a combiner":   {Claim: "ref", Not: &claims.Node{Claim: "x", Present: new(bool)}},
		"a leaf without operator": {Claim: "ref"},
	} {
		if claims.CompileCondition(n).Matches(c) || n.Evaluate(c).Matched {
			t.Errorf("%s matched", name)
		}
	}
	if (claims.Condition{}).Matches(c) {
		t.Error("a condition that was never compiled matched")
	}
}

// Q-CI-49: the compiled condition holds its regular expressions; an evaluation compiles nothing, so a regex leaf on
// a scalar claim costs no allocation.
func TestR_CI_010_TheCompiledConditionCompilesNothingPerEvaluation(t *testing.T) {
	c := tokenClaims()
	cond := claims.CompileCondition(parse(t, `{"all":[{"claim":"ref","regex":"v[0-9]+\\.[0-9]+\\.[0-9]+"},{"claim":"namespace_id","in":["4711","4712"]}]}`))
	if !cond.Matches(c) {
		t.Fatal("no match")
	}
	if n := testing.AllocsPerRun(100, func() { cond.Matches(c) }); n > 2 {
		t.Fatalf("%v allocations per evaluation", n)
	}
}

// Q-CI-17 as amended by Q-CI-47, R-CI-017, R-CI-024 and Q-CI-112: the bundle is version 7, with a per-contribution expiry, the
// authorization epoch of the exchange, the groups of a contribution by principal ID, the grant version of its mapping and whether
// the issuer is public; a bundle of an earlier version does not decode (pre-alpha, no reader of an older shape).
func TestR_CI_017_TheBundleCarriesGroupIDsAndGrantVersions(t *testing.T) {
	at := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	sysID := mapping("ci:gitlab-com/acme-read", "m-1", "system", nil, "0b5c6f7e-0000-4000-8000-000000000001")
	sysID.GrantVersion = 4
	sys := claims.Freeze(sysID, claims.Rendered{Groups: []string{"readers"}})
	proj := claims.Freeze(mapping("ci:gitlab-com/web-read", "m-2", "project:web", &claims.FrozenProject{Key: "web", ID: "p-7"}), claims.Rendered{})
	proj.ExpiresAt = &at
	f := frozenOf(t, sys, proj)
	f.AuthzEpoch, f.PublicIssuer = 42, true
	if claims.FrozenVersion != 7 || f.Version != 7 {
		t.Fatalf("the bundle this code writes is version %d", f.Version)
	}
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	back, err := claims.DecodeFrozen(raw)
	if err != nil {
		t.Fatal(err)
	}
	if back.AuthzEpoch != 42 || !back.PublicIssuer || back.Contributions[0].ExpiresAt != nil || !back.Contributions[1].ExpiresAt.Equal(at) {
		t.Fatalf("%+v", back)
	}
	if got := back.Contributions[0]; len(got.Groups) != 1 || got.Groups[0] != "0b5c6f7e-0000-4000-8000-000000000001" || got.GrantVersion != 4 {
		t.Fatalf("the system contribution carries its groups by ID and its grant version: %+v", got)
	}
	if back.Contributions[1].ExpiredAt(at.Add(-time.Second)) || !back.Contributions[1].ExpiredAt(at) || back.Contributions[0].ExpiredAt(at.Add(time.Hour)) {
		t.Fatal("ExpiredAt")
	}
	v7 := string(raw)
	for name, s := range map[string]string{
		"version 6":                   strings.Replace(v7, `"version":7`, `"version":6`, 1),
		"version 1":                   strings.Replace(v7, `"version":7`, `"version":1`, 1),
		"a negative epoch":            strings.Replace(v7, `"authzEpoch":42`, `"authzEpoch":-1`, 1),
		"a contribution of version 2": strings.Replace(v7, `"grantVersion":4`, `"grantVersion":0`, 1),
	} {
		if _, err := claims.DecodeFrozen([]byte(s)); err == nil {
			t.Errorf("%s decoded", name)
		}
	}
}
