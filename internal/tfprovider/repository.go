package tfprovider

//go:generate go run ./blockgen -in ../../api/openapi.yaml -out repository_fields.gen.go

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/guided-traffic/quader/internal/tfprovider/gen"
)

// The resource's own attributes besides the document's members (R-TFP-007).
const (
	attrID               = "id"
	attrProject          = "project"
	attrKey              = "key"
	attrClass            = "class"
	attrFormat           = "format"
	attrConfirmShadowing = "confirm_shadowing"
	attrDetach           = "detach"
	attrTimeouts         = "timeouts"
	attrDelete           = "delete"
	confirmationPattern  = `^[0-9a-f]{64}(\.[0-9A-Za-z_-]+)?$`
	confirmationMax      = 2048
	mediaMergePatch      = "application/merge-patch+json"
	mediaJSON            = "application/json"
)

// repositoryResource is quader_repository (R-TFP-007): one resource for every format and class, its members generated from the
// document's (repository_fields.gen.go).
type repositoryResource struct {
	api    *api
	fields []field
	once   sync.Once
	schema schema.Schema
}

func newRepositoryResource() resource.Resource {
	return &repositoryResource{fields: repositoryFields()}
}

func (r *repositoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository"
}

func (r *repositoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = r.built()
}

// built is the schema, built once from the table.
func (r *repositoryResource) built() schema.Schema {
	r.once.Do(func() { r.schema = repositorySchema(r.fields) })
	return r.schema
}

// repositorySchema is the resource's schema: the identity, the members of the table, the write-only arguments of its secrets and
// the resource's own arguments. A member whose name is one of the resource's own is a programming error of the table.
func repositorySchema(fs []field) schema.Schema {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	attrs := map[string]schema.Attribute{
		attrID: schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "The import ID: <project>/<key>."},
		attrProject: schema.StringAttribute{
			Required: true, PlanModifiers: replace, Validators: projectKeyValidators(),
			Description: "The key of the project that holds the repository; a change creates a new repository.",
		},
		attrKey: schema.StringAttribute{
			Required: true, PlanModifiers: replace, Validators: repositoryKeyValidators(),
			Description: "The repository's key, unique within the project; a change creates a new repository.",
		},
		attrClass: schema.StringAttribute{
			Required: true, PlanModifiers: replace,
			Validators:  []validator.String{stringvalidator.OneOf(repositoryClasses()...)},
			Description: "local, remote or virtual; a change creates a new repository. Only this class's block may be set.",
		},
		attrFormat: schema.StringAttribute{
			Required: true, PlanModifiers: replace,
			Validators:  []validator.String{stringvalidator.UTF8LengthBetween(1, repositoryFormatMax)},
			Description: "The format, a name of GET /api/v1/formats; a change creates a new repository. Only this format's block may be set.",
		},
		attrConfirmShadowing: schema.StringAttribute{
			Optional: true,
			Validators: []validator.String{
				stringvalidator.UTF8LengthAtMost(confirmationMax),
				stringvalidator.RegexMatches(regexp.MustCompile(confirmationPattern), "the confirmation of a 409 shadowing_unconfirmed"),
			},
			Description: "The confirmation a 409 shadowing_unconfirmed named: the write that follows lets local packages shadow the names " +
				"that answer listed, and those the value sent before covered, in a virtual repository (R-REPO-048). Sent with every write; " +
				"a write that shadows nothing ignores it.",
		},
		attrManagedByPipeline: managedByPipelineAttribute(),
		attrDetach: schema.BoolAttribute{
			Optional: true,
			Description: "Destroy removes the repository from the virtual repositories that list it, deploy to it or pin it (R-REPO-013); " +
				"without it such a destroy fails with 409 repository_referenced.",
		},
	}
	for name, a := range resourceAttributes(fs, levelTop) {
		if _, taken := attrs[name]; taken {
			panic("tfprovider: the member " + name + " of Repository collides with an attribute of the resource")
		}
		attrs[name] = a
	}
	for _, s := range secretsOf(fs) {
		attrs[s.woName()] = woAttribute(fs, s)
		attrs[s.woVersionName()] = schema.Int64Attribute{
			Optional: true, Computed: true,
			Validators: []validator.Int64{int64validator.Between(0, maxSecretVersion)},
			Description: fmt.Sprintf("A number of yours, stored beside the value and read back: raise it to send %s again, for a rotation. "+
				"A value given without one has the version 0. A value that was replaced outside Terraform has another version or none, so "+
				"the next plan sends the configuration's again.", s.woName()),
		}
	}
	return schema.Schema{
		Description: "A repository of a project: one resource for every format and class, with the block of its class and the block " +
			"of its format. A member left out keeps the server's value; one that may be null, as its description says, is cleared.",
		Attributes: attrs,
		Blocks: map[string]schema.Block{
			attrTimeouts: schema.SingleNestedBlock{
				Description: "How long a write that answers with a job waits for it (R-TFP-004).",
				Attributes: map[string]schema.Attribute{
					attrDelete: schema.StringAttribute{
						Optional: true, Validators: []validator.String{durationValidator{}},
						Description: "The wait for the job of a destroy, a duration such as 30m. Default: 20m.",
					},
				},
			},
		},
	}
}

