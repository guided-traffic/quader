package tfprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// The constraints of a CI mapping in api/openapi.yaml (CiMappingInput, CiCondition, CiGrants, CiInlineGrant, CiGroupsFromClaim,
// CiTriggeringUser), the plan-time validators of R-TFP-004; TestR_TFP_004_TheValidatorsAreTheDocuments compares them with the
// document.
const (
	ciNamePattern         = `^[a-z0-9][a-z0-9._-]{1,63}$`
	mappingDescriptionMax = 1024
	mappingPriorityMin    = 1
	mappingPriorityMax    = 1000000
	mappingLabelsMax      = 16
	mappingLabelMax       = 256
	grantNameMax          = 128
	grantNamesMax         = 256
	inlineGrantsMax       = 256
	grantSelectorMax      = 256
	grantPatternMax       = 1024
	serviceAccountsMax    = 64
	serviceAccountMax     = 256
	claimPattern          = `^[a-z_][a-z0-9_]{0,255}$`
	claimTemplateMax      = 1024
	claimAllowedMax       = 256
	claimGlobMax          = 1024
	loginProviderMax      = 64
	ownershipBindProject  = "bind_project"
	ownershipNone         = "none"
	ifUnknownDeny         = "deny"
)

// conditionMembers are the members a node of a condition may have (CiCondition): a combinator, or a leaf's target, operator and
// modifier. The plan refuses another; the server judges the rest (R-CI-010).
func conditionMembers() []string {
	return []string{"all", "any", "not", "claim", "path", "equals", "in", "glob", "regex", "present", "ignoreCase", "everyJob"}
}

// inlineActions are the actions an inline grant may give (CiInlineGrant): manage is never grantable.
func inlineActions() []string { return []string{"read", "annotate", "deploy", "overwrite", "delete"} }

func ownerships() []string { return []string{ownershipBindProject, ownershipNone} }

func ifUnknowns() []string { return []string{ifUnknownDeny, "mapping_only"} }

// matchForm is the server's form of a condition (R-TFP-009, Q-TFP-26): the server parses it and writes it back in its own order,
// without whitespace and without "ignoreCase": false. The form is the JSON with sorted keys, its numbers as written, that member
// dropped; false for a value that is no JSON.
func matchForm(raw string) (string, bool) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "", false
	}
	b, err := json.Marshal(withoutDefaults(v))
	if err != nil {
		return "", false
	}
	return string(b), true
}

// withoutDefaults drops the members a node holds at the value the server leaves out.
func withoutDefaults(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			if b, ok := x.(bool); ok && k == "ignoreCase" && !b {
				continue
			}
			out[k] = withoutDefaults(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = withoutDefaults(x)
		}
		return out
	}
	return v
}

// conditionValidator refuses at plan a match that is no JSON object or whose nodes have a member a condition does not have.
type conditionValidator struct{}

func (conditionValidator) Description(context.Context) string {
	return "a condition of R-CI-010 as JSON: a node is all, any, not, or a leaf with claim or path and one operator"
}

func (v conditionValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (conditionValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !known(req.ConfigValue) {
		return
	}
	if ptr, problem := conditionProblem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "No condition", fmt.Sprintf("At %q: %s. Write match = jsonencode({...}).", ptr, problem))
	}
}

// conditionProblem is the JSON pointer and the reason of the first thing a condition may not hold, "" when there is none.
func conditionProblem(raw string) (string, string) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", "the value is no JSON"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "", "data after the condition"
	}
	return nodeProblem(v, "")
}

func nodeProblem(v any, ptr string) (string, string) {
	m, ok := v.(map[string]any)
	if !ok {
		return ptr, "a node is a JSON object"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if !slices.Contains(conditionMembers(), k) {
			return ptr + "/" + k, "a node has no member " + strconv.Quote(k)
		}
	}
	for _, k := range []string{"all", "any"} {
		list, present := m[k]
		if !present {
			continue
		}
		items, ok := list.([]any)
		if !ok {
			return ptr + "/" + k, k + " holds a list of conditions"
		}
		for i, it := range items {
			if p, problem := nodeProblem(it, ptr+"/"+k+"/"+strconv.Itoa(i)); problem != "" {
				return p, problem
			}
		}
	}
	if not, present := m["not"]; present {
		return nodeProblem(not, ptr+"/not")
	}
	return "", ""
}

// mappingResource is quader_ci_mapping, a mapping of an issuer's system tier, and quader_project_ci_mapping, one of a project's
// tier (R-TFP-009). They share everything but the project and the grants the project's tier refuses: groups, service accounts and
// groups from a claim, which its schema does not have (R-CI-013, R-CI-024).
type mappingResource struct {
	api     *api
	project bool
}

func newCIMappingResource() resource.Resource { return &mappingResource{} }

func newProjectCIMappingResource() resource.Resource { return &mappingResource{project: true} }

