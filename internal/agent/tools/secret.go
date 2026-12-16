package tools

import (
	"fmt"
	"sort"
	"strings"
)

// Secret fields (R-AGENT-005): a member whose schema is a SecretField, writeOnly, x-quader-secret or of the format password. Such a
// member is never in a form's input, a fill that names it is refused, and a read answer loses it before the model reads it.

// secretSchema is a schema that is itself a secret field; defs resolves a reference, seen guards a cycle.
func secretSchema(s map[string]any, defs func(string) map[string]any, seen map[string]bool) bool {
	if s == nil {
		return false
	}
	if s["writeOnly"] == true || s["x-quader-secret"] == true || s["format"] == "password" {
		return true
	}
	if name := refName(s); name != "" {
		if name == "SecretField" {
			return true
		}
		if seen[name] {
			return false
		}
		seen[name] = true
		return secretSchema(defs(name), defs, seen)
	}
	for _, k := range []string{"oneOf", "anyOf", "allOf"} {
		list, _ := s[k].([]any)
		for _, b := range list {
			if m, ok := b.(map[string]any); ok && secretSchema(m, defs, seen) {
				return true
			}
		}
	}
	return false
}

// docDefs resolves a reference within a document's $defs.
func docDefs(doc map[string]any) func(string) map[string]any {
	defs, _ := doc["$defs"].(map[string]any)
	return func(name string) map[string]any {
		m, _ := defs[name].(map[string]any)
		return m
	}
}

// dropped are the keys of the document's schemas the model and the check need not read: examples, the vendor extensions,
// OpenAPI's discriminator.
func dropped(k string) bool {
	return k == "example" || k == "examples" || k == "discriminator" || strings.HasPrefix(k, "x-")
}

// rewrite copies a schema document, every schema object passing through fn after its children; a property schema fn returns nil
// for is removed.
func rewrite(v any, fn func(map[string]any) map[string]any, prop func(name string, s map[string]any) (map[string]any, bool)) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			if dropped(k) {
				continue
			}
			switch k {
			case "properties":
				props, _ := e.(map[string]any)
				kept := make(map[string]any, len(props))
				for name, ps := range props {
					m, ok := ps.(map[string]any)
					if !ok {
						kept[name] = ps
						continue
					}
					if repl, keep := prop(name, m); keep {
						kept[name] = rewrite(repl, fn, prop)
					}
				}
				out[k] = kept
			case "$defs":
				defs, _ := e.(map[string]any)
				copied := make(map[string]any, len(defs))
				for name, d := range defs {
					copied[name] = rewrite(d, fn, prop)
				}
				out[k] = copied
			case "enum", "const", "default", "required":
				out[k] = e
			default:
				out[k] = rewrite(e, fn, prop)
			}
		}
		return fn(out)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = rewrite(e, fn, prop)
		}
		return out
	}
	return v
}

// clean is a schema without examples, extensions and discriminators.
func clean(v any) any {
	return rewrite(v, func(m map[string]any) map[string]any { return m }, func(_ string, s map[string]any) (map[string]any, bool) { return s, true })
}

// presented is a form's input as the model reads it: without secret and read-only members, and without descriptions where it
// would not fit a tool's result whole.
func presented(doc map[string]any) map[string]any {
	defs := docDefs(doc)
	gone := map[string]bool{}
	out := rewrite(doc, func(m map[string]any) map[string]any {
		if req, ok := m["required"].([]any); ok {
			kept := make([]any, 0, len(req))
			props, _ := m["properties"].(map[string]any)
			for _, r := range req {
				name, _ := r.(string)
				if _, ok := props[name]; ok || !gone[name] {
					kept = append(kept, r)
				}
			}
			m["required"] = kept
		}
		return m
	}, func(name string, s map[string]any) (map[string]any, bool) {
		if s["readOnly"] == true {
			gone[name] = true
			return nil, false
		}
		if secretSchema(s, defs, map[string]bool{}) {
			gone[name] = true
			return nil, false
		}
		return s, true
	}).(map[string]any)
	if len(marshal(out)) > presentedMax {
		out = rewrite(out, func(m map[string]any) map[string]any {
			delete(m, "description")
			return m
		}, func(_ string, s map[string]any) (map[string]any, bool) { return s, true }).(map[string]any)
	}
	return out
}

// presentedMax is the size of a form's input above which its descriptions go: ui_catalog's answer fits the 32 KiB of a tool's result.
const presentedMax = 24 << 10

