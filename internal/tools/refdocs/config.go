package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// configKey is one key of a configuration tree, or one field of the elements of a list of objects (path `list[].field`).
type configKey struct {
	path, typ, def, env, doc string
}

// configurationPage is the page of every key of the main installation's tree (schema.json) and of the Bastion's (bastion.schema.json).
func configurationPage(mainSchema, bastionSchema []byte) ([]byte, error) {
	mainKeys, err := configKeys(mainSchema)
	if err != nil {
		return nil, fmt.Errorf("schema.json: %w", err)
	}
	bastionKeys, err := configKeys(bastionSchema)
	if err != nil {
		return nil, fmt.Errorf("bastion.schema.json: %w", err)
	}
	d := newDoc("Configuration keys",
		"Every key of the configuration file of this version, with its type, default and environment variable.")
	d.para("Where Quader reads its configuration, which source wins and how a key becomes a variable: " +
		"[Configuration](../operate/configuration.md). With the chart, the keys go under the value `config` " +
		"([Helm values](helm-values.md)). A duration is written `500ms`, `30s` or `1h30m`; a size `512KiB`, `16MiB`, `1GiB` or a number of " +
		"bytes. A list or a map takes a JSON value in its variable.")
	for _, g := range groupKeys(mainKeys) {
		d.heading(code(g.name))
		d.open(count(len(g.keys), "key", "keys"))
		d.table(configHead(), configRows(g.keys))
		d.close()
	}
	d.heading("Bastion")
	d.para("A Bastion reads a tree of its own; the chart `quader-bastion` renders it from its value `config`.")
	for _, g := range groupKeys(bastionKeys) {
		d.open(g.name + " · " + count(len(g.keys), "key", "keys"))
		d.table(configHead(), configRows(g.keys))
		d.close()
	}
	return d.done("`internal/config/schema.json` and `bastion.schema.json`"), nil
}

func configHead() []string { return []string{"Key and variable", "Type and default", "Description"} }

func configRows(keys []configKey) [][]string {
	rows := make([][]string, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, []string{strings.TrimSpace(code(k.path) + " " + code(k.env)), typeAndDefault(k), cell(k.doc)})
	}
	return rows
}

// keyGroup is the keys below one top-level key.
type keyGroup struct {
	name string
	keys []configKey
}

func groupKeys(keys []configKey) []keyGroup {
	var out []keyGroup
	for _, k := range keys {
		top, _, _ := strings.Cut(k.path, ".")
		top, _, _ = strings.Cut(top, "[")
		if len(out) == 0 || out[len(out)-1].name != top {
			out = append(out, keyGroup{name: top})
		}
		out[len(out)-1].keys = append(out[len(out)-1].keys, k)
	}
	return out
}

// configKeys lists every key of a JSON Schema of the configuration in the order of its paths: a node with x-quader-env is a key, an
// object without it a section; the fields of a list of objects follow their list.
func configKeys(schema []byte) ([]configKey, error) {
	dec := json.NewDecoder(bytes.NewReader(schema))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, err
	}
	var out []configKey
	if err := walkSchema(root, "", &out); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no key")
	}
	return out, nil
}

func walkSchema(node map[string]any, prefix string, out *[]configKey) error {
	props, _ := node["properties"].(map[string]any)
	names := make([]string, 0, len(props))
	for n := range props {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		child, ok := props[name].(map[string]any)
		if !ok {
			return fmt.Errorf("%s%s: not an object", prefix, name)
		}
		path := prefix + name
		env, isKey := child["x-quader-env"].(string)
		if !isKey {
			if child["type"] != "object" {
				return fmt.Errorf("%s: neither a key nor a section", path)
			}
			if err := walkSchema(child, path+".", out); err != nil {
				return err
			}
			continue
		}
		*out = append(*out, configKey{path: path, typ: keyType(child, isRequired(node, name)), def: defaultText(child), env: env, doc: str(child["description"])})
		if items, ok := child["items"].(map[string]any); ok && items["type"] == "object" {
			fields, _ := items["properties"].(map[string]any)
			fnames := make([]string, 0, len(fields))
			for f := range fields {
				fnames = append(fnames, f)
			}
			sort.Strings(fnames)
			for _, f := range fnames {
				fn, _ := fields[f].(map[string]any)
				*out = append(*out, configKey{path: path + "[]." + f, typ: keyType(fn, isRequired(items, f)), def: defaultText(fn), doc: str(fn["description"])})
			}
		}
	}
	return nil
}

func isRequired(parent map[string]any, name string) bool {
	req, _ := parent["required"].([]any)
	for _, r := range req {
		if r == name {
			return true
		}
	}
	return false
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// keyType is the type of a key as a reader writes it: duration, size, one of the allowed values, a number with its bounds, a list.
func keyType(n map[string]any, required bool) string {
	var t string
	switch {
	case n["x-quader-type"] == "duration":
		t = "duration" + bounds(str(n["x-quader-minimum"]), str(n["x-quader-maximum"]))
	case n["x-quader-type"] == "bytes":
		t = "size" + bounds(str(n["x-quader-minimum"]), str(n["x-quader-maximum"]))
	case n["x-quader-secret"] == "file-only":
		t = "path of a secret file"
	case n["enum"] != nil:
		var vals []string
		for _, v := range n["enum"].([]any) {
			vals = append(vals, "`"+fmt.Sprint(v)+"`")
		}
		t = "one of " + strings.Join(vals, ", ")
	default:
		switch n["type"] {
		case "integer", "number":
			t = n["type"].(string) + bounds(num(n["minimum"]), num(n["maximum"]))
		case "string":
			t = "string"
			if lo, hi := num(n["minLength"]), num(n["maxLength"]); hi != "" {
				t += bounds(lo, hi) + " characters"
			}
		case "boolean":
			t = "boolean"
		case "array":
			t = "list"
			if items, _ := n["items"].(map[string]any); items["type"] == "object" {
				t = "list of objects"
			}
		case "object":
			t = "map"
		default:
			t = fmt.Sprint(n["type"])
		}
	}
	if required {
		t += ", required"
	}
	return t
}

func num(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// bounds is the range of a value: ", 1 to 10", ", at least 1", ", at most 10" or nothing.
func bounds(lo, hi string) string {
	switch {
	case lo != "" && hi != "":
		return ", " + lo + " to " + hi
	case lo != "":
		return ", at least " + lo
	case hi != "":
		return ", at most " + hi
	}
	return ""
}

// defaultText is the default of a key as JSON, a string as it is written; "" when the key has none.
func defaultText(n map[string]any) string {
	v, ok := n["default"]
	if !ok {
		return ""
	}
	if s, isString := v.(string); isString {
		if s == "" {
			return `""`
		}
		return s
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimSpace(b.String())
}

// typeAndDefault is the cell of a key's type and its default: "duration, 1h to 24h; default `2h`".
func typeAndDefault(k configKey) string {
	if k.def == "" {
		return cell(k.typ)
	}
	return cell(k.typ) + "; default " + code(k.def)
}