// The attribute names of a mapping.
const (
	attrIssuer         = "issuer"
	attrName           = "name"
	attrDescription    = "description"
	attrPriority       = "priority"
	attrEnabled        = "enabled"
	attrMatch          = "match"
	attrLabels         = "labels"
	attrMaxTTL         = "max_ttl_seconds"
	attrAllowUnprotect = "allow_unprotected_refs"
	attrGrants         = "grants"
)

func (r *mappingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	if r.project {
		resp.TypeName = req.ProviderTypeName + "_project_ci_mapping"
		return
	}
	resp.TypeName = req.ProviderTypeName + "_ci_mapping"
}

func (r *mappingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = mappingSchema(r.project)
}

func nameValidators() []validator.String {
	return []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(ciNamePattern), "the pattern "+ciNamePattern)}
}

// mappingSchema is the schema of a mapping of the system tier, or of a project's tier. What the mapping grants and to whom it
// gives it (match, grants, max_ttl_seconds, allow_unprotected_refs) is the configuration's whole; the description, enabled and
// the picker's labels keep the server's value when left out (Q-TFP-25).
func mappingSchema(project bool) schema.Schema {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	idDesc := "The import ID: <issuer>/<name>."
	desc := "A CI mapping of an issuer's system tier: which jobs of the CI system get a token, and what it grants (R-CI-009). " +
		"The tiers every-job, delegation and provisioning are not this resource."
	if project {
		idDesc = "The import ID: <project>/<issuer>/<name>."
		desc = "A CI mapping of a project's tier: which jobs get a token that holds the project's grants (R-CI-009). The issuer " +
			"must be available to projects."
	}
	attrs := map[string]schema.Attribute{
		attrID: schema.StringAttribute{Computed: true, Description: idDesc, PlanModifiers: keep},
		attrIssuer: schema.StringAttribute{
			Required: true, Description: "The CI issuer's name.", PlanModifiers: replace, Validators: nameValidators(),
		},
		attrName: schema.StringAttribute{
			Required: true, Description: "The mapping's name, unique within the issuer's tier, immutable.", PlanModifiers: replace,
			Validators: nameValidators(),
		},
		attrDescription: schema.StringAttribute{
			Optional: true, Computed: true, Description: "What the mapping is for. Unset keeps the server's value.", PlanModifiers: keep,
			Validators: []validator.String{stringvalidator.UTF8LengthAtMost(mappingDescriptionMax)},
		},
		attrPriority: schema.Int64Attribute{
			Required: true, Description: "The place in the tier's evaluation, unique within it: the first mapping whose match holds gives the tier's grants.",
			Validators: []validator.Int64{int64validator.Between(mappingPriorityMin, mappingPriorityMax)},
		},
		attrEnabled: schema.BoolAttribute{
			Optional: true, Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			Description: "Whether the mapping gives tokens. Unset keeps the server's value: a mapping disabled in the screen stays disabled.",
		},
		attrMatch: schema.StringAttribute{
			Required: true,
			Description: "The condition on the job's claims (R-CI-010) as JSON, typically jsonencode({...}) or the match the picker " +
				"answers. Compared in the server's form: key order, whitespace and \"ignoreCase\": false plan no change.",
			Validators:    []validator.String{conditionValidator{}},
			PlanModifiers: []planmodifier.String{sameStringInForm{form: matchForm, what: "the server's form of a condition"}},
		},
		attrLabels: schema.MapAttribute{
			Optional: true, Computed: true, ElementType: types.StringType,
			PlanModifiers: []planmodifier.Map{mapplanmodifier.UseStateForUnknown()},
			Description:   "The picker's display texts of the IDs the condition compares (an ID to its path), never evaluated.",
			Validators: []validator.Map{
				mapvalidator.SizeAtMost(mappingLabelsMax),
				mapvalidator.KeysAre(stringvalidator.UTF8LengthBetween(1, mappingLabelMax)),
				mapvalidator.ValueStringsAre(stringvalidator.UTF8LengthBetween(1, mappingLabelMax)),
			},
		},
		attrManagedByPipeline: managedByPipelineAttribute(),
		attrMaxTTL: schema.Int64Attribute{
			Optional:    true,
			Description: "The bound of what the mapping gives a token, in seconds; unset is none (R-CI-016).",
			Validators:  []validator.Int64{int64validator.AtLeast(1)},
		},
		attrAllowUnprotect: schema.BoolAttribute{
			Optional: true, Computed: true, Default: booldefault.StaticBool(false),
			Description: "Whether a writing mapping holds for a job of an unprotected ref (R-CI-011). Default false.",
		},
		attrGrants: schema.SingleNestedAttribute{
			Required: true, Description: "What a token of a matching job holds (R-CI-013); a member left out grants nothing.",
			Attributes: grantsAttributes(project),
		},
	}
	if project {
		attrs[attrProject] = schema.StringAttribute{
			Required: true, Description: "The project's key.", PlanModifiers: replace, Validators: projectKeyValidators(),
		}
	}
	return schema.Schema{Description: desc, Attributes: attrs}
}

