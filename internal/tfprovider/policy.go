package tfprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// The constraints of a permission policy in api/openapi.yaml (PermissionPolicyInput, PolicyResources, PatternLists, PolicyEntry),
// the plan-time validators of R-TFP-004; TestR_TFP_004_TheValidatorsAreTheDocuments compares them with the document.
const (
	policyNamePattern    = `^[a-z0-9][a-z0-9._-]{0,127}$`
	policyDescriptionMax = 1024
	policySelectorsMax   = 256
	policySelectorMax    = 256
	policyPatternsMax    = 256
	policyPatternMax     = 1024
	policyEntriesMax     = 1000
	policyPrincipalMax   = 256
	policyActionMax      = 64
)

// The repository actions (R-AUTHZ-006) and the presets a policy's entry takes in their place, expanded by the server, which stores
// and answers the alphabetical list of actions (R-AUTHZ-001). The provider holds the expansion to compare an entry in the server's
// form (Q-TFP-26); TestR_TFP_009_APolicysEntriesAreComparedExpanded holds it.
func policyActions() []string {
	return []string{"annotate", "delete", "deploy", "manage", "overwrite", "read"}
}

func policyPresets() map[string][]string {
	return map[string][]string{
		"read":     {"read"},
		"write":    {"annotate", "deploy", "read"},
		"maintain": {"annotate", "delete", "deploy", "overwrite", "read"},
		"full":     {"annotate", "delete", "deploy", "manage", "overwrite", "read"},
	}
}

