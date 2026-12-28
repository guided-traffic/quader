package tfprovider

import (
	"context"
	"net/http"
	"regexp"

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

// The constraints of a project's members in api/openapi.yaml (ProjectInput, VisibilityLevel), the plan-time validators of
// R-TFP-004; TestR_TFP_004_TheValidatorsAreTheDocuments compares them with the document.
const (
	projectKeyPattern  = `^[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$`
	projectKeyMin      = 2
	projectKeyMax      = 32
	displayNameMax     = 128
	descriptionMax     = 1024
	visibilityPrivate  = "private"
	visibilityInternal = "internal"
	visibilityPublic   = "public"
)

func visibilityLevels() []string {
	return []string{visibilityPrivate, visibilityInternal, visibilityPublic}
}

func projectKeyValidators() []validator.String {
	return []validator.String{
		stringvalidator.LengthBetween(projectKeyMin, projectKeyMax),
		stringvalidator.RegexMatches(regexp.MustCompile(projectKeyPattern), "a project key: lower-case letters and digits, words joined by -"),
	}
}

// projectFields maps a problem's pointers into a project's bodies to the attributes (R-TFP-004).
func projectFields() attrs {
	return attrs{
		"/key": path.Root("key"), "/displayName": path.Root("display_name"), "/description": path.Root("description"),
		"/visibility": path.Root("visibility"), "/level": path.Root("visibility"),
	}
}

// projectResource is quader_project (R-TFP-005).
type projectResource struct{ api *api }

func newProjectResource() resource.Resource { return &projectResource{} }

type projectModel struct {
	ID          types.String `tfsdk:"id"`
	Key         types.String `tfsdk:"key"`
	DisplayName types.String `tfsdk:"display_name"`
	Description types.String `tfsdk:"description"`
	Visibility  types.String `tfsdk:"visibility"`
	Managed     types.Bool   `tfsdk:"managed_by_pipeline"`
}

func (r *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A project: the unit that holds repositories, members and policies.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true, Description: "The import ID: the project's key.", PlanModifiers: keep,
			},
			"key": schema.StringAttribute{
				Required: true, Description: "The project's key, immutable: a change creates a new project.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    projectKeyValidators(),
			},
			"display_name": schema.StringAttribute{
				Required: true, Description: "The name the screens show.",
				Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, displayNameMax)},
			},
			"description": schema.StringAttribute{
				Optional: true, Computed: true, Description: "What the project is for. Unset keeps the server's value.",
				PlanModifiers: keep, Validators: []validator.String{stringvalidator.UTF8LengthAtMost(descriptionMax)},
			},
			"visibility": schema.StringAttribute{
				Optional: true, Computed: true, PlanModifiers: keep,
				Description: "Who sees the project besides its members: private, internal or public. Unset takes the " +
					"installation's default level at create and keeps the server's value afterwards.",
				Validators: []validator.String{stringvalidator.OneOf(visibilityLevels()...)},
			},
			attrManagedByPipeline: managedByPipelineAttribute(),
		},
	}
}

func (r *projectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.api = configured(req.ProviderData, &resp.Diagnostics)
}

// ModifyPlan plans the marker of a provisioning pipeline on a project that has none (R-TFP-013).
func (r *projectResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planMarker(ctx, req, resp)
}

// Create sends the create with an Idempotency-Key that Do keeps for the create's retries (R-TFP-004).
func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key := plan.Key.ValueString()
	body := gen.ProjectInput{Key: ptr(key), DisplayName: ptr(plan.DisplayName.ValueString())}
	if known(plan.Description) {
		body.Description = ptr(plan.Description.ValueString())
	}
	if known(plan.Visibility) {
		v := gen.VisibilityLevel(plan.Visibility.ValueString())
		body.Visibility = &v
	}
	idem := newIdempotencyKey()
	res, err := r.api.ops.CreateProjectWithResponse(ctx, &gen.CreateProjectParams{IdempotencyKey: &idem}, body)
	if err != nil {
		resp.Diagnostics.AddError("The project "+key+" was not created", err.Error())
		return
	}
	if res.JSON201 == nil {
		diagnose(&resp.Diagnostics, answerOf("create the project "+key, res.HTTPResponse, res.Body), projectFields())
		return
	}
	p, etag := *res.JSON201, res.HTTPResponse.Header.Get("ETag")
	if etag == "" {
		// An answer without an ETag is followed by one read (R-TFP-004).
		var found bool
		if p, etag, found = r.read(ctx, key, &resp.Diagnostics); !found {
			if !resp.Diagnostics.HasError() {
				resp.Diagnostics.AddError("The project "+key+" vanished", "The project was created and then not found by the read that followed.")
			}
			return
		}
	}
	setETag(ctx, resp.Private, etag, &resp.Diagnostics)
	setMarks(ctx, resp.Private, marks(res.HTTPResponse), &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, projectState(p))...)
}

// read reads a project: the project, its ETag and whether it exists.
func (r *projectResource) read(ctx context.Context, key string, diags *diag.Diagnostics) (gen.Project, string, bool) {
	res, err := r.api.ops.GetProjectWithResponse(ctx, key)
	if err != nil {
		diags.AddError("The project "+key+" was not read", err.Error())
		return gen.Project{}, "", false
	}
	if res.JSON200 == nil {
		if res.StatusCode() != http.StatusNotFound {
			diagnose(diags, answerOf("read the project "+key, res.HTTPResponse, res.Body), nil)
		}
		return gen.Project{}, "", false
	}
	return *res.JSON200, res.HTTPResponse.Header.Get("ETag"), true
}

