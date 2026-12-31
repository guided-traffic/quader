package tfprovider

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// openapiSchema is the part of a schema of api/openapi.yaml the plan-time validators copy.
type openapiSchema struct {
	Pattern       string                   `yaml:"pattern"`
	MinLength     *int                     `yaml:"minLength"`
	MaxLength     *int                     `yaml:"maxLength"`
	Minimum       *int                     `yaml:"minimum"`
	Maximum       *int                     `yaml:"maximum"`
	MinItems      *int                     `yaml:"minItems"`
	MaxItems      *int                     `yaml:"maxItems"`
	MaxProperties *int                     `yaml:"maxProperties"`
	Enum          []string                 `yaml:"enum"`
	Items         *openapiSchema           `yaml:"items"`
	Properties    map[string]openapiSchema `yaml:"properties"`
	// AdditionalProperties is a schema or a boolean; the test reads the schema of a map's values from it.
	AdditionalProperties yaml.Node `yaml:"additionalProperties"`
}

// mapValues is the schema of a map's values.
func (o openapiSchema) mapValues(t *testing.T) openapiSchema {
	t.Helper()
	var v openapiSchema
	if err := o.AdditionalProperties.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// item is the schema of an array's items.
func (o openapiSchema) item() openapiSchema {
	if o.Items == nil {
		return openapiSchema{}
	}
	return *o.Items
}

func TestR_TFP_004_TheValidatorsAreTheDocuments(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]openapiSchema `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	s := doc.Components.Schemas
	in := s["ProjectInput"].Properties
	length := func(p *int) string {
		if p == nil {
			return "none"
		}
		return fmt.Sprint(*p)
	}
	between := func(lo, hi *int) string { return length(lo) + ".." + length(hi) }
	policy, entry, selectors := s["PermissionPolicyInput"].Properties, s["PolicyEntry"].Properties, s["PolicyResources"].Properties
	mapping, grants, inline := s["CiMappingInput"].Properties, s["CiGrants"].Properties, s["CiInlineGrant"].Properties
	confirmation := s["RepositoryBatchConfirmations"].mapValues(t)
	claimGroups, user := s["CiGroupsFromClaim"].Properties, s["CiTriggeringUser"].Properties
	var members []string
	for k := range s["CiCondition"].Properties {
		members = append(members, k)
	}
	slices.Sort(members)
	for _, c := range []struct{ what, document, provider string }{
		{"the key's pattern", in["key"].Pattern, projectKeyPattern},
		{"the key's minimum", length(in["key"].MinLength), fmt.Sprint(projectKeyMin)},
		{"the key's maximum", length(in["key"].MaxLength), fmt.Sprint(projectKeyMax)},
		{"the display name's minimum", length(in["displayName"].MinLength), "1"},
		{"the display name's maximum", length(in["displayName"].MaxLength), fmt.Sprint(displayNameMax)},
		{"the description's maximum", length(in["description"].MaxLength), fmt.Sprint(descriptionMax)},
		{"the levels", fmt.Sprint(s["VisibilityLevel"].Enum), fmt.Sprint(visibilityLevels())},
		{"the roles", fmt.Sprint(s["ProjectRole"].Enum), fmt.Sprint(projectRoles())},
		{"the principal's maximum", length(s["MemberInput"].Properties["principal"].MaxLength), fmt.Sprint(principalMax)},
		// quader_repository (R-TFP-007).
		{"a confirmation of shadowing", confirmation.Pattern, confirmationPattern},
		{"a confirmation's maximum", length(confirmation.MaxLength), fmt.Sprint(confirmationMax)},
		// quader_project_policy (R-TFP-009).
		{"a policy's name", policy["name"].Pattern, policyNamePattern},
		{"a policy's description", length(policy["description"].MaxLength), fmt.Sprint(policyDescriptionMax)},
		{"a policy's selectors", length(selectors["repositories"].MaxItems), fmt.Sprint(policySelectorsMax)},
		{"a policy's selector", length(selectors["repositories"].item().MaxLength), fmt.Sprint(policySelectorMax)},
		{"a policy's patterns", length(s["PatternLists"].Properties["include"].MaxItems), fmt.Sprint(policyPatternsMax)},
		{"a policy's pattern", length(s["PatternLists"].Properties["exclude"].item().MaxLength), fmt.Sprint(policyPatternMax)},
		{"a policy's entries", length(policy["entries"].MaxItems), fmt.Sprint(policyEntriesMax)},
		{"an entry's principal", length(entry["principal"].MaxLength), fmt.Sprint(policyPrincipalMax)},
		{"an entry's action", length(entry["actions"].item().MaxLength), fmt.Sprint(policyActionMax)},
		// quader_ci_mapping and quader_project_ci_mapping (R-TFP-009).
		{"a mapping's name", mapping["name"].Pattern, ciNamePattern},
		{"an issuer's name", s["CiIssuerInput"].Properties["name"].Pattern, ciNamePattern},
		{"a mapping's description", length(mapping["description"].MaxLength), fmt.Sprint(mappingDescriptionMax)},
		{
			"a mapping's priority", between(mapping["priority"].Minimum, mapping["priority"].Maximum),
			fmt.Sprintf("%d..%d", mappingPriorityMin, mappingPriorityMax),
		},
		{"a mapping's lifetime bound", length(mapping["maxTtlSeconds"].Minimum), "1"},
		{"a mapping's labels", length(mapping["labels"].MaxProperties), fmt.Sprint(mappingLabelsMax)},
		{
			"a label", between(mapping["labels"].mapValues(t).MinLength, mapping["labels"].mapValues(t).MaxLength),
			fmt.Sprintf("1..%d", mappingLabelMax),
		},
		{"a condition's members", fmt.Sprint(members), fmt.Sprint(slices.Sorted(slices.Values(conditionMembers())))},
		{"a granted policy", length(grants["policies"].item().MaxLength), fmt.Sprint(grantNameMax)},
		{"a granted group", length(grants["groups"].item().MaxLength), fmt.Sprint(grantNameMax)},
		{"the service accounts", length(grants["serviceAccounts"].MaxItems), fmt.Sprint(serviceAccountsMax)},
		{"a service account", length(grants["serviceAccounts"].item().MaxLength), fmt.Sprint(serviceAccountMax)},
		{"the inline grants", length(grants["inline"].MaxItems), fmt.Sprint(inlineGrantsMax)},
		{"the policies", length(grants["policies"].MaxItems), fmt.Sprint(grantNamesMax)},
		{"the groups", length(grants["groups"].MaxItems), fmt.Sprint(grantNamesMax)},
		{"an inline grant's selector", length(inline["repositories"].item().MaxLength), fmt.Sprint(grantSelectorMax)},
		{"an inline grant's pattern", length(s["CiPatternSet"].Properties["include"].item().MaxLength), fmt.Sprint(grantPatternMax)},
		{"an inline grant's actions", fmt.Sprint(inline["actions"].item().Enum), fmt.Sprint(inlineActions())},
		{"an inline grant's ownership", fmt.Sprint(inline["ownership"].Enum), fmt.Sprint(ownerships())},
		{"a claim of groups", claimGroups["claim"].Pattern, claimPattern},
		{"a template of groups", length(claimGroups["template"].MaxLength), fmt.Sprint(claimTemplateMax)},
		{"the allowed globs", between(claimGroups["allowed"].MinItems, claimGroups["allowed"].MaxItems), fmt.Sprintf("1..%d", claimAllowedMax)},
		{"an allowed glob", length(claimGroups["allowed"].item().MaxLength), fmt.Sprint(claimGlobMax)},
		{"a login provider", length(user["loginProvider"].MaxLength), fmt.Sprint(loginProviderMax)},
		{"what an unknown user gets", fmt.Sprint(user["ifUnknown"].Enum), fmt.Sprint(ifUnknowns())},
		// quader_default_theme (api-and-ui.md R-UI-294).
		{"the themes", fmt.Sprint(s["Theme"].Enum), fmt.Sprint(themes())},
	} {
		if c.document != c.provider {
			t.Errorf("%s: the document says %s, the provider validates %s", c.what, c.document, c.provider)
		}
	}
}