// ciPatternAttribute is an include and exclude pair of an inline grant (CiPatternSet); a pattern may be a template (R-CI-014).
func ciPatternAttribute(desc string) schema.SingleNestedAttribute {
	globs := []validator.Set{setvalidator.ValueStringsAre(stringvalidator.UTF8LengthAtMost(grantPatternMax))}
	return schema.SingleNestedAttribute{
		Optional: true, Description: desc,
		Attributes: map[string]schema.Attribute{
			"include": schema.SetAttribute{Optional: true, ElementType: types.StringType, Validators: globs, Description: "Globs, or templates of R-CI-014."},
			"exclude": schema.SetAttribute{Optional: true, ElementType: types.StringType, Validators: globs, Description: "Globs, or templates of R-CI-014."},
		},
	}
}

// grantsAttributes are the members of grants; the project's tier has neither groups, service accounts nor groups from a claim.
func grantsAttributes(project bool) map[string]schema.Attribute {
	names := []validator.Set{setvalidator.SizeAtMost(grantNamesMax), setvalidator.ValueStringsAre(stringvalidator.UTF8LengthAtMost(grantNameMax))}
	m := map[string]schema.Attribute{
		"policies": schema.SetAttribute{
			Optional: true, ElementType: types.StringType, Validators: names,
			Description: "Permission policies the mapping becomes a principal of; a project mapping names the project's.",
		},
		"inline": schema.ListNestedAttribute{
			Optional: true, Description: "Grants defined in the mapping, each on repositories with exactly one of packages and paths.",
			Validators: []validator.List{listvalidator.SizeAtMost(inlineGrantsMax)},
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"repositories": schema.ListAttribute{
					Required: true, ElementType: types.StringType,
					Description: "Repository keys, key patterns or templates; a project mapping names the project's by bare key, @any for all.",
					Validators:  []validator.List{listvalidator.ValueStringsAre(stringvalidator.UTF8LengthAtMost(grantSelectorMax))},
				},
				"packages": ciPatternAttribute("Package-name patterns."),
				"paths":    ciPatternAttribute("Path patterns."),
				"actions": schema.SetAttribute{
					Required: true, ElementType: types.StringType, Description: "read, annotate, deploy, overwrite, delete.",
					Validators: []validator.Set{setvalidator.ValueStringsAre(stringvalidator.OneOf(inlineActions()...))},
				},
				"ownership": schema.StringAttribute{
					Optional: true, Validators: []validator.String{stringvalidator.OneOf(ownerships()...)},
					Description: "bind_project or none. Left out: bind_project for a grant that deploys, overwrites or deletes, none otherwise.",
				},
			}},
		},
		"triggering_user": schema.SingleNestedAttribute{
			Optional: true, Description: "Bounds the token by the rights of the user who triggered the job (R-CI-024).",
			Attributes: map[string]schema.Attribute{
				"login_provider": schema.StringAttribute{
					Required: true, Description: "The ID of a login provider whose issuer is the CI issuer's.",
					Validators: []validator.String{stringvalidator.UTF8LengthAtMost(loginProviderMax)},
				},
				"if_unknown": schema.StringAttribute{
					Optional: true, Validators: []validator.String{stringvalidator.OneOf(ifUnknowns()...)},
					Description: "What a job whose user is not found gets: deny or mapping_only. Left out: deny.",
				},
			},
		},
	}
	if project {
		return m
	}
	m["groups"] = schema.SetAttribute{
		Optional: true, ElementType: types.StringType, Validators: names, Description: "Groups whose grants the token also carries.",
	}
	m["service_accounts"] = schema.SetAttribute{
		Optional: true, ElementType: types.StringType,
		Description: "Service accounts whose live grants the token also carries, by name without sa: (R-CI-024).",
		Validators: []validator.Set{
			setvalidator.SizeAtMost(serviceAccountsMax),
			setvalidator.ValueStringsAre(stringvalidator.UTF8LengthAtMost(serviceAccountMax)),
		},
	}
	m["groups_from_claim"] = schema.SingleNestedAttribute{
		Optional: true, Description: "Groups named by a claim of the job (R-CI-024).",
		Attributes: map[string]schema.Attribute{
			"claim": schema.StringAttribute{
				Required: true, Description: "A top-level claim, such as groups_direct.",
				Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(claimPattern), "the pattern "+claimPattern)},
			},
			"template": schema.StringAttribute{
				Required: true, Description: "The group name per element of the claim, with {{ value }}.",
				Validators: []validator.String{stringvalidator.UTF8LengthAtMost(claimTemplateMax)},
			},
			"allowed": schema.ListAttribute{
				Required: true, ElementType: types.StringType, Description: "Globs a rendered name must match.",
				Validators: []validator.List{
					listvalidator.SizeBetween(1, claimAllowedMax),
					listvalidator.ValueStringsAre(stringvalidator.UTF8LengthAtMost(claimGlobMax)),
				},
			},
		},
	}
	return m
}

func (r *mappingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.api = configured(req.ProviderData, &resp.Diagnostics)
}

// ModifyPlan plans the marker of a provisioning pipeline on a mapping that has none (R-TFP-013).
func (r *mappingResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planMarker(ctx, req, resp)
}