// woAttribute is the write-only argument of a secret: a string, or of a list of named values a map of the sensitive values by name.
func woAttribute(fs []field, s secretMember) schema.Attribute {
	if s.f.kind == kindNamedValues {
		name := s.f.fields[0]
		return schema.MapAttribute{
			Optional: true, WriteOnly: true, Sensitive: true, ElementType: types.StringType,
			Validators: []validator.Map{
				mapvalidator.SizeAtMost(max(s.f.maxItems, 1)),
				mapvalidator.KeysAre(name.stringValidators()...),
				mapvalidator.ValueStringsAre(stringvalidator.UTF8LengthBetween(1, max(s.f.item.maxLength, 1))),
			},
			Description: fmt.Sprintf("The sensitive elements of %s, value by name, write-only (Terraform and OpenTofu 1.11 and later): "+
				"never in the plan or the state. Given, it is the whole set of sensitive values: a name it lacks is removed, unless "+
				"%s names it. A value is sent on create, when %s changes, when what receives it changes and for a name "+
				"the server holds no value of; otherwise the stored value stays. Left out, the stored values stay (R-TFP-008, "+
				"Q-TFP-44).", s.pointer(fs), strings.Join(append(append([]string(nil), s.parents...), s.f.name+suffixSecretRef), "."),
				s.woVersionName()),
		}
	}
	return schema.StringAttribute{
		Optional: true, WriteOnly: true, Sensitive: true,
		Validators: []validator.String{stringvalidator.UTF8LengthBetween(1, max(s.f.maxLength, 1))},
		Description: fmt.Sprintf("The value of %s, write-only (Terraform and OpenTofu 1.11 and later): never in the plan or the "+
			"state. Sent on create, when %s changes and when what receives it changes; otherwise the stored value "+
			"stays (R-TFP-008).", s.pointer(fs), s.woVersionName()),
	}
}

func repositoryKeyValidators() []validator.String {
	return []validator.String{
		stringvalidator.LengthBetween(repositoryKeyMin, repositoryKeyMax),
		stringvalidator.RegexMatches(regexp.MustCompile(repositoryKeyPattern), "a repository key: lower-case letters and digits, joined by ., _, __ or -"),
	}
}

func (r *repositoryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.api = configured(req.ProviderData, &resp.Diagnostics)
}

// whole reads a plan, a state or a configuration as its top-level attribute values.
func (r *repositoryResource) whole(ctx context.Context, raw tftypes.Value, diags *diag.Diagnostics) map[string]attr.Value {
	t, _ := r.built().Type().(types.ObjectType)
	v, err := t.ValueFromTerraform(ctx, raw)
	if err != nil {
		diags.AddError("The plan could not be read", err.Error())
		return nil
	}
	o, ok := v.(types.Object)
	if !ok || o.IsNull() || o.IsUnknown() {
		return map[string]attr.Value{}
	}
	return o.Attributes()
}

