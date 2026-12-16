package tools

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The API half of the registry, read from api/openapi.yaml through kin-openapi (R-AGENT-010, R-AGENT-012): the read operations, each
// with its parameters and its answer as JSON schema, and the operations the forms submit, each with its
// input schema. It is built at the first turn that needs it, not at the start: an installation whose assistant is off never reads
// the document a second time.

// Operation is an operation of the API as the registry holds it.
type Operation struct {
	ID      string
	Method  string
	Path    string
	Summary string
	// Params is the JSON schema of the operation's path and query parameters, an object.
	Params map[string]any
	// Input is a form's input as the model reads it: the JSON body without secret and read-only members, or, for an operation
	// without a JSON body, its query parameters. Nil for a read operation.
	Input map[string]any
	// Secrets are the secret members of the input as dotted paths ("remote.password"), which a fill never sets (R-AGENT-005).
	Secrets []string

	params *jsonschema.Schema
	// check is the input with every member optional and every secret member refused, built at the first fill.
	check     func() (*jsonschema.Schema, error)
	full      map[string]any // the input as the document has it, secret members included, for the check of a fill
	answer    map[string]any // the JSON schema of a read's 200 answer
	pathNames []string
}

// apiIndex is the document's operations below /api/v1/.
type apiIndex struct {
	reads   map[string]*Operation
	readIDs []string
	ops     map[string]*Operation // every operation, by operationId, for the forms
	// defs are the component schemas, for the filter of read answers.
	defs map[string]map[string]any
}

// lazyAPI builds the index once, from the document spec returns.
type lazyAPI struct {
	once sync.Once
	spec func() []byte
	idx  *apiIndex
	err  error
}

func (l *lazyAPI) get() (*apiIndex, error) {
	l.once.Do(func() { l.idx, l.err = buildAPI(l.spec()) })
	return l.idx, l.err
}

const componentRef = "#/components/schemas/"

// converter turns the document's schemas into JSON schema documents: a component is a member of $defs, referenced as #/$defs/<name>.
type converter struct {
	doc *openapi3.T
	raw map[string]map[string]any
}

// component is a component schema as JSON, its references rewritten.
func (c *converter) component(name string) (map[string]any, error) {
	if m, ok := c.raw[name]; ok {
		return m, nil
	}
	ref := c.doc.Components.Schemas[name]
	if ref == nil || ref.Value == nil {
		return nil, fmt.Errorf("the schema %s is not in the document", name)
	}
	m, err := c.marshal(ref.Value)
	if err != nil {
		return nil, fmt.Errorf("the schema %s: %w", name, err)
	}
	c.raw[name] = m
	return m, nil
}

// schema is a schema reference as JSON: a component's {"$ref": "#/$defs/<name>"}, else the schema itself.
func (c *converter) schema(ref *openapi3.SchemaRef) (map[string]any, error) {
	if ref == nil {
		return map[string]any{}, nil
	}
	if name, ok := strings.CutPrefix(ref.Ref, componentRef); ok {
		return map[string]any{"$ref": "#/$defs/" + name}, nil
	}
	if ref.Value == nil {
		return nil, fmt.Errorf("the reference %s is not resolved", ref.Ref)
	}
	return c.marshal(ref.Value)
}

func (c *converter) marshal(s *openapi3.Schema) (map[string]any, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	rewriteRefs(m)
	return m, nil
}

// rewriteRefs points every component reference below v at $defs.
func rewriteRefs(v any) {
	switch x := v.(type) {
	case map[string]any:
		if r, ok := x["$ref"].(string); ok {
			if name, ok := strings.CutPrefix(r, componentRef); ok {
				x["$ref"] = "#/$defs/" + name
			}
		}
		for _, e := range x {
			rewriteRefs(e)
		}
	case []any:
		for _, e := range x {
			rewriteRefs(e)
		}
	}
}

// refName is the component a {"$ref"} names, or "".
func refName(m map[string]any) string {
	r, _ := m["$ref"].(string)
	name, _ := strings.CutPrefix(r, "#/$defs/")
	return name
}