// mappingDoc is a mapping as the API answers it, and the body the provider writes (CiMappingInput): every member the
// configuration decides is sent, so the replace leaves nothing of the stored mapping that the configuration does not name.
type mappingDoc struct {
	Name          string             `json:"name"`
	Issuer        string             `json:"issuer,omitempty"`
	Description   *string            `json:"description,omitempty"`
	Priority      int64              `json:"priority"`
	Enabled       *bool              `json:"enabled,omitempty"`
	Match         json.RawMessage    `json:"match"`
	Grants        grantsDoc          `json:"grants"`
	MaxTTLSeconds *int64             `json:"maxTtlSeconds"`
	Options       mappingOptionsDoc  `json:"options"`
	Labels        *map[string]string `json:"labels,omitempty"`
	Warnings      []mappingWarning   `json:"warnings,omitempty"`
	ManagedBy     *gen.ManagedBy     `json:"managedBy,omitempty"`
}

type mappingOptionsDoc struct {
	AllowUnprotectedRefs bool `json:"allowUnprotectedRefs"`
}

type mappingWarning struct {
	Code    string `json:"code"`
	Detail  string `json:"detail"`
	Pointer string `json:"pointer,omitempty"`
}

type grantsDoc struct {
	Policies        []string           `json:"policies,omitempty"`
	Groups          []string           `json:"groups,omitempty"`
	Inline          []inlineDoc        `json:"inline,omitempty"`
	ServiceAccounts []string           `json:"serviceAccounts,omitempty"`
	GroupsFromClaim *claimGroupsDoc    `json:"groupsFromClaim,omitempty"`
	TriggeringUser  *triggeringUserDoc `json:"triggeringUser,omitempty"`
}

type inlineDoc struct {
	Repositories []string       `json:"repositories"`
	Packages     *ciPatternsDoc `json:"packages,omitempty"`
	Paths        *ciPatternsDoc `json:"paths,omitempty"`
	Actions      []string       `json:"actions"`
	Ownership    string         `json:"ownership,omitempty"`
}