// set writes the attribute values as the whole state.
func (r *repositoryResource) set(ctx context.Context, st interface {
	Set(context.Context, any) diag.Diagnostics
}, vals map[string]attr.Value, diags *diag.Diagnostics,
) {
	t, _ := r.built().Type().(types.ObjectType)
	o, d := types.ObjectValue(t.AttrTypes, vals)
	diags.Append(d...)
	if !d.HasError() {
		diags.Append(st.Set(ctx, o)...)
	}
}

// ValidateConfig refuses at plan a block of another class or format than the resource's (R-TFP-004, R-TFP-007), and a secret
// given both as a value and as a reference.
func (r *repositoryResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	cfg := r.whole(ctx, req.Config.Raw, &resp.Diagnostics)
	validateBlocks(r.fields, cfg, &resp.Diagnostics)
}

// validateBlocks is ValidateConfig on the configuration's values; a class or a format not yet known is not checked.
func validateBlocks(fs []field, cfg map[string]attr.Value, diags *diag.Diagnostics) {
	class, _ := cfg[attrClass].(types.String)
	format, _ := cfg[attrFormat].(types.String)
	refuse := func(at path.Path, name string, b blockKind) {
		switch {
		case b == blockClass && known(class) && name != class.ValueString():
			diags.AddAttributeError(at, "A "+name+" block on a "+class.ValueString()+" repository",
				fmt.Sprintf("The block %s applies to a %s repository only; this repository's class is %s.", name, name, class.ValueString()))
		case b == blockFormat && known(format) && name != format.ValueString():
			diags.AddAttributeError(at, "A "+name+" block on a "+format.ValueString()+" repository",
				fmt.Sprintf("The block %s holds the settings of the format %s; this repository's format is %s.", name, name, format.ValueString()))
		}
	}
	for _, f := range fs {
		if v := cfg[f.name]; f.block != blockShared && v != nil && !v.IsNull() {
			refuse(path.Root(f.name), f.name, f.block)
		}
	}
	for _, s := range secretsOf(fs) {
		validateVersion(s, cfg, diags)
		wo := cfg[s.woName()]
		if wo == nil || wo.IsNull() {
			continue
		}
		if len(s.parents) > 0 {
			for _, top := range fs {
				if top.name == s.parents[0] && top.block != blockShared {
					refuse(path.Root(s.woName()), top.name, top.block)
				}
			}
		}
		refName := strings.Join(append(append([]string(nil), s.parents...), s.f.name+suffixSecretRef), ".")
		if s.f.kind == kindNamedValues {
			validateNamed(s, cfg, refName, diags)
			continue
		}
		if ref, ok := attrAt(cfg, s.parents, s.f.name+suffixSecretRef).(types.String); ok && !ref.IsNull() {
			diags.AddAttributeError(path.Root(s.woName()), "A value and a reference",
				fmt.Sprintf("%s and %s name the same secret; set one.", s.woName(), refName))
		}
	}
}

// validateNamed refuses a name of a list of named values' write-only map that the configuration also gives by reference or as a
// plain element (names compare in any case, as the server's do). A name not yet known is not checked.
func validateNamed(s secretMember, cfg map[string]attr.Value, refName string, diags *diag.Diagnostics) {
	plain, _ := namedPlainNames(s.f, attrAt(cfg, s.parents, s.f.name))
	refs := map[string]bool{}
	for n := range stringMap(attrAt(cfg, s.parents, s.f.name+suffixSecretRef)) {
		refs[strings.ToLower(n)] = true
	}
	listName := strings.Join(append(append([]string(nil), s.parents...), s.f.name), ".")
	values := stringMap(cfg[s.woName()])
	for _, n := range slices.Sorted(maps.Keys(values)) {
		switch lower := strings.ToLower(n); {
		case refs[lower]:
			diags.AddAttributeError(path.Root(s.woName()).AtMapKey(n), "A value and a reference",
				fmt.Sprintf("%s and %s both name %s; set one.", s.woName(), refName, n))
		case plain[lower]:
			diags.AddAttributeError(path.Root(s.woName()).AtMapKey(n), "A sensitive and a plain element of the same name",
				fmt.Sprintf("%s and %s both name %s; a name stands once.", s.woName(), listName, n))
		}
	}
}

