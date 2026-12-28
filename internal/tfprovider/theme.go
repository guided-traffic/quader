package tfprovider

import (
	"context"
	"net/http"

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

// defaultThemeID is the import ID of quader_default_theme: the installation has one theme.
const defaultThemeID = "default_theme"

// themes are the values of api/openapi.yaml Theme (R-UI-293).
func themes() []string { return []string{string(gen.Cold), string(gen.Warm)} }

// defaultThemeResource is quader_default_theme (api-and-ui.md R-UI-294): the installation's theme, PUT /api/v1/system/theme.
type defaultThemeResource struct{ api *api }

func newDefaultThemeResource() resource.Resource { return &defaultThemeResource{} }

type defaultThemeModel struct {
	ID      types.String `tfsdk:"id"`
	Theme   types.String `tfsdk:"theme"`
	Managed types.Bool   `tfsdk:"managed_by_pipeline"`
}

func (r *defaultThemeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_default_theme"
}

func (r *defaultThemeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "The installation's theme: the colours of every page whose reader chose no theme of their own, and of the " +
			"pages without a signed-in reader. One per installation. A theme the Helm values declare (config.ui.default_theme) " +
			"cannot be set here. Destroying the resource leaves the theme as it is.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true, Description: "The import ID: " + defaultThemeID + ".",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"theme": schema.StringAttribute{
				Required: true, Description: "cold or warm.",
				Validators: []validator.String{stringvalidator.OneOf(themes()...)},
			},
			attrManagedByPipeline: managedByPipelineAttribute(),
		},
	}
}

func (r *defaultThemeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.api = configured(req.ProviderData, &resp.Diagnostics)
}

// ModifyPlan plans the marker of a provisioning pipeline on a theme that has none (R-TFP-013).
func (r *defaultThemeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	planMarker(ctx, req, resp)
}

func (r *defaultThemeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, req.Plan.Get, resp.Private, &resp.State, &resp.Diagnostics)
}

func (r *defaultThemeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, req.Plan.Get, resp.Private, &resp.State, &resp.Diagnostics)
}

// write sets the planned theme and keeps what the server answered; the same theme again writes the marker alone (R-TFP-013).
func (r *defaultThemeResource) write(
	ctx context.Context, plan func(context.Context, any) diag.Diagnostics, private privateSetter, state stateSetter, diags *diag.Diagnostics,
) {
	var m defaultThemeModel
	diags.Append(plan(ctx, &m)...)
	if diags.HasError() {
		return
	}
	t, ok := r.api.putTheme(ctx, m.Theme.ValueString(), diags)
	if !ok {
		return
	}
	setMarks(ctx, private, t.marks, diags)
	m.ID, m.Theme, m.Managed = types.StringValue(defaultThemeID), types.StringValue(t.theme), markedAfter(m.Managed, t.marked)
	diags.Append(state.Set(ctx, m)...)
}

// Read reads the installation's theme, which always exists: a refresh after a change in the screen shows it as drift.
func (r *defaultThemeResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	t, ok := r.api.theme(ctx, &resp.Diagnostics)
	if !ok {
		return
	}
	setMarks(ctx, resp.Private, t.marks, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, defaultThemeModel{
		ID: types.StringValue(defaultThemeID), Theme: types.StringValue(t.theme), Managed: types.BoolValue(t.marked),
	})...)
}

// Delete forgets the resource: the installation keeps its theme, which has no absence to return to (R-UI-294).
func (r *defaultThemeResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

// ImportState takes the one ID; the read fills the theme.
func (r *defaultThemeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != defaultThemeID {
		resp.Diagnostics.AddError("Not the default theme's import ID", "The installation has one theme; its import ID is "+defaultThemeID+".")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), defaultThemeID)...)
}

// installationTheme is what a read or a write of the theme answered: the theme, whether it carries a marker, and whether the token's
// writes mark it.
type installationTheme struct {
	theme         string
	marked, marks bool
}

func themeOf(t gen.ThemeSetting, res *http.Response) installationTheme {
	return installationTheme{theme: string(t.Theme), marked: t.ManagedBy != nil, marks: marks(res)}
}

// theme reads GET /api/v1/system/theme.
func (a *api) theme(ctx context.Context, diags *diag.Diagnostics) (installationTheme, bool) {
	res, err := a.ops.GetSystemThemeWithResponse(ctx)
	if err != nil {
		diags.AddError("The installation's theme was not read", err.Error())
		return installationTheme{}, false
	}
	if res.JSON200 == nil {
		diagnose(diags, answerOf("read the installation's theme", res.HTTPResponse, res.Body), nil)
		return installationTheme{}, false
	}
	return themeOf(*res.JSON200, res.HTTPResponse), true
}

// putTheme sets the installation's theme: PUT /api/v1/system/theme needs no If-Match, the last write wins and a repeat changes
// nothing (R-API-012). A theme the Helm values declare answers 409 managed_by_config, which names the values.
func (a *api) putTheme(ctx context.Context, theme string, diags *diag.Diagnostics) (installationTheme, bool) {
	res, err := a.ops.PutSystemThemeWithResponse(ctx, gen.ThemeSettingInput{Theme: gen.Theme(theme)})
	if err != nil {
		diags.AddError("The installation's theme was not set", err.Error())
		return installationTheme{}, false
	}
	if res.StatusCode() != http.StatusOK || res.JSON200 == nil {
		diagnose(diags, answerOf("set the installation's theme to "+theme, res.HTTPResponse, res.Body), attrs{"/theme": path.Root("theme")})
		return installationTheme{}, false
	}
	return themeOf(*res.JSON200, res.HTTPResponse), true
}