// expandActions is the server's form of an entry's actions: the presets expanded, each action once, in alphabetical order. A name
// that is neither stays as it is; the server refuses it.
func expandActions(names []string) []string {
	var out []string
	for _, n := range names {
		if set, ok := policyPresets()[n]; ok {
			out = append(out, set...)
			continue
		}
		out = append(out, n)
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// policyResource is quader_project_policy (R-TFP-009).
type policyResource struct{ api *api }

func newPolicyResource() resource.Resource { return &policyResource{} }

type policyModel struct {
	ID           types.String `tfsdk:"id"`
	Project      types.String `tfsdk:"project"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	Repositories types.List   `tfsdk:"repositories"`
	Packages     types.Object `tfsdk:"packages"`
	Paths        types.Object `tfsdk:"paths"`
	Entries      types.Set    `tfsdk:"entries"`
	Mappings     types.Set    `tfsdk:"mapping_entries"`
	Managed      types.Bool   `tfsdk:"managed_by_pipeline"`
}

func entryTypes() map[string]attr.Type {
	return map[string]attr.Type{"principal": types.StringType, "actions": types.SetType{ElemType: types.StringType}}
}

func (r *policyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_policy"
}

// patternAttribute is an include and exclude pair of globs: optional, the configuration's whole.
func patternAttribute(desc string) schema.SingleNestedAttribute {
	globs := []validator.Set{
		setvalidator.SizeAtMost(policyPatternsMax),
		setvalidator.ValueStringsAre(stringvalidator.UTF8LengthAtMost(policyPatternMax)),
	}
	return schema.SingleNestedAttribute{
		Optional: true, Description: desc,
		Attributes: map[string]schema.Attribute{
			"include": schema.SetAttribute{
				Optional: true, ElementType: types.StringType, Validators: globs,
				Description: "Globs a name must match; none is unrestricted.",
			},
			"exclude": schema.SetAttribute{
				Optional: true, ElementType: types.StringType, Validators: globs,
				Description: "Globs a name must not match.",
			},
		},
	}
}

func (r *policyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A permission policy of a project: actions on the project's repositories for users, groups, service " +
			"accounts and CI mappings. What it grants is the configuration's whole; only the description keeps the server's value " +
			"when left out.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true, Description: "The import ID: <project>/<name>.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project": schema.StringAttribute{
				Required: true, Description: "The project's key.", PlanModifiers: replace, Validators: projectKeyValidators(),
			},
			"name": schema.StringAttribute{
				Required: true, Description: "The policy's name within the project, immutable.", PlanModifiers: replace,
				Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(policyNamePattern), "the pattern "+policyNamePattern)},
			},
			"description": schema.StringAttribute{
				Optional: true, Computed: true, Description: "What the policy is for. Unset keeps the server's value.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:    []validator.String{stringvalidator.UTF8LengthAtMost(policyDescriptionMax)},
			},
			"repositories": schema.ListAttribute{
				Optional: true, ElementType: types.StringType,
				Description: "Repository selectors of the project: a bare key (npm-internal), a key pattern (npm-*) or a class " +
					"(@any-local, @any-remote, @any-virtual, @any), each optionally with a format (@any-local:npm).",
				Validators: []validator.List{
					listvalidator.SizeAtMost(policySelectorsMax),
					listvalidator.ValueStringsAre(stringvalidator.UTF8LengthAtMost(policySelectorMax)),
				},
			},
			"mapping_entries": schema.SetAttribute{
				Computed: true, ElementType: types.StringType,
				Description: "The CI mappings that list this policy in grants.policies and that entries does not name: each is a member " +
					"of the policy with read, which its own resource or screen decides.",
			},
			attrManagedByPipeline: managedByPipelineAttribute(),
			"packages":            patternAttribute("Package-name globs that narrow the selected repositories."),
			"paths":               patternAttribute("Path globs that narrow the selected repositories; a package or a folder, never a file."),
			"entries": schema.SetNestedAttribute{
				Optional: true,
				Description: "The actions given to principals, at most one entry per principal. A preset (read, write, maintain, " +
					"full) is compared with the actions the server expands it to, so it plans no change. A CI mapping that lists this " +
					"policy in grants.policies is a member of it with read: that entry is no change of this policy's plan, whether the mapping is " +
					"in the code or not, and stands in mapping_entries. Name a mapping here only to give it more, and only once the mapping exists; an entry that gave more " +
					"and is taken out again leaves it read." +
					" An entry named here with read alone goes when it is taken out, and the mapping lists the policy no more.",
				Validators:    []validator.Set{setvalidator.SizeAtMost(policyEntriesMax)},
				PlanModifiers: []planmodifier.Set{sameSetInForm{form: entriesForm, what: "the server's expanded actions"}},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"principal": schema.StringAttribute{
						Required: true,
						Description: "user:<name>, group:<name>, sa:<name>, sa:<project>/<name>, ci:<issuer>/<mapping> or " +
							"ci:<issuer>/<project>/<mapping>.",
						Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, policyPrincipalMax)},
					},
					"actions": schema.SetAttribute{
						Required: true, ElementType: types.StringType,
						Description: "Actions (" + strings.Join(policyActions(), ", ") + ") or presets (read, write, maintain, full).",
						Validators: []validator.Set{
							setvalidator.SizeAtLeast(1),
							setvalidator.ValueStringsAre(
								stringvalidator.UTF8LengthAtMost(policyActionMax),
								stringvalidator.OneOf(slices.Concat(policyActions(), []string{"write", "maintain", "full"})...),
							),
						},
					},
				}},
			},
		},
	}
}

func (r *policyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.api = configured(req.ProviderData, &resp.Diagnostics)
}

// ModifyPlan plans the marker of a provisioning pipeline on a policy that has none (R-TFP-013), and the entries of CI mappings a change
// leaves beside the code's (R-TFP-009).
func (r *policyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planMarker(ctx, req, resp)
	if req.Plan.Raw.IsNull() || resp.Diagnostics.HasError() {
		return
	}
	var plan, state policyModel
	resp.Diagnostics.Append(resp.Plan.Get(ctx, &plan)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if _, ok := entriesForm(plan.Entries); !ok || plan.Entries.IsUnknown() || !plan.Mappings.IsUnknown() || resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("mapping_entries"), principalSet(mappingsKept(plan, state)))...)
}

// mappingEntry reports an entry as the save of a CI mapping writes it into the policy the mapping lists (R-CI-013): read, no more.
func mappingEntry(principal string, actions []string) bool {
	return ofMapping(principal) && slices.Equal(expandActions(actions), []string{"read"})
}

func ofMapping(principal string) bool { return strings.HasPrefix(principal, "ci:") }

// mappingsKept are the CI mappings whose entry stays with read when the plan's entries are written: those of the state the plan names no
// entry for, and those it names no more after they had more than read. An entry with read that the code named goes with the code.
func mappingsKept(plan, state policyModel) []string {
	kept := strs(state.Mappings)
	for _, e := range *entriesOf(state.Entries) {
		if ofMapping(e.Principal) && !mappingEntry(e.Principal, e.Actions) {
			kept = append(kept, e.Principal)
		}
	}
	named := *entriesOf(plan.Entries)
	kept = slices.DeleteFunc(kept, func(p string) bool {
		return slices.ContainsFunc(named, func(e policyEntry) bool { return e.Principal == p })
	})
	slices.Sort(kept)
	return slices.Compact(kept)
}

// principalSet is a set of principals; none is the empty set.
func principalSet(names []string) types.Set {
	elems := make([]attr.Value, len(names))
	for i, n := range names {
		elems[i] = types.StringValue(n)
	}
	return types.SetValueMust(types.StringType, elems)
}

// policyDoc is a policy as the API answers it, and the part of a body the provider writes.
type policyDoc struct {
	Name        string         `json:"name,omitempty"`
	Description *string        `json:"description,omitempty"`
	Resources   *policyRes     `json:"resources,omitempty"`
	Entries     *[]policyEntry `json:"entries,omitempty"`
	Warnings    []string       `json:"warnings,omitempty"`
	ManagedBy   *gen.ManagedBy `json:"managedBy,omitempty"`
}

type policyRes struct {
	Repositories []string     `json:"repositories"`
	Packages     patternLists `json:"packages"`
	Paths        patternLists `json:"paths"`
}

type patternLists struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

type policyEntry struct {
	Principal string   `json:"principal"`
	Actions   []string `json:"actions"`
}

// resourcesOf is the resource set of a model, every list present: a member left out is none (Q-TFP-25).
func resourcesOf(m policyModel) *policyRes {
	pi, pe, _ := patternsOf(m.Packages)
	ti, te, _ := patternsOf(m.Paths)
	return &policyRes{
		Repositories: orNone(strs(m.Repositories)),
		Packages:     patternLists{Include: orNone(pi), Exclude: orNone(pe)},
		Paths:        patternLists{Include: orNone(ti), Exclude: orNone(te)},
	}
}

// entriesOf are the entries of a model, ordered by principal.
func entriesOf(v types.Set) *[]policyEntry {
	out := []policyEntry{}
	for _, e := range v.Elements() {
		a := objectAttrs(e)
		p, _ := a["principal"].(types.String)
		out = append(out, policyEntry{Principal: p.ValueString(), Actions: strs(a["actions"])})
	}
	sortEntries(out)
	return &out
}

func sortEntries(es []policyEntry) {
	sort.Slice(es, func(i, j int) bool { return es[i].Principal < es[j].Principal })
}

// entriesForm is the server's form of a set of entries: each principal with its expanded actions, ordered by principal. false
// while a principal or an action is not known.
func entriesForm(v types.Set) (string, bool) {
	var parts []string
	for _, e := range v.Elements() {
		a := objectAttrs(e)
		p, ok := a["principal"].(types.String)
		if !ok || !known(p) {
			return "", false
		}
		acts, _ := a["actions"].(types.Set)
		if acts.IsUnknown() {
			return "", false
		}
		for _, x := range acts.Elements() {
			if x.IsUnknown() {
				return "", false
			}
		}
		parts = append(parts, p.ValueString()+"="+strings.Join(expandActions(strs(acts)), ","))
	}
	sort.Strings(parts)
	return strings.Join(parts, ";"), true
}

// policyState is the state of an answer. prior is the plan or the state: an entry whose actions the server expanded from the
// prior's presets keeps the prior's spelling, and a list the prior left out stays null (Q-TFP-26). The entry a CI mapping's save wrote,
// which the prior does not name as such, is the mapping's and stands in mapping_entries (Q-TFP-17370).
func policyState(project string, d policyDoc, prior policyModel) policyModel {
	m := policyModel{
		ID: types.StringValue(project + "/" + d.Name), Project: types.StringValue(project), Name: types.StringValue(d.Name),
		Description: types.StringValue(deref(d.Description)), Managed: types.BoolValue(d.ManagedBy != nil),
	}
	res := policyRes{}
	if d.Resources != nil {
		res = *d.Resources
	}
	m.Repositories = stringList(res.Repositories, prior.Repositories)
	m.Packages = patterns(res.Packages.Include, res.Packages.Exclude, prior.Packages)
	m.Paths = patterns(res.Paths.Include, res.Paths.Exclude, prior.Paths)
	spelled := map[string]attr.Value{}
	for _, e := range prior.Entries.Elements() {
		a := objectAttrs(e)
		if p, ok := a["principal"].(types.String); ok && known(p) {
			spelled[p.ValueString()] = a["actions"]
		}
	}
	var entries []policyEntry
	var mappings []string
	if d.Entries != nil {
		for _, e := range *d.Entries {
			if mappingEntry(e.Principal, e.Actions) && !mappingEntry(e.Principal, strs(spelled[e.Principal])) {
				mappings = append(mappings, e.Principal)
				continue
			}
			entries = append(entries, e)
		}
	}
	m.Mappings = principalSet(mappings)
	if len(entries) == 0 && !emptyCollection(prior.Entries) {
		m.Entries = types.SetNull(types.ObjectType{AttrTypes: entryTypes()})
		return m
	}
	elems := make([]attr.Value, 0, len(entries))
	for _, e := range entries {
		actions := attr.Value(stringSet(e.Actions, nil))
		if p, ok := spelled[e.Principal]; ok && slices.Equal(expandActions(strs(p)), expandActions(e.Actions)) {
			actions = p
		}
		elems = append(elems, types.ObjectValueMust(entryTypes(), map[string]attr.Value{
			"principal": types.StringValue(e.Principal), "actions": actions,
		}))
	}
	m.Entries = types.SetValueMust(types.ObjectType{AttrTypes: entryTypes()}, elems)
	return m
}

// policyFields maps a problem's pointers into a policy's body to the attributes (R-TFP-004).
func policyFields() attrs {
	return attrs{
		"/name": path.Root("name"), "/description": path.Root("description"), "/resources/repositories": path.Root("repositories"),
		"/resources/packages/include": path.Root("packages").AtName("include"), "/resources/packages/exclude": path.Root("packages").AtName("exclude"),
		"/resources/paths/include": path.Root("paths").AtName("include"), "/resources/paths/exclude": path.Root("paths").AtName("exclude"),
		"/entries": path.Root("entries"),
	}
}

// policyWarnings turn a write's warnings into warnings of the apply.
func policyWarnings(d policyDoc, name string, diags *diag.Diagnostics) {
	for _, w := range d.Warnings {
		diags.AddWarning("Quader warns about the policy "+name+": "+w, policyWarningText(w))
	}
}

func policyWarningText(code string) string {
	switch code {
	case "selector_matches_nothing":
		return "A repository selector of the policy matches no repository of the project now; it grants on the repositories it matches later."
	case "path_patterns_on_package_format":
		return "A selected repository's format names packages, not paths; the path patterns decide its documents and files apart."
	case "package_patterns_hide_index":
		return "Package patterns leave APT, dnf and apk without the index of a Debian, RPM or Alpine repository, so they install nothing " +
			"from it: give such readers a repository they read whole, or for RPM an endpoint whose exposure rules select the packages."
	}
	return "The policy was saved."
}

func (r *policyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan policyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	project, name := plan.Project.ValueString(), plan.Name.ValueString()
	id := project + "/" + name
	body := policyDoc{Name: name, Resources: resourcesOf(plan), Entries: entriesOf(plan.Entries)}
	if known(plan.Description) {
		body.Description = ptr(plan.Description.ValueString())
	}
	raw, err := json.Marshal(body)
	if err != nil {
		resp.Diagnostics.AddError("The policy "+id+" was not created", err.Error())
		return
	}
	idem := newIdempotencyKey()
	res, err := r.api.ops.CreateProjectPermissionPolicyWithBodyWithResponse(ctx, project,
		&gen.CreateProjectPermissionPolicyParams{IdempotencyKey: &idem}, mediaJSON, bytes.NewReader(raw))
	if err != nil {
		resp.Diagnostics.AddError("The policy "+id+" was not created", err.Error())
		return
	}
	if res.StatusCode() != http.StatusCreated {
		diagnose(&resp.Diagnostics, answerOf("create the policy "+id, res.HTTPResponse, res.Body), policyFields())
		return
	}
	r.answered(ctx, project, id, res.Body, res.HTTPResponse, plan, resp.Private, &resp.State, &resp.Diagnostics)
}

// answered keeps a write's answer: its warnings, its ETag (read once more when it has none, R-TFP-004) and the state.
func (r *policyResource) answered(
	ctx context.Context, project, id string, body []byte, res *http.Response, prior policyModel, private privateSetter,
	st stateSetter, diags *diag.Diagnostics,
) {
	var d policyDoc
	if _, err := decodeInto(body, &d); err != nil {
		diags.AddError("The policy "+id+" was written but its answer not read", err.Error())
		return
	}
	policyWarnings(d, id, diags)
	etag := res.Header.Get("ETag")
	if etag == "" {
		var found bool
		if d, etag, _, found = r.read(ctx, project, d.Name, diags); !found {
			if !diags.HasError() {
				diags.AddError("The policy "+id+" vanished", "The policy was written and then not found by the read that followed.")
			}
			return
		}
	}
	setETag(ctx, private, etag, diags)
	setMarks(ctx, private, marks(res), diags)
	r.keep(ctx, project, d, prior, st, diags)
}

// keep writes the state of a write's document: the marker and the mappings' entries as planned, which Terraform holds the apply to. A
// mapping saved since the write shows in the next read.
func (r *policyResource) keep(ctx context.Context, project string, d policyDoc, plan policyModel, st stateSetter, diags *diag.Diagnostics) {
	next := policyState(project, d, plan)
	next.Managed = markedAfter(plan.Managed, d.ManagedBy != nil)
	if !plan.Mappings.IsUnknown() {
		next.Mappings = plan.Mappings
	}
	diags.Append(st.Set(ctx, next)...)
}

// stateSetter is the state of a create's or an update's response.
type stateSetter interface {
	Set(ctx context.Context, val any) diag.Diagnostics
}

// read reads a policy: the document, its ETag, whether the token's writes mark it and whether it exists.
func (r *policyResource) read(ctx context.Context, project, name string, diags *diag.Diagnostics) (d policyDoc, etag string, marking, found bool) {
	res, err := r.api.ops.GetProjectPermissionPolicyWithResponse(ctx, project, name)
	if err != nil {
		diags.AddError("The policy "+project+"/"+name+" was not read", err.Error())
		return policyDoc{}, "", false, false
	}
	if res.StatusCode() != http.StatusOK {
		if res.StatusCode() != http.StatusNotFound {
			diagnose(diags, answerOf("read the policy "+project+"/"+name, res.HTTPResponse, res.Body), nil)
		}
		return policyDoc{}, "", false, false
	}
	if _, err := decodeInto(res.Body, &d); err != nil {
		diags.AddError("The policy "+project+"/"+name+" was not read", err.Error())
		return policyDoc{}, "", false, false
	}
	d.Warnings = nil // a read's warnings are no news of this run
	return d, res.HTTPResponse.Header.Get("ETag"), marks(res.HTTPResponse), true
}

// Read refreshes the policy; a 404 removes it from the state (R-TFP-004).
func (r *policyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state policyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	project, name := state.Project.ValueString(), state.Name.ValueString()
	d, etag, marking, found := r.read(ctx, project, name, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	setETag(ctx, resp.Private, etag, &resp.Diagnostics)
	setMarks(ctx, resp.Private, marking, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, policyState(project, d, state))...)
}

// policyPatch is the merge patch from the state to the plan: the description, the resource set whole, the entries whole with those of the
// CI mappings that stay (mappingsKept).
func policyPatch(plan, state policyModel) policyDoc {
	var patch policyDoc
	if known(plan.Description) && !plan.Description.Equal(state.Description) {
		patch.Description = ptr(plan.Description.ValueString())
	}
	if !plan.Repositories.Equal(state.Repositories) || !plan.Packages.Equal(state.Packages) || !plan.Paths.Equal(state.Paths) {
		patch.Resources = resourcesOf(plan)
	}
	if !plan.Entries.Equal(state.Entries) {
		entries := *entriesOf(plan.Entries)
		for _, p := range mappingsKept(plan, state) {
			entries = append(entries, policyEntry{Principal: p, Actions: []string{"read"}})
		}
		sortEntries(entries)
		patch.Entries = &entries
	}
	return patch
}

// empty reports a patch that changes nothing.
func (d policyDoc) empty() bool {
	return d.Description == nil && d.Resources == nil && d.Entries == nil
}

// Update sends the merge patch of what changed with the ETag of the last read (Q-TFP-6). A planned marker alone sends the empty patch,
// which writes the marker and changes nothing (R-TFP-013).
func (r *policyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state policyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	project, name := state.Project.ValueString(), state.Name.ValueString()
	id := project + "/" + name
	patch := policyPatch(plan, state)
	if patch.empty() && !writesMarker(plan.Managed, state.Managed) {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
		return
	}
	etag, ok := etagOf(ctx, req.Private, &resp.Diagnostics)
	if !ok {
		return
	}
	raw, err := json.Marshal(patch)
	if err != nil {
		resp.Diagnostics.AddError("The policy "+id+" was not changed", err.Error())
		return
	}
	res, err := r.api.ops.PatchProjectPermissionPolicyWithBodyWithResponse(ctx, project, name,
		&gen.PatchProjectPermissionPolicyParams{IfMatch: etag}, mediaMergePatch, bytes.NewReader(raw))
	if err != nil {
		resp.Diagnostics.AddError("The policy "+id+" was not changed", err.Error())
		return
	}
	if res.StatusCode() != http.StatusOK {
		a := answerOf("change the policy "+id, res.HTTPResponse, res.Body)
		if a.own() {
			// The refusal may answer this update's own first sending: it succeeded when the policy is as planned (Q-TFP-7810).
			var unread diag.Diagnostics
			if d, etag, _, found := r.read(ctx, project, name, &unread); found {
				if now := policyState(project, d, plan); policyPatch(plan, now).empty() && !writesMarker(plan.Managed, now.Managed) {
					setETag(ctx, resp.Private, etag, &resp.Diagnostics)
					r.keep(ctx, project, d, plan, &resp.State, &resp.Diagnostics)
					return
				}
			}
		}
		diagnose(&resp.Diagnostics, a, policyFields())
		return
	}
	r.answered(ctx, project, id, res.Body, res.HTTPResponse, plan, resp.Private, &resp.State, &resp.Diagnostics)
}

// Delete deletes the policy; one already gone is no error.
func (r *policyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state policyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	project, name := state.Project.ValueString(), state.Name.ValueString()
	res, err := r.api.ops.DeleteProjectPermissionPolicyWithResponse(ctx, project, name, &gen.DeleteProjectPermissionPolicyParams{})
	if err != nil {
		resp.Diagnostics.AddError("The policy "+project+"/"+name+" was not deleted", err.Error())
		return
	}
	if res.StatusCode() != http.StatusNoContent && res.StatusCode() != http.StatusNotFound {
		diagnose(&resp.Diagnostics, answerOf("delete the policy "+project+"/"+name, res.HTTPResponse, res.Body), nil)
	}
}

// ImportState takes <project>/<name>, the policy's import ID (R-TFP-004).
func (r *policyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, ok := importParts(req.ID, 2)
	if !ok {
		resp.Diagnostics.AddError("Not a policy's import ID", fmt.Sprintf("%q is not <project>/<name>, for example web/publishers.", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[1])...)
}

// importParts splits an import ID into exactly n parts divided by "/", none empty. No key or name the ID holds contains a "/".
func importParts(id string, n int) ([]string, bool) {
	parts := strings.Split(id, "/")
	if len(parts) != n || slices.Contains(parts, "") {
		return nil, false
	}
	return parts, true
}
