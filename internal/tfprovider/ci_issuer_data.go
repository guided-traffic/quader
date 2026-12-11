package tfprovider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ciIssuerDataSource is the data source quader_ci_issuer: a CI issuer by its name, what a mapping of it needs (R-TFP-010). An
// issuer is no resource of the first cut: the Helm values usually declare it, and a CI token never writes one (Q-AUTHZ-446).
type ciIssuerDataSource struct{ api *api }

func newCIIssuerDataSource() datasource.DataSource { return &ciIssuerDataSource{} }

type ciIssuerDataModel struct {
	ID                  types.String   `tfsdk:"id"`
	Name                types.String   `tfsdk:"name"`
	Kind                types.String   `tfsdk:"kind"`
	Recipe              types.String   `tfsdk:"recipe"`
	Issuer              types.String   `tfsdk:"issuer"`
	Description         types.String   `tfsdk:"description"`
	Enabled             types.Bool     `tfsdk:"enabled"`
	PublicIssuer        types.Bool     `tfsdk:"public_issuer"`
	AvailableToProjects types.Bool     `tfsdk:"available_to_projects"`
	AllowedAudiences    []types.String `tfsdk:"allowed_audiences"`
	PinClaims           []types.String `tfsdk:"pin_claims"`
	MaxTTLSeconds       types.Int64    `tfsdk:"max_ttl_seconds"`
	Source              types.String   `tfsdk:"source"`
}

func (d *ciIssuerDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ci_issuer"
}

func (d *ciIssuerDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	strs := func(desc string) schema.ListAttribute {
		return schema.ListAttribute{Computed: true, ElementType: types.StringType, Description: desc}
	}
	resp.Schema = schema.Schema{
		Description: "Reads a CI issuer by its name: its profile, its audiences and whether it is public.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, Description: "The issuer's name."},
			"name": schema.StringAttribute{Required: true, Description: "The issuer's name.", Validators: []validator.String{nameValidators()[0]}},
			"kind": schema.StringAttribute{Computed: true, Description: "gitlab, github, bitbucket or generic: the profile of its tokens."},
			"recipe": schema.StringAttribute{
				Computed: true, Description: "The recipe a generic issuer was made from, null for a named kind.",
			},
			"issuer":                schema.StringAttribute{Computed: true, Description: "The iss its tokens carry, compared exactly."},
			"description":           schema.StringAttribute{Computed: true, Description: "What the issuer is."},
			"enabled":               schema.BoolAttribute{Computed: true, Description: "Whether its tokens are exchanged."},
			"public_issuer":         schema.BoolAttribute{Computed: true, Description: "Whether anyone can run jobs on the CI system: a mapping then pins a pin claim."},
			"available_to_projects": schema.BoolAttribute{Computed: true, Description: "Whether a project's mapping may name it."},
			"allowed_audiences":     strs("The audiences a job's ID token may carry; the first is the one a pipeline asks for."),
			"pin_claims":            strs("The claims whose equals or in leaf pins a mapping of a public issuer."),
			"max_ttl_seconds":       schema.Int64Attribute{Computed: true, Description: "The bound of a token's lifetime, null for the installation's."},
			"source":                schema.StringAttribute{Computed: true, Description: "api, or configuration: declared in the Helm values and read-only."},
		},
	}
}

func (d *ciIssuerDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.api = configured(req.ProviderData, &resp.Diagnostics)
}

func (d *ciIssuerDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m ciIssuerDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := m.Name.ValueString()
	res, err := d.api.ops.GetCiIssuerWithResponse(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError("The CI issuer "+name+" was not read", err.Error())
		return
	}
	if res.JSON200 == nil {
		diagnose(&resp.Diagnostics, answerOf("read the CI issuer "+name, res.HTTPResponse, res.Body), nil)
		return
	}
	is := res.JSON200
	m.ID, m.Kind, m.Recipe, m.Issuer = types.StringValue(is.Name), types.StringValue(string(is.Kind)), types.StringPointerValue(is.Recipe), types.StringValue(is.Issuer)
	m.Description, m.Enabled = types.StringValue(is.Description), types.BoolValue(is.Enabled)
	m.PublicIssuer, m.AvailableToProjects = types.BoolValue(is.PublicIssuer), types.BoolValue(is.AvailableToProjects)
	m.MaxTTLSeconds, m.Source = types.Int64PointerValue(is.MaxTtlSeconds), types.StringValue(string(is.Source))
	m.AllowedAudiences, m.PinClaims = stringValues(is.AllowedAudiences), stringValues(is.PinClaims)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func stringValues(vs []string) []types.String {
	out := make([]types.String, 0, len(vs))
	for _, v := range vs {
		out = append(out, types.StringValue(v))
	}
	return out
}