// attrAt is the value at the path of attribute names below the top level; nil where an object on the way is null or unknown.
func attrAt(vals map[string]attr.Value, parents []string, name string) attr.Value {
	for _, p := range parents {
		vals = objectAttrs(vals[p])
	}
	return vals[name]
}

// ModifyPlan plans whether a secret's value is stored (R-TFP-008): true where the configuration gives the write-only value, so a
// value removed in the screen plans the value again; false where it gives a reference. Of a list of named values it plans the names
// of the stored values (plannedSealed). The version of each value is planned beside it (plannedVersion), and the marker of a
// provisioning pipeline (planMarker).
func (r *repositoryResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	cfg := r.whole(ctx, req.Config.Raw, &resp.Diagnostics)
	plan := r.whole(ctx, req.Plan.Raw, &resp.Diagnostics)
	state := r.whole(ctx, req.State.Raw, &resp.Diagnostics)
	planMarker(ctx, req, resp)
	for _, s := range secretsOf(r.fields) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(s.woVersionName()), plannedVersion(s, cfg, state))...)
		if !holderKnown(plan, s.parents) {
			continue
		}
		at := path.Empty()
		for _, p := range s.parents {
			at = at.AtName(p)
		}
		at = at.AtName(s.f.name + suffixSet)
		if s.f.kind == kindNamedValues {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, at, plannedSealed(s, cfg, plan, state))...)
			continue
		}
		ref, _ := attrAt(cfg, s.parents, s.f.name+suffixSecretRef).(types.String)
		switch wo := cfg[s.woName()]; {
		case wo != nil && !wo.IsNull():
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, at, types.BoolValue(true))...)
		case !ref.IsNull() && !ref.IsUnknown():
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, at, types.BoolValue(false))...)
		}
	}
}

// holderKnown reports whether every object on the path of attribute names is known and not null.
func holderKnown(vals map[string]attr.Value, parents []string) bool {
	for _, p := range parents {
		v := vals[p]
		if v == nil || v.IsNull() || v.IsUnknown() {
			return false
		}
		vals = objectAttrs(v)
	}
	return true
}

// identity is the resource's import ID.
func identity(project, key string) string { return project + "/" + key }

// stateOf is the state of an answer's document: the identity and the members from the document, the resource's own arguments
// from prior, the plan or the state the write or read started from. The write-only values are never kept; their versions and the
// marker are the document's.
func (r *repositoryResource) stateOf(doc map[string]any, prior map[string]attr.Value) map[string]attr.Value {
	m := valuesOf(r.fields, doc, prior, "")
	project, _ := doc["project"].(string)
	if project == "" {
		if p, ok := prior[attrProject].(types.String); ok {
			project = p.ValueString()
		}
	}
	key, _ := doc["key"].(string)
	m[attrID], m[attrProject], m[attrKey] = types.StringValue(identity(project, key)), types.StringValue(project), types.StringValue(key)
	class, _ := doc["class"].(string)
	format, _ := doc["format"].(string)
	m[attrClass], m[attrFormat] = types.StringValue(class), types.StringValue(format)
	t, _ := r.built().Type().(types.ObjectType)
	for _, name := range []string{attrConfirmShadowing, attrDetach, attrTimeouts} {
		m[name] = priorOr(prior[name], t.AttrTypes[name])
	}
	for _, s := range secretsOf(r.fields) {
		m[s.woName()] = types.StringNull()
		if s.f.kind == kindNamedValues {
			m[s.woName()] = types.MapNull(types.StringType)
		}
		m[s.woVersionName()] = storedVersion(r.fields, s, doc, prior[s.woVersionName()])
	}
	m[attrManagedByPipeline] = types.BoolValue(doc["managedBy"] != nil)
	return m
}

