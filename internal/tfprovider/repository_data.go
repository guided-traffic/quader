package tfprovider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// The data sources quader_repository and quader_repository_defaults (R-TFP-010), with the members of the same table as the
// resource (repository_fields.gen.go), every one computed.

// setWhole writes the attribute values as the data source's whole state.
func setWhole(ctx context.Context, s schema.Schema, resp *datasource.ReadResponse, vals map[string]attr.Value) {
	t, _ := s.Type().(types.ObjectType)
	o, d := types.ObjectValue(t.AttrTypes, vals)
	resp.Diagnostics.Append(d...)
	if !d.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, o)...)
	}
}

// repositoryDataSource is the data source quader_repository: a repository by its project and key.
type repositoryDataSource struct {
	api    *api
	fields []field
}

func newRepositoryDataSource() datasource.DataSource {
	return &repositoryDataSource{fields: repositoryFields()}
}

func (d *repositoryDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository"
}

func (d *repositoryDataSource) schema() schema.Schema {
	attrs := dataAttributes(d.fields)
	attrs[attrID] = schema.StringAttribute{Computed: true, Description: "<project>/<key>."}
	attrs[attrProject] = schema.StringAttribute{Required: true, Description: "The project's key.", Validators: projectKeyValidators()}
	attrs[attrKey] = schema.StringAttribute{Required: true, Description: "The repository's key.", Validators: repositoryKeyValidators()}
	attrs[attrClass] = schema.StringAttribute{Computed: true, Description: "local, remote or virtual."}
	attrs[attrFormat] = schema.StringAttribute{Computed: true, Description: "The format."}
	return schema.Schema{Description: "Reads a repository's configuration by its project and key; secrets show only whether one is stored.", Attributes: attrs}
}

func (d *repositoryDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.schema()
}

func (d *repositoryDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.api = configured(req.ProviderData, &resp.Diagnostics)
}

func (d *repositoryDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var project, key types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(attrProject), &project)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(attrKey), &key)...)
	if resp.Diagnostics.HasError() {
		return
	}
	doc, _, status, _ := readRepository(ctx, d.api, project.ValueString(), key.ValueString(), &resp.Diagnostics)
	if doc == nil {
		if status == http.StatusNotFound {
			resp.Diagnostics.AddError("No repository "+identity(project.ValueString(), key.ValueString()),
				"Quader has no such repository, or the token may not see it.")
		}
		return
	}
	vals := valuesOf(d.fields, doc, nil, "")
	vals[attrID] = types.StringValue(identity(project.ValueString(), key.ValueString()))
	vals[attrProject], vals[attrKey] = project, key
	class, _ := doc["class"].(string)
	format, _ := doc["format"].(string)
	vals[attrClass], vals[attrFormat] = types.StringValue(class), types.StringValue(format)
	setWhole(ctx, d.schema(), resp, vals)
}

// repositoryDefaultsDataSource is the data source quader_repository_defaults: what a create of only key, class and format would
// store in the project, a free key and the installation's registry presets (R-REPO-063, R-REPO-076).
type repositoryDefaultsDataSource struct {
	api    *api
	fields []field
}

func newRepositoryDefaultsDataSource() datasource.DataSource {
	return &repositoryDefaultsDataSource{fields: repositoryFields()}
}

func (d *repositoryDefaultsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository_defaults"
}

// The attributes of a registry preset (RegistryPresetChoice).
const (
	attrRepository      = "repository"
	attrSuggestedKey    = "suggested_key"
	attrRegistryPresets = "registry_presets"
	attrDisplayName     = "display_name"
	attrURL             = "url"
	attrExtraHosts      = "extra_hosts"
	attrPattern         = "pattern"
	attrSendCredentials = "send_credentials"
)

func presetHostType() types.ObjectType {
	return types.ObjectType{AttrTypes: map[string]attr.Type{attrPattern: types.StringType, attrSendCredentials: types.BoolType}}
}

func presetType() types.ObjectType {
	return types.ObjectType{AttrTypes: map[string]attr.Type{
		attrDisplayName: types.StringType, attrURL: types.StringType, attrExtraHosts: types.ListType{ElemType: presetHostType()},
	}}
}

