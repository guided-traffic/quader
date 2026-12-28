package tfprovider

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The marker of a provisioning pipeline as a resource shows it (R-TFP-013, Q-TFP-7800). The server marks an object with a write, so an
// object the pipeline imported, or one its code declares the way it is, has none. The answer to a token whose writes mark carries the
// header Quader-Managed-By; a refresh keeps that in private state, the plan of an unmarked object then sets managed_by_pipeline, and
// the update writes the object as it is.

// attrManagedByPipeline is the computed attribute of every resource whose object carries a marker.
const attrManagedByPipeline = "managed_by_pipeline"

// privateMarks is the key of what the last read said: the token's writes mark this object.
const privateMarks = "marks"

func managedByPipelineAttribute() schema.BoolAttribute {
	return schema.BoolAttribute{
		Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
		Description: "Whether the object carries the marker of a provisioning pipeline, which Quader's screens show as a notice. With a " +
			"provisioning token an unmarked object, for example an imported one, plans the marker; with any other token it plans nothing.",
	}
}

// marks reports whether the answer says that the token's writes mark what the request read or wrote.
func marks(res *http.Response) bool { return res != nil && res.Header.Get(headerManagedBy) != "" }

// setMarks keeps it in private state.
func setMarks(ctx context.Context, p privateSetter, v bool, diags *diag.Diagnostics) {
	b, _ := json.Marshal(v) // a boolean always encodes
	diags.Append(p.SetKey(ctx, privateMarks, b)...)
}

// marksOf is what the last read kept; false where none did.
func marksOf(ctx context.Context, p privateGetter, diags *diag.Diagnostics) bool {
	b, d := p.GetKey(ctx, privateMarks)
	diags.Append(d...)
	var v bool
	if len(b) > 0 {
		_ = json.Unmarshal(b, &v)
	}
	return v
}

// planMarker plans the marker of an existing object without one where the token's writes mark it. An object another pipeline marked
// plans nothing: two pipelines that declare one object would write it in turn for ever.
func planMarker(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}
	var marked types.Bool
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(attrManagedByPipeline), &marked)...)
	if marked.ValueBool() || !marksOf(ctx, req.Private, &resp.Diagnostics) {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(attrManagedByPipeline), types.BoolValue(true))...)
}

// writesMarker reports whether an update writes the marker: planned, and not in the state.
func writesMarker(plan, state types.Bool) bool { return plan.ValueBool() && !state.ValueBool() }

// markedAfter is the attribute after a write: the planned value where the plan knew it, which Terraform holds the apply to, else the
// answer's.
func markedAfter(plan types.Bool, answered bool) types.Bool {
	if !plan.IsNull() && !plan.IsUnknown() {
		return plan
	}
	return types.BoolValue(answered)
}