// written is stateOf after a write: the versions and the marker as planned, which Terraform holds the apply to.
func (r *repositoryResource) written(doc map[string]any, plan map[string]attr.Value) map[string]attr.Value {
	m := r.stateOf(doc, plan)
	for _, s := range secretsOf(r.fields) {
		if v := plan[s.woVersionName()]; v != nil && !v.IsUnknown() {
			m[s.woVersionName()] = v
		}
	}
	m[attrManagedByPipeline] = markedAfter(boolAt(plan), doc["managedBy"] != nil)
	return m
}

// boolAt is the marker of the attribute values.
func boolAt(vals map[string]attr.Value) types.Bool {
	b, _ := vals[attrManagedByPipeline].(types.Bool)
	return b
}

// priorOr is the prior value, or the type's null where there is none or it is unknown.
func priorOr(v attr.Value, t attr.Type) attr.Value {
	if v != nil && !v.IsUnknown() {
		return v
	}
	switch {
	case t.Equal(types.BoolType):
		return types.BoolNull()
	case t.Equal(types.Int64Type):
		return types.Int64Null()
	}
	if o, ok := t.(types.ObjectType); ok {
		return types.ObjectNull(o.AttrTypes)
	}
	return types.StringNull()
}

// decode reads an answer's document, its numbers as json.Number.
func decode(body []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("the answer is no repository document: %w", err)
	}
	return doc, nil
}

// decodeInto reads a JSON answer into v, numbers as json.Number; false for a body that is no JSON object.
func decodeInto(body []byte, v any) (bool, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return false, err
	}
	return true, nil
}

// warn turns a write's warnings into warnings of the apply (R-REPO-008).
func warn(doc map[string]any, name string, diags *diag.Diagnostics) {
	ws, _ := doc["warnings"].([]any)
	for _, w := range ws {
		m, _ := w.(map[string]any)
		detail, _ := m["detail"].(string)
		if p, _ := m["pointer"].(string); p != "" {
			detail += " (" + p + ")"
		}
		diags.AddWarning(fmt.Sprintf("Quader warns about the repository %s: %v", name, m["code"]), detail)
	}
}

// ownFields are the pointers of the identity, for diagnose.
func ownFields() attrs {
	return attrs{"/key": path.Root(attrKey), "/class": path.Root(attrClass), "/format": path.Root(attrFormat), "/project": path.Root(attrProject)}
}

// confirmation is the confirmation to send, or nil.
func confirmation(vals map[string]attr.Value) *gen.ConfirmShadowing {
	if c, ok := vals[attrConfirmShadowing].(types.String); ok && known(c) && c.ValueString() != "" {
		return ptr(c.ValueString())
	}
	return nil
}

