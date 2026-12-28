package tfprovider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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

// The constraints of a member (api/openapi.yaml Member, MemberInput, ProjectRole): only users and groups are members, and the
// reference is at most 256 characters long.
const (
	principalPattern = `^(user|group):.+$`
	principalMax     = 256
)

func projectRoles() []string { return []string{"reader", "developer", "maintainer", "owner"} }

// memberResource is quader_project_member (R-TFP-006).
type memberResource struct{ api *api }

func newMemberResource() resource.Resource { return &memberResource{} }

type memberModel struct {
	ID        types.String `tfsdk:"id"`
	Project   types.String `tfsdk:"project"`
	Principal types.String `tfsdk:"principal"`
	Role      types.String `tfsdk:"role"`
	Managed   types.Bool   `tfsdk:"managed_by_pipeline"`
}

func (r *memberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_member"
}

func (r *memberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "A user or a group as a member of a project, with its role.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true, Description: "The import ID: <project>/<principal>.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project": schema.StringAttribute{
				Required: true, Description: "The project's key.", PlanModifiers: replace, Validators: projectKeyValidators(),
			},
			"principal": schema.StringAttribute{
				Required: true, Description: "user:<name> or group:<name>.", PlanModifiers: replace,
				Validators: []validator.String{
					stringvalidator.UTF8LengthAtMost(principalMax),
					stringvalidator.RegexMatches(regexp.MustCompile(principalPattern), "user:<name> or group:<name>"),
				},
			},
			"role": schema.StringAttribute{
				Required: true, Description: "reader, developer, maintainer or owner.",
				Validators: []validator.String{stringvalidator.OneOf(projectRoles()...)},
			},
			attrManagedByPipeline: managedByPipelineAttribute(),
		},
	}
}

func (r *memberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.api = configured(req.ProviderData, &resp.Diagnostics)
}

// ModifyPlan plans the marker of a provisioning pipeline on a member that has none (R-TFP-013).
func (r *memberResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planMarker(ctx, req, resp)
}

func (r *memberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan memberModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.put(ctx, &plan, resp.Private, &resp.Diagnostics) {
		plan.ID = types.StringValue(plan.Project.ValueString() + "/" + plan.Principal.ValueString())
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	}
}

// put sets the member's role: PUT …/members/{principalRef} adds the member or changes its role, needs no If-Match and is
// idempotent (R-TFP-006); the same role again writes the marker alone (R-TFP-013). It keeps the answer's marker in m and forgets the
// project's member list of the run.
func (r *memberResource) put(ctx context.Context, m *memberModel, private privateSetter, diags *diag.Diagnostics) bool {
	project, principal := m.Project.ValueString(), m.Principal.ValueString()
	defer r.api.members.forget(project)
	op := fmt.Sprintf("set the role of %s in the project %s", principal, project)
	res, err := r.api.ops.SetProjectMemberWithResponse(ctx, project, principal, gen.MemberInput{Role: gen.ProjectRole(m.Role.ValueString())})
	if err != nil {
		diags.AddError("The member was not set", err.Error())
		return false
	}
	if res.StatusCode() != http.StatusOK && res.StatusCode() != http.StatusCreated {
		diagnose(diags, answerOf(op, res.HTTPResponse, res.Body), attrs{"/role": path.Root("role")})
		return false
	}
	answered := res.JSON200
	if answered == nil {
		answered = res.JSON201
	}
	m.Managed = markedAfter(m.Managed, answered != nil && answered.ManagedBy != nil)
	setMarks(ctx, private, marks(res.HTTPResponse), diags)
	return true
}

// Read finds the principal in its project's member list, read once per project and run; a member that is not in the list,
// or whose project is gone, is removed from the state (R-TFP-004, R-TFP-006).
func (r *memberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state memberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	m := r.api.member(ctx, state.Project.ValueString(), state.Principal.ValueString(), &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !m.is || !m.project {
		resp.State.RemoveResource(ctx)
		return
	}
	state.Role, state.Managed = types.StringValue(string(m.Role)), types.BoolValue(m.ManagedBy != nil)
	setMarks(ctx, resp.Private, m.marks, &resp.Diagnostics)
	state.ID = types.StringValue(state.Project.ValueString() + "/" + state.Principal.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *memberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan memberModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.put(ctx, &plan, resp.Private, &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
	}
}

// Delete removes the member; one that is no member any more is no error.
func (r *memberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state memberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	project, principal := state.Project.ValueString(), state.Principal.ValueString()
	defer r.api.members.forget(project)
	res, err := r.api.ops.RemoveProjectMemberWithResponse(ctx, project, principal)
	if err != nil {
		resp.Diagnostics.AddError("The member was not removed", err.Error())
		return
	}
	if res.StatusCode() != http.StatusNoContent && res.StatusCode() != http.StatusNotFound {
		diagnose(&resp.Diagnostics, answerOf(fmt.Sprintf("remove %s from the project %s", principal, project), res.HTTPResponse, res.Body), nil)
	}
}

// ImportState takes <project>/<principal>; the project key holds no "/", so the first one divides the two.
func (r *memberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	project, principal, ok := strings.Cut(req.ID, "/")
	if !ok || project == "" || principal == "" {
		resp.Diagnostics.AddError("Not a member's import ID", fmt.Sprintf("%q is not <project>/<principal>, for example web/group:web-leads.", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project"), project)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("principal"), principal)...)
}
