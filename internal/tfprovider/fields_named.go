package tfprovider

import (
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The mapping of a list of named values (kindNamedValues, Q-TFP-44), remote.headers: an element whose flag is false is a plain
// element of the list attribute, one whose flag is true is sensitive and stands by its name in <member>_secret_ref (a reference) or
// <member>_set (a sealed value). The table's fields of the kind are the name, then the plain value. A sealed value is never read; the
// write-only map at the top level gives it.

// namedValues are the attribute values of a read's list: the plain elements in the list's order, the references by name and the
// names of the sealed values. A list the read leaves out is empty.
func namedValues(f field, raw any) (plain, refs, sealed attr.Value) {
	el := objectType(f.fields)
	name, value := f.fields[0], f.fields[1]
	var elems, names []attr.Value
	byName := map[string]attr.Value{}
	items, _ := raw.([]any)
	for _, it := range items {
		m, _ := it.(map[string]any)
		n, _ := m[name.json].(string)
		if m[f.flag] == true {
			ref, set := secretValues(m[value.json])
			switch {
			case !ref.IsNull():
				byName[n] = ref
			case set.ValueBool():
				names = append(names, types.StringValue(n))
			}
			continue
		}
		v, _ := m[value.json].(string)
		elems = append(elems, types.ObjectValueMust(el.AttrTypes, map[string]attr.Value{name.name: types.StringValue(n), value.name: types.StringValue(v)}))
	}
	return types.ListValueMust(el, nonNil(elems)), types.MapValueMust(types.StringType, byName), types.SetValueMust(types.StringType, nonNil(names))
}

func nonNil(v []attr.Value) []attr.Value {
	if v == nil {
		return []attr.Value{}
	}
	return v
}

// namedDocument is the list a write sends of the values: the plain elements in their order, then the sensitive ones sorted by name,
// each its reference, what send holds of it (sealedJSON) or {"set": true}, which keeps the stored value of the same name (Q-REPO-584). false where
// the values hold none of the three attributes, or one of them is unknown.
func namedDocument(f field, vals map[string]attr.Value, send map[string]map[string]any) ([]any, bool) {
	plain, refs, sealed := vals[f.name], vals[f.name+suffixSecretRef], vals[f.name+suffixSet]
	held := false
	for _, v := range []attr.Value{plain, refs, sealed} {
		if v != nil && v.IsUnknown() {
			return nil, false
		}
		held = held || (v != nil && !v.IsNull())
	}
	if !held {
		return nil, false
	}
	name, value := f.fields[0], f.fields[1]
	out := []any{}
	for _, e := range listElems(plain) {
		a := objectAttrs(e)
		n, _ := a[name.name].(types.String)
		v, _ := a[value.name].(types.String)
		out = append(out, map[string]any{name.json: n.ValueString(), value.json: v.ValueString()})
	}
	secret := map[string]any{}
	for n, r := range stringMap(refs) {
		secret[n] = map[string]any{"secretRef": map[string]any{"file": r}}
	}
	for _, n := range namesOf(sealed) {
		if _, ok := secret[n]; ok {
			continue
		}
		secret[n] = map[string]any{"set": true}
		if v, ok := send[n]; ok {
			secret[n] = v
		}
	}
	names := make([]string, 0, len(secret))
	for n := range secret {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		out = append(out, map[string]any{name.json: n, f.flag: true, value.json: secret[n]})
	}
	return out, true
}

// namedVersion is the version the sealed values of a read's list were stored with (Q-TFP-7780): the one all of them share, null where
// one has another or none. sealed is false for a list without a sealed value, which has no version to compare.
func namedVersion(f field, raw any) (version types.Int64, sealed bool) {
	items, _ := raw.([]any)
	for _, it := range items {
		m, _ := it.(map[string]any)
		held, _ := m[f.fields[1].json].(map[string]any)
		if m[f.flag] != true || held["set"] != true {
			continue
		}
		v := secretVersion(held)
		if sealed && !v.Equal(version) {
			return types.Int64Null(), true
		}
		version, sealed = v, true
	}
	return version, sealed
}

// namedPlainNames are the names of a list attribute's plain elements, in lower case; false where the list is unknown.
func namedPlainNames(f field, plain attr.Value) (map[string]bool, bool) {
	if plain != nil && plain.IsUnknown() {
		return nil, false
	}
	out := map[string]bool{}
	for _, e := range listElems(plain) {
		n, ok := objectAttrs(e)[f.fields[0].name].(types.String)
		if !ok || n.IsUnknown() {
			return nil, false
		}
		out[strings.ToLower(n.ValueString())] = true
	}
	return out, true
}

// stringMap is a known map of strings; an unknown element is left out.
func stringMap(v attr.Value) map[string]string {
	out := map[string]string{}
	m, ok := v.(types.Map)
	if !ok || m.IsNull() || m.IsUnknown() {
		return out
	}
	for k, e := range m.Elements() {
		if s, ok := e.(types.String); ok && known(s) {
			out[k] = s.ValueString()
		}
	}
	return out
}

// namesOf is a known set of strings, sorted; an unknown element is left out.
func namesOf(v attr.Value) []string {
	s, ok := v.(types.Set)
	if !ok || s.IsNull() || s.IsUnknown() {
		return nil
	}
	var out []string
	for _, e := range s.Elements() {
		if x, ok := e.(types.String); ok && known(x) {
			out = append(out, x.ValueString())
		}
	}
	sort.Strings(out)
	return out
}

// setOf is a set of the names.
func setOf(names []string) types.Set {
	vals := make([]attr.Value, 0, len(names))
	for _, n := range names {
		vals = append(vals, types.StringValue(n))
	}
	return types.SetValueMust(types.StringType, vals)
}