// Create sends the document of the plan with an Idempotency-Key (R-TFP-004) and the write-only values the configuration gives.
func (r *repositoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	plan := r.whole(ctx, req.Plan.Raw, &resp.Diagnostics)
	cfg := r.whole(ctx, req.Config.Raw, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	project, key := plan[attrProject].(types.String).ValueString(), plan[attrKey].(types.String).ValueString()
	name := identity(project, key)
	body := r.createBody(cfg, plan, project, key, plan[attrClass].(types.String).ValueString(), plan[attrFormat].(types.String).ValueString())
	raw, err := json.Marshal(body)
	if err != nil {
		resp.Diagnostics.AddError("The repository "+name+" was not created", err.Error())
		return
	}
	idem := newIdempotencyKey()
	res, err := r.api.ops.CreateProjectRepositoryWithBodyWithResponse(ctx, project,
		&gen.CreateProjectRepositoryParams{IdempotencyKey: &idem, ConfirmShadowing: confirmation(plan)}, mediaJSON, bytes.NewReader(raw))
	if err != nil {
		resp.Diagnostics.AddError("The repository "+name+" was not created", err.Error())
		return
	}
	if res.StatusCode() != http.StatusCreated {
		diagnose(&resp.Diagnostics, answerOf("create the repository "+name, res.HTTPResponse, res.Body), problemFields(res.Body, r.fields, ownFields()))
		return
	}
	doc, err := decode(res.Body)
	if err != nil {
		resp.Diagnostics.AddError("The repository "+name+" was created but not read", err.Error())
		return
	}
	warn(doc, name, &resp.Diagnostics)
	etag := res.HTTPResponse.Header.Get("ETag")
	if etag == "" {
		// An answer without an ETag is followed by one read (R-TFP-004).
		if doc, etag, _, _ = readRepository(ctx, r.api, project, key, &resp.Diagnostics); doc == nil {
			if !resp.Diagnostics.HasError() {
				resp.Diagnostics.AddError("The repository "+name+" vanished", "The repository was created and then not found by the read that followed.")
			}
			return
		}
	}
	setETag(ctx, resp.Private, etag, &resp.Diagnostics)
	setMarks(ctx, resp.Private, marks(res.HTTPResponse), &resp.Diagnostics)
	r.set(ctx, &resp.State, r.written(doc, plan), &resp.Diagnostics)
}

// createBody is the document a create sends: the plan's known members, the identity and every write-only value the configuration
// gives (R-TFP-008). The project is the path's.
func (r *repositoryResource) createBody(cfg, plan map[string]attr.Value, _, key, class, format string) map[string]any {
	body := documentOf(r.fields, plan)
	body["key"], body["class"], body["format"] = key, class, format
	for _, s := range secretsOf(r.fields) {
		if s.f.kind == kindNamedValues {
			if list, send := namedToSend(r.fields, s, cfg, plan, map[string]attr.Value{}, true); send {
				putAt(body, s.pointer(r.fields), list)
			}
			continue
		}
		if wo, ok := cfg[s.woName()].(types.String); ok && known(wo) {
			putAt(body, s.pointer(r.fields), sealedJSON(wo.ValueString(), plan[s.woVersionName()]))
		}
	}
	return body
}

// updateBody is the merge patch an update sends: what changed between the state and the plan, and each write-only value that must
// go (R-TFP-008). Empty when the document holds no change.
func (r *repositoryResource) updateBody(cfg, plan, state map[string]attr.Value) map[string]any {
	patch := patchOf(r.fields, state, plan)
	for _, s := range secretsOf(r.fields) {
		if s.f.kind == kindNamedValues {
			if list, send := namedToSend(r.fields, s, cfg, plan, state, false); send {
				putAt(patch, s.pointer(r.fields), list)
			}
			continue
		}
		if value, send := secretToSend(r.fields, s, cfg, plan, state); send {
			putAt(patch, s.pointer(r.fields), sealedJSON(value, plan[s.woVersionName()]))
		}
	}
	return patch
}

// putAt sets the member at the pointer in the document, creating the objects on the way.
func putAt(doc map[string]any, pointer string, value any) {
	segs := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	m := doc
	for _, s := range segs[:len(segs)-1] {
		next, ok := m[s].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[s] = next
		}
		m = next
	}
	m[segs[len(segs)-1]] = value
}