// document is root with the $defs of every component it reaches.
func (c *converter) document(root map[string]any) (map[string]any, error) {
	defs := map[string]any{}
	var visit func(v any) error
	visit = func(v any) error {
		switch x := v.(type) {
		case map[string]any:
			if name := refName(x); name != "" {
				if _, seen := defs[name]; !seen {
					m, err := c.component(name)
					if err != nil {
						return err
					}
					defs[name] = m
					if err := visit(m); err != nil {
						return err
					}
				}
			}
			for k, e := range x {
				if k == "$defs" {
					continue
				}
				if err := visit(e); err != nil {
					return err
				}
			}
		case []any:
			for _, e := range x {
				if err := visit(e); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(root); err != nil {
		return nil, err
	}
	out := make(map[string]any, len(root)+1)
	for k, v := range root {
		out[k] = v
	}
	if len(defs) > 0 {
		out["$defs"] = defs
	}
	return out, nil
}

// jsonMedia is the JSON member of a content map: application/json, a merge patch or another +json type.
func jsonMedia(content openapi3.Content) *openapi3.MediaType {
	if mt := content["application/json"]; mt != nil {
		return mt
	}
	keys := make([]string, 0, len(content))
	for k := range content {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.HasSuffix(k, "+json") && !strings.HasPrefix(k, "application/problem") {
			return content[k]
		}
	}
	return nil
}

func buildAPI(spec []byte) (*apiIndex, error) {
	if len(spec) == 0 {
		return nil, errors.New("tools: no API document")
	}
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData(spec)
	if err != nil {
		return nil, fmt.Errorf("tools: the API document: %w", err)
	}
	c := &converter{doc: doc, raw: map[string]map[string]any{}}
	idx := &apiIndex{reads: map[string]*Operation{}, ops: map[string]*Operation{}}
	for path, item := range doc.Paths.Map() {
		if !strings.HasPrefix(path, "/api/v1/") {
			continue
		}
		for method, op := range item.Operations() {
			if op.OperationID == "" {
				continue
			}
			o, err := c.operation(method, path, item, op)
			if err != nil {
				return nil, fmt.Errorf("tools: %s: %w", op.OperationID, err)
			}
			idx.ops[o.ID] = o
			if method == "GET" && answersJSON(op) {
				idx.reads[o.ID] = o
				idx.readIDs = append(idx.readIDs, o.ID)
			}
		}
	}
	sort.Strings(idx.readIDs)
	if err := idx.secrets(c); err != nil {
		return nil, err
	}
	return idx, nil
}

// answersJSON is an operation with a success answer in JSON: a download, a stream or a text is no read operation.
func answersJSON(op *openapi3.Operation) bool {
	if op.Responses == nil {
		return false
	}
	for code, r := range op.Responses.Map() {
		if strings.HasPrefix(code, "2") && r.Value != nil && jsonMedia(r.Value.Content) != nil {
			return true
		}
	}
	return false
}

func (c *converter) operation(method, path string, item *openapi3.PathItem, op *openapi3.Operation) (*Operation, error) {
	o := &Operation{ID: op.OperationID, Method: method, Path: path, Summary: op.Summary}
	props := map[string]any{}
	query := map[string]any{}
	var required, queryRequired []string
	params := append(openapi3.Parameters{}, item.Parameters...)
	params = append(params, op.Parameters...)
	for _, p := range params {
		if p.Value == nil || (p.Value.In != "path" && p.Value.In != "query") {
			continue
		}
		s, err := c.schema(p.Value.Schema)
		if err != nil {
			return nil, err
		}
		if p.Value.Description != "" {
			s = withDescription(s, p.Value.Description)
		}
		props[p.Value.Name] = s
		if p.Value.In == "path" {
			o.pathNames = append(o.pathNames, p.Value.Name)
			required = append(required, p.Value.Name)
			continue
		}
		query[p.Value.Name] = s
		if p.Value.Required {
			required = append(required, p.Value.Name)
			queryRequired = append(queryRequired, p.Value.Name)
		}
	}
	doc, err := c.document(object(props, required...))
	if err != nil {
		return nil, err
	}
	o.Params = clean(doc).(map[string]any)
	if o.params, err = compile("params/"+o.ID, o.Params); err != nil {
		return nil, err
	}
	var input map[string]any
	if rb := op.RequestBody; rb != nil && rb.Value != nil {
		if mt := jsonMedia(rb.Value.Content); mt != nil {
			if input, err = c.schema(patched(mt.Schema, item)); err != nil {
				return nil, err
			}
		}
	}
	if input == nil {
		input = object(query, queryRequired...)
	}
	full, err := c.document(input)
	if err != nil {
		return nil, err
	}
	o.Input, o.Secrets = presented(full), secretPaths(full)
	o.full = full
	o.check = sync.OnceValues(func() (*jsonschema.Schema, error) { return compile("form/"+o.ID, checked(full)) })
	if method == "GET" && op.Responses != nil {
		if r := op.Responses.Status(200); r != nil && r.Value != nil {
			if mt := jsonMedia(r.Value.Content); mt != nil {
				if o.answer, err = c.schema(mt.Schema); err != nil {
					return nil, err
				}
			}
		}
	}
	return o, nil
}

// patched is a body's schema, or, for a merge patch that declares a free object, the schema of the resource the GET of the same
// path answers: a merge patch is a part of that document (RFC 7396), and its members are what the form edits.
func patched(body *openapi3.SchemaRef, item *openapi3.PathItem) *openapi3.SchemaRef {
	if body == nil || body.Ref != "" || body.Value == nil || len(body.Value.Properties) > 0 || len(body.Value.OneOf)+len(body.Value.AnyOf)+len(body.Value.AllOf) > 0 {
		return body
	}
	if item.Get == nil || item.Get.Responses == nil {
		return body
	}
	if r := item.Get.Responses.Status(200); r != nil && r.Value != nil {
		if mt := jsonMedia(r.Value.Content); mt != nil && mt.Schema != nil {
			return mt.Schema
		}
	}
	return body
}

// withDescription is s with a description, wrapped where s is a reference.
func withDescription(s map[string]any, d string) map[string]any {
	if refName(s) != "" {
		return map[string]any{"allOf": []any{s}, "description": d}
	}
	out := make(map[string]any, len(s)+1)
	for k, v := range s {
		out[k] = v
	}
	out["description"] = d
	return out
}

// compile compiles a JSON schema document of draft 2020-12.
func compile(name string, doc map[string]any) (*jsonschema.Schema, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	url := "quader:agent/" + name + ".json"
	if err := c.AddResource(url, v); err != nil {
		return nil, err
	}
	return c.Compile(url)
}

// FormSecrets are the secret members of each of forms' inputs as dotted paths ("remote.password", "headers[].value"), as the API
// document marks them (R-AGENT-005): what the browser's fill of a form refuses and leaves out of the values a turn carries. A form
// whose input holds no secret is left out.
func FormSecrets(spec []byte, forms []string) (map[string][]string, error) {
	idx, err := buildAPI(spec)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, id := range forms {
		if o := idx.ops[id]; o != nil && len(o.Secrets) > 0 {
			out[id] = o.Secrets
		}
	}
	return out, nil
}
