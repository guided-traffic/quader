package tfprovider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// projectDataSource is the data source quader_project: a project by its key (R-TFP-010).
type projectDataSource struct{ api *api }

func newProjectDataSource() datasource.DataSource { return &projectDataSource{} }

type projectDataModel struct {
	ID          types.String   `tfsdk:"id"`
	Key         types.String   `tfsdk:"key"`
	DisplayName types.String   `tfsdk:"display_name"`
	Description types.String   `tfsdk:"description"`
	Visibility  types.String   `tfsdk:"visibility"`
	Owners      []types.String `tfsdk:"owners"`
}

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads a project by its key.",
		Attributes: map[string]schema.Attribute{
			"id":           schema.StringAttribute{Computed: true, Description: "The project's key."},
			"key":          schema.StringAttribute{Required: true, Description: "The project's key.", Validators: projectKeyValidators()},
			"display_name": schema.StringAttribute{Computed: true, Description: "The name the screens show."},
			"description":  schema.StringAttribute{Computed: true, Description: "What the project is for."},
			"visibility":   schema.StringAttribute{Computed: true, Description: "private, internal or public."},
			"owners": schema.ListAttribute{
				Computed: true, ElementType: types.StringType,
				Description: "The members with the role Owner, user:<name> and group:<name>. Empty as well where the token is not told them: an external user's or a public CI's that has no part in the project.",
			},
		},
	}
}

func (d *projectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.api = configured(req.ProviderData, &resp.Diagnostics)
}

func (d *projectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m projectDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	key := m.Key.ValueString()
	res, err := d.api.ops.GetProjectWithResponse(ctx, key)
	if err != nil {
		resp.Diagnostics.AddError("The project "+key+" was not read", err.Error())
		return
	}
	if res.JSON200 == nil {
		diagnose(&resp.Diagnostics, answerOf("read the project "+key, res.HTTPResponse, res.Body), nil)
		return
	}
	p := res.JSON200
	m.ID, m.DisplayName = types.StringValue(p.Key), types.StringValue(p.DisplayName)
	m.Description, m.Visibility = types.StringValue(p.Description), types.StringValue(string(p.Visibility))
	m.Owners = ownerValues(p.Owners)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

// ownerValues is the list of a project's Owners; the API answers null to a caller who is not told them (Q-AUTHZ-470), which reads as
// an empty list.
func ownerValues(owners *[]string) []types.String {
	if owners == nil {
		return []types.String{}
	}
	out := make([]types.String, 0, len(*owners))
	for _, o := range *owners {
		out = append(out, types.StringValue(o))
	}
	return out
}
