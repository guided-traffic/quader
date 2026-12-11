package tfprovider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The values of the policies and the CI mappings (R-TFP-009): what such an object grants is the configuration's whole (Q-TFP-25),
// so a list or a set the configuration leaves out is null, and the server's empty answer reads as that null; and a value the server
// stores in its own form is compared in that form (Q-TFP-26): the read keeps the configuration's spelling of an equal value, and the
// plan keeps the state's when the configuration's is equal to it.

// strs is the strings of a list or a set; null and unknown are none.
func strs(v attr.Value) []string {
	var elems []attr.Value
	switch t := v.(type) {
	case types.List:
		elems = t.Elements()
	case types.Set:
		elems = t.Elements()
	}
	out := make([]string, 0, len(elems))
	for _, e := range elems {
		if s, ok := e.(types.String); ok && known(s) {
			out = append(out, s.ValueString())
		}
	}
	return out
}

// emptyCollection reports whether a prior value is a known, empty list or set.
func emptyCollection(prior attr.Value) bool {
	switch t := prior.(type) {
	case types.List:
		return !t.IsNull() && !t.IsUnknown() && len(t.Elements()) == 0
	case types.Set:
		return !t.IsNull() && !t.IsUnknown() && len(t.Elements()) == 0
	}
	return false
}

// stringSet is the set of the server's values. None reads as the prior empty set where the configuration wrote one, else as null.
func stringSet(vals []string, prior attr.Value) types.Set {
	if len(vals) == 0 {
		if emptyCollection(prior) {
			return types.SetValueMust(types.StringType, []attr.Value{})
		}
		return types.SetNull(types.StringType)
	}
	elems := make([]attr.Value, len(vals))
	for i, v := range vals {
		elems[i] = types.StringValue(v)
	}
	return types.SetValueMust(types.StringType, elems)
}

// stringList is stringSet for a list, whose order is the server's.
func stringList(vals []string, prior attr.Value) types.List {
	if len(vals) == 0 {
		if emptyCollection(prior) {
			return types.ListValueMust(types.StringType, []attr.Value{})
		}
		return types.ListNull(types.StringType)
	}
	elems := make([]attr.Value, len(vals))
	for i, v := range vals {
		elems[i] = types.StringValue(v)
	}
	return types.ListValueMust(types.StringType, elems)
}

// patternTypes are the attribute types of an include and exclude pair (PatternLists, CiPatternSet).
func patternTypes() map[string]attr.Type {
	return map[string]attr.Type{"include": types.SetType{ElemType: types.StringType}, "exclude": types.SetType{ElemType: types.StringType}}
}

// patterns is the include and exclude pair of an answer. Neither reads as the prior null object; an object the configuration
// wrote stays an object.
func patterns(include, exclude []string, prior attr.Value) types.Object {
	p := objectAttrs(prior)
	if len(include) == 0 && len(exclude) == 0 && len(p) == 0 {
		return types.ObjectNull(patternTypes())
	}
	return types.ObjectValueMust(patternTypes(), map[string]attr.Value{
		"include": stringSet(include, p["include"]), "exclude": stringSet(exclude, p["exclude"]),
	})
}

// patternsOf is the include and exclude pair the configuration gives, nil for none.
func patternsOf(v attr.Value) (include, exclude []string, set bool) {
	p := objectAttrs(v)
	if len(p) == 0 {
		return nil, nil, false
	}
	return strs(p["include"]), strs(p["exclude"]), true
}

// orNone is a list never sent as null.
func orNone(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// sameStringInForm keeps the state's value in the plan when the configuration's is the same in the server's form, so a value the
// server stores in its own form (a condition's key order, its whitespace) plans no change (Q-TFP-26). Terraform takes the prior
// value in place of the configuration's as the provider's statement that both are the same.
type sameStringInForm struct {
	form func(string) (string, bool)
	what string
}

func (m sameStringInForm) Description(context.Context) string {
	return "A value equal to the state's in " + m.what + " plans no change."
}

func (m sameStringInForm) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (m sameStringInForm) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !known(req.StateValue) || !known(req.PlanValue) || req.PlanValue.Equal(req.StateValue) {
		return
	}
	a, okA := m.form(req.PlanValue.ValueString())
	b, okB := m.form(req.StateValue.ValueString())
	if okA && okB && a == b {
		resp.PlanValue = req.StateValue
	}
}

// sameSetInForm is sameStringInForm for a set (a policy's entries, whose presets the server expands).
type sameSetInForm struct {
	form func(types.Set) (string, bool)
	what string
}

func (m sameSetInForm) Description(context.Context) string {
	return "A value equal to the state's in " + m.what + " plans no change."
}

func (m sameSetInForm) MarkdownDescription(ctx context.Context) string { return m.Description(ctx) }

func (m sameSetInForm) PlanModifySet(_ context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() ||
		req.PlanValue.Equal(req.StateValue) {
		return
	}
	a, okA := m.form(req.PlanValue)
	b, okB := m.form(req.StateValue)
	if okA && okB && a == b {
		resp.PlanValue = req.StateValue
	}
}
