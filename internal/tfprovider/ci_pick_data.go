package tfprovider

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// ciPickDataSource is the data source quader_ci_pick (R-TFP-010, Q-TFP-41): a repository picked at the CI system, with its branch
// and environment, turned into a mapping's condition by the server's own rule (conditions:from-pick, R-CI-038), so the code names
// the pipeline and no configuration holds a copy of the CI systems' claims. With a project the project's route answers, which also
// says whether the issuer is available to projects; without one the system tier's. It stores nothing.
type ciPickDataSource struct{ api *api }

func newCIPickDataSource() datasource.DataSource { return &ciPickDataSource{} }

// pickTextMax is the bound of a pick's texts, the bound of a label (CiPick).
const pickTextMax = 256

type ciPickDataModel struct {
	ID             types.String `tfsdk:"id"`
	Project        types.String `tfsdk:"project"`
	Issuer         types.String `tfsdk:"issuer"`
	RepositoryID   types.String `tfsdk:"repository_id"`
	RepositoryPath types.String `tfsdk:"repository_path"`
	Branch         types.String `tfsdk:"branch"`
	Environment    types.String `tfsdk:"environment"`
	Write          types.Bool   `tfsdk:"write"`
	Match          types.String `tfsdk:"match"`
	Labels         types.Map    `tfsdk:"labels"`
}

func (d *ciPickDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ci_pick"
}

func (d *ciPickDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	text := func(desc string, required bool) schema.StringAttribute {
		return schema.StringAttribute{
			Required: required, Optional: !required, Description: desc,
			Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, pickTextMax)},
		}
	}
	resp.Schema = schema.Schema{
		Description: "The condition of a CI mapping for a repository picked at the CI system, by the server's rule of a pick: the " +
			"repository's immutable ID, the branch in the CI system's ref form, the protection claim for a write, the environment.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, Description: "<issuer>/<repository_id>."},
			"project": schema.StringAttribute{
				Optional: true, Validators: projectKeyValidators(),
				Description: "The project whose mapping the condition is for: the issuer must be available to projects. Unset: the system tier.",
			},
			"issuer": schema.StringAttribute{
				Required: true, Description: "The CI issuer's name.", Validators: []validator.String{nameValidators()[0]},
			},
			"repository_id":   text("The repository's immutable ID, as the job's ID token carries it (GitLab's project ID).", true),
			"repository_path": text("The repository's path, the label the screens show for its ID.", true),
			"branch":          text("The branch the condition pins.", false),
			"environment":     text("The environment the condition pins, where the CI system names one.", false),
			"write": schema.BoolAttribute{
				Optional:    true,
				Description: "The mapping's grants write: the condition pins the protection claim where the CI system confirms protection.",
			},
			"match": schema.StringAttribute{
				Computed: true, Description: "The condition as JSON in the server's form, for a mapping's match.",
			},
			"labels": schema.MapAttribute{
				Computed: true, ElementType: types.StringType, Description: "The display texts of the IDs the condition compares.",
			},
		},
	}
}

func (d *ciPickDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.api = configured(req.ProviderData, &resp.Diagnostics)
}

func (d *ciPickDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m ciPickDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := pickOf(m)
	issuer, op := m.Issuer.ValueString(), "turn the pick of "+m.RepositoryPath.ValueString()+" into a condition of "+m.Issuer.ValueString()
	var raw []byte
	var err error
	if known(m.Project) {
		var res *gen.ProjectCiConditionFromPickResponse
		if res, err = d.api.ops.ProjectCiConditionFromPickWithResponse(ctx, m.Project.ValueString(), issuer, body); err == nil {
			raw = res.Body
			if res.JSON200 == nil {
				diagnose(&resp.Diagnostics, answerOf(op, res.HTTPResponse, res.Body), pickFields())
				return
			}
		}
	} else {
		var res *gen.CiConditionFromPickResponse
		if res, err = d.api.ops.CiConditionFromPickWithResponse(ctx, issuer, body); err == nil {
			raw = res.Body
			if res.JSON200 == nil {
				diagnose(&resp.Diagnostics, answerOf(op, res.HTTPResponse, res.Body), pickFields())
				return
			}
		}
	}
	if err != nil {
		resp.Diagnostics.AddError("Quader did not "+op, err.Error())
		return
	}
	match, labels, ok := pickAnswer(raw)
	if !ok {
		resp.Diagnostics.AddError("Quader did not "+op, "The answer is no condition.")
		return
	}
	lv, diags := types.MapValueFrom(ctx, types.StringType, labels)
	resp.Diagnostics.Append(diags...)
	m.ID, m.Match, m.Labels = types.StringValue(issuer+"/"+m.RepositoryID.ValueString()), types.StringValue(match), lv
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

// pickOf is the request's body: the repository, and the branch, the environment and write where the configuration names them.
func pickOf(m ciPickDataModel) gen.CiPick {
	var p gen.CiPick
	p.Repository = &struct {
		Id   string `json:"id"`
		Path string `json:"path"`
	}{Id: m.RepositoryID.ValueString(), Path: m.RepositoryPath.ValueString()}
	if known(m.Branch) {
		p.Branch = ptr(m.Branch.ValueString())
	}
	if known(m.Environment) {
		p.Environment = ptr(m.Environment.ValueString())
	}
	if !m.Write.IsNull() && !m.Write.IsUnknown() {
		p.Write = ptr(m.Write.ValueBool())
	}
	return p
}

// pickAnswer reads the condition as the server wrote it (its own form, which a mapping's match compares in, Q-TFP-26) and the
// labels; false for an answer that is no condition.
func pickAnswer(raw []byte) (string, map[string]string, bool) {
	var a struct {
		Match  json.RawMessage   `json:"match"`
		Labels map[string]string `json:"labels"`
	}
	if err := json.Unmarshal(raw, &a); err != nil || len(a.Match) == 0 {
		return "", nil, false
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, a.Match); err != nil {
		return "", nil, false
	}
	if a.Labels == nil {
		a.Labels = map[string]string{}
	}
	return compact.String(), a.Labels, true
}

// pickFields maps a problem's pointers into a pick to the attributes.
func pickFields() attrs {
	return attrs{
		"/repository/id": path.Root("repository_id"), "/repository/path": path.Root("repository_path"),
		"/branch": path.Root("branch"), "/environment": path.Root("environment"),
	}
}
