package claims_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The provisioning choices (R-CI-040, Q-CI-122): what a choice administers, and the save rules of its tier.

const provisioningMatch = `{"all": [
	{"claim": "project_id", "equals": "4711"},
	{"claim": "ref", "equals": "main"},
	{"claim": "ref_protected", "equals": true}
]}`

const provisioningEnvMatch = `{"all": [
	{"claim": "project_id", "equals": "4711"},
	{"claim": "ref", "equals": "main"},
	{"claim": "ref_protected", "equals": true},
	{"claim": "environment", "equals": "production"}
]}`

func provisioningIssuer() claims.IssuerFacts {
	f := privateIssuer()
	f.Provisioning = true
	return f
}

func provisioningInput(t testing.TB, match string, p *claims.Provisioning) claims.SaveInput {
	t.Helper()
	in := claims.SaveInput{Name: "infra", Match: parse(t, match)}
	in.Options.Provisioning = p
	return in
}

func TestR_CI_040_TheSaveRulesOfAChoice(t *testing.T) {
	all := &claims.Provisioning{All: true}
	t.Run("a pinned, protected choice saves without grants; without an environment it warns", func(t *testing.T) {
		_, ws, err := check(t, provisioningIssuer(), provisioningInput(t, provisioningMatch, all))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(codes(ws), string(reason.WarnProvisioningWithoutEnvironment)) {
			t.Errorf("warnings %v, want provisioning_without_environment", codes(ws))
		}
		_, ws, err = check(t, provisioningIssuer(), provisioningInput(t, provisioningEnvMatch, &claims.Provisioning{Projects: []string{"web", "team-*"}}))
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(codes(ws), string(reason.WarnProvisioningWithoutEnvironment)) {
			t.Errorf("warnings %v: the environment is pinned", codes(ws))
		}
		f := provisioningIssuer()
		f.Roles.Environment = claims.ClaimRef{}
		if _, ws, _ = check(t, f, provisioningInput(t, provisioningMatch, all)); slices.Contains(codes(ws), string(reason.WarnProvisioningWithoutEnvironment)) {
			t.Errorf("warnings %v on a CI system that names no environment", codes(ws))
		}
	})
	t.Run("what it administers", func(t *testing.T) {
		refused(t, provisioningIssuer(), provisioningInput(t, provisioningMatch, nil), reason.InvalidValue, "/provisioning")
		refused(t, provisioningIssuer(), provisioningInput(t, provisioningMatch, &claims.Provisioning{}), reason.InvalidValue, "/provisioning/projects")
		refused(t, provisioningIssuer(), provisioningInput(t, provisioningMatch, &claims.Provisioning{Projects: []string{"web", "Web"}}), reason.InvalidPattern, "/provisioning/projects/1")
		many := make([]string, claims.MaxProvisioningProjects+1)
		for i := range many {
			many[i] = "p"
		}
		refused(t, provisioningIssuer(), provisioningInput(t, provisioningMatch, &claims.Provisioning{Projects: many}), reason.InvalidValue, "/provisioning/projects")
		other := input(t, publishMatch, claims.Spec{Inline: []claims.InlineGrant{npmPublish()}})
		other.Options.Provisioning = all
		refused(t, privateIssuer(), other, reason.InvalidValue, "/provisioning")
	})
	t.Run("pinned and protected like a write, whatever the grants", func(t *testing.T) {
		refused(t, provisioningIssuer(), provisioningInput(t, `{"all": [{"claim": "ref", "equals": "main"}, {"claim": "ref_protected", "equals": true}]}`, all), reason.PinRequired, "/match")
		in := provisioningInput(t, provisioningMatch, all)
		in.Options.AllowUnprotectedRefs = true
		refused(t, provisioningIssuer(), in, reason.UnprotectedWrite, "/options/allowUnprotectedRefs")
		refused(t, provisioningIssuer(), provisioningInput(t, `{"everyJob": true}`, all), reason.EveryJobTierOnly, "/match")
		in = provisioningInput(t, provisioningMatch, all)
		in.Grants.TriggeringUser = &claims.TriggeringUser{LoginProvider: "gitlab"}
		refused(t, provisioningIssuer(), in, reason.DerivedGrantNotAllowedInTier, "/grants/triggeringUser")
	})
	t.Run("the wire form", func(t *testing.T) {
		for raw, want := range map[string]claims.Provisioning{
			`{"projects":"all"}`:         {All: true},
			`{"projects":["web","t-*"]}`: {Projects: []string{"web", "t-*"}},
		} {
			var p claims.Provisioning
			if err := json.Unmarshal([]byte(raw), &p); err != nil || p.All != want.All || !slices.Equal(p.Projects, want.Projects) {
				t.Errorf("%s decoded to %+v (%v)", raw, p, err)
			}
			if b, _ := json.Marshal(p); string(b) != raw {
				t.Errorf("%+v encodes to %s, want %s", p, b, raw)
			}
		}
		for _, bad := range []string{`{"projects":"some"}`, `{"projects":3}`, `{"projects":"all","x":1}`} {
			var p claims.Provisioning
			if err := json.Unmarshal([]byte(bad), &p); err == nil {
				t.Errorf("%s decoded", bad)
			}
		}
	})
}

func TestR_CI_040_AChoiceCoversItsProjects(t *testing.T) {
	p := claims.Provisioning{Projects: []string{"web", "team-*"}}
	for project, want := range map[string]bool{"web": true, "team-a": true, "team-": true, "shop": false, "webshop": false, "": false} {
		if got := p.Covers(project); got != want {
			t.Errorf("Covers(%q) = %v", project, got)
		}
	}
	if !(claims.Provisioning{All: true}).Covers("anything") {
		t.Error("all does not cover a project")
	}
	if u := p.Union(claims.Provisioning{Projects: []string{"shop", "web"}}); u.All || !slices.Equal(u.Projects, []string{"web", "team-*", "shop"}) {
		t.Errorf("union %+v", u)
	}
	if u := p.Union(claims.Provisioning{All: true}); !u.All {
		t.Errorf("union with all %+v", u)
	}
}