func (d *repositoryDefaultsDataSource) schema() schema.Schema {
	return schema.Schema{
		Description: "The defaults of a new repository of a format and class in a project (R-REPO-063): a free key, the document a " +
			"create of only key, class and format would store (for a remote the format's default upstream), and the installation's " +
			"registry presets of the format (R-REPO-076).",
		Attributes: map[string]schema.Attribute{
			attrID:      schema.StringAttribute{Computed: true, Description: "<project>/<format>/<class>."},
			attrProject: schema.StringAttribute{Required: true, Description: "The project's key.", Validators: projectKeyValidators()},
			attrFormat:  schema.StringAttribute{Required: true, Description: "The format, a name of GET /api/v1/formats."},
			attrClass: schema.StringAttribute{
				Required: true, Description: "local, remote or virtual.",
				Validators: []validator.String{stringvalidator.OneOf(repositoryClasses()...)},
			},
			attrSuggestedKey: schema.StringAttribute{
				Computed:    true,
				Description: "<format>-<class>, or the first of <format>-<class>-2 to -9 the project does not hold; null when all are taken.",
			},
			attrRepository: schema.SingleNestedAttribute{
				Computed: true, Attributes: dataAttributes(d.fields),
				Description: "The members a create of only key, class and format would store; the format's own block is null, its " +
					"defaults are those of the format's settings schema.",
			},
			attrRegistryPresets: schema.ListNestedAttribute{
				Computed:    true,
				Description: "For a remote, the installation's registry presets of the format in the administrator's order; empty otherwise.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					attrDisplayName: schema.StringAttribute{Computed: true, Description: "The label of its button."},
					attrURL:         schema.StringAttribute{Computed: true, Description: "The upstream URL."},
					attrExtraHosts: schema.ListNestedAttribute{
						Computed: true, Description: "The further hosts a repository of it needs.",
						NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
							attrPattern:         schema.StringAttribute{Computed: true, Description: "A host name pattern."},
							attrSendCredentials: schema.BoolAttribute{Computed: true, Description: "Whether the host receives the credentials."},
						}},
					},
				}},
			},
		},
	}
}

func (d *repositoryDefaultsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = d.schema()
}

func (d *repositoryDefaultsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.api = configured(req.ProviderData, &resp.Diagnostics)
}

func (d *repositoryDefaultsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var project, format, class types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(attrProject), &project)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(attrFormat), &format)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(attrClass), &class)...)
	if resp.Diagnostics.HasError() {
		return
	}
	op := "read the defaults of a " + format.ValueString() + " " + class.ValueString() + " repository in " + project.ValueString()
	res, err := d.api.ops.GetRepositoryDefaultsWithResponse(ctx, project.ValueString(),
		&gen.GetRepositoryDefaultsParams{Format: format.ValueString(), Class: gen.GetRepositoryDefaultsParamsClass(class.ValueString())})
	if err != nil {
		resp.Diagnostics.AddError("Quader did not "+op, err.Error())
		return
	}
	if res.StatusCode() != http.StatusOK {
		diagnose(&resp.Diagnostics, answerOf(op, res.HTTPResponse, res.Body), ownFields())
		return
	}
	var body struct {
		Repository map[string]any `json:"repository"`
	}
	if b, err := decodeInto(res.Body, &body); err != nil || !b {
		resp.Diagnostics.AddError("Quader did not "+op, "The answer is no defaults document.")
		return
	}
	presets, diags := presetValues(res.JSON200)
	resp.Diagnostics.Append(diags...)
	key := types.StringNull()
	if res.JSON200.SuggestedKey != nil {
		key = types.StringValue(*res.JSON200.SuggestedKey)
	}
	repo := types.ObjectValueMust(objectType(d.fields).AttrTypes, valuesOf(d.fields, body.Repository, nil, ""))
	setWhole(ctx, d.schema(), resp, map[string]attr.Value{
		attrID: types.StringValue(project.ValueString() + "/" + format.ValueString() + "/" + class.ValueString()), attrProject: project,
		attrFormat: format, attrClass: class, attrSuggestedKey: key, attrRepository: repo, attrRegistryPresets: presets,
	})
}

// presetValues are the registry presets of the answer.
func presetValues(d *gen.RepositoryDefaults) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	items := make([]attr.Value, 0, len(d.RegistryPresets))
	for _, p := range d.RegistryPresets {
		hosts := make([]attr.Value, 0, len(p.ExtraHosts))
		for _, h := range p.ExtraHosts {
			o, dd := types.ObjectValue(presetHostType().AttrTypes, map[string]attr.Value{
				attrPattern: types.StringValue(h.Pattern), attrSendCredentials: types.BoolValue(h.SendCredentials),
			})
			diags.Append(dd...)
			hosts = append(hosts, o)
		}
		hl, dd := types.ListValue(presetHostType(), hosts)
		diags.Append(dd...)
		o, dd := types.ObjectValue(presetType().AttrTypes, map[string]attr.Value{
			attrDisplayName: types.StringValue(p.DisplayName), attrURL: types.StringValue(p.Url), attrExtraHosts: hl,
		})
		diags.Append(dd...)
		items = append(items, o)
	}
	l, dd := types.ListValue(presetType(), items)
	diags.Append(dd...)
	return l, diags
}
