package tfprovider

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci/claims"
)

// serverForm is what the server answers for a stored condition: its parser, then its writer (internal/ci/claims), the code the
// mapping service runs on every save and read.
func serverForm(t *testing.T, raw string) string {
	t.Helper()
	n, err := claims.ParseCondition([]byte(raw))
	if err != nil {
		t.Fatalf("the server refuses %s: %v", raw, err)
	}
	b, err := json.Marshal(n)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestR_TFP_009_MatchIsComparedNormalized: a condition the configuration spells in another order, with other whitespace or with
// "ignoreCase": false is the stored one: the read keeps the configuration's spelling of the server's answer, and the plan keeps the
// state's. A change of what the condition tests (the order of all's children, of in's values, a string for a number) is a change.
func TestR_TFP_009_MatchIsComparedNormalized(t *testing.T) {
	const stored = `{"all":[{"claim":"project_id","equals":"4711"},{"claim":"ref","in":["refs/heads/main","refs/tags/v1"],"ignoreCase":true}]}`
	for _, c := range []struct {
		what, config string
		same         bool
	}{
		{"the stored spelling", stored, true},
		{"keys in another order", `{"all":[{"equals":"4711","claim":"project_id"},{"ignoreCase":true,"in":["refs/heads/main","refs/tags/v1"],"claim":"ref"}]}`, true},
		{"whitespace and newlines", "{\n  \"all\": [\n    {\"claim\": \"project_id\", \"equals\": \"4711\"},\n    {\"claim\": \"ref\", \"in\": [\"refs/heads/main\", \"refs/tags/v1\"], \"ignoreCase\": true}\n  ]\n}\n", true},
		{"ignoreCase false written out", `{"all":[{"claim":"project_id","equals":"4711","ignoreCase":false},{"claim":"ref","in":["refs/heads/main","refs/tags/v1"],"ignoreCase":true}]}`, true},
		{"jsonencode's sorted keys", `{"all":[{"claim":"project_id","equals":"4711"},{"claim":"ref","ignoreCase":true,"in":["refs/heads/main","refs/tags/v1"]}]}`, true},
		{"all's children reordered", `{"all":[{"claim":"ref","in":["refs/heads/main","refs/tags/v1"],"ignoreCase":true},{"claim":"project_id","equals":"4711"}]}`, false},
		{"in's values reordered", `{"all":[{"claim":"project_id","equals":"4711"},{"claim":"ref","in":["refs/tags/v1","refs/heads/main"],"ignoreCase":true}]}`, false},
		{"a number for a string", `{"all":[{"claim":"project_id","equals":4711},{"claim":"ref","in":["refs/heads/main","refs/tags/v1"],"ignoreCase":true}]}`, false},
		{"ignoreCase dropped", `{"all":[{"claim":"project_id","equals":"4711"},{"claim":"ref","in":["refs/heads/main","refs/tags/v1"]}]}`, false},
	} {
		t.Run(c.what, func(t *testing.T) {
			// The plan: the state holds the stored spelling, the configuration this one.
			resp := &planmodifier.StringResponse{PlanValue: types.StringValue(c.config)}
			sameStringInForm{form: matchForm}.PlanModifyString(context.Background(), planmodifier.StringRequest{
				StateValue: types.StringValue(stored), PlanValue: types.StringValue(c.config), ConfigValue: types.StringValue(c.config),
			}, resp)
			if planned := resp.PlanValue.ValueString() == stored; planned != c.same {
				t.Errorf("the plan keeps the state's value: %v, want %v", planned, c.same)
			}
			// The read after the apply of this configuration: the server answers its own form of it.
			r := &mappingResource{}
			prior := map[string]attr.Value{
				attrMatch:  types.StringValue(c.config),
				attrIssuer: types.StringValue("gitlab-com"),
				attrName:   types.StringValue("publish"),
			}
			got := r.stateOf(mappingDoc{Name: "publish", Match: json.RawMessage(serverForm(t, c.config))}, prior)[attrMatch].(types.String)
			if got.ValueString() != c.config {
				t.Errorf("the read gives %s, want the configuration's spelling", got.ValueString())
			}
		})
	}
	t.Run("an integer beyond a float's precision", func(t *testing.T) {
		const big = `{"claim":"repository_id","equals":12345678901234567891}`
		if got, _ := matchForm(serverForm(t, big)); !strings.Contains(got, "12345678901234567891") {
			t.Errorf("the form %s loses the literal", got)
		}
	})
	t.Run("an import reads the server's form", func(t *testing.T) {
		r := &mappingResource{}
		prior := map[string]attr.Value{attrIssuer: types.StringValue("gitlab-com"), attrName: types.StringValue("publish")}
		got := r.stateOf(mappingDoc{Name: "publish", Match: json.RawMessage(serverForm(t, stored))}, prior)[attrMatch].(types.String)
		if want, _ := matchForm(stored); got.ValueString() != want {
			t.Errorf("the import reads %s, want %s", got.ValueString(), want)
		}
	})
}

// TestR_TFP_009_APolicysEntriesAreComparedExpanded: the provider expands a preset as the server does (internal/authz), so an entry
// written with a preset reads with the configuration's spelling and plans no change against the server's expanded actions.
func TestR_TFP_009_APolicysEntriesAreComparedExpanded(t *testing.T) {
	for preset := range policyPresets() {
		set, bad := authz.ParseActions([]string{preset})
		if len(bad) > 0 || !slices.Equal(set.Strings(), expandActions([]string{preset})) {
			t.Errorf("the preset %s: the server expands it to %v, the provider to %v", preset, set.Strings(), expandActions([]string{preset}))
		}
	}
	var six []string
	for _, a := range authz.Actions() {
		six = append(six, string(a))
	}
	if !slices.Equal(six, policyActions()) {
		t.Errorf("the server's actions %v, the provider's %v", six, policyActions())
	}

	entries := func(principal string, actions ...string) types.Set {
		acts := make([]attr.Value, len(actions))
		for i, a := range actions {
			acts[i] = types.StringValue(a)
		}
		return types.SetValueMust(types.ObjectType{AttrTypes: entryTypes()}, []attr.Value{types.ObjectValueMust(entryTypes(), map[string]attr.Value{
			"principal": types.StringValue(principal), "actions": types.SetValueMust(types.StringType, acts),
		})})
	}
	configured := entries("group:web", "write")
	answer := policyDoc{Name: "publish", Entries: &[]policyEntry{{Principal: "group:web", Actions: []string{"annotate", "deploy", "read"}}}}
	if got := policyState("web", answer, policyModel{Entries: configured}).Entries; !got.Equal(configured) {
		t.Errorf("the read gives %v, want the configuration's preset", got)
	}
	expanded := entries("group:web", "read", "deploy", "annotate")
	resp := &planmodifier.SetResponse{PlanValue: configured}
	sameSetInForm{form: entriesForm}.PlanModifySet(context.Background(), planmodifier.SetRequest{StateValue: expanded, PlanValue: configured}, resp)
	if !resp.PlanValue.Equal(expanded) {
		t.Error("a preset planned a change against its expanded actions")
	}
	resp = &planmodifier.SetResponse{PlanValue: entries("group:web", "maintain")}
	sameSetInForm{form: entriesForm}.PlanModifySet(context.Background(), planmodifier.SetRequest{StateValue: expanded, PlanValue: resp.PlanValue}, resp)
	if resp.PlanValue.Equal(expanded) {
		t.Error("another preset planned no change")
	}
}

// TestR_TFP_004_AnImportIDNamesTheObject: the import IDs of a project policy, a project CI mapping and a system CI mapping fill
// the attributes that name the object; another form is refused.
func TestR_TFP_004_AnImportIDNamesTheObject(t *testing.T) {
	type importer interface {
		resource.Resource
		resource.ResourceWithImportState
	}
	for _, c := range []struct {
		what string
		r    importer
		id   string
		want map[string]string // nil: refused
	}{
		{"a project policy", &policyResource{}, "web/publishers", map[string]string{"project": "web", "name": "publishers"}},
		{
			"a project CI mapping", &mappingResource{project: true}, "web/gitlab-com/release",
			map[string]string{"project": "web", "issuer": "gitlab-com", "name": "release"},
		},
		{"a system CI mapping", &mappingResource{}, "gitlab-com/release", map[string]string{"issuer": "gitlab-com", "name": "release"}},
		{"a policy without its project", &policyResource{}, "publishers", nil},
		{"a project mapping without its project", &mappingResource{project: true}, "gitlab-com/release", nil},
		{"a system mapping with a project", &mappingResource{}, "web/gitlab-com/release", nil},
		{"an empty part", &mappingResource{}, "gitlab-com/", nil},
	} {
		t.Run(c.what, func(t *testing.T) {
			ctx := context.Background()
			var sr resource.SchemaResponse
			c.r.Schema(ctx, resource.SchemaRequest{}, &sr)
			st := tfsdk.State{Schema: sr.Schema, Raw: tftypes.NewValue(sr.Schema.Type().TerraformType(ctx), nil)}
			resp := &resource.ImportStateResponse{State: st}
			c.r.ImportState(ctx, resource.ImportStateRequest{ID: c.id}, resp)
			if c.want == nil {
				if !resp.Diagnostics.HasError() {
					t.Errorf("%q was taken", c.id)
				}
				return
			}
			if resp.Diagnostics.HasError() {
				t.Fatalf("%q was refused: %v", c.id, resp.Diagnostics)
			}
			c.want["id"] = c.id
			for n, v := range c.want {
				var got types.String
				resp.State.GetAttribute(ctx, path.Root(n), &got)
				if got.ValueString() != v {
					t.Errorf("%s = %q, want %q", n, got.ValueString(), v)
				}
			}
		})
	}
}

// TestR_TFP_009_TheProjectTierHasNoGrantItRefuses: the grants the project's tier refuses (groups, service accounts, groups from a
// claim; R-CI-013, R-CI-024) are no attributes of quader_project_ci_mapping, so the plan refuses them; and a match that is no
// condition is refused at plan.
func TestR_TFP_009_TheProjectTierHasNoGrantItRefuses(t *testing.T) {
	grantsOf := func(project bool) []string {
		var names []string
		for n := range mappingSchema(project).Attributes[attrGrants].(schema.SingleNestedAttribute).Attributes {
			names = append(names, n)
		}
		slices.Sort(names)
		return names
	}
	if got := grantsOf(true); !slices.Equal(got, []string{"inline", "policies", "triggering_user"}) {
		t.Errorf("the project mapping's grants %v", got)
	}
	if got := grantsOf(false); !slices.Equal(got, []string{"groups", "groups_from_claim", "inline", "policies", "service_accounts", "triggering_user"}) {
		t.Errorf("the system mapping's grants %v", got)
	}
	for _, c := range []struct {
		match   string
		refused bool
		pointer string
	}{
		{`{"claim":"ref","equals":"main"}`, false, ""},
		{`{"all":[{"claim":"ref","equals":"main"},{"not":{"claim":"ref","glob":"x/*"}}]}`, false, ""},
		{`["claim"]`, true, ""},
		{`{"claim":"ref"} {}`, true, ""},
		{`{"all":[{"claim":"ref","equal":"main"}]}`, true, "/all/0/equal"},
		{`{"not":{"any":[{"claim":"a","present":true},{"Claim":"b"}]}}`, true, "/not/any/1/Claim"},
	} {
		ptr, problem := conditionProblem(c.match)
		if refused := problem != ""; refused != c.refused || ptr != c.pointer {
			t.Errorf("%s: refused %v at %q (%s), want refused %v at %q", c.match, refused, ptr, problem, c.refused, c.pointer)
		}
	}
}

// TestR_TFP_009_AnInlineGrantsDefaultsReadAsLeftOut: an ownership or an if_unknown the server resolves to its default reads as left
// out where the configuration left it out, and as written where it wrote it.
func TestR_TFP_009_AnInlineGrantsDefaultsReadAsLeftOut(t *testing.T) {
	r := &mappingResource{project: true}
	answer := mappingDoc{Name: "publish", Match: json.RawMessage(`{"claim":"ref","equals":"main"}`), Grants: grantsDoc{
		Inline: []inlineDoc{
			{Repositories: []string{"npm-local"}, Actions: []string{"deploy", "read"}, Ownership: ownershipBindProject},
			{Repositories: []string{"npm-local"}, Actions: []string{"read"}, Ownership: ownershipNone},
			{Repositories: []string{"npm-local"}, Actions: []string{"deploy"}, Ownership: ownershipNone},
		},
		TriggeringUser: &triggeringUserDoc{LoginProvider: "gitlab", IfUnknown: ifUnknownDeny},
	}}
	st := r.stateOf(answer, map[string]attr.Value{
		attrProject: types.StringValue("web"), attrIssuer: types.StringValue("gitlab-com"),
		attrName: types.StringValue("publish"),
	})
	grants := objectAttrs(st[attrGrants])
	var got []string
	for _, e := range listElems(grants["inline"]) {
		o, _ := objectAttrs(e)["ownership"].(types.String)
		got = append(got, o.String())
	}
	if want := []string{"<null>", "<null>", `"none"`}; !slices.Equal(got, want) {
		t.Errorf("ownership reads %v, want %v", got, want)
	}
	if iu := objectAttrs(grants["triggering_user"])["if_unknown"]; !iu.IsNull() {
		t.Errorf("if_unknown reads %v, want null", iu)
	}
}
