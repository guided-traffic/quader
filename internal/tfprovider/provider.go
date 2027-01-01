// Package tfprovider is Quader's Terraform provider `quader` (docs/spec/terraform-provider.md): the provider block, the client
// wrapper every request passes (api.go), the rules every resource shares (rules.go, diag.go) and the resources and data sources.
// It talks to the management API only, through the client generated from api/openapi.yaml (internal/tfprovider/gen), and
// links no package of the server (R-TFP-001, held by internal/archtest).
package tfprovider

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The defaults of the provider block (R-TFP-001).
const (
	defaultRequestTimeout = 60 * time.Second
	defaultRetries        = 4
	// versionTimeout bounds the read of the server's version at configure: a server that does not answer is met again by
	// the first resource, which names the error; the warning is not worth a long wait.
	versionTimeout = 10 * time.Second
)

// quaderProvider is the provider `quader`. version is the provider's own, Quader's release (Q-TFP-3); getenv reads the
// environment (os.Getenv, a map in the tests).
type quaderProvider struct {
	version string
	getenv  func(string) string
}

// New returns the constructor of the provider of the version, for providerserver.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &quaderProvider{version: version, getenv: os.Getenv} }
}

type providerModel struct {
	Endpoint       types.String `tfsdk:"endpoint"`
	Token          types.String `tfsdk:"token"`
	CAFile         types.String `tfsdk:"ca_file"`
	RequestTimeout types.String `tfsdk:"request_timeout"`
	Retries        types.Int64  `tfsdk:"retries"`
}

func (p *quaderProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "quader"
	resp.Version = p.version
}

func (p *quaderProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Keeps a Quader installation's configuration in code and applies it through the management API.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional:    true,
				Description: "The installation's base URL, for example https://quader.example.com. Default: QUADER_ENDPOINT.",
			},
			"token": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "A Quader token: a personal or technical token with admin, or the CI token of a provisioning pipeline. " +
					"Default: QUADER_TOKEN, then TF_TOKEN_<host> of the endpoint, the variable terraform init reads too.",
			},
			"ca_file": schema.StringAttribute{
				Optional:    true,
				Description: "A PEM bundle trusted besides the system's roots.",
			},
			"request_timeout": schema.StringAttribute{
				Optional:    true,
				Description: "The bound of one request, a duration such as 60s. Default: 60s.",
				Validators:  []validator.String{durationValidator{}},
			},
			"retries": schema.Int64Attribute{
				Optional:    true,
				Description: "How often one request is repeated after a network error or a 429 or 503 answer. Default: 4.",
				Validators:  []validator.Int64{int64validator.Between(0, 20)},
			},
		},
	}
}

// Configure builds the client of the run from the provider block and the environment, and warns once when the server's
// version is not the provider's (R-TFP-002).
func (p *quaderProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var m providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if m.Endpoint.IsUnknown() || m.Token.IsUnknown() {
		// A value another resource computes is known at apply; Terraform configures the provider again then.
		return
	}
	cfg, ok := p.config(m, &resp.Diagnostics)
	if !ok {
		return
	}
	a, err := newAPI(cfg)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("ca_file"), "The client could not be built", err.Error())
		return
	}
	if w := a.versionWarning(ctx, p.version); w != "" {
		resp.Diagnostics.AddWarning("The provider and the Quader server have different versions", w)
	}
	resp.ResourceData = a
	resp.DataSourceData = a
}

// config reads the provider block and the environment.
func (p *quaderProvider) config(m providerModel, diags *diag.Diagnostics) (apiConfig, bool) {
	raw := m.Endpoint.ValueString()
	if raw == "" {
		raw = p.getenv("QUADER_ENDPOINT")
	}
	if raw == "" {
		diags.AddAttributeError(path.Root("endpoint"), "No endpoint", "Set endpoint in the provider block or QUADER_ENDPOINT.")
		return apiConfig{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		diags.AddAttributeError(path.Root("endpoint"), "The endpoint is no base URL",
			fmt.Sprintf("%q is not an http or https URL without query and fragment.", raw))
		return apiConfig{}, false
	}
	if u.Scheme == "http" && !loopback(u.Hostname()) {
		// The token would cross the network in the clear (Q-TFP-17).
		diags.AddAttributeError(path.Root("endpoint"), "The endpoint is not https",
			fmt.Sprintf("%q sends the token unencrypted; use https, or http to a loopback address only.", raw))
		return apiConfig{}, false
	}
	token, _ := resolveToken(m.Token.ValueString(), strings.ToLower(u.Hostname()), p.getenv)
	if token == "" {
		diags.AddAttributeError(path.Root("token"), "No token",
			fmt.Sprintf("Set token in the provider block, QUADER_TOKEN or %s.", tokenVariable(strings.ToLower(u.Hostname()))))
		return apiConfig{}, false
	}
	timeout := defaultRequestTimeout
	if s := m.RequestTimeout.ValueString(); s != "" {
		timeout, _ = time.ParseDuration(s) // the validator refused anything else
	}
	retries := defaultRetries
	if !m.Retries.IsNull() {
		retries = int(m.Retries.ValueInt64())
	}
	return apiConfig{
		Endpoint: u, Token: token, CAFile: m.CAFile.ValueString(), RequestTimeout: timeout, Retries: retries,
		UserAgent: "terraform-provider-quader/" + p.version,
	}, true
}

// versionWarning reads the server's version and returns the warning of R-TFP-002, or "" when the versions agree or the
// server does not say (a refused read, no answer).
func (a *api) versionWarning(ctx context.Context, mine string) string {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	res, err := a.ops.GetVersionWithResponse(ctx)
	if err != nil || res.JSON200 == nil {
		return ""
	}
	theirs := res.JSON200.Version
	if strings.TrimPrefix(theirs, "v") == strings.TrimPrefix(mine, "v") {
		return ""
	}
	return fmt.Sprintf("This provider is version %s; the Quader server at %s is version %s. The provider of the server's version "+
		"fits it: update the version constraint and the lock file. A difference is not refused, but an attribute may have "+
		"changed its meaning between the two.", mine, a.endpoint.Redacted(), theirs)
}

func (p *quaderProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newProjectResource, newMemberResource, newRepositoryResource, newPolicyResource, newProjectCIMappingResource, newCIMappingResource,
		newDefaultThemeResource, newReleaseCheckResource,
	}
}

func (p *quaderProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		newProjectDataSource, newRepositoryDataSource, newRepositoryDefaultsDataSource, newCIIssuerDataSource, newCIPickDataSource,
		newFormatDataSource,
	}
}

// durationValidator refuses a value that is no positive Go duration.
type durationValidator struct{}

func (durationValidator) Description(context.Context) string {
	return "a positive duration such as 60s or 2m"
}

func (v durationValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (durationValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if d, err := time.ParseDuration(req.ConfigValue.ValueString()); err != nil || d <= 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "No duration",
			fmt.Sprintf("%q is not a positive duration such as 60s or 2m.", req.ConfigValue.ValueString()))
	}
}

// loopback reports whether a host is the machine itself: localhost or a loopback address.
func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// configured is the client a resource or data source got at configure; nil before.
func configured(data any, diags *diag.Diagnostics) *api {
	if data == nil {
		return nil
	}
	a, ok := data.(*api)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("%T is not the provider's client.", data))
		return nil
	}
	return a
}
