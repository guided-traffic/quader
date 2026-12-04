package claims_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The every-job mapping of an issuer (R-CI-039, Q-CI-87): the node {"everyJob": true}, its tier's save rules and the
// two checks of a saved mapping that a policy or an issuer change runs.

const everyJobMatch = `{"everyJob": true}`

func everyJobIssuer() claims.IssuerFacts {
	f := privateIssuer()
	f.EveryJob = true
	return f
}

func upstreamRead() claims.Spec {
	return claims.Spec{Inline: []claims.InlineGrant{{
		Repositories: []string{"upstream/*"}, Packages: &claims.PatternSet{Include: []string{"**"}}, Actions: []claims.Action{claims.Read},
	}}}
}

func everyJobInput(t testing.TB, g claims.Spec) claims.SaveInput {
	t.Helper()
	return claims.SaveInput{Name: claims.EveryJobName, Match: parse(t, everyJobMatch), Grants: g}
}

func TestR_CI_039_TheEveryJobNodeMatchesEveryToken(t *testing.T) {
	n := parse(t, everyJobMatch)
	if !n.IsEveryJob() {
		t.Fatalf("parsed %+v, not the every-job node", n)
	}
	if b, _ := json.Marshal(n); string(b) != `{"everyJob":true}` {
		t.Errorf("the stored form is %s", b)
	}
	for _, c := range []claims.Claims{{}, {"project_id": "4711", "ref_protected": "false"}} {
		if !n.Evaluate(c).Matched || !claims.CompileCondition(n).Matches(c) {
			t.Errorf("the node does not match %v", c)
		}
	}
	for _, bad := range []string{`{"everyJob": false}`, `{"everyJob": "true"}`, `{"everyJob": true, "claim": "sub", "present": true}`, `{"everyJob": true, "all": [{"claim": "sub", "present": true}]}`} {
		if _, err := claims.ParseCondition([]byte(bad)); err == nil {
			t.Errorf("%s parsed", bad)
		} else if r, _ := reasonOf(t, err); r != reason.ConditionInvalid {
			t.Errorf("%s: %s, want condition_invalid", bad, r)
		}
	}
	if err := (claims.Node{}).Validate(claims.DefaultLimits()); err == nil {
		t.Error("the empty condition validated: it stays catch_all_condition")
	}
}

func TestR_CI_039_TheSaveRulesOfTheEveryJobMapping(t *testing.T) {
	t.Run("read on a private issuer saves, without the unpinned warning", func(t *testing.T) {
		_, ws, err := check(t, everyJobIssuer(), everyJobInput(t, upstreamRead()))
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(codes(ws), string(reason.WarnUnpinnedCondition)) {
			t.Errorf("warnings %v: the every-job mapping pins nothing by design", codes(ws))
		}
		in := everyJobInput(t, claims.Spec{Policies: []string{"upstream-readers"}})
		in.PolicyActions = []claims.Action{claims.Read}
		if _, _, err := check(t, everyJobIssuer(), in); err != nil {
			t.Errorf("a policy that reads: %v", err)
		}
	})
	t.Run("every_job_tier_only", func(t *testing.T) {
		refused(t, everyJobIssuer(), input(t, `{"all": [{"claim": "namespace_id", "equals": "4711"}]}`, upstreamRead()), reason.EveryJobTierOnly, "/match")
		refused(t, privateIssuer(), input(t, everyJobMatch, upstreamRead()), reason.EveryJobTierOnly, "/match")
		refused(t, privateIssuer(), input(t, `{"any": [{"claim": "namespace_id", "equals": "4711"}, {"everyJob": true}]}`, upstreamRead()), reason.EveryJobTierOnly, "/match/any/1")
	})
	t.Run("every_job_on_public_issuer", func(t *testing.T) {
		f := everyJobIssuer()
		f.PublicIssuer = true
		refused(t, f, everyJobInput(t, upstreamRead()), reason.EveryJobOnPublicIssuer, "/match")
	})
	t.Run("every_job_read_only", func(t *testing.T) {
		for _, a := range []claims.Action{claims.Annotate, claims.Deploy} {
			g := upstreamRead()
			g.Inline[0].Actions = []claims.Action{claims.Read, a}
			refused(t, everyJobIssuer(), everyJobInput(t, g), reason.EveryJobReadOnly, "/grants/inline/0/actions/1")
		}
		in := everyJobInput(t, claims.Spec{Groups: []string{"publishers"}})
		in.PolicyActions = []claims.Action{claims.Read, claims.Deploy}
		refused(t, everyJobIssuer(), in, reason.EveryJobReadOnly, "/grants/policies")
		in = everyJobInput(t, upstreamRead())
		in.Options.AllowUnprotectedRefs = true
		refused(t, everyJobIssuer(), in, reason.EveryJobReadOnly, "/options/allowUnprotectedRefs")
	})
	t.Run("manage stays action_not_allowed and nothing stays empty_grant", func(t *testing.T) {
		g := upstreamRead()
		g.Inline[0].Actions = []claims.Action{"manage"}
		refused(t, everyJobIssuer(), everyJobInput(t, g), reason.ActionNotAllowed, "/grants/inline/0/actions/0")
		refused(t, everyJobIssuer(), everyJobInput(t, claims.Spec{}), reason.EmptyGrant, "/grants")
	})
}

// A policy or group write that would give the every-job mapping more than read is refused like a widening (R-CI-013,
// 409 mappings_widened); an issuer switched to public while it has one is refused (Q-CI-50, 409 mappings_unpinned).
func TestR_CI_039_PolicyAndIssuerChangesMeetTheEveryJobRules(t *testing.T) {
	in := everyJobInput(t, claims.Spec{Policies: []string{"upstream-readers"}})
	in.PolicyActions = []claims.Action{claims.Read}
	if err := claims.WriteRuleViolation(everyJobIssuer(), in); err != nil {
		t.Errorf("a policy that still reads: %v", err)
	}
	in.PolicyActions = []claims.Action{claims.Read, claims.Annotate}
	if r, _ := reasonOf(t, claims.WriteRuleViolation(everyJobIssuer(), in)); r != reason.EveryJobReadOnly {
		t.Errorf("a policy that annotates: %s", r)
	}
	if err := claims.PinViolation(everyJobIssuer(), everyJobInput(t, upstreamRead())); err != nil {
		t.Errorf("a private issuer: %v", err)
	}
	public := everyJobIssuer()
	public.PublicIssuer = true
	if r, _ := reasonOf(t, claims.PinViolation(public, everyJobInput(t, upstreamRead()))); r != reason.EveryJobOnPublicIssuer {
		t.Errorf("the issuer switched to public: %s", r)
	}
}
