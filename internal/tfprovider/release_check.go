package tfprovider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// releaseCheckID is the import ID of quader_release_check: the installation has one check for newer versions.
const releaseCheckID = "release_check"

// releaseCheckResource is quader_release_check (operations-and-observability.md R-OPS-1080, Q-TFP-30630): the switch of the daily look for
// a newer version, PUT /api/v1/system/release-check. What the check found is no attribute: it changes without anybody's plan.
type releaseCheckResource struct{ api *api }

func newReleaseCheckResource() resource.Resource { return &releaseCheckResource{} }

type releaseCheckModel struct {
	ID      types.String `tfsdk:"id"`
	Enabled types.Bool   `tfsdk:"enabled"`
}

func releaseCheckState(enabled bool) releaseCheckModel {
	return releaseCheckModel{ID: types.StringValue(releaseCheckID), Enabled: types.BoolValue(enabled)}
}

func (r *releaseCheckResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_release_check"
}

func (r *releaseCheckResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Whether Quader looks once a day for a newer version of itself in its public chart repository and shows it on the " +
			"dashboard. It installs nothing. One per installation, on until changed. A switch the Helm values declare " +
			"(config.system.release_check) cannot be set here. Destroying the resource leaves the switch as it is.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true, Description: "The import ID: " + releaseCheckID + ".",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"enabled": schema.BoolAttribute{
				Required: true, Description: "true looks once a day, the first time as soon as it is turned on; false fetches nothing.",
			},
		},
	}
}

func (r *releaseCheckResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.api = configured(req.ProviderData, &resp.Diagnostics)
}

func (r *releaseCheckResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, req.Plan.Get, &resp.State, &resp.Diagnostics)
}

func (r *releaseCheckResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, req.Plan.Get, &resp.State, &resp.Diagnostics)
}

// write sets the planned switch and keeps what the server answered.
func (r *releaseCheckResource) write(ctx context.Context, plan func(context.Context, any) diag.Diagnostics, state stateSetter, diags *diag.Diagnostics) {
	var m releaseCheckModel
	diags.Append(plan(ctx, &m)...)
	if diags.HasError() {
		return
	}
	if enabled, ok := r.api.putReleaseCheck(ctx, m.Enabled.ValueBool(), diags); ok {
		diags.Append(state.Set(ctx, releaseCheckState(enabled))...)
	}
}

// Read reads the switch, which always exists: a refresh after a change in the screen shows it as drift.
func (r *releaseCheckResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	if enabled, ok := r.api.releaseCheck(ctx, &resp.Diagnostics); ok {
		resp.Diagnostics.Append(resp.State.Set(ctx, releaseCheckState(enabled))...)
	}
}

// Delete forgets the resource: the installation keeps its switch, which has no absence to return to.
func (r *releaseCheckResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

// ImportState takes the one ID; the read fills the switch.
func (r *releaseCheckResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != releaseCheckID {
		resp.Diagnostics.AddError("Not the import ID of the check for newer versions",
			"The installation has one check for newer versions; its import ID is "+releaseCheckID+".")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), releaseCheckID)...)
}

// releaseCheck reads GET /api/v1/system/release-check: whether the check is on.
func (a *api) releaseCheck(ctx context.Context, diags *diag.Diagnostics) (enabled, ok bool) {
	res, err := a.ops.GetReleaseCheckWithResponse(ctx)
	if err != nil {
		diags.AddError("The check for newer versions was not read", err.Error())
		return false, false
	}
	if res.JSON200 == nil {
		diagnose(diags, answerOf("read the check for newer versions", res.HTTPResponse, res.Body), nil)
		return false, false
	}
	return res.JSON200.Enabled, true
}

// putReleaseCheck turns the check on or off: PUT /api/v1/system/release-check needs no If-Match, the last write wins and a repeat changes
// nothing (R-API-012). A switch the Helm values declare answers 409 managed_by_config, an error at the argument enabled.
func (a *api) putReleaseCheck(ctx context.Context, on bool, diags *diag.Diagnostics) (enabled, ok bool) {
	res, err := a.ops.PutReleaseCheckWithResponse(ctx, gen.ReleaseCheckInput{Enabled: on})
	if err != nil {
		diags.AddError("The check for newer versions was not set", err.Error())
		return false, false
	}
	if res.StatusCode() != http.StatusOK || res.JSON200 == nil {
		op := "turn the check for newer versions off"
		if on {
			op = "turn the check for newer versions on"
		}
		at := path.Root("enabled")
		diagnose(diags, answerOf(op, res.HTTPResponse, res.Body), attrs{wholeValue: at, "/enabled": at})
		return false, false
	}
	return res.JSON200.Enabled, true
}
