package tfprovider

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The mapping of the table's members between a JSON document and attribute values, both ways (R-TFP-007).

// normalForms are the members the server stores in a normal form, by JSON pointer with * for an index: a configured value that
// is the stored one in that form stays as the configuration spells it, so neither the apply nor the next plan sees a change.
// A member the server normalizes is added here.
func normalForms() map[string]func(string) string {
	return map[string]func(string) string{
		"/remote/url":                  upstreamURL,
		"/remote/extraHosts/*/pattern": func(s string) string { return strings.ToLower(strings.TrimSpace(s)) },
	}
}

// upstreamURL is R-REPO-024's normal form of an upstream URL: scheme and host in lower case, the default port removed, an empty
// path "/". A value that does not parse is its own form; the server refuses it.
func upstreamURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port == "" || (port == "80" && u.Scheme == "http") || (port == "443" && u.Scheme == "https") {
		u.Host = host
	} else {
		u.Host = host + ":" + port
	}
	if u.Path == "" && u.RawPath == "" {
		u.Path = "/"
	}
	return u.String()
}

// valuesOf maps the members of a document to attribute values. prior are the values the plan or the state held for them: a
// member the answer leaves out whose prior value is a zero (false, 0, "", an empty list, an object of zeros) keeps it, because
// the server leaves out such a member (an absent unlisted is false); every other absent member is null. A null reads as the 0 the
// configuration gives for it (zeroIsNull), else as null. at is the document's JSON pointer, for the normal forms.
func valuesOf(fs []field, doc map[string]any, prior map[string]attr.Value, at string) map[string]attr.Value {
	out := make(map[string]attr.Value, len(fs))
	for _, f := range fs {
		raw, present := doc[f.json]
		switch f.kind {
		case kindSecret:
			ref, set := secretValues(raw)
			out[f.name+suffixSecretRef], out[f.name+suffixSet] = ref, set
		case kindNamedValues:
			out[f.name], out[f.name+suffixSecretRef], out[f.name+suffixSet] = namedValues(f, raw)
		default:
			out[f.name] = valueOf(f, raw, present, prior[f.name], at+"/"+f.json)
		}
	}
	return out
}

func valueOf(f field, raw any, present bool, prior attr.Value, at string) attr.Value {
	if !present || raw == nil {
		if (!present || f.zeroIsNull != "") && zero(prior) {
			return prior
		}
		return nullOf(f)
	}
	switch f.kind {
	case kindString:
		s, ok := raw.(string)
		if !ok {
			return nullOf(f)
		}
		if p, ok := prior.(types.String); ok && known(p) && p.ValueString() != s {
			if norm := normalForms()[at]; norm != nil && norm(p.ValueString()) == s {
				return p
			}
		}
		return types.StringValue(s)
	case kindBool:
		b, ok := raw.(bool)
		if !ok {
			return nullOf(f)
		}
		return types.BoolValue(b)
	case kindInt:
		n, ok := intValue(raw)
		if !ok {
			return nullOf(f)
		}
		return types.Int64Value(n)
	case kindStrings:
		return stringsValue(f, raw, prior, at)
	case kindObject:
		m, ok := raw.(map[string]any)
		if !ok {
			return nullOf(f)
		}
		return types.ObjectValueMust(objectType(f.fields).AttrTypes, valuesOf(f.fields, m, objectAttrs(prior), at))
	case kindObjects:
		items, ok := raw.([]any)
		if !ok {
			return nullOf(f)
		}
		el := objectType(f.fields)
		priors := listElems(prior)
		vals := make([]attr.Value, 0, len(items))
		for i, it := range items {
			m, _ := it.(map[string]any)
			var p attr.Value
			if i < len(priors) {
				p = priors[i]
			}
			pa := objectAttrs(p)
			v := valuesOf(f.fields, m, pa, at+"/*")
			for _, c := range f.fields {
				// An element's member is not computed: the default it took when left out reads as left out.
				if pv := pa[c.name]; c.def != "" && (pv == nil || pv.IsNull()) {
					if j, ok := jsonOf(c, v[c.name]); ok {
						if b, _ := json.Marshal(j); string(b) == c.def {
							v[c.name] = nullOf(c)
						}
					}
				}
			}
			vals = append(vals, types.ObjectValueMust(el.AttrTypes, v))
		}
		return types.ListValueMust(el, vals)
	}
	return nullOf(f)
}