// readRepository reads the repository: its document, its ETag, the answer's status and whether the token's writes mark it (marks); the
// document is nil on any status but 200, and a 404 is not diagnosed. A reader who receives the consumer view (R-REPO-010) may not read
// the configuration, which a refresh needs.
func readRepository(ctx context.Context, a *api, project, key string, diags *diag.Diagnostics) (map[string]any, string, int, bool) {
	name := identity(project, key)
	res, err := a.ops.GetRepositoryWithResponse(ctx, project, key, &gen.GetRepositoryParams{})
	if err != nil {
		diags.AddError("The repository "+name+" was not read", err.Error())
		return nil, "", 0, false
	}
	if res.StatusCode() != http.StatusOK {
		if res.StatusCode() != http.StatusNotFound {
			diagnose(diags, answerOf("read the repository "+name, res.HTTPResponse, res.Body), nil)
		}
		return nil, "", res.StatusCode(), false
	}
	etag := res.HTTPResponse.Header.Get("ETag")
	if strings.HasSuffix(strings.Trim(etag, `"`), "-consumer") {
		diags.AddError("The token may not read the repository's configuration",
			"Quader answered the read of "+name+" with the consumer view (R-REPO-010): the token needs repositories:read-config or the role Owner of the project.")
		return nil, "", res.StatusCode(), false
	}
	doc, err := decode(res.Body)
	if err != nil {
		diags.AddError("The repository "+name+" was not read", err.Error())
		return nil, "", res.StatusCode(), false
	}
	return doc, etag, res.StatusCode(), marks(res.HTTPResponse)
}