// secretPaths are the secret members of a form's input as dotted paths ("remote.password"), for the model: what it never fills.
func secretPaths(doc map[string]any) []string {
	defs := docDefs(doc)
	found := map[string]bool{}
	var visit func(s map[string]any, at string, onPath map[string]bool, depth int)
	visit = func(s map[string]any, at string, onPath map[string]bool, depth int) {
		if s == nil || depth > 8 {
			return
		}
		if name := refName(s); name != "" {
			if onPath[name] {
				return
			}
			onPath[name] = true
			visit(defs(name), at, onPath, depth+1)
			delete(onPath, name)
		}
		for _, k := range []string{"allOf", "oneOf", "anyOf"} {
			list, _ := s[k].([]any)
			for _, b := range list {
				m, _ := b.(map[string]any)
				visit(m, at, onPath, depth+1)
			}
		}
		props, _ := s["properties"].(map[string]any)
		for name, ps := range props {
			m, _ := ps.(map[string]any)
			p := name
			if at != "" {
				p = at + "." + name
			}
			if m != nil && secretSchema(m, defs, map[string]bool{}) {
				found[p] = true
				continue
			}
			visit(m, p, onPath, depth+1)
		}
		if items, ok := s["items"].(map[string]any); ok {
			visit(items, at+"[]", onPath, depth+1)
		}
		if addl, ok := s["additionalProperties"].(map[string]any); ok {
			visit(addl, at+".*", onPath, depth+1)
		}
	}
	visit(doc, "", map[string]bool{}, 0)
	out := make([]string, 0, len(found))
	for p := range found {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// secretIn is the JSON pointer of the first member of v whose schema in the document is a secret field, or "".
func secretIn(v any, s map[string]any, defs func(string) map[string]any, at string, depth int) string {
	if s == nil || depth > 64 {
		return ""
	}
	if name := refName(s); name != "" {
		return secretIn(v, defs(name), defs, at, depth+1)
	}
	for _, k := range []string{"allOf", "oneOf", "anyOf"} {
		list, _ := s[k].([]any)
		for _, b := range list {
			m, _ := b.(map[string]any)
			if p := secretIn(v, m, defs, at, depth+1); p != "" {
				return p
			}
		}
	}
	switch x := v.(type) {
	case map[string]any:
		props, _ := s["properties"].(map[string]any)
		addl, _ := s["additionalProperties"].(map[string]any)
		names := make([]string, 0, len(x))
		for name := range x {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			ms, _ := props[name].(map[string]any)
			if ms == nil {
				ms = addl
			}
			if ms == nil {
				continue
			}
			if secretSchema(ms, defs, map[string]bool{}) {
				return at + "/" + name
			}
			if p := secretIn(x[name], ms, defs, at+"/"+name, depth+1); p != "" {
				return p
			}
		}
	case []any:
		items, _ := s["items"].(map[string]any)
		for i, e := range x {
			if p := secretIn(e, items, defs, fmt.Sprintf("%s/%d", at, i), depth+1); p != "" {
				return p
			}
		}
	}
	return ""
}

// checked is a form's input as a fill is checked against it: every member optional, a oneOf an anyOf (a part of a body may fit
// several branches), and a secret or read-only member refused.
func checked(doc map[string]any) map[string]any {
	defs := docDefs(doc)
	return rewrite(doc, func(m map[string]any) map[string]any {
		delete(m, "required")
		if one, ok := m["oneOf"]; ok {
			delete(m, "oneOf")
			m["anyOf"] = one
		}
		return m
	}, func(_ string, s map[string]any) (map[string]any, bool) {
		if s["readOnly"] == true || secretSchema(s, defs, map[string]bool{}) {
			return map[string]any{"not": map[string]any{}, "description": "a secret or read-only field: the user types it"}, true
		}
		return s, true
	}).(map[string]any)
}

// secrets keeps of the document what the filter of read answers needs: the components that hold a secret member somewhere below
// them, and the answer schema of the reads whose answer can hold one.
func (idx *apiIndex) secrets(c *converter) error {
	for name := range c.doc.Components.Schemas {
		if _, err := c.component(name); err != nil {
			return err
		}
	}
	lookup := func(name string) map[string]any { return c.raw[name] }
	memo := map[string]int{} // 0 unknown, 1 being computed, 2 no, 3 yes
	var holds func(v any) bool
	holds = func(v any) bool {
		switch x := v.(type) {
		case map[string]any:
			if secretSchema(x, lookup, map[string]bool{}) {
				return true
			}
			if name := refName(x); name != "" {
				switch memo[name] {
				case 1, 2:
					return false
				case 3:
					return true
				}
				memo[name] = 1
				yes := holds(c.raw[name])
				memo[name] = 2
				if yes {
					memo[name] = 3
				}
				return yes
			}
			for k, e := range x {
				if k != "enum" && k != "const" && k != "default" && k != "example" && k != "examples" && holds(e) {
					return true
				}
			}
		case []any:
			for _, e := range x {
				if holds(e) {
					return true
				}
			}
		}
		return false
	}
	idx.secretDefs = map[string]map[string]any{}
	for name, m := range c.raw {
		if holds(map[string]any{"$ref": "#/$defs/" + name}) {
			idx.secretDefs[name] = m
		}
	}
	for _, o := range idx.ops {
		if o.answer != nil && !holds(o.answer) {
			o.answer = nil
		}
	}
	return nil
}

// filterAnswer removes from a read's answer every member whose schema is a secret field. Where the answer can hold none, it is
// returned as it is.
func (idx *apiIndex) filterAnswer(o *Operation, v any) any {
	if o.answer == nil {
		return v
	}
	return idx.walk(v, o.answer, 0)
}

func (idx *apiIndex) def(name string) map[string]any { return idx.secretDefs[name] }

// walk filters v by the schema s; a reference to a component that holds no secret ends the walk there.
func (idx *apiIndex) walk(v any, s map[string]any, depth int) any {
	if s == nil || depth > 64 {
		return v
	}
	if name := refName(s); name != "" {
		d := idx.def(name)
		if d == nil {
			return v
		}
		return idx.walk(v, d, depth+1)
	}
	for _, k := range []string{"allOf", "oneOf", "anyOf"} {
		list, _ := s[k].([]any)
		for _, b := range list {
			if m, ok := b.(map[string]any); ok {
				v = idx.walk(v, m, depth+1)
			}
		}
	}
	switch x := v.(type) {
	case map[string]any:
		props, _ := s["properties"].(map[string]any)
		addl, _ := s["additionalProperties"].(map[string]any)
		for name, member := range x {
			ms, _ := props[name].(map[string]any)
			if ms == nil {
				ms = addl
			}
			if ms == nil {
				continue
			}
			if secretSchema(ms, idx.def, map[string]bool{}) {
				delete(x, name)
				continue
			}
			x[name] = idx.walk(member, ms, depth+1)
		}
	case []any:
		items, _ := s["items"].(map[string]any)
		for i, e := range x {
			x[i] = idx.walk(e, items, depth+1)
		}
	}
	return v
}