type ciPatternsDoc struct {
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

type claimGroupsDoc struct {
	Claim    string   `json:"claim"`
	Template string   `json:"template"`
	Allowed  []string `json:"allowed"`
}

type triggeringUserDoc struct {
	LoginProvider string `json:"loginProvider"`
	IfUnknown     string `json:"ifUnknown,omitempty"`
}

// defaultOwnership is the ownership an inline grant has when it names none (R-CI-013, Q-CI-6).
func defaultOwnership(actions []string) string {
	for _, a := range actions {
		if a == "deploy" || a == "overwrite" || a == "delete" {
			return ownershipBindProject
		}
	}
	return ownershipNone
}

// whole reads a plan, a state or a configuration as its top-level attribute values.
func (r *mappingResource) whole(ctx context.Context, raw tftypes.Value, diags *diag.Diagnostics) map[string]attr.Value {
	t, _ := mappingSchema(r.project).Type().(types.ObjectType)
	v, err := t.ValueFromTerraform(ctx, raw)
	if err != nil {
		diags.AddError("The plan could not be read", err.Error())
		return nil
	}
	return objectAttrs(v)
}

// set writes the attribute values as the whole state.
func (r *mappingResource) set(ctx context.Context, st stateSetter, vals map[string]attr.Value, diags *diag.Diagnostics) {
	t, _ := mappingSchema(r.project).Type().(types.ObjectType)
	o, d := types.ObjectValue(t.AttrTypes, vals)
	diags.Append(d...)
	if !d.HasError() {
		diags.Append(st.Set(ctx, o)...)
	}
}

// mappingID names a mapping by its attribute values: where it is, and its import ID.
type mappingID struct{ project, issuer, name string }

func idOf(vals map[string]attr.Value) mappingID {
	s := func(n string) string {
		v, _ := vals[n].(types.String)
		return v.ValueString()
	}
	return mappingID{project: s(attrProject), issuer: s(attrIssuer), name: s(attrName)}
}

func (m mappingID) String() string {
	if m.project != "" {
		return m.project + "/" + m.issuer + "/" + m.name
	}
	return m.issuer + "/" + m.name
}

// bodyOf is the body of a create or a replace from the plan's values.
func (r *mappingResource) bodyOf(vals map[string]attr.Value) mappingDoc {
	id := idOf(vals)
	d := mappingDoc{Name: id.name, Match: json.RawMessage(vals[attrMatch].(types.String).ValueString())}
	if r.project {
		d.Issuer = id.issuer
	}
	if v, _ := vals[attrDescription].(types.String); known(v) {
		d.Description = ptr(v.ValueString())
	}
	if v, _ := vals[attrPriority].(types.Int64); !v.IsNull() && !v.IsUnknown() {
		d.Priority = v.ValueInt64()
	}
	if v, _ := vals[attrEnabled].(types.Bool); !v.IsNull() && !v.IsUnknown() {
		d.Enabled = ptr(v.ValueBool())
	}
	if v, _ := vals[attrMaxTTL].(types.Int64); !v.IsNull() && !v.IsUnknown() {
		d.MaxTTLSeconds = ptr(v.ValueInt64())
	}
	if v, _ := vals[attrAllowUnprotect].(types.Bool); !v.IsNull() && !v.IsUnknown() {
		d.Options.AllowUnprotectedRefs = v.ValueBool()
	}
	if v, _ := vals[attrLabels].(types.Map); !v.IsNull() && !v.IsUnknown() {
		labels := map[string]string{}
		for k, e := range v.Elements() {
			if s, ok := e.(types.String); ok {
				labels[k] = s.ValueString()
			}
		}
		d.Labels = &labels
	}
	d.Grants = grantsOf(objectAttrs(vals[attrGrants]))
	return d
}

// grantsOf is the grants of the plan's values: a member left out is none.
func grantsOf(g map[string]attr.Value) grantsDoc {
	out := grantsDoc{Policies: strs(g["policies"]), Groups: strs(g["groups"]), ServiceAccounts: strs(g["service_accounts"])}
	for _, e := range listElems(g["inline"]) {
		a := objectAttrs(e)
		in := inlineDoc{Repositories: orNone(strs(a["repositories"])), Actions: orNone(strs(a["actions"]))}
		if inc, exc, set := patternsOf(a["packages"]); set {
			in.Packages = &ciPatternsDoc{Include: inc, Exclude: exc}
		}
		if inc, exc, set := patternsOf(a["paths"]); set {
			in.Paths = &ciPatternsDoc{Include: inc, Exclude: exc}
		}
		if o, _ := a["ownership"].(types.String); known(o) {
			in.Ownership = o.ValueString()
		}
		out.Inline = append(out.Inline, in)
	}
	if c := objectAttrs(g["groups_from_claim"]); len(c) > 0 {
		claim, _ := c["claim"].(types.String)
		tmpl, _ := c["template"].(types.String)
		out.GroupsFromClaim = &claimGroupsDoc{Claim: claim.ValueString(), Template: tmpl.ValueString(), Allowed: orNone(strs(c["allowed"]))}
	}
	if u := objectAttrs(g["triggering_user"]); len(u) > 0 {
		lp, _ := u["login_provider"].(types.String)
		iu, _ := u["if_unknown"].(types.String)
		out.TriggeringUser = &triggeringUserDoc{LoginProvider: lp.ValueString(), IfUnknown: iu.ValueString()}
	}
	return out
}

// stateOf is the state of an answer. prior is the plan or the state: a condition equal in the server's form keeps the prior's
// spelling, a list the prior left out stays null, and a default the server fills in reads as left out where the prior left it
// out (Q-TFP-26).
func (r *mappingResource) stateOf(d mappingDoc, prior map[string]attr.Value) map[string]attr.Value {
	t, _ := mappingSchema(r.project).Type().(types.ObjectType)
	id := idOf(prior)
	vals := map[string]attr.Value{
		attrID: types.StringValue(id.String()), attrIssuer: types.StringValue(id.issuer), attrName: types.StringValue(id.name),
		attrDescription: types.StringValue(deref(d.Description)), attrPriority: types.Int64Value(d.Priority),
		attrEnabled: types.BoolValue(d.Enabled == nil || *d.Enabled), attrAllowUnprotect: types.BoolValue(d.Options.AllowUnprotectedRefs),
		attrMaxTTL: types.Int64PointerValue(d.MaxTTLSeconds), attrManagedByPipeline: types.BoolValue(d.ManagedBy != nil),
	}
	if r.project {
		vals[attrProject] = types.StringValue(id.project)
	}
	match := string(d.Match)
	if form, ok := matchForm(match); ok {
		match = form
		if p, _ := prior[attrMatch].(types.String); known(p) {
			if pf, ok := matchForm(p.ValueString()); ok && pf == form {
				match = p.ValueString()
			}
		}
	}
	vals[attrMatch] = types.StringValue(match)
	labels := map[string]attr.Value{}
	if d.Labels != nil {
		for k, v := range *d.Labels {
			labels[k] = types.StringValue(v)
		}
	}
	vals[attrLabels] = types.MapValueMust(types.StringType, labels)
	gt, _ := t.AttrTypes[attrGrants].(types.ObjectType)
	vals[attrGrants] = grantsState(d.Grants, objectAttrs(prior[attrGrants]), gt, r.project)
	return vals
}

// grantsState is the grants of an answer as the schema's object.
func grantsState(g grantsDoc, prior map[string]attr.Value, t types.ObjectType, project bool) types.Object {
	inlineType, _ := t.AttrTypes["inline"].(types.ListType)
	elemType, _ := inlineType.ElemType.(types.ObjectType)
	vals := map[string]attr.Value{
		"policies":        stringSet(g.Policies, prior["policies"]),
		"inline":          inlineState(g.Inline, prior["inline"], elemType),
		"triggering_user": triggeringUserState(g.TriggeringUser, prior["triggering_user"], t.AttrTypes["triggering_user"].(types.ObjectType)),
	}
	if !project {
		vals["groups"] = stringSet(g.Groups, prior["groups"])
		vals["service_accounts"] = stringSet(g.ServiceAccounts, prior["service_accounts"])
		ct, _ := t.AttrTypes["groups_from_claim"].(types.ObjectType)
		vals["groups_from_claim"] = types.ObjectNull(ct.AttrTypes)
		if c := g.GroupsFromClaim; c != nil {
			vals["groups_from_claim"] = types.ObjectValueMust(ct.AttrTypes, map[string]attr.Value{
				"claim": types.StringValue(c.Claim), "template": types.StringValue(c.Template),
				"allowed": stringList(c.Allowed, objectAttrs(prior["groups_from_claim"])["allowed"]),
			})
		}
	}
	return types.ObjectValueMust(t.AttrTypes, vals)
}

// inlineState is the inline grants of an answer, matched to the prior's by position (Q-TFP-24): an ownership the server resolved
// to the default reads as left out where the prior's element left it out.
func inlineState(gs []inlineDoc, prior attr.Value, t types.ObjectType) types.List {
	if len(gs) == 0 {
		if emptyCollection(prior) {
			return types.ListValueMust(t, []attr.Value{})
		}
		return types.ListNull(t)
	}
	priors := listElems(prior)
	elems := make([]attr.Value, 0, len(gs))
	for i, g := range gs {
		var p map[string]attr.Value
		if i < len(priors) {
			p = objectAttrs(priors[i])
		}
		ownership := types.StringNull()
		po, _ := p["ownership"].(types.String)
		if g.Ownership != "" && (known(po) || g.Ownership != defaultOwnership(g.Actions)) {
			ownership = types.StringValue(g.Ownership)
		}
		pkgs, paths := patternsOfDoc(g.Packages, p["packages"]), patternsOfDoc(g.Paths, p["paths"])
		elems = append(elems, types.ObjectValueMust(t.AttrTypes, map[string]attr.Value{
			"repositories": stringList(g.Repositories, p["repositories"]), "packages": pkgs, "paths": paths,
			"actions": stringSet(g.Actions, p["actions"]), "ownership": ownership,
		}))
	}
	return types.ListValueMust(t, elems)
}

func patternsOfDoc(d *ciPatternsDoc, prior attr.Value) types.Object {
	if d == nil {
		return patterns(nil, nil, prior)
	}
	return patterns(d.Include, d.Exclude, prior)
}

// triggeringUserState is the bound of an answer; "deny", the default, reads as left out where the prior left it out.
func triggeringUserState(u *triggeringUserDoc, prior attr.Value, t types.ObjectType) types.Object {
	if u == nil {
		return types.ObjectNull(t.AttrTypes)
	}
	ifUnknown := types.StringNull()
	pu, _ := objectAttrs(prior)["if_unknown"].(types.String)
	if u.IfUnknown != "" && (known(pu) || u.IfUnknown != ifUnknownDeny) {
		ifUnknown = types.StringValue(u.IfUnknown)
	}
	return types.ObjectValueMust(t.AttrTypes, map[string]attr.Value{"login_provider": types.StringValue(u.LoginProvider), "if_unknown": ifUnknown})
}

// mappingFields maps a problem's pointers into a mapping's body to the attributes (R-TFP-004).
func mappingFields() attrs {
	return attrs{
		"/name": path.Root(attrName), "/description": path.Root(attrDescription), "/priority": path.Root(attrPriority),
		"/match": path.Root(attrMatch), "/grants": path.Root(attrGrants), "/maxTtlSeconds": path.Root(attrMaxTTL),
		"/labels": path.Root(attrLabels), "/options/allowUnprotectedRefs": path.Root(attrAllowUnprotect),
		"/grants/policies": path.Root(attrGrants).AtName("policies"), "/grants/groups": path.Root(attrGrants).AtName("groups"),
		"/grants/inline": path.Root(attrGrants).AtName("inline"), "/grants/serviceAccounts": path.Root(attrGrants).AtName("service_accounts"),
		"/issuer": path.Root(attrIssuer),
	}
}

// mappingWarnings turn a save's warnings (R-CI-010, R-CI-011: shared_ownership, unpinned_condition, …) into warnings of the
// apply.
func mappingWarnings(d mappingDoc, id mappingID, diags *diag.Diagnostics) {
	for _, w := range d.Warnings {
		detail := w.Detail
		if w.Pointer != "" {
			detail += " (" + w.Pointer + ")"
		}
		diags.AddWarning("Quader warns about the CI mapping "+id.String()+": "+w.Code, detail)
	}
}

// reply is what an operation of either tier answered; the generated client has read and closed the body.
type reply struct {
	status int
	etag   string
	method string
	path   string
	body   []byte
	resent bool
	marks  bool // the token's writes mark the mapping (R-TFP-013)
}

// replyOf keeps of a generated client's response what the resource reads.
func replyOf(res *http.Response, body []byte) reply {
	a := answerOf("", res, body)
	rep := reply{status: a.status, method: a.method, path: a.path, body: body, resent: a.resent, marks: marks(res)}
	if res != nil {
		rep.etag = res.Header.Get("ETag")
	}
	return rep
}

// answer is the reply as the diagnostic of op.
func (rep reply) answer(op string) answer {
	return answer{op: op, method: rep.method, path: rep.path, status: rep.status, body: rep.body, resent: rep.resent}
}

// The operations of the two tiers: the same four, under the issuer's routes or the project's.

func (r *mappingResource) create(ctx context.Context, id mappingID, idem string, body []byte) (reply, error) {
	if r.project {
		res, err := r.api.ops.CreateProjectCiMappingWithBodyWithResponse(ctx, id.project,
			&gen.CreateProjectCiMappingParams{IdempotencyKey: &idem}, mediaJSON, bytes.NewReader(body))
		if err != nil {
			return reply{}, err
		}
		return replyOf(res.HTTPResponse, res.Body), nil
	}
	res, err := r.api.ops.CreateCiMappingWithBodyWithResponse(ctx, id.issuer, &gen.CreateCiMappingParams{IdempotencyKey: &idem},
		mediaJSON, bytes.NewReader(body))
	if err != nil {
		return reply{}, err
	}
	return replyOf(res.HTTPResponse, res.Body), nil
}

func (r *mappingResource) get(ctx context.Context, id mappingID) (reply, error) {
	if r.project {
		res, err := r.api.ops.GetProjectCiMappingWithResponse(ctx, id.project, id.issuer, id.name)
		if err != nil {
			return reply{}, err
		}
		return replyOf(res.HTTPResponse, res.Body), nil
	}
	res, err := r.api.ops.GetCiMappingWithResponse(ctx, id.issuer, id.name, &gen.GetCiMappingParams{})
	if err != nil {
		return reply{}, err
	}
	return replyOf(res.HTTPResponse, res.Body), nil
}

func (r *mappingResource) replace(ctx context.Context, id mappingID, etag string, body []byte) (reply, error) {
	if r.project {
		res, err := r.api.ops.ReplaceProjectCiMappingWithBodyWithResponse(ctx, id.project, id.issuer, id.name,
			&gen.ReplaceProjectCiMappingParams{IfMatch: etag}, mediaJSON, bytes.NewReader(body))
		if err != nil {
			return reply{}, err
		}
		return replyOf(res.HTTPResponse, res.Body), nil
	}
	res, err := r.api.ops.ReplaceCiMappingWithBodyWithResponse(ctx, id.issuer, id.name, &gen.ReplaceCiMappingParams{IfMatch: etag},
		mediaJSON, bytes.NewReader(body))
	if err != nil {
		return reply{}, err
	}
	return replyOf(res.HTTPResponse, res.Body), nil
}

func (r *mappingResource) remove(ctx context.Context, id mappingID) (reply, error) {
	if r.project {
		res, err := r.api.ops.DeleteProjectCiMappingWithResponse(ctx, id.project, id.issuer, id.name, &gen.DeleteProjectCiMappingParams{})
		if err != nil {
			return reply{}, err
		}
		return replyOf(res.HTTPResponse, res.Body), nil
	}
	res, err := r.api.ops.DeleteCiMappingWithResponse(ctx, id.issuer, id.name, &gen.DeleteCiMappingParams{})
	if err != nil {
		return reply{}, err
	}
	return replyOf(res.HTTPResponse, res.Body), nil
}

// Create sends the mapping with an Idempotency-Key (R-TFP-004).
func (r *mappingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	plan := r.whole(ctx, req.Plan.Raw, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	id := idOf(plan)
	raw, err := json.Marshal(r.bodyOf(plan))
	if err != nil {
		resp.Diagnostics.AddError("The CI mapping "+id.String()+" was not created", err.Error())
		return
	}
	rep, err := r.create(ctx, id, newIdempotencyKey(), raw)
	if err != nil {
		resp.Diagnostics.AddError("The CI mapping "+id.String()+" was not created", err.Error())
		return
	}
	if rep.status != http.StatusCreated {
		diagnose(&resp.Diagnostics, rep.answer("create the CI mapping "+id.String()), mappingFields())
		return
	}
	r.answered(ctx, id, rep, plan, resp.Private, &resp.State, &resp.Diagnostics)
}

// answered keeps a write's answer: its warnings, its ETag (read once more when it has none, R-TFP-004) and the state.
func (r *mappingResource) answered(
	ctx context.Context, id mappingID, rep reply, prior map[string]attr.Value, private privateSetter, st stateSetter,
	diags *diag.Diagnostics,
) {
	var d mappingDoc
	if _, err := decodeInto(rep.body, &d); err != nil {
		diags.AddError("The CI mapping "+id.String()+" was written but its answer not read", err.Error())
		return
	}
	mappingWarnings(d, id, diags)
	etag := rep.etag
	if etag == "" {
		var found bool
		if d, etag, _, found = r.read(ctx, id, diags); !found {
			if !diags.HasError() {
				diags.AddError("The CI mapping "+id.String()+" vanished", "The mapping was written and then not found by the read that followed.")
			}
			return
		}
	}
	setETag(ctx, private, etag, diags)
	setMarks(ctx, private, rep.marks, diags)
	r.set(ctx, st, r.written(d, prior), diags)
}

// written is stateOf after a write: the marker as planned, which Terraform holds the apply to.
func (r *mappingResource) written(d mappingDoc, plan map[string]attr.Value) map[string]attr.Value {
	vals := r.stateOf(d, plan)
	vals[attrManagedByPipeline] = markedAfter(boolAt(plan), d.ManagedBy != nil)
	return vals
}

// read reads a mapping: the document, its ETag, whether the token's writes mark it and whether it exists.
func (r *mappingResource) read(ctx context.Context, id mappingID, diags *diag.Diagnostics) (d mappingDoc, etag string, marking, found bool) {
	rep, err := r.get(ctx, id)
	if err != nil {
		diags.AddError("The CI mapping "+id.String()+" was not read", err.Error())
		return mappingDoc{}, "", false, false
	}
	if rep.status != http.StatusOK {
		if rep.status != http.StatusNotFound {
			diagnose(diags, rep.answer("read the CI mapping "+id.String()), nil)
		}
		return mappingDoc{}, "", false, false
	}
	if _, err := decodeInto(rep.body, &d); err != nil {
		diags.AddError("The CI mapping "+id.String()+" was not read", err.Error())
		return mappingDoc{}, "", false, false
	}
	return d, rep.etag, rep.marks, true
}

// Read refreshes the mapping; a 404 removes it from the state (R-TFP-004).
func (r *mappingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	state := r.whole(ctx, req.State.Raw, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	id := idOf(state)
	d, etag, marking, found := r.read(ctx, id, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	setETag(ctx, resp.Private, etag, &resp.Diagnostics)
	setMarks(ctx, resp.Private, marking, &resp.Diagnostics)
	r.set(ctx, &resp.State, r.stateOf(d, state), &resp.Diagnostics)
}

// Update replaces the mapping with the ETag of the last read (R-API-012): a mapping has no merge patch, and the replace sends what
// the plan holds, the server's values of what the configuration leaves out included. For a planned marker alone it sends the mapping as it
// is (R-TFP-013).
func (r *mappingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	plan := r.whole(ctx, req.Plan.Raw, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	etag, ok := etagOf(ctx, req.Private, &resp.Diagnostics)
	if !ok {
		return
	}
	id := idOf(plan)
	raw, err := json.Marshal(r.bodyOf(plan))
	if err != nil {
		resp.Diagnostics.AddError("The CI mapping "+id.String()+" was not changed", err.Error())
		return
	}
	rep, err := r.replace(ctx, id, etag, raw)
	if err != nil {
		resp.Diagnostics.AddError("The CI mapping "+id.String()+" was not changed", err.Error())
		return
	}
	if rep.status != http.StatusOK {
		a := rep.answer("change the CI mapping " + id.String())
		if a.own() {
			// The refusal may answer this update's own first sending: it succeeded when the mapping is as planned (Q-TFP-7810).
			var unread diag.Diagnostics
			if d, etag, _, found := r.read(ctx, id, &unread); found && asPlanned(r.stateOf(d, plan), plan) {
				setETag(ctx, resp.Private, etag, &resp.Diagnostics)
				r.set(ctx, &resp.State, r.written(d, plan), &resp.Diagnostics)
				return
			}
		}
		diagnose(&resp.Diagnostics, a, mappingFields())
		return
	}
	r.answered(ctx, id, rep, plan, resp.Private, &resp.State, &resp.Diagnostics)
}

// asPlanned reports whether every value the plan knows is the read's; a marker beside an unplanned one is no difference.
func asPlanned(now, plan map[string]attr.Value) bool {
	for n, v := range plan {
		if v == nil || v.IsUnknown() || n == attrManagedByPipeline {
			continue
		}
		if !v.Equal(now[n]) {
			return false
		}
	}
	return !writesMarker(boolAt(plan), boolAt(now))
}

// Delete deletes the mapping, which revokes its tokens (R-CI-017); one already gone is no error.
func (r *mappingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	state := r.whole(ctx, req.State.Raw, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	id := idOf(state)
	rep, err := r.remove(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("The CI mapping "+id.String()+" was not deleted", err.Error())
		return
	}
	if rep.status != http.StatusNoContent && rep.status != http.StatusNotFound {
		diagnose(&resp.Diagnostics, rep.answer("delete the CI mapping "+id.String()), nil)
	}
}

// ImportState takes <issuer>/<name> of a system mapping, <project>/<issuer>/<name> of a project's (R-TFP-004).
func (r *mappingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	names := []string{attrIssuer, attrName}
	form := "<issuer>/<name>, for example gitlab-com/release-publish"
	if r.project {
		names = []string{attrProject, attrIssuer, attrName}
		form = "<project>/<issuer>/<name>, for example web/gitlab-com/release-publish"
	}
	parts, ok := importParts(req.ID, len(names))
	if !ok {
		resp.Diagnostics.AddError("Not a CI mapping's import ID", fmt.Sprintf("%q is not %s.", req.ID, form))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attrID), req.ID)...)
	for i, n := range names {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(n), parts[i])...)
	}
}