// Read refreshes the repository; a 404 removes it from the state (R-TFP-004).
func (r *repositoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	state := r.whole(ctx, req.State.Raw, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	project, key := state[attrProject].(types.String).ValueString(), state[attrKey].(types.String).ValueString()
	doc, etag, status, marking := readRepository(ctx, r.api, project, key, &resp.Diagnostics)
	if gone(ctx, status, resp) || doc == nil {
		return
	}
	setETag(ctx, resp.Private, etag, &resp.Diagnostics)
	setMarks(ctx, resp.Private, marking, &resp.Diagnostics)
	r.set(ctx, &resp.State, r.stateOf(doc, state), &resp.Diagnostics)
}

// Update sends the merge patch of what changed with the ETag of the last read (Q-TFP-6), and the write-only values that must go
// (R-TFP-008). A change of the resource's own arguments alone sends nothing; a planned marker alone sends the empty patch, which
// writes the marker and changes nothing (R-TFP-013).
func (r *repositoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	plan := r.whole(ctx, req.Plan.Raw, &resp.Diagnostics)
	state := r.whole(ctx, req.State.Raw, &resp.Diagnostics)
	cfg := r.whole(ctx, req.Config.Raw, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	project, key := state[attrProject].(types.String).ValueString(), state[attrKey].(types.String).ValueString()
	name := identity(project, key)
	patch := r.updateBody(cfg, plan, state)
	if len(patch) == 0 && !writesMarker(boolAt(plan), boolAt(state)) {
		// Nothing the document holds changed: the members stay as the state has them, the arguments as planned.
		next := r.written(map[string]any{}, plan)
		for _, f := range r.fields {
			if f.kind == kindSecret || f.kind == kindNamedValues {
				next[f.name+suffixSecretRef], next[f.name+suffixSet] = state[f.name+suffixSecretRef], state[f.name+suffixSet]
			}
			if f.kind != kindSecret {
				next[f.name] = state[f.name]
			}
		}
		for _, n := range []string{attrID, attrProject, attrKey, attrClass, attrFormat} {
			next[n] = state[n]
		}
		r.set(ctx, &resp.State, next, &resp.Diagnostics)
		return
	}
	etag, ok := etagOf(ctx, req.Private, &resp.Diagnostics)
	if !ok {
		return
	}
	raw, err := json.Marshal(patch)
	if err != nil {
		resp.Diagnostics.AddError("The repository "+name+" was not changed", err.Error())
		return
	}
	res, err := r.api.ops.UpdateRepositoryWithBodyWithResponse(ctx, project, key,
		&gen.UpdateRepositoryParams{IfMatch: etag, ConfirmShadowing: confirmation(plan)}, mediaMergePatch, bytes.NewReader(raw))
	if err != nil {
		resp.Diagnostics.AddError("The repository "+name+" was not changed", err.Error())
		return
	}
	if res.StatusCode() != http.StatusOK {
		a := answerOf("change the repository "+name, res.HTTPResponse, res.Body)
		if a.own() {
			if doc, etag, ok := r.tookEffect(ctx, project, key, cfg, plan); ok {
				setETag(ctx, resp.Private, etag, &resp.Diagnostics)
				r.set(ctx, &resp.State, r.written(doc, plan), &resp.Diagnostics)
				return
			}
		}
		diagnose(&resp.Diagnostics, a, problemFields(res.Body, r.fields, ownFields()))
		return
	}
	doc, err := decode(res.Body)
	if err != nil {
		resp.Diagnostics.AddError("The repository "+name+" was changed but not read", err.Error())
		return
	}
	warn(doc, name, &resp.Diagnostics)
	setETag(ctx, resp.Private, res.HTTPResponse.Header.Get("ETag"), &resp.Diagnostics)
	setMarks(ctx, resp.Private, marks(res.HTTPResponse), &resp.Diagnostics)
	r.set(ctx, &resp.State, r.written(doc, plan), &resp.Diagnostics)
}

// tookEffect reads the repository after a 412 that may answer the provider's own write (answer.own) and reports whether it is as
// planned: nothing is left to send, the versions of the secrets included, and the planned marker is written.
func (r *repositoryResource) tookEffect(ctx context.Context, project, key string, cfg, plan map[string]attr.Value) (map[string]any, string, bool) {
	var unread diag.Diagnostics // a read that fails leaves the 412, which the caller diagnoses
	doc, etag, _, _ := readRepository(ctx, r.api, project, key, &unread)
	if doc == nil {
		return nil, "", false
	}
	now := r.stateOf(doc, plan)
	return doc, etag, len(r.updateBody(cfg, plan, now)) == 0 && !writesMarker(boolAt(plan), boolAt(now))
}

// Delete deletes the repository and waits for its job within timeouts.delete (R-TFP-004); a repository already gone is no
// error.
func (r *repositoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	state := r.whole(ctx, req.State.Raw, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	project, key := state[attrProject].(types.String).ValueString(), state[attrKey].(types.String).ValueString()
	var detach *bool
	if d, ok := state[attrDetach].(types.Bool); ok && d.ValueBool() {
		detach = ptr(true)
	}
	wait := defaultJobTimeout
	if d := deleteTimeout(state); d > 0 {
		wait = d
	}
	r.api.deleteRepository(ctx, project, key, detach, confirmation(state), wait, &resp.Diagnostics)
}

// deleteTimeout is timeouts.delete, 0 when it is not set.
func deleteTimeout(vals map[string]attr.Value) time.Duration {
	t, ok := attrAt(vals, []string{attrTimeouts}, attrDelete).(types.String)
	if !ok || !known(t) {
		return 0
	}
	d, _ := time.ParseDuration(t.ValueString()) // the validator refused anything else
	return d
}

// deleteRepository sends the delete and waits up to wait for the job a 202 names.
func (a *api) deleteRepository(ctx context.Context, project, key string, detach *bool, confirm *string, wait time.Duration, diags *diag.Diagnostics) {
	name := identity(project, key)
	idem := newIdempotencyKey()
	res, err := a.ops.DeleteRepositoryWithResponse(ctx, project, key,
		&gen.DeleteRepositoryParams{Detach: detach, ConfirmShadowing: confirm, IdempotencyKey: &idem})
	if err != nil {
		diags.AddError("The repository "+name+" was not deleted", err.Error())
		return
	}
	switch {
	case res.StatusCode() == http.StatusNoContent, res.StatusCode() == http.StatusNotFound:
		return
	case res.JSON202 != nil:
		ctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		a.waitJob(ctx, "delete the repository "+name, res.JSON202.Job.Id, diags)
		return
	}
	diagnose(diags, answerOf("delete the repository "+name, res.HTTPResponse, res.Body), nil)
}

// ImportState takes <project>/<key>, the repository's import ID (R-TFP-004).
func (r *repositoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	project, key, ok := strings.Cut(req.ID, "/")
	if !ok || project == "" || key == "" || strings.Contains(key, "/") {
		resp.Diagnostics.AddError("No repository ID", fmt.Sprintf("%q is not <project>/<key>.", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attrID), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attrProject), project)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attrKey), key)...)
}