func stringsValue(f field, raw any, prior attr.Value, at string) attr.Value {
	items, ok := raw.([]any)
	if !ok {
		return nullOf(f)
	}
	priors := listElems(prior)
	vals := make([]attr.Value, 0, len(items))
	for i, it := range items {
		if m, ok := it.(map[string]any); ok && f.itemKey != "" {
			it = m[f.itemKey]
		}
		s, _ := it.(string)
		if i < len(priors) {
			if p, ok := priors[i].(types.String); ok && known(p) && p.ValueString() != s {
				if norm := normalForms()[at+"/*"]; norm != nil && norm(p.ValueString()) == s {
					s = p.ValueString()
				}
			}
		}
		vals = append(vals, types.StringValue(s))
	}
	return types.ListValueMust(types.StringType, vals)
}

// secretVersion is the version the read shows for a sealed value (Q-TFP-7780); null where the server holds none.
func secretVersion(raw any) types.Int64 {
	m, _ := raw.(map[string]any)
	if n, ok := intValue(m["version"]); ok && m["set"] == true {
		return types.Int64Value(n)
	}
	return types.Int64Null()
}

// secretValues are a secret member's reference and whether a sealed value is stored, as the read shows them: {"set": true} for
// a sealed value, the reference itself for a reference, nothing for none.
func secretValues(raw any) (types.String, types.Bool) {
	m, _ := raw.(map[string]any)
	ref := types.StringNull()
	if r, ok := m["secretRef"].(map[string]any); ok {
		if file, ok := r["file"].(string); ok {
			ref = types.StringValue(file)
		}
	}
	return ref, types.BoolValue(m["set"] == true)
}

func nullOf(f field) attr.Value {
	switch f.kind {
	case kindString:
		return types.StringNull()
	case kindBool:
		return types.BoolNull()
	case kindInt:
		return types.Int64Null()
	case kindStrings:
		return types.ListNull(types.StringType)
	case kindObject:
		return types.ObjectNull(objectType(f.fields).AttrTypes)
	case kindObjects:
		return types.ListNull(objectType(f.fields))
	}
	return types.StringNull()
}

// zero reports whether a value is known and a zero: what the server's encoding leaves out.
func zero(v attr.Value) bool {
	if v == nil || v.IsNull() || v.IsUnknown() {
		return false
	}
	switch x := v.(type) {
	case types.String:
		return x.ValueString() == ""
	case types.Bool:
		return !x.ValueBool()
	case types.Int64:
		return x.ValueInt64() == 0
	case types.List:
		return len(x.Elements()) == 0
	case types.Object:
		for _, c := range x.Attributes() {
			if !c.IsNull() && !zero(c) {
				return false
			}
		}
		return true
	}
	return false
}

func objectAttrs(v attr.Value) map[string]attr.Value {
	if o, ok := v.(types.Object); ok && !o.IsNull() && !o.IsUnknown() {
		return o.Attributes()
	}
	return map[string]attr.Value{}
}

func listElems(v attr.Value) []attr.Value {
	if l, ok := v.(types.List); ok && !l.IsNull() && !l.IsUnknown() {
		return l.Elements()
	}
	return nil
}