// Read refreshes the project; a 404 removes it from the state (R-TFP-004).
func (r *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state projectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key := state.Key.ValueString()
	res, err := r.api.ops.GetProjectWithResponse(ctx, key)
	if err != nil {
		resp.Diagnostics.AddError("The project "+key+" was not read", err.Error())
		return
	}
	if gone(ctx, res.StatusCode(), resp) {
		return
	}
	if res.JSON200 == nil {
		diagnose(&resp.Diagnostics, answerOf("read the project "+key, res.HTTPResponse, res.Body), nil)
		return
	}
	setETag(ctx, resp.Private, res.HTTPResponse.Header.Get("ETag"), &resp.Diagnostics)
	setMarks(ctx, resp.Private, marks(res.HTTPResponse), &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, projectState(*res.JSON200))...)
}

// Update replaces the display name and the description when either changed and sets the level when it changed, each with
// the ETag of the last read or write as If-Match (R-TFP-005, Q-TFP-6). A planned marker alone sets the level the project has, which
// writes the marker and changes nothing (R-TFP-013).
func (r *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state projectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	etag, ok := etagOf(ctx, req.Private, &resp.Diagnostics)
	if resp.Diagnostics.HasError() || !ok {
		return
	}
	key := state.Key.ValueString()
	var p *gen.Project
	if !plan.DisplayName.Equal(state.DisplayName) || (known(plan.Description) && !plan.Description.Equal(state.Description)) {
		body := gen.ProjectInput{Key: ptr(key), DisplayName: ptr(plan.DisplayName.ValueString())}
		if known(plan.Description) {
			body.Description = ptr(plan.Description.ValueString())
		} else {
			body.Description = ptr(state.Description.ValueString())
		}
		res, err := r.api.ops.ReplaceProjectWithResponse(ctx, key, &gen.ReplaceProjectParams{IfMatch: etag}, body)
		if err != nil {
			resp.Diagnostics.AddError("The project "+key+" was not changed", err.Error())
			return
		}
		if res.JSON200 != nil {
			p, etag = res.JSON200, res.HTTPResponse.Header.Get("ETag")
		} else if p, etag = r.tookEffect(ctx, answerOf("change the project "+key, res.HTTPResponse, res.Body), key,
			projectModel{DisplayName: plan.DisplayName, Description: types.StringValue(*body.Description), Visibility: state.Visibility},
			&resp.Diagnostics); p == nil {
			return
		}
	}
	if known(plan.Visibility) && (!plan.Visibility.Equal(state.Visibility) || (p == nil && writesMarker(plan.Managed, state.Managed))) {
		body := gen.ProjectVisibilityRequest{Level: gen.VisibilityLevel(plan.Visibility.ValueString())}
		res, err := r.api.ops.SetProjectVisibilityWithResponse(ctx, key, &gen.SetProjectVisibilityParams{IfMatch: etag}, body)
		if err != nil {
			resp.Diagnostics.AddError("The visibility of the project "+key+" was not set", err.Error())
			return
		}
		if res.JSON200 != nil {
			p, etag = &res.JSON200.Project, res.HTTPResponse.Header.Get("ETag")
		} else if p, etag = r.tookEffect(ctx, answerOf("set the visibility of the project "+key, res.HTTPResponse, res.Body), key,
			plan, &resp.Diagnostics); p == nil {
			return
		}
	}
	if p == nil {
		// Nothing the API stores changed; the state takes the plan.
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
		return
	}
	setETag(ctx, resp.Private, etag, &resp.Diagnostics)
	next := projectState(*p)
	next.Managed = markedAfter(plan.Managed, p.ManagedBy != nil)
	resp.Diagnostics.Append(resp.State.Set(ctx, next)...)
}

// tookEffect turns the refusal of a write into its success where the refusal may answer the provider's own write (answer.own) and the
// project, read again, holds what the write sent: the project and its ETag. Otherwise it diagnoses the refusal and the project is nil.
func (r *projectResource) tookEffect(ctx context.Context, a answer, key string, want projectModel, diags *diag.Diagnostics) (*gen.Project, string) {
	if a.own() {
		var unread diag.Diagnostics // a read that fails leaves the 412
		if p, etag, found := r.read(ctx, key, &unread); found {
			now := projectState(p)
			if now.DisplayName.Equal(want.DisplayName) && (!known(want.Description) || now.Description.Equal(want.Description)) &&
				now.Visibility.Equal(want.Visibility) && !writesMarker(want.Managed, now.Managed) {
				return &p, etag
			}
		}
	}
	diagnose(diags, a, projectFields())
	return nil, ""
}

// Delete deletes the project; the server refuses one that holds repositories, service accounts or CI mappings
// (409 project_not_empty), and the diagnostic says so. A project already gone is no error.
func (r *projectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key := state.Key.ValueString()
	res, err := r.api.ops.DeleteProjectWithResponse(ctx, key, &gen.DeleteProjectParams{})
	if err != nil {
		resp.Diagnostics.AddError("The project "+key+" was not deleted", err.Error())
		return
	}
	if res.StatusCode() != http.StatusNoContent && res.StatusCode() != http.StatusNotFound {
		diagnose(&resp.Diagnostics, answerOf("delete the project "+key, res.HTTPResponse, res.Body), nil)
	}
}

// ImportState takes the key, the project's import ID (R-TFP-004).
func (r *projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("key"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func projectState(p gen.Project) projectModel {
	return projectModel{
		ID: types.StringValue(p.Key), Key: types.StringValue(p.Key), DisplayName: types.StringValue(p.DisplayName),
		Description: types.StringValue(p.Description), Visibility: types.StringValue(string(p.Visibility)),
		Managed: types.BoolValue(p.ManagedBy != nil),
	}
}

// known reports whether a planned value is set: neither null nor unknown.
func known(v types.String) bool { return !v.IsNull() && !v.IsUnknown() }

func ptr[T any](v T) *T { return &v }
