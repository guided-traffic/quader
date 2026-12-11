package tfprovider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// formatDataSource is the data source quader_format (R-TFP-010, Q-TFP-41): a format of the catalog (GET /api/v1/formats) with the
// base URL of the endpoint the provider calls, which together give a repository's client address as the screens show it. The
// operation is open to every caller, a CI token of a choice narrowed to projects included (Q-AUTHZ-450).
type formatDataSource struct{ api *api }

func newFormatDataSource() datasource.DataSource { return &formatDataSource{} }

type formatDataModel struct {
	ID               types.String   `tfsdk:"id"`
	Name             types.String   `tfsdk:"name"`
	BaseURL          types.String   `tfsdk:"base_url"`
	ProtocolBasePath types.String   `tfsdk:"protocol_base_path"`
	PatternSubject   types.String   `tfsdk:"pattern_subject"`
	Classes          []types.String `tfsdk:"classes"`
}

func (d *formatDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_format"
}

func (d *formatDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A package format of the installation: the classes it accepts and the client address of its repositories, the " +
			"base URL plus the protocol base path with {project} and {key} replaced.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "The format's name."},
			"name": schema.StringAttribute{Required: true, Description: "The format, a name of GET /api/v1/formats (npm, oci, …)."},
			"base_url": schema.StringAttribute{
				Computed: true, Description: "The base URL of the endpoint the provider calls, without a trailing slash; null when the installation configures none.",
			},
			"protocol_base_path": schema.StringAttribute{
				Computed: true, Description: "The client address template: /api/<format>/{project}/{key}/, or /v2/{project}/{key}/ for OCI.",
			},
			"pattern_subject": schema.StringAttribute{
				Computed: true, Description: "What a grant's patterns match: name (packages) or path (paths).",
			},
			"classes": schema.ListAttribute{
				Computed: true, ElementType: types.StringType, Description: "The classes the format accepts: local, remote, virtual.",
			},
		},
	}
}

func (d *formatDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.api = configured(req.ProviderData, &resp.Diagnostics)
}

func (d *formatDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m formatDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := m.Name.ValueString()
	res, err := d.api.ops.ListFormatsWithResponse(ctx)
	if err != nil {
		resp.Diagnostics.AddError("The formats were not read", err.Error())
		return
	}
	if res.JSON200 == nil {
		diagnose(&resp.Diagnostics, answerOf("read the formats", res.HTTPResponse, res.Body), nil)
		return
	}
	for _, f := range res.JSON200.Formats {
		if f.Name != name {
			continue
		}
		m.ID, m.BaseURL, m.ProtocolBasePath = types.StringValue(name), types.StringPointerValue(res.JSON200.BaseUrl), types.StringValue(f.ProtocolBasePath)
		m.PatternSubject = types.StringValue(string(f.PatternSubject))
		m.Classes = make([]types.String, 0, len(f.Classes))
		for _, c := range f.Classes {
			m.Classes = append(m.Classes, types.StringValue(string(c)))
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
		return
	}
	resp.Diagnostics.AddError("No format "+name, "The installation has no format of this name: GET /api/v1/formats lists those it has.")
}