func intValue(raw any) (int64, bool) {
	switch n := raw.(type) {
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case float64:
		return int64(n), n == float64(int64(n))
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

// documentOf is the document of the values: every member whose value is known and not null. A secret gives its reference; its
// value is added by the write that must send it (R-TFP-008).
func documentOf(fs []field, vals map[string]attr.Value) map[string]any {
	out := map[string]any{}
	for _, f := range fs {
		if f.kind == kindSecret {
			if ref, ok := vals[f.name+suffixSecretRef].(types.String); ok && known(ref) {
				out[f.json] = map[string]any{"secretRef": map[string]any{"file": ref.ValueString()}}
			}
			continue
		}
		if f.kind == kindNamedValues {
			if j, ok := namedDocument(f, vals, nil); ok {
				out[f.json] = j
			}
			continue
		}
		if j, ok := jsonOf(f, vals[f.name]); ok {
			out[f.json] = j
		}
	}
	return out
}

// jsonOf is a value's JSON; false for a value that is null or unknown. The 0 that stands for the API's null is null.
func jsonOf(f field, v attr.Value) (any, bool) {
	if v == nil || v.IsNull() || v.IsUnknown() {
		return nil, false
	}
	switch f.kind {
	case kindString:
		return v.(types.String).ValueString(), true
	case kindBool:
		return v.(types.Bool).ValueBool(), true
	case kindInt:
		n := v.(types.Int64).ValueInt64()
		if n == 0 && f.zeroIsNull != "" {
			return nil, true
		}
		return n, true
	case kindStrings:
		out := []any{}
		for _, e := range v.(types.List).Elements() {
			if s, ok := e.(types.String); ok && known(s) {
				out = append(out, s.ValueString())
			}
		}
		return out, true
	case kindObject:
		return documentOf(f.fields, v.(types.Object).Attributes()), true
	case kindObjects:
		out := []any{}
		for _, e := range v.(types.List).Elements() {
			out = append(out, documentOf(f.fields, objectAttrs(e)))
		}
		return out, true
	}
	return nil, false
}

// patchOf is the merge patch from the state's values to the plan's (Q-TFP-6): an object member that both hold is compared member
// by member, every other member whose planned value differs is sent whole, and a member the plan does not know is not sent. A nullable
// member the plan holds as null is sent as null, which clears it (Q-TFP-7790); the plan keeps every other value the configuration
// leaves out.
func patchOf(fs []field, state, plan map[string]attr.Value) map[string]any {
	out := map[string]any{}
	for _, f := range fs {
		if f.kind == kindSecret {
			p, _ := plan[f.name+suffixSecretRef].(types.String)
			if known(p) && !p.Equal(state[f.name+suffixSecretRef]) {
				out[f.json] = map[string]any{"secretRef": map[string]any{"file": p.ValueString()}}
			}
			continue
		}
		if f.kind == kindNamedValues {
			pj, ok := namedDocument(f, plan, nil)
			if sj, _ := namedDocument(f, state, nil); ok && !reflect.DeepEqual(pj, sj) {
				out[f.json] = pj
			}
			continue
		}
		p, s := plan[f.name], state[f.name]
		pj, ok := jsonOf(f, p)
		if !ok {
			if f.nullable && p != nil && p.IsNull() && s != nil && !s.IsNull() {
				out[f.json] = nil
			}
			continue
		}
		if f.kind == kindObject {
			if _, held := jsonOf(f, s); held {
				if sub := patchOf(f.fields, objectAttrs(s), objectAttrs(p)); len(sub) > 0 {
					out[f.json] = sub
				}
				continue
			}
		}
		if sj, _ := jsonOf(f, s); !reflect.DeepEqual(pj, sj) {
			out[f.json] = pj
		}
	}
	return out
}

// pathOf is the attribute a JSON pointer into the document names, as deep as the table describes it; a pointer at or below a
// secret member names its write-only argument.
func pathOf(fs []field, pointer string) (path.Path, bool) {
	segs := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	var p path.Path
	var names []string
	for i := 0; i < len(segs); i++ {
		f, ok := fieldNamed(fs, segs[i])
		if !ok {
			return p, i > 0
		}
		if f.kind == kindSecret {
			return path.Root(secretMember{parents: names, f: f}.woName()), true
		}
		if f.kind == kindNamedValues {
			// The element's index is its place in the list the write sent, plain and sensitive together: the list names it.
			if i == 0 {
				return path.Root(f.name), true
			}
			return p.AtName(f.name), true
		}
		if i == 0 {
			p = path.Root(f.name)
		} else {
			p = p.AtName(f.name)
		}
		names = append(names, f.name)
		if f.kind != kindStrings && f.kind != kindObjects {
			fs = f.fields
			continue
		}
		if i+1 < len(segs) {
			n, err := strconv.Atoi(segs[i+1])
			if err != nil {
				return p, true
			}
			p = p.AtListIndex(n)
			i++
		}
		fs = f.fields
	}
	return p, len(segs) > 0 && segs[0] != ""
}

func fieldNamed(fs []field, jsonName string) (field, bool) {
	for _, f := range fs {
		if f.json == jsonName {
			return f, true
		}
	}
	return field{}, false
}

// problemFields maps the pointers of a problem's errors[] to the attributes the table and own name, for diagnose.
func problemFields(body []byte, fs []field, own attrs) attrs {
	var p struct {
		Errors []struct {
			Pointer string `json:"pointer"`
		} `json:"errors"`
	}
	out := attrs{}
	for k, v := range own {
		out[k] = v
	}
	if json.Unmarshal(body, &p) != nil {
		return out
	}
	for _, e := range p.Errors {
		if _, ok := out[e.Pointer]; ok {
			continue
		}
		if at, ok := pathOf(fs, e.Pointer); ok {
			out[e.Pointer] = at
		}
	}
	return out
}
